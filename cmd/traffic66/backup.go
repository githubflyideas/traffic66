package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/githubflyideas/traffic66/internal/backup"
)

func fileSHA256(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// backupCmd writes a checked snapshot of the data directory.
func backupCmd(args []string) {
	fs := withHelp(flag.NewFlagSet("backup", flag.ExitOnError), "backup")
	data := fs.String("data", defaultDir("traffic66-data"), "data directory")
	out := fs.String("out", "", "snapshot file to write; empty writes traffic66-backup-<date>.tar.gz here")
	noRaw := fs.Bool("no-raw", false, "leave out the flow detail (raw/); the summaries and billing figures stay")
	fs.Parse(args)
	if *out == "" {
		*out = "traffic66-backup-" + time.Now().UTC().Format("20060102-150405") + ".tar.gz"
	}
	start := time.Now()
	m, err := backup.Create(backup.Options{Dir: *data, Out: *out, NoRaw: *noRaw, Version: version})
	if err != nil {
		fmt.Fprintln(os.Stderr, "backup:", err)
		os.Exit(1)
	}
	abs, _ := filepath.Abs(*out)
	fi, _ := os.Stat(abs)
	var size int64
	if fi != nil {
		size = fi.Size()
	}
	fmt.Printf("snapshot written: %s\n  %d files, %s (%s compressed), checked by reading it back, in %s\n  SHA-256 of the snapshot: %s\n",
		abs, len(m.Files), humanBytes(m.Bytes()), humanBytes(size), time.Since(start).Round(time.Second), fileSHA256(abs))
	if *noRaw {
		fmt.Println("  the flow detail (raw/) is not in it")
	}
	fmt.Println("Keep it on another disk or machine. Restore: traffic66 restore -data <empty directory> " + filepath.Base(abs))
}

// restoreCmd checks a snapshot and puts it into a data directory.
func restoreCmd(args []string) {
	fs := withHelp(flag.NewFlagSet("restore", flag.ExitOnError), "restore")
	data := fs.String("data", defaultDir("traffic66-data"), "data directory to restore into")
	force := fs.Bool("force", false, "when the data directory is not empty, move it aside (never deleted) and restore")
	check := fs.Bool("check", false, "only check the snapshot against its checksums; restore nothing")
	s3f := addS3Flags(fs)
	s3id := fs.String("s3-backup", "", "the S3 backup to restore, by its name from -s3-list; empty is the newest")
	s3list := fs.Bool("s3-list", false, "list the S3 backups in the bucket; restore nothing")
	fs.Parse(args)
	if s3f.bucket != "" {
		if fs.NArg() != 0 || *check {
			fmt.Fprintln(os.Stderr, "restore: with -s3-bucket the backup comes from the bucket: give no file and no -check")
			os.Exit(2)
		}
		restoreS3Cmd(s3f, *data, *s3id, *force, *s3list)
		return
	}
	if *s3id != "" || *s3list {
		fmt.Fprintln(os.Stderr, "restore: -s3-backup and -s3-list need -s3-bucket")
		os.Exit(2)
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "restore: give the snapshot file, after the options: traffic66 restore [-data DIR] [-force] FILE")
		os.Exit(2)
	}
	snap := fs.Arg(0)
	if *check {
		m, err := backup.Verify(snap)
		if err != nil {
			fmt.Fprintln(os.Stderr, "restore:", err)
			os.Exit(1)
		}
		fmt.Printf("the snapshot is complete and every file matches its checksum: %d files, %s, made %s by traffic66 %s\n",
			len(m.Files), humanBytes(m.Bytes()), m.Created.Format(time.RFC3339), m.Version)
		return
	}
	m, aside, err := backup.Restore(snap, *data, *force)
	if err != nil {
		fmt.Fprintln(os.Stderr, "restore:", err)
		os.Exit(1)
	}
	abs, _ := filepath.Abs(*data)
	fmt.Printf("restored %d files (%s) into %s, made %s by traffic66 %s\n", len(m.Files), humanBytes(m.Bytes()), abs, m.Created.Format(time.RFC3339), m.Version)
	if aside != "" {
		fmt.Printf("what was there before is in %s\n", aside)
	}
	if m.NoRaw {
		fmt.Println("the snapshot was made without the flow detail: the flow records of that time are not in it")
	}
	fmt.Println("Start traffic66 with -data " + abs + " (a version stops with a message when the data was written by a newer one).")
}
