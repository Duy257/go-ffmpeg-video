# Backend Video Catalog Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Persist uploaded video metadata in Redis and expose a backend API that lets the frontend fetch uploaded videos for display and HLS playback.

**Architecture:** Extend the existing `internal/status` store into the canonical Redis-backed video catalog. Upload creates a full metadata record, workers preserve that metadata while changing status, and `GET /api/videos` reads a Redis sorted-set index newest-first.

**Tech Stack:** Go 1.22, Gin, go-redis v9, Redis hashes and sorted sets, Asynq, existing fake stores and `go test`.

---

## File Structure

- Modify: `backend/internal/status/status.go` to add metadata fields, `StatusURL`, `UploadedAt`, `List`, `IndexKey`, Redis sorted-set indexing, and parsing helpers.
- Modify: `backend/internal/status/fake.go` to support catalog list behavior, injected list errors, and deterministic newest-first ordering.
- Modify: `backend/internal/status/status_test.go` to cover metadata persistence, list ordering, and fallback records that are not indexed.
- Modify: `backend/internal/api/handlers.go` to write upload metadata, expose list response types, implement `listVideosHandler`, and keep enqueue failure records listed as failed.
- Modify: `backend/internal/api/router.go` to register `GET /api/videos`.
- Modify: `backend/internal/api/handlers_test.go` to cover upload metadata, list responses, empty list, list errors, and failed enqueue record behavior.
- Modify: `backend/internal/worker/handler.go` to preserve metadata when setting `processing`, `ready`, and `failed`.
- Modify: `backend/internal/worker/handler_test.go` to cover metadata preservation and unlisted fallback records.
- Modify: `backend/docs/api.md` and `backend/docs/openapi.json` to document `GET /api/videos`.
- Modify: `backend/README.md` to include a list-videos curl example.

## Implementation Tasks

### Task 1: Extend Status Store Into A Video Catalog

**Files:**
- Modify: `backend/internal/status/status_test.go`
- Modify: `backend/internal/status/status.go`
- Modify: `backend/internal/status/fake.go`

- [ ] **Step 1: Add failing catalog tests**

Append these tests to `backend/internal/status/status_test.go`:

```go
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
```

- [ ] **Step 2: Run status tests to verify they fail**

Run:

```powershell
cd backend
go test ./internal/status
```

Expected: FAIL with `store.List undefined`, `unknown field Filename`, `unknown field SizeBytes`, `unknown field StatusURL`, or `unknown field UploadedAt`.

- [ ] **Step 3: Extend record and store interfaces**

In `backend/internal/status/status.go`, replace `Record` and `Store` with:

```go
type Record struct {
	VideoID    string
	Filename   string
	SizeBytes  int64
	State      VideoState
	StatusURL  string
	StreamURL  string
	Error      string
	UploadedAt time.Time
	UpdatedAt  time.Time
}

type Store interface {
	Set(ctx context.Context, record Record) error
	Get(ctx context.Context, videoID string) (Record, error)
	List(ctx context.Context) ([]Record, error)
}
```

Add the catalog index key helper:

```go
func IndexKey() string {
	return "videos:index"
}
```

- [ ] **Step 4: Update Redis `Set` to write metadata and index**

Replace `RedisStore.Set` in `backend/internal/status/status.go` with:

```go
func (s *RedisStore) Set(ctx context.Context, record Record) error {
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = time.Now().UTC()
	}

	fields := map[string]any{
		"video_id":    record.VideoID,
		"filename":    record.Filename,
		"size_bytes":  record.SizeBytes,
		"status":      string(record.State),
		"status_url":  record.StatusURL,
		"stream_url":  record.StreamURL,
		"error":       TruncateError(record.Error),
		"uploaded_at": record.UploadedAt.Format(time.RFC3339Nano),
		"updated_at":  record.UpdatedAt.Format(time.RFC3339Nano),
	}

	if !record.UploadedAt.IsZero() {
		pipe := s.client.TxPipeline()
		pipe.HSet(ctx, Key(record.VideoID), fields)
		pipe.ZAdd(ctx, IndexKey(), redis.Z{
			Score:  float64(record.UploadedAt.UnixNano()),
			Member: record.VideoID,
		})
		_, err := pipe.Exec(ctx)
		return err
	}

	return s.client.HSet(ctx, Key(record.VideoID), fields).Err()
}
```

- [ ] **Step 5: Add parsing helpers and Redis `List`**

In `backend/internal/status/status.go`, replace `RedisStore.Get` with helper-based parsing and add `List`:

```go
func (s *RedisStore) Get(ctx context.Context, videoID string) (Record, error) {
	values, err := s.client.HGetAll(ctx, Key(videoID)).Result()
	if err != nil {
		return Record{}, err
	}
	if len(values) == 0 {
		return Record{}, ErrNotFound
	}
	return recordFromHash(values), nil
}

func (s *RedisStore) List(ctx context.Context) ([]Record, error) {
	videoIDs, err := s.client.ZRevRange(ctx, IndexKey(), 0, -1).Result()
	if err != nil {
		return nil, err
	}

	records := make([]Record, 0, len(videoIDs))
	for _, videoID := range videoIDs {
		record, err := s.Get(ctx, videoID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

func recordFromHash(values map[string]string) Record {
	updatedAt := parseStoredTime(values["updated_at"], values["updated_at_unix"])
	uploadedAt := parseStoredTime(values["uploaded_at"], "")
	sizeBytes, _ := strconv.ParseInt(values["size_bytes"], 10, 64)

	return Record{
		VideoID:    values["video_id"],
		Filename:   values["filename"],
		SizeBytes:  sizeBytes,
		State:      VideoState(values["status"]),
		StatusURL:  values["status_url"],
		StreamURL:  values["stream_url"],
		Error:      values["error"],
		UploadedAt: uploadedAt,
		UpdatedAt:  updatedAt,
	}
}

func parseStoredTime(rfc3339Value string, unixValue string) time.Time {
	if unixValue != "" {
		if seconds, err := strconv.ParseInt(unixValue, 10, 64); err == nil {
			return time.Unix(seconds, 0).UTC()
		}
	}
	if rfc3339Value == "" {
		return time.Time{}
	}
	parsed, _ := time.Parse(time.RFC3339Nano, rfc3339Value)
	return parsed
}
```

Keep the existing `errors`, `strconv`, and `time` imports; `errors` is now used by `List`.

- [ ] **Step 6: Extend fake store**

In `backend/internal/status/fake.go`, update `FakeStore` and add list support:

```go
type FakeStore struct {
	mu      sync.Mutex
	records map[string]Record
	setErr  error
	getErr  error
	listErr error
}

func (s *FakeStore) ListError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listErr = err
}

func (s *FakeStore) List(ctx context.Context) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}

	records := make([]Record, 0, len(s.records))
	for _, record := range s.records {
		if record.UploadedAt.IsZero() {
			continue
		}
		records = append(records, record)
	}
	sort.SliceStable(records, func(i, j int) bool {
		return records[i].UploadedAt.After(records[j].UploadedAt)
	})
	return records, nil
}
```

Add `sort` to the import block:

```go
import (
	"context"
	"sort"
	"sync"
)
```

- [ ] **Step 7: Run status tests to verify they pass**

Run:

```powershell
cd backend
go test ./internal/status
```

Expected: PASS.

- [ ] **Step 8: Commit**

Run:

```powershell
git add internal/status/status.go internal/status/fake.go internal/status/status_test.go
git commit -m "feat: add redis video catalog store"
```

### Task 2: Add Video List API And Upload Metadata

**Files:**
- Modify: `backend/internal/api/handlers_test.go`
- Modify: `backend/internal/api/handlers.go`
- Modify: `backend/internal/api/router.go`

- [ ] **Step 1: Add failing upload metadata and list tests**

Append these tests to `backend/internal/api/handlers_test.go`:

```go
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
```

Add `time` to the test imports.

- [ ] **Step 2: Run API tests to verify they fail**

Run:

```powershell
cd backend
go test ./internal/api
```

Expected: FAIL with `undefined: ListVideosResponse` or `404` for `GET /api/videos`.

- [ ] **Step 3: Add response types**

In `backend/internal/api/handlers.go`, after `StatusResponse`, add:

```go
type VideoResponse struct {
	VideoID    string `json:"video_id"`
	Filename   string `json:"filename"`
	Status     string `json:"status"`
	StatusURL  string `json:"status_url"`
	StreamURL  string `json:"stream_url"`
	Error      string `json:"error"`
	UploadedAt string `json:"uploaded_at"`
	UpdatedAt  string `json:"updated_at"`
	SizeBytes  int64  `json:"size_bytes"`
}

type ListVideosResponse struct {
	Videos []VideoResponse `json:"videos"`
}
```

- [ ] **Step 4: Store upload metadata**

In `uploadHandler`, replace the queued `record := status.Record{...}` block with:

```go
now := time.Now().UTC()
record := status.Record{
	VideoID:    videoID,
	Filename:   file.Filename,
	SizeBytes:  file.Size,
	State:      status.Queued,
	StatusURL:  statusURL,
	StreamURL:  streamURL,
	Error:      "",
	UploadedAt: now,
	UpdatedAt:  now,
}
```

- [ ] **Step 5: Implement list handler**

Add this function to `backend/internal/api/handlers.go`:

```go
func listVideosHandler(cfg Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		records, err := cfg.StatusStore.List(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list videos"})
			return
		}

		videos := make([]VideoResponse, 0, len(records))
		for _, record := range records {
			videos = append(videos, videoResponse(record))
		}
		c.JSON(http.StatusOK, ListVideosResponse{Videos: videos})
	}
}

func videoResponse(record status.Record) VideoResponse {
	return VideoResponse{
		VideoID:    record.VideoID,
		Filename:   record.Filename,
		Status:     string(record.State),
		StatusURL:  record.StatusURL,
		StreamURL:  record.StreamURL,
		Error:      record.Error,
		UploadedAt: formatAPITime(record.UploadedAt),
		UpdatedAt:  formatAPITime(record.UpdatedAt),
		SizeBytes:  record.SizeBytes,
	}
}

func formatAPITime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}
```

- [ ] **Step 6: Register list route**

In `backend/internal/api/router.go`, add the list route before the status route:

```go
router.POST("/api/upload", uploadHandler(cfg))
router.GET("/api/videos", listVideosHandler(cfg))
router.GET("/api/videos/:id/status", statusHandler(cfg))
router.StaticFS("/hls", http.Dir(cfg.HLSOutputDir))
```

- [ ] **Step 7: Run API tests to verify they pass**

Run:

```powershell
cd backend
go test ./internal/api
```

Expected: PASS.

- [ ] **Step 8: Commit**

Run:

```powershell
git add internal/api/handlers.go internal/api/router.go internal/api/handlers_test.go
git commit -m "feat: add video list api"
```

### Task 3: Keep Failed Enqueue Attempts In The Catalog

**Files:**
- Modify: `backend/internal/api/handlers_test.go`
- Modify: `backend/internal/api/handlers.go`

- [ ] **Step 1: Strengthen enqueue failure test**

In `backend/internal/api/handlers_test.go`, extend `TestUploadRemovesSavedFileWhenEnqueueFails` after the raw directory assertion:

```go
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
```

- [ ] **Step 2: Run API tests to verify they fail**

Run:

```powershell
cd backend
go test ./internal/api
```

Expected: FAIL because the enqueue failure update currently writes a status-only record and loses filename/upload timestamp, so `store.List` returns `0`.

- [ ] **Step 3: Preserve metadata when enqueue fails**

In `backend/internal/api/handlers.go`, replace the enqueue failure status update with a mutation of the original record:

```go
if err != nil {
	_ = os.Remove(inputPath)
	record.State = status.Failed
	record.Error = "failed to enqueue encode task"
	record.UpdatedAt = time.Now().UTC()
	_ = cfg.StatusStore.Set(c.Request.Context(), record)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to enqueue encode task"})
	return
}
```

- [ ] **Step 4: Run API tests to verify they pass**

Run:

```powershell
cd backend
go test ./internal/api
```

Expected: PASS.

- [ ] **Step 5: Commit**

Run:

```powershell
git add internal/api/handlers.go internal/api/handlers_test.go
git commit -m "fix: keep failed enqueue uploads listed"
```

### Task 4: Preserve Upload Metadata In Worker Status Updates

**Files:**
- Modify: `backend/internal/worker/handler_test.go`
- Modify: `backend/internal/worker/handler.go`

- [ ] **Step 1: Add failing worker metadata tests**

Append these tests to `backend/internal/worker/handler_test.go`:

```go
func TestHandleEncodeHLSPreservesUploadMetadata(t *testing.T) {
	ctx := context.Background()
	rawDir := t.TempDir()
	outputDir := t.TempDir()
	inputPath := filepath.Join(rawDir, "video.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	uploadedAt := time.Date(2026, 7, 3, 9, 0, 0, 0, time.UTC)
	store := status.NewFakeStore()
	if err := store.Set(ctx, status.Record{
		VideoID:    "video-1",
		Filename:   "movie.mp4",
		SizeBytes:  123,
		State:      status.Queued,
		StatusURL:  "/api/videos/video-1/status",
		StreamURL:  "/hls/video-1/master.m3u8",
		UploadedAt: uploadedAt,
		UpdatedAt:  uploadedAt,
	}); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	handler := Handler{StatusStore: store, FFmpeg: &fakeRunner{}}
	task := mustTask(t, tasks.EncodeHLSPayload{
		VideoID:   "video-1",
		InputPath: inputPath,
		OutputDir: outputDir,
	})

	if err := handler.HandleEncodeHLS(ctx, task); err != nil {
		t.Fatalf("HandleEncodeHLS() error = %v", err)
	}

	record, err := store.Get(ctx, "video-1")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if record.State != status.Ready {
		t.Fatalf("state = %q, want ready", record.State)
	}
	if record.Filename != "movie.mp4" || record.SizeBytes != 123 || !record.UploadedAt.Equal(uploadedAt) {
		t.Fatalf("metadata not preserved: %#v", record)
	}

	videos, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(videos) != 1 || videos[0].VideoID != "video-1" {
		t.Fatalf("listed videos = %#v, want video-1", videos)
	}
}

func TestHandleEncodeHLSFallbackRecordIsNotListed(t *testing.T) {
	ctx := context.Background()
	rawDir := t.TempDir()
	outputDir := t.TempDir()
	inputPath := filepath.Join(rawDir, "video.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store := status.NewFakeStore()
	handler := Handler{StatusStore: store, FFmpeg: &fakeRunner{}}
	task := mustTask(t, tasks.EncodeHLSPayload{
		VideoID:   "fallback-video",
		InputPath: inputPath,
		OutputDir: outputDir,
	})

	if err := handler.HandleEncodeHLS(ctx, task); err != nil {
		t.Fatalf("HandleEncodeHLS() error = %v", err)
	}

	videos, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(videos) != 0 {
		t.Fatalf("len(videos) = %d, want 0 for fallback record", len(videos))
	}
}
```

Add `time` to the test imports.

- [ ] **Step 2: Run worker tests to verify they fail**

Run:

```powershell
cd backend
go test ./internal/worker
```

Expected: FAIL because the worker currently overwrites records with status-only data and loses filename, size, status URL, and uploaded timestamp.

- [ ] **Step 3: Add status update helper in worker**

In `backend/internal/worker/handler.go`, add this helper below `NewHandler`:

```go
func (h Handler) statusRecord(ctx context.Context, videoID string, state status.VideoState, streamURL string, message string) status.Record {
	record, err := h.StatusStore.Get(ctx, videoID)
	if err != nil {
		record = status.Record{
			VideoID:   videoID,
			StreamURL: streamURL,
		}
	}
	record.State = state
	record.StreamURL = streamURL
	record.Error = status.TruncateError(message)
	record.UpdatedAt = time.Now().UTC()
	return record
}
```

- [ ] **Step 4: Use helper for processing, failed, and ready**

In `HandleEncodeHLS`, replace each direct `status.Record{...}` passed to `h.StatusStore.Set` with the helper:

```go
if err := h.StatusStore.Set(ctx, h.statusRecord(ctx, payload.VideoID, status.Processing, streamURL, "")); err != nil {
	return err
}
```

For FFmpeg failure:

```go
if err := runner.RunHLS(ctx, payload.InputPath, payload.OutputDir); err != nil {
	_ = h.StatusStore.Set(ctx, h.statusRecord(ctx, payload.VideoID, status.Failed, streamURL, err.Error()))
	return err
}
```

For success:

```go
if err := h.StatusStore.Set(ctx, h.statusRecord(ctx, payload.VideoID, status.Ready, streamURL, "")); err != nil {
	return err
}
```

- [ ] **Step 5: Run worker tests to verify they pass**

Run:

```powershell
cd backend
go test ./internal/worker
```

Expected: PASS.

- [ ] **Step 6: Commit**

Run:

```powershell
git add internal/worker/handler.go internal/worker/handler_test.go
git commit -m "fix: preserve video metadata in worker"
```

### Task 5: Document List Videos API And Verify Everything

**Files:**
- Modify: `backend/docs/api.md`
- Modify: `backend/docs/openapi.json`
- Modify: `backend/README.md`

- [ ] **Step 1: Update markdown API docs**

In `backend/docs/api.md`, insert a new section after Upload and before status polling:

````markdown
## 2. List Uploaded Videos

Frontend uses this endpoint to hydrate the uploaded video list when the app loads.

**Endpoint:** `GET /api/videos`

**Response `200`:**

```json
{
  "videos": [
    {
      "video_id": "550e8400-e29b-41d4-a716-446655440000",
      "filename": "movie.mp4",
      "status": "ready",
      "status_url": "/api/videos/550e8400-e29b-41d4-a716-446655440000/status",
      "stream_url": "/hls/550e8400-e29b-41d4-a716-446655440000/master.m3u8",
      "error": "",
      "uploaded_at": "2026-07-03T06:00:00Z",
      "updated_at": "2026-07-03T06:01:00Z",
      "size_bytes": 123456
    }
  ]
}
```

Videos are sorted by `uploaded_at`, newest first.

**Response `200` when no videos exist:**

```json
{
  "videos": []
}
```

**Response `500`:**

```json
{
  "error": "failed to list videos"
}
```
````

Renumber the existing status section from `## 2` to `## 3`, HLS from `## 3` to `## 4`, and following sections accordingly.

- [ ] **Step 2: Update README with list command**

In `backend/README.md`, add this section after Upload:

````markdown
## List Uploaded Videos

```powershell
curl.exe http://localhost:8080/api/videos
```

The response is sorted newest-first and includes `stream_url` for videos that are ready to play.
````

- [ ] **Step 3: Update OpenAPI JSON**

In `backend/docs/openapi.json`, add a `GET /api/videos` path with `operationId` `listVideos`, response schema `ListVideosResponse`, and schemas `ListVideosResponse` plus `VideoResponse`.

Use these schema definitions:

```json
"ListVideosResponse": {
  "type": "object",
  "required": ["videos"],
  "properties": {
    "videos": {
      "type": "array",
      "items": { "$ref": "#/components/schemas/VideoResponse" }
    }
  }
},
"VideoResponse": {
  "type": "object",
  "required": ["video_id", "filename", "status", "status_url", "stream_url", "error", "uploaded_at", "updated_at", "size_bytes"],
  "properties": {
    "video_id": { "type": "string", "format": "uuid" },
    "filename": { "type": "string", "example": "movie.mp4" },
    "status": { "type": "string", "enum": ["queued", "processing", "ready", "failed"] },
    "status_url": { "type": "string" },
    "stream_url": { "type": "string" },
    "error": { "type": "string" },
    "uploaded_at": { "type": "string", "format": "date-time" },
    "updated_at": { "type": "string", "format": "date-time" },
    "size_bytes": { "type": "integer", "format": "int64" }
  }
}
```

- [ ] **Step 4: Run full backend tests**

Run:

```powershell
cd backend
go test ./...
```

Expected: PASS for all packages.

- [ ] **Step 5: Run backend builds**

Run:

```powershell
cd backend
go build ./cmd/api
go build ./cmd/worker
```

Expected: both commands exit 0.

- [ ] **Step 6: Commit**

Run:

```powershell
git add docs/api.md docs/openapi.json README.md
git commit -m "docs: document video catalog api"
```

### Task 6: Final Verification Checklist

**Files:**
- Read: `backend/docs/superpowers/specs/2026-07-03-video-catalog-design.md`
- Verify: all files modified in Tasks 1-5

- [ ] **Step 1: Verify spec coverage**

Check each requirement maps to implementation:

```text
Save upload metadata -> internal/api/handlers.go and internal/status/status.go
Keep metadata across statuses -> internal/worker/handler.go
GET /api/videos -> internal/api/router.go and internal/api/handlers.go
Newest-first ordering -> internal/status/fake.go and internal/status/status.go
No SQL/new service -> docker-compose.yml unchanged
No exposed filesystem paths -> API response types omit raw and HLS local paths
Existing upload/status contracts -> UploadResponse and StatusResponse unchanged
```

- [ ] **Step 2: Run final test suite**

Run:

```powershell
cd backend
go test ./...
```

Expected: PASS for all packages.

- [ ] **Step 3: Run final builds**

Run:

```powershell
cd backend
go build ./cmd/api
go build ./cmd/worker
```

Expected: both commands exit 0.

- [ ] **Step 4: Optional API smoke test with Docker Compose**

Run services:

```powershell
cd backend
docker compose up --build
```

In another terminal, upload a sample video:

```powershell
curl.exe -F "video=@sample.mp4" http://localhost:8080/api/upload
```

Then list videos:

```powershell
curl.exe http://localhost:8080/api/videos
```

Expected: response contains the uploaded `video_id`, original `filename`, `status_url`, `stream_url`, `uploaded_at`, `updated_at`, and `size_bytes`.

- [ ] **Step 5: Commit only if final verification changed docs or code**

Run this only if Step 4 leads to a real file change:

```powershell
git add internal docs README.md
git commit -m "chore: finalize video catalog verification"
```

If no files changed, do not create an empty commit.

## Plan Self-Review

- Spec coverage: upload metadata, Redis catalog index, list API, metadata preservation, failed enqueue behavior, docs, and verification are covered by Tasks 1-6.
- Placeholder scan: there are no unfinished-marker tokens or vague implementation-only steps; each code change includes concrete snippets and exact commands.
- Type consistency: `Record.Filename`, `Record.SizeBytes`, `Record.StatusURL`, `Record.UploadedAt`, `Store.List`, `VideoResponse`, and `ListVideosResponse` are introduced before downstream tasks use them.
- Scope check: the plan stays backend-only, uses Redis, does not add SQL, does not add pagination/search/auth/delete, and leaves Docker Compose services unchanged.
