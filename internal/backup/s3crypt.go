package backup

// Client-side encryption of S3 backups.
//
// With a passphrase, every object a backup sends is encrypted on this
// machine before it leaves, so the store, and anyone who reads the bucket,
// sees only ciphertext. The manifests stay readable: they hold the names,
// sizes and checksums of the files, not their contents, and a backup must
// be found (to time the next one, to list them) without the passphrase.
//
// The key is made once per folder: <prefix>/encryption.json holds the
// scrypt parameters, a random salt and a check value, so a wrong
// passphrase is told apart from a damaged object. Each object starts with
// a magic line and a random salt of its own, from which its key is derived
// (HKDF-SHA256), and is sealed in chunks of 64 KiB with AES-256-GCM. The
// nonce of a chunk is its number and whether it is the last, so chunks
// cannot be reordered, dropped or cut off without the opening failing.

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/scrypt"

	"github.com/githubflyideas/traffic66/internal/s3"
)

// PassphraseEnv names the environment variable the passphrase comes from:
// neither in the process list nor in the data directory, and so not in the
// backups it protects.
const PassphraseEnv = "TRAFFIC66_S3_PASSPHRASE"

const (
	cryptMagic  = "traffic66-enc-1\n"
	cryptChunk  = 64 << 10
	cryptSalt   = 32
	cryptFile   = "encryption.json"
	cryptFormat = 1
)

// ErrPassphrase is a passphrase that is not the one the folder's backups
// were encrypted with.
var ErrPassphrase = errors.New("the passphrase is not the one the backups in this folder were encrypted with")

// cryptParams is <prefix>/encryption.json.
type cryptParams struct {
	Format int    `json:"format"`
	KDF    string `json:"kdf"`
	N      int    `json:"n"`
	R      int    `json:"r"`
	P      int    `json:"p"`
	Salt   string `json:"salt"`  // hex
	Check  string `json:"check"` // hex HMAC-SHA256 of the key over checkLabel
}

const checkLabel = "traffic66 S3 backup key check"

// sealer encrypts and opens the objects of one folder.
type sealer struct{ key []byte }

func deriveKey(pass string, p cryptParams) ([]byte, error) {
	salt, err := hex.DecodeString(p.Salt)
	if err != nil || len(salt) < 16 {
		return nil, errors.New("encryption.json: the salt is not readable")
	}
	// n*r bounds the memory scrypt allocates (about 128 bytes per unit):
	// the parameters traffic66 writes are 2^19, and 2^20 is about 128 MiB.
	if p.KDF != "scrypt" || p.N < 1<<14 || p.N > 1<<20 || p.R < 1 || p.R > 32 || p.P < 1 || p.P > 16 || p.N*p.R > 1<<20 {
		return nil, fmt.Errorf("encryption.json: unsupported key derivation %s n=%d r=%d p=%d", p.KDF, p.N, p.R, p.P)
	}
	return scrypt.Key([]byte(pass), salt, p.N, p.R, p.P, 32)
}

func keyCheck(key []byte) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(checkLabel))
	return hex.EncodeToString(m.Sum(nil))
}

// loadCrypt reads the folder's encryption.json; ok is false when there is
// none.
func loadCrypt(ctx context.Context, c *s3.Client, pre string) (p cryptParams, ok bool, err error) {
	rc, err := c.Get(ctx, pre+cryptFile)
	if err != nil {
		if s3.NotFound(err) {
			return p, false, nil
		}
		return p, false, err
	}
	defer rc.Close()
	if err := json.NewDecoder(io.LimitReader(rc, 1<<16)).Decode(&p); err != nil {
		return p, false, fmt.Errorf("%s cannot be read: %w", cryptFile, err)
	}
	if p.Format != cryptFormat {
		return p, false, fmt.Errorf("%s is of format %d; this traffic66 reads format %d", cryptFile, p.Format, cryptFormat)
	}
	return p, true, nil
}

// folderSealer is the sealer of the folder pre for the passphrase: the key
// of its encryption.json, which is written when create is set and the
// folder has none yet. With no passphrase it is nil, and an error when the
// folder's backups are encrypted.
func folderSealer(ctx context.Context, c *s3.Client, pre, pass string, create bool) (*sealer, error) {
	p, ok, err := loadCrypt(ctx, c, pre)
	if err != nil {
		return nil, err
	}
	switch {
	case pass == "" && ok:
		return nil, fmt.Errorf("the backups in this folder are encrypted: give their passphrase in %s", PassphraseEnv)
	case pass == "":
		return nil, nil
	case !ok && !create:
		return nil, nil // nothing here was encrypted
	case !ok:
		salt := make([]byte, cryptSalt)
		rand.Read(salt)
		p = cryptParams{Format: cryptFormat, KDF: "scrypt", N: 1 << 16, R: 8, P: 1, Salt: hex.EncodeToString(salt)}
		key, err := deriveKey(pass, p)
		if err != nil {
			return nil, err
		}
		p.Check = keyCheck(key)
		b, _ := json.MarshalIndent(p, "", "  ")
		if err := c.Put(ctx, pre+cryptFile, strings.NewReader(string(b))); err != nil {
			return nil, fmt.Errorf("%s: %w", cryptFile, err)
		}
		return &sealer{key: key}, nil
	}
	key, err := deriveKey(pass, p)
	if err != nil {
		return nil, err
	}
	if !hmac.Equal([]byte(keyCheck(key)), []byte(p.Check)) {
		return nil, ErrPassphrase
	}
	return &sealer{key: key}, nil
}

func (s *sealer) aead(salt []byte) (cipher.AEAD, error) {
	k, err := hkdf.Key(sha256.New, s.key, salt, "traffic66 S3 object", 32)
	if err != nil {
		return nil, err
	}
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func chunkNonce(n uint64, last bool) []byte {
	nonce := make([]byte, 12)
	binary.BigEndian.PutUint64(nonce[3:11], n)
	if last {
		nonce[11] = 1
	}
	return nonce
}

// seal returns a reader of the encryption of r. Closing it ends the
// writer behind it, so a reader given up on does not leave it waiting.
func (s *sealer) seal(r io.Reader) io.ReadCloser {
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(s.sealTo(pw, r)) }()
	return pr
}

func (s *sealer) sealTo(w io.Writer, r io.Reader) error {
	salt := make([]byte, cryptSalt)
	rand.Read(salt)
	a, err := s.aead(salt)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, cryptMagic); err != nil {
		return err
	}
	if _, err := w.Write(salt); err != nil {
		return err
	}
	br := bufio.NewReaderSize(r, cryptChunk+1)
	buf := make([]byte, cryptChunk)
	out := make([]byte, 0, cryptChunk+a.Overhead())
	for n := uint64(0); ; n++ {
		k, err := io.ReadFull(br, buf)
		if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
			return err
		}
		_, perr := br.Peek(1)
		last := err != nil || perr != nil
		out = a.Seal(out[:0], chunkNonce(n, last), buf[:k], nil)
		if _, err := w.Write(out); err != nil {
			return err
		}
		if last {
			return nil
		}
	}
}

// open returns a reader of the plaintext of r, an object seal made. A
// wrong key, a changed byte and a cut-off end all fail the read.
func (s *sealer) open(r io.Reader) (io.ReadCloser, error) {
	head := make([]byte, len(cryptMagic)+cryptSalt)
	if _, err := io.ReadFull(r, head); err != nil || string(head[:len(cryptMagic)]) != cryptMagic {
		return nil, errors.New("the object is not encrypted by traffic66")
	}
	a, err := s.aead(head[len(cryptMagic):])
	if err != nil {
		return nil, err
	}
	pr, pw := io.Pipe()
	go func() {
		br := bufio.NewReaderSize(r, cryptChunk+a.Overhead()+1)
		buf := make([]byte, cryptChunk+a.Overhead())
		var plain []byte
		for n := uint64(0); ; n++ {
			k, err := io.ReadFull(br, buf)
			if err != nil && err != io.ErrUnexpectedEOF {
				if err == io.EOF {
					err = errors.New("the encrypted object is cut off")
				}
				pw.CloseWithError(err)
				return
			}
			_, perr := br.Peek(1)
			last := err != nil || perr != nil
			plain, err = a.Open(plain[:0], chunkNonce(n, last), buf[:k], nil)
			if err != nil {
				pw.CloseWithError(errors.New("the encrypted object does not open: it was changed, cut off, or encrypted with another passphrase"))
				return
			}
			if _, err := pw.Write(plain); err != nil {
				return
			}
			if last {
				pw.Close()
				return
			}
		}
	}()
	return pr, nil
}

// wrap is r sealed, or r itself with no sealer. The caller closes it.
func (s *sealer) wrap(r io.Reader) io.ReadCloser {
	if s == nil {
		return io.NopCloser(r)
	}
	return s.seal(r)
}

// unwrap opens the object of f read from r when f is encrypted. An
// encrypted object without a sealer, or a sealer for a plain object, is an
// error: neither is ever written. The caller closes the reader.
func (s *sealer) unwrap(r io.Reader, f S3File) (io.ReadCloser, error) {
	switch {
	case !f.Encrypted && s != nil:
		return nil, errors.New("plain, in a backup whose objects are encrypted")
	case !f.Encrypted:
		return io.NopCloser(r), nil
	case s == nil:
		return nil, fmt.Errorf("encrypted, and no passphrase was given in %s", PassphraseEnv)
	}
	return s.open(r)
}
