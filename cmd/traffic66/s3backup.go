package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/backup"
	"github.com/githubflyideas/traffic66/internal/s3"
	"github.com/githubflyideas/traffic66/internal/store"
)

// s3Flags name the bucket of the S3 backups; serve and restore share them.
// The credentials come from the environment, as AWS's own tools take them,
// so they are neither in the process list nor in the data directory (and
// so not in the backups themselves).
type s3Flags struct {
	bucket, prefix, region, endpoint string
	sse, sseKey                      string
	pathStyle                        bool
}

func addS3Flags(fs *flag.FlagSet) *s3Flags {
	f := &s3Flags{}
	fs.StringVar(&f.bucket, "s3-bucket", "", "S3 bucket for backups taken while traffic66 runs; credentials from AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY; set TRAFFIC66_S3_PASSPHRASE to encrypt the backups before they leave this machine (see the manual)")
	fs.StringVar(&f.prefix, "s3-prefix", "traffic66", "folder in the bucket the backups go in")
	fs.StringVar(&f.region, "s3-region", "us-east-1", "region of the bucket")
	fs.StringVar(&f.endpoint, "s3-endpoint", "", "address of an S3-compatible store, such as https://minio.example.org:9000; empty is Amazon S3")
	fs.BoolVar(&f.pathStyle, "s3-path-style", false, "put the bucket in the path instead of the host name, as most self-hosted stores want")
	fs.StringVar(&f.sse, "s3-sse", "", "have the store encrypt the backups: AES256 or aws:kms; empty leaves it to the bucket's default")
	fs.StringVar(&f.sseKey, "s3-sse-kms-key", "", "the KMS key for -s3-sse aws:kms; empty is the account's default key")
	return f
}

func (f *s3Flags) client() (*s3.Client, error) {
	c := &s3.Client{Endpoint: f.endpoint, Region: f.region, Bucket: f.bucket, PathStyle: f.pathStyle, SSE: f.sse, SSEKey: f.sseKey,
		AccessKey: os.Getenv("AWS_ACCESS_KEY_ID"), SecretKey: os.Getenv("AWS_SECRET_ACCESS_KEY"), Token: os.Getenv("AWS_SESSION_TOKEN")}
	if err := c.Check(); err != nil {
		return nil, fmt.Errorf("S3 backup: %w", err)
	}
	return c, nil
}

// plainNote is a warning when the store is reached over plain http://
// on another machine: the backup, which holds the whole data directory,
// then crosses the network unencrypted. Empty otherwise.
func (f *s3Flags) plainNote() string {
	u, err := url.Parse(f.endpoint)
	if err != nil || !strings.EqualFold(u.Scheme, "http") {
		return ""
	}
	if ip := net.ParseIP(u.Hostname()); (ip != nil && ip.IsLoopback()) || strings.EqualFold(u.Hostname(), "localhost") {
		return ""
	}
	return fmt.Sprintf("the S3 endpoint %s is plain http://: the backups cross the network unencrypted; give an https:// address", u.Host)
}

// The S3 schedule when -s3-bucket is given alone: one backup a day, the
// newest 30 kept.
const (
	defaultS3Every = 24 * time.Hour
	defaultS3Keep  = 30
)

// nextS3Backup is when the first backup after a start is taken: a whole
// interval after the newest one in the bucket while that is still ahead,
// and otherwise a whole interval after the start, so a start or a
// restart never takes a backup by itself.
func nextS3Backup(now, last time.Time, every time.Duration) time.Time {
	if next := last.Add(every); !last.IsZero() && next.After(now) {
		return next
	}
	return now.Add(every)
}

// checkS3 checks the S3 backup options of serve before anything starts.
func checkS3(f *s3Flags, every time.Duration, keep int) error {
	switch {
	case f.bucket == "" && (every != defaultS3Every || keep != defaultS3Keep):
		return errors.New("-s3-every and -s3-keep need -s3-bucket")
	case every < 0:
		return errors.New("-s3-every cannot be negative")
	case keep < 0:
		return errors.New("-s3-keep cannot be negative")
	case f.bucket == "":
		return nil
	}
	_, err := f.client()
	return err
}

// startS3Backups takes an S3 backup every -s3-every while traffic66 runs,
// one at a time; stop ends the one in progress and waits for it. The
// time is counted from the newest backup in the bucket, so restarts do
// not put a backup off; a start never takes one by itself, so one that
// is overdue waits a whole -s3-every from the start. A backup that failed is tried again after half an hour
// (or -s3-every, when that is shorter).
func startS3Backups(f *s3Flags, every time.Duration, keep int, archive bool, st *store.Store, data string, keepFree uint64, installation string) (stop func()) {
	if f.bucket == "" {
		return nil
	}
	if every == 0 {
		log.Printf("backup: -s3-bucket is set but -s3-every is not: no S3 backups are taken")
		return nil
	}
	c, err := f.client()
	if err != nil { // checked at the start
		log.Printf("backup: %v", err)
		return nil
	}
	if n := f.plainNote(); n != "" {
		log.Printf("backup: warning: %s", n)
	}
	keepNote := "all are kept"
	if keep > 0 {
		keepNote = fmt.Sprintf("the newest %d are kept", keep)
	}
	if os.Getenv(backup.PassphraseEnv) != "" {
		keepNote += "; encrypted with " + backup.PassphraseEnv
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		retry := min(30*time.Minute, every)
		last, err := backup.LatestS3(ctx, c, f.prefix)
		if err != nil {
			log.Printf("backup: cannot list the S3 backups yet: %v", err)
		}
		next := nextS3Backup(time.Now(), last, every)
		log.Printf("backup: to S3 bucket %s, folder %s, every %s, the next at %s; %s",
			f.bucket, f.prefix, every, next.Format("2006-01-02 15:04"), keepNote)
		for {
			t := time.NewTimer(time.Until(next))
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
			start := time.Now()
			r, err := backup.BackupS3(ctx, st, data, backup.S3Options{Client: c, Prefix: f.prefix, Keep: keep, Version: version,
				KeepFree: keepFree, Installation: installation, Passphrase: os.Getenv(backup.PassphraseEnv), Archive: archive})
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				next = time.Now().Add(retry)
				log.Printf("backup: S3 backup failed: %v; trying again at %s", err, next.Format("2006-01-02 15:04"))
				continue
			}
			next = start.Add(every)
			m := r.Manifest
			log.Printf("backup: S3 backup %s done in %s: database %s, %d flow files sent (%s), %d unchanged and not sent again (%s)",
				m.ID, time.Since(start).Round(time.Second), humanBytes(m.DB.Size), r.Sent, humanBytes(r.SentBytes-m.DB.Size), r.Reused, humanBytes(r.ReusedBytes))
			if len(m.Missing) > 0 {
				log.Printf("backup: %d flow files were removed before they could be copied (disk space); the backup holds the rest", len(m.Missing))
			}
			if m.Outside > 0 {
				log.Printf("backup: %d flow files in the archive directory are not in S3 backups (-s3-archive sends them)", m.Outside)
			}
			if len(r.Pruned) > 0 {
				log.Printf("backup: deleted %d old S3 backups (%d objects)", len(r.Pruned), r.PrunedObjects)
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// restoreS3Cmd lists the S3 backups, or restores one into a data directory.
func restoreS3Cmd(f *s3Flags, data, id string, force, list bool) {
	c, err := f.client()
	if err != nil {
		fmt.Fprintln(os.Stderr, "restore:", err)
		os.Exit(2)
	}
	if n := f.plainNote(); n != "" {
		fmt.Fprintln(os.Stderr, "restore: warning:", n)
	}
	ctx := context.Background()
	if list {
		ms, err := backup.ListS3(ctx, c, f.prefix)
		if err != nil {
			fmt.Fprintln(os.Stderr, "restore:", err)
			os.Exit(1)
		}
		if len(ms) == 0 {
			fmt.Printf("no backups in bucket %s, folder %s\n", f.bucket, f.prefix)
			return
		}
		for _, m := range ms {
			enc := ""
			if m.Encrypted {
				enc = "  encrypted"
			}
			fmt.Printf("%s  traffic66 %-8s  %4d flow files  %s%s\n", m.ID, m.Version, len(m.Raw), humanBytes(m.Bytes()), enc)
		}
		return
	}
	start := time.Now()
	m, aside, err := backup.RestoreS3(ctx, c, f.prefix, id, data, os.Getenv(backup.PassphraseEnv), force)
	if err != nil {
		fmt.Fprintln(os.Stderr, "restore:", err)
		os.Exit(1)
	}
	abs, _ := filepath.Abs(data)
	fmt.Printf("restored S3 backup %s (%d flow files, %s, made by traffic66 %s) into %s in %s; every file matched its checksum\n",
		m.ID, len(m.Raw), humanBytes(m.Bytes()), m.Version, abs, time.Since(start).Round(time.Second))
	if aside != "" {
		fmt.Printf("what was there before is in %s\n", aside)
	}
	if len(m.Missing) > 0 {
		fmt.Printf("%d flow files were removed before the backup could copy them; their records are not in it\n", len(m.Missing))
	}
	fmt.Println("Start traffic66 with -data " + abs + " (a version stops with a message when the data was written by a newer one).")
}
