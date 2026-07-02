package status

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestVideoStatusValues(t *testing.T) {
	values := []VideoState{Queued, Processing, Ready, Failed}
	want := []string{"queued", "processing", "ready", "failed"}

	for i, value := range values {
		if string(value) != want[i] {
			t.Fatalf("state %d = %q, want %q", i, value, want[i])
		}
	}
}

func TestKey(t *testing.T) {
	got := Key("abc-123")
	if got != "video:abc-123:status" {
		t.Fatalf("Key() = %q, want video:abc-123:status", got)
	}
}

func TestTruncateError(t *testing.T) {
	long := ""
	for i := 0; i < 700; i++ {
		long += "x"
	}

	got := TruncateError(long)

	if len(got) != 500 {
		t.Fatalf("len(TruncateError()) = %d, want 500", len(got))
	}
}

func TestFakeStoreSetGetAndNotFound(t *testing.T) {
	ctx := context.Background()
	store := NewFakeStore()
	now := time.Date(2026, 7, 3, 10, 0, 0, 0, time.UTC)
	record := Record{
		VideoID:   "video-1",
		State:     Queued,
		StreamURL: "/hls/video-1/master.m3u8",
		Error:     "",
		UpdatedAt: now,
	}

	if err := store.Set(ctx, record); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	got, err := store.Get(ctx, "video-1")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got != record {
		t.Fatalf("Get() = %#v, want %#v", got, record)
	}

	_, err = store.Get(ctx, "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing Get() error = %v, want ErrNotFound", err)
	}
}
