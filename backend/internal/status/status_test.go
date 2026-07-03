package status

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestVideoStatusValues kiểm tra giá trị chuỗi của các hằng số trạng thái.
func TestVideoStatusValues(t *testing.T) {
	values := []VideoState{Queued, Processing, Ready, Failed}
	want := []string{"queued", "processing", "ready", "failed"}

	for i, value := range values {
		if string(value) != want[i] {
			t.Fatalf("state %d = %q, want %q", i, value, want[i])
		}
	}
}

// TestKey kiểm tra format Redis key cho video status.
func TestKey(t *testing.T) {
	got := Key("abc-123")
	if got != "video:abc-123:status" {
		t.Fatalf("Key() = %q, want video:abc-123:status", got)
	}
}

// TestTruncateError kiểm tra hàm cắt chuỗi lỗi không vượt quá 500 ký tự.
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

// TestFakeStoreSetGetAndNotFound kiểm tra FakeStore: Set, Get và xử lý not found.
func TestFakeStoreListReturnsUploadedVideosNewestFirst(t *testing.T) {
	ctx := context.Background()
	store := NewFakeStore()
	older := time.Date(2026, 7, 3, 9, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 7, 3, 10, 0, 0, 0, time.UTC)

	records := []Record{
		{
			VideoID:    "old-video",
			Filename:   "old.mp4",
			SizeBytes:  100,
			State:      Queued,
			StatusURL:  "/api/videos/old-video/status",
			StreamURL:  "/hls/old-video/master.m3u8",
			UploadedAt: older,
			UpdatedAt:  older,
		},
		{
			VideoID:    "new-video",
			Filename:   "new.mp4",
			SizeBytes:  200,
			State:      Ready,
			StatusURL:  "/api/videos/new-video/status",
			StreamURL:  "/hls/new-video/master.m3u8",
			UploadedAt: newer,
			UpdatedAt:  newer,
		},
		{
			VideoID:   "fallback-status-only",
			State:     Processing,
			StreamURL: "/hls/fallback-status-only/master.m3u8",
			UpdatedAt: newer,
		},
	}

	for _, record := range records {
		if err := store.Set(ctx, record); err != nil {
			t.Fatalf("Set(%s) error = %v", record.VideoID, err)
		}
	}

	got, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(List()) = %d, want 2", len(got))
	}
	if got[0].VideoID != "new-video" || got[1].VideoID != "old-video" {
		t.Fatalf("List order = [%s %s], want [new-video old-video]", got[0].VideoID, got[1].VideoID)
	}
	if got[0].Filename != "new.mp4" || got[0].SizeBytes != 200 {
		t.Fatalf("new record metadata = %#v", got[0])
	}
}

func TestFakeStoreListReturnsInjectedError(t *testing.T) {
	ctx := context.Background()
	store := NewFakeStore()
	store.ListError(errors.New("redis down"))

	_, err := store.List(ctx)
	if err == nil {
		t.Fatal("List() error = nil, want error")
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
