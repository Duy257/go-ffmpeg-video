package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

// TestUploadQueuesVideo kiểm tra upload thành công:
// video_id được sinh, trạng thái = queued, file được lưu, task được enqueue.
func TestUploadQueuesVideo(t *testing.T) {
	rawDir := t.TempDir()
	hlsDir := t.TempDir()
	store := status.NewFakeStore()
	queue := &fakeQueue{}
	router := NewRouter(Config{
		RawUploadDir: rawDir,
		HLSOutputDir: hlsDir,
		StatusStore:  store,
		Queue:        queue,
	})

	body, contentType := multipartBody(t, "video", "movie.mp4", "video-bytes")
	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var response UploadResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if response.VideoID == "" {
		t.Fatal("video_id empty")
	}
	if response.Status != string(status.Queued) {
		t.Fatalf("status = %q, want queued", response.Status)
	}
	if response.StreamURL != "/hls/"+response.VideoID+"/master.m3u8" {
		t.Fatalf("stream_url = %q", response.StreamURL)
	}
	// Kiểm tra task được enqueue với đúng video_id
	if queue.payload.VideoID != response.VideoID {
		t.Fatalf("queued video id = %q, want %q", queue.payload.VideoID, response.VideoID)
	}
	if !strings.HasPrefix(queue.payload.InputPath, rawDir) {
		t.Fatalf("input path = %q, want under %q", queue.payload.InputPath, rawDir)
	}
	if filepath.Ext(queue.payload.InputPath) != ".mp4" {
		t.Fatalf("input ext = %q, want .mp4", filepath.Ext(queue.payload.InputPath))
	}
	// File raw phải tồn tại trên đĩa
	if _, err := os.Stat(queue.payload.InputPath); err != nil {
		t.Fatalf("saved upload missing: %v", err)
	}

	record, err := store.Get(context.Background(), response.VideoID)
	if err != nil {
		t.Fatalf("status Get() error = %v", err)
	}
	if record.State != status.Queued {
		t.Fatalf("record state = %q, want queued", record.State)
	}
}

// TestUploadRejectsUnsupportedExtension kiểm tra từ chối extension không hợp lệ.
func TestUploadRejectsUnsupportedExtension(t *testing.T) {
	router := NewRouter(Config{
		RawUploadDir: t.TempDir(),
		HLSOutputDir: t.TempDir(),
		StatusStore:  status.NewFakeStore(),
		Queue:        &fakeQueue{},
	})

	body, contentType := multipartBody(t, "video", "movie.exe", "not-video")
	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// TestUploadRemovesSavedFileWhenEnqueueFails kiểm tra file raw bị xoá
// khi enqueue thất bại (tránh rác).
func TestUploadRemovesSavedFileWhenEnqueueFails(t *testing.T) {
	rawDir := t.TempDir()
	store := status.NewFakeStore()
	router := NewRouter(Config{
		RawUploadDir: rawDir,
		HLSOutputDir: t.TempDir(),
		StatusStore:  store,
		Queue:        &fakeQueue{err: errors.New("queue down")},
	})

	body, contentType := multipartBody(t, "video", "movie.mp4", "video")
	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	entries, err := os.ReadDir(rawDir)
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("raw dir entries = %d, want 0", len(entries))
	}

	videos, err := store.List(context.Background())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(videos) != 1 {
		t.Fatalf("len(videos) = %d, want 1", len(videos))
	}
	if videos[0].State != status.Failed {
		t.Fatalf("failed enqueue state = %q, want failed", videos[0].State)
	}
	if videos[0].Filename != "movie.mp4" {
		t.Fatalf("filename = %q, want movie.mp4", videos[0].Filename)
	}
	if videos[0].Error != "failed to enqueue encode task" {
		t.Fatalf("error = %q, want failed to enqueue encode task", videos[0].Error)
	}
}

// TestStatusReturnsRecord kiểm tra GET /api/videos/:id/status trả về đúng trạng thái.
func TestStatusReturnsRecord(t *testing.T) {
	store := status.NewFakeStore()
	if err := store.Set(context.Background(), status.Record{
		VideoID:   "video-1",
		State:     status.Ready,
		StreamURL: "/hls/video-1/master.m3u8",
		Error:     "",
	}); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	router := NewRouter(Config{
		RawUploadDir: t.TempDir(),
		HLSOutputDir: t.TempDir(),
		StatusStore:  store,
		Queue:        &fakeQueue{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/videos/video-1/status", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response StatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if response.Status != "ready" {
		t.Fatalf("status = %q, want ready", response.Status)
	}
}

// TestStatusMissingReturns404 kiểm tra GET video_id không tồn tại trả về 404.
func TestStatusMissingReturns404(t *testing.T) {
	router := NewRouter(Config{
		RawUploadDir: t.TempDir(),
		HLSOutputDir: t.TempDir(),
		StatusStore:  status.NewFakeStore(),
		Queue:        &fakeQueue{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/videos/missing/status", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestUploadStoresVideoMetadata(t *testing.T) {
	rawDir := t.TempDir()
	store := status.NewFakeStore()
	router := NewRouter(Config{
		RawUploadDir: rawDir,
		HLSOutputDir: t.TempDir(),
		StatusStore:  store,
		Queue:        &fakeQueue{},
	})

	body, contentType := multipartBody(t, "video", "movie.mp4", "video-bytes")
	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var response UploadResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	record, err := store.Get(context.Background(), response.VideoID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if record.Filename != "movie.mp4" {
		t.Fatalf("Filename = %q, want movie.mp4", record.Filename)
	}
	if record.SizeBytes != int64(len("video-bytes")) {
		t.Fatalf("SizeBytes = %d, want %d", record.SizeBytes, len("video-bytes"))
	}
	if record.StatusURL != response.StatusURL {
		t.Fatalf("StatusURL = %q, want %q", record.StatusURL, response.StatusURL)
	}
	if record.UploadedAt.IsZero() || record.UpdatedAt.IsZero() {
		t.Fatalf("timestamps not set: uploaded=%v updated=%v", record.UploadedAt, record.UpdatedAt)
	}
}

func TestListVideosReturnsNewestFirst(t *testing.T) {
	store := status.NewFakeStore()
	ctx := context.Background()
	older := time.Date(2026, 7, 3, 9, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 7, 3, 10, 0, 0, 0, time.UTC)
	for _, record := range []status.Record{
		{
			VideoID:    "old-video",
			Filename:   "old.mp4",
			SizeBytes:  100,
			State:      status.Queued,
			StatusURL:  "/api/videos/old-video/status",
			StreamURL:  "/hls/old-video/master.m3u8",
			UploadedAt: older,
			UpdatedAt:  older,
		},
		{
			VideoID:    "new-video",
			Filename:   "new.mp4",
			SizeBytes:  200,
			State:      status.Ready,
			StatusURL:  "/api/videos/new-video/status",
			StreamURL:  "/hls/new-video/master.m3u8",
			UploadedAt: newer,
			UpdatedAt:  newer,
		},
	} {
		if err := store.Set(ctx, record); err != nil {
			t.Fatalf("Set() error = %v", err)
		}
	}

	router := NewRouter(Config{
		RawUploadDir: t.TempDir(),
		HLSOutputDir: t.TempDir(),
		StatusStore:  store,
		Queue:        &fakeQueue{},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/videos", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response ListVideosResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if len(response.Videos) != 2 {
		t.Fatalf("len(videos) = %d, want 2", len(response.Videos))
	}
	if response.Videos[0].VideoID != "new-video" || response.Videos[1].VideoID != "old-video" {
		t.Fatalf("video order = [%s %s]", response.Videos[0].VideoID, response.Videos[1].VideoID)
	}
	if response.Videos[0].Status != string(status.Ready) {
		t.Fatalf("status = %q, want ready", response.Videos[0].Status)
	}
}

func TestListVideosReturnsEmptyArray(t *testing.T) {
	router := NewRouter(Config{
		RawUploadDir: t.TempDir(),
		HLSOutputDir: t.TempDir(),
		StatusStore:  status.NewFakeStore(),
		Queue:        &fakeQueue{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/videos", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != `{"videos":[]}` {
		t.Fatalf("body = %s, want empty videos array", rec.Body.String())
	}
}

func TestListVideosStoreErrorReturns500(t *testing.T) {
	store := status.NewFakeStore()
	store.ListError(errors.New("redis down"))
	router := NewRouter(Config{
		RawUploadDir: t.TempDir(),
		HLSOutputDir: t.TempDir(),
		StatusStore:  store,
		Queue:        &fakeQueue{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/videos", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

// multipartBody tạo multipart form data body để test upload.
func multipartBody(t *testing.T, field string, filename string, content string) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatalf("part.Write() error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer.Close() error = %v", err)
	}
	return body, writer.FormDataContentType()
}

// fakeQueue giả lập Enqueuer để test không cần Asynq thật.
type fakeQueue struct {
	payload tasks.EncodeHLSPayload
	err     error
}

func (q *fakeQueue) Enqueue(ctx context.Context, payload tasks.EncodeHLSPayload) error {
	q.payload = payload
	return q.err
}
