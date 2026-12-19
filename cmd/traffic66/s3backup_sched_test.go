package main

import (
	"testing"
	"time"
)

// A start never takes a backup by itself: an overdue one waits a whole
// interval, and one still ahead keeps its time.
func TestNextS3Backup(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, c := range []struct {
		last time.Time
		want time.Time
	}{
		{time.Time{}, now.Add(day)},                        // no backup yet
		{now.Add(-3 * day), now.Add(day)},                  // overdue
		{now.Add(-day), now.Add(day)},                      // due right now
		{now.Add(-20 * time.Hour), now.Add(4 * time.Hour)}, // still ahead
	} {
		if got := nextS3Backup(now, c.last, day); !got.Equal(c.want) {
			t.Errorf("last %v: next %v, want %v", c.last, got, c.want)
		}
	}
}

// -s3-every and -s3-keep have defaults, so -s3-bucket alone backs up once
// a day and keeps 30; changing them without a bucket is refused.
func TestCheckS3Defaults(t *testing.T) {
	if err := checkS3(&s3Flags{}, defaultS3Every, defaultS3Keep); err != nil {
		t.Errorf("defaults without a bucket: %v", err)
	}
	if err := checkS3(&s3Flags{}, time.Hour, defaultS3Keep); err == nil {
		t.Error("-s3-every without a bucket was taken")
	}
	if err := checkS3(&s3Flags{}, defaultS3Every, 5); err == nil {
		t.Error("-s3-keep without a bucket was taken")
	}
}
