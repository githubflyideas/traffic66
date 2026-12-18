// Package s3 is the small part of the Amazon S3 API that backups need:
// putting, getting, listing and deleting objects, with large objects sent
// in parts. Requests are signed with AWS Signature Version 4, which the
// S3-compatible stores take too, so no SDK is linked in.
package s3

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PartSize is the size of the parts a large object is sent in, and so the
// memory one upload holds. With S3's limit of 10,000 parts it allows
// objects of up to 160 GiB.
const PartSize = 16 << 20

// Client talks to one bucket.
type Client struct {
	// Endpoint is the service address, such as https://s3.eu-west-1.amazonaws.com
	// or the address of an S3-compatible store. Empty means AWS in Region.
	Endpoint  string
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
	Token     string // a session token, for temporary credentials
	// PathStyle puts the bucket in the path (endpoint/bucket/key) instead of
	// the host name (bucket.endpoint/key); most self-hosted stores need it.
	PathStyle bool
	// SSE asks the store to encrypt what is written with its own keys:
	// "AES256" (keys the store manages) or "aws:kms" (a KMS key, SSEKey
	// or the account's default). Empty leaves it to the bucket's default.
	SSE    string
	SSEKey string
	HTTP   *http.Client // defaultHTTP when nil
	now    func() time.Time
	wait   func(context.Context, time.Duration) error // between tries; a test makes it instant
}

// defaultHTTP gives up on a store that does not connect or answer, so one
// stalled connection cannot hold a backup forever. There is no limit on a
// whole request: a part of PartSize takes as long as the link needs.
var defaultHTTP = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout:   30 * time.Second,
	ResponseHeaderTimeout: 2 * time.Minute,
	ExpectContinueTimeout: time.Second,
	IdleConnTimeout:       90 * time.Second,
	MaxIdleConnsPerHost:   4,
	ForceAttemptHTTP2:     true,
}}

// tries is how many times a request is sent before its error is returned,
// when the error is one a later try can get past (see retryable).
const tries = 4

// Object is one entry of a listing.
type Object struct {
	Key  string
	Size int64
}

// Error is an error answer of the service.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("S3 answered %d", e.Status)
	}
	return fmt.Sprintf("S3 answered %d %s: %s", e.Status, e.Code, e.Message)
}

// NotFound reports whether err is the service saying the object is not there.
func NotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Status == http.StatusNotFound || e.Code == "NoSuchKey")
}

// Check says what is missing for the client to work.
func (c *Client) Check() error {
	switch {
	case c.Bucket == "":
		return errors.New("no bucket")
	case c.Region == "":
		return errors.New("no region")
	case c.AccessKey == "" || c.SecretKey == "":
		return errors.New("no credentials: set AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY")
	}
	switch c.SSE {
	case "", "AES256", "aws:kms":
	default:
		return fmt.Errorf("server-side encryption %q is not AES256 or aws:kms", c.SSE)
	}
	if c.SSEKey != "" && c.SSE != "aws:kms" {
		return errors.New("a KMS key is given with aws:kms encryption only")
	}
	if c.Endpoint != "" {
		u, err := url.Parse(c.Endpoint)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return fmt.Errorf("the endpoint %q is not an http:// or https:// address", c.Endpoint)
		}
	}
	return nil
}

func (c *Client) base() *url.URL {
	ep := c.Endpoint
	if ep == "" {
		ep = "https://s3." + c.Region + ".amazonaws.com"
	}
	u, _ := url.Parse(strings.TrimRight(ep, "/"))
	if c.PathStyle {
		u.Path += "/" + c.Bucket
	} else {
		u.Host = c.Bucket + "." + u.Host
	}
	return u
}

func (c *Client) objectURL(key string, q url.Values) *url.URL {
	u := c.base()
	if key != "" {
		u.Path += "/" + key
	} else if u.Path == "" {
		u.Path = "/"
	}
	u.RawQuery = canonicalQuery(q)
	return u
}

// do signs and sends one request whose body is held in memory, and returns
// the answer when it is a success. A failure a later try can get past (a
// lost connection, a busy or failing server) is tried again, after 1, 2
// and 4 seconds.
func (c *Client) do(ctx context.Context, method, key string, q url.Values, body []byte, hdr http.Header) (*http.Response, error) {
	wait := c.wait
	if wait == nil {
		wait = sleep
	}
	for i := 0; ; i++ {
		resp, err := c.once(ctx, method, key, q, body, hdr)
		if err == nil || i == tries-1 || ctx.Err() != nil || !retryable(err) {
			return resp, err
		}
		if werr := wait(ctx, time.Second<<i); werr != nil {
			return nil, err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// retryable says whether a request that failed with err may succeed when
// sent again: the service was busy or failed (429, 5xx, or the codes S3
// gives for a slow or reset upload), or no answer came at all.
func retryable(err error) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Status == http.StatusTooManyRequests || e.Status >= 500 ||
			e.Code == "RequestTimeout" || e.Code == "SlowDown" || e.Code == "InternalError"
	}
	return true
}

// once signs and sends the request one time.
func (c *Client) once(ctx context.Context, method, key string, q url.Values, body []byte, hdr http.Header) (*http.Response, error) {
	u := c.objectURL(key, q)
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.ContentLength = int64(len(body))
	for k, v := range hdr {
		req.Header[k] = v
	}
	sum := sha256.Sum256(body)
	c.sign(req, u, hex.EncodeToString(sum[:]))
	hc := c.HTTP
	if hc == nil {
		hc = defaultHTTP
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		e := &Error{Status: resp.StatusCode}
		var x struct {
			Code    string
			Message string
		}
		if xml.Unmarshal(b, &x) == nil {
			e.Code, e.Message = x.Code, x.Message
		}
		return nil, e
	}
	return resp, nil
}

// sseHeader is what a write that creates an object carries to ask for
// server-side encryption: a single PUT, or the start of a multipart
// upload (the parts follow the upload's setting).
func (c *Client) sseHeader() http.Header {
	if c.SSE == "" {
		return nil
	}
	h := http.Header{"X-Amz-Server-Side-Encryption": {c.SSE}}
	if c.SSEKey != "" {
		h.Set("X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id", c.SSEKey)
	}
	return h
}

// Put stores the bytes read from r under key. A body of up to PartSize is
// sent in one request, a larger one in parts; nothing of a failed upload
// is left behind as an object.
func (c *Client) Put(ctx context.Context, key string, r io.Reader) error {
	buf := make([]byte, PartSize)
	n, err := io.ReadFull(r, buf)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		resp, err := c.do(ctx, http.MethodPut, key, nil, buf[:n], c.sseHeader())
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	}
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, http.MethodPost, key, url.Values{"uploads": {""}}, nil, c.sseHeader())
	if err != nil {
		return err
	}
	var init struct{ UploadId string }
	err = xml.NewDecoder(resp.Body).Decode(&init)
	resp.Body.Close()
	if err != nil || init.UploadId == "" {
		return fmt.Errorf("start of a multipart upload of %s: no upload id (%v)", key, err)
	}
	abort := func(err error) error {
		// the upload is abandoned with a context of its own, so a
		// cancelled backup still cleans up after itself
		actx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if resp, aerr := c.do(actx, http.MethodDelete, key, url.Values{"uploadId": {init.UploadId}}, nil, nil); aerr == nil {
			resp.Body.Close()
		}
		return err
	}
	type part struct {
		Number int    `xml:"PartNumber"`
		ETag   string `xml:"ETag"`
	}
	var parts []part
	for num := 1; ; num++ {
		if num > 10000 {
			return abort(fmt.Errorf("%s is larger than %d parts of %d bytes", key, 10000, PartSize))
		}
		q := url.Values{"partNumber": {strconv.Itoa(num)}, "uploadId": {init.UploadId}}
		resp, err := c.do(ctx, http.MethodPut, key, q, buf[:n], nil)
		if err != nil {
			return abort(err)
		}
		resp.Body.Close()
		parts = append(parts, part{num, resp.Header.Get("ETag")})
		n, err = io.ReadFull(r, buf)
		if err == io.EOF {
			break
		}
		if err != nil && err != io.ErrUnexpectedEOF {
			return abort(err)
		}
	}
	body, _ := xml.Marshal(struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Parts   []part   `xml:"Part"`
	}{Parts: parts})
	resp, err = c.do(ctx, http.MethodPost, key, url.Values{"uploadId": {init.UploadId}}, body, http.Header{"Content-Type": {"application/xml"}})
	if err != nil {
		return abort(err)
	}
	// a completion can fail after the 200 has been sent: the error is then
	// in the body
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	var x struct {
		XMLName xml.Name
		Code    string
		Message string
	}
	if xml.Unmarshal(b, &x) == nil && x.XMLName.Local == "Error" {
		return abort(&Error{Status: resp.StatusCode, Code: x.Code, Message: x.Message})
	}
	return nil
}

// Get opens the object under key. The caller closes it.
func (c *Client) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	resp, err := c.do(ctx, http.MethodGet, key, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// Delete removes the object under key; one that is not there is no error.
func (c *Client) Delete(ctx context.Context, key string) error {
	resp, err := c.do(ctx, http.MethodDelete, key, nil, nil, nil)
	if err != nil {
		if NotFound(err) {
			return nil
		}
		return err
	}
	resp.Body.Close()
	return nil
}

// List returns the objects whose keys start with prefix, in key order.
func (c *Client) List(ctx context.Context, prefix string) ([]Object, error) {
	var out []Object
	token := ""
	for {
		q := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		resp, err := c.do(ctx, http.MethodGet, "", q, nil, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Contents []struct {
				Key  string
				Size int64
			}
			IsTruncated           bool
			NextContinuationToken string
		}
		err = xml.NewDecoder(resp.Body).Decode(&page)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("listing %s: %w", prefix, err)
		}
		for _, o := range page.Contents {
			out = append(out, Object{Key: o.Key, Size: o.Size})
		}
		if !page.IsTruncated || page.NextContinuationToken == "" {
			break
		}
		token = page.NextContinuationToken
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// sign adds the AWS Signature Version 4 headers to req.
func (c *Client) sign(req *http.Request, u *url.URL, payload string) {
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	t := now().UTC()
	amzDate := t.Format("20060102T150405Z")
	day := t.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payload)
	if c.Token != "" {
		req.Header.Set("X-Amz-Security-Token", c.Token)
	}
	req.Host = u.Host
	names := []string{"host"}
	vals := map[string]string{"host": u.Host}
	for k, v := range req.Header {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "x-amz-") || lk == "content-type" {
			names = append(names, lk)
			vals[lk] = strings.TrimSpace(strings.Join(v, ","))
		}
	}
	sort.Strings(names)
	var ch strings.Builder
	for _, n := range names {
		ch.WriteString(n + ":" + vals[n] + "\n")
	}
	signed := strings.Join(names, ";")
	creq := strings.Join([]string{req.Method, encodePath(u.Path), u.RawQuery, ch.String(), signed, payload}, "\n")
	scope := day + "/" + c.Region + "/s3/aws4_request"
	h := sha256.Sum256([]byte(creq))
	sts := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(h[:])
	key := hmacSHA256([]byte("AWS4"+c.SecretKey), day)
	key = hmacSHA256(key, c.Region)
	key = hmacSHA256(key, "s3")
	key = hmacSHA256(key, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(key, sts))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.AccessKey+"/"+scope+", SignedHeaders="+signed+", Signature="+sig)
	// the request goes out with the path exactly as signed
	req.URL.RawPath = encodePath(u.Path)
}

func hmacSHA256(key []byte, s string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(s))
	return m.Sum(nil)
}

// encode is the URI encoding of Signature Version 4: everything but
// A-Z a-z 0-9 - _ . ~ is percent-encoded, slashes too unless keepSlash.
func encode(s string, keepSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case 'A' <= ch && ch <= 'Z', 'a' <= ch && ch <= 'z', '0' <= ch && ch <= '9', ch == '-', ch == '_', ch == '.', ch == '~':
			b.WriteByte(ch)
		case ch == '/' && keepSlash:
			b.WriteByte(ch)
		default:
			fmt.Fprintf(&b, "%%%02X", ch)
		}
	}
	return b.String()
}

func encodePath(p string) string {
	if p == "" {
		return "/"
	}
	return encode(p, true)
}

func canonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vs := append([]string(nil), q[k]...)
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, encode(k, false)+"="+encode(v, false))
		}
	}
	return strings.Join(parts, "&")
}
