# Go FFmpeg MVP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Docker Compose based Go MVP that uploads videos, queues asynchronous FFmpeg HLS encoding, exposes status polling, and serves generated 360p/720p ABR HLS files.

**Architecture:** The API and worker are separate Go commands sharing internal packages for config, tasks, status storage, and FFmpeg command construction. Redis stores both Asynq queue data and video status hashes. A host bind mount `./data:/data` gives API and worker shared local storage for raw uploads and generated HLS output.

**Tech Stack:** Go 1.22, Gin, Asynq, go-redis v9, google/uuid, Redis 7, FFmpeg, Docker Compose.

---

## File Structure

- Create: `go.mod` and `go.sum` for module `go-ffmpeg`.
- Create: `.gitignore` for build artifacts and local video data.
- Create: `internal/config/config.go` and `internal/config/config_test.go` for environment-driven configuration.
- Create: `internal/status/status.go`, `internal/status/fake.go`, and `internal/status/status_test.go` for status types, Redis-backed status store, and a fake store for tests.
- Create: `internal/tasks/tasks.go` and `internal/tasks/tasks_test.go` for Asynq task payloads and enqueue behavior.
- Create: `internal/ffmpeg/ffmpeg.go` and `internal/ffmpeg/ffmpeg_test.go` for FFmpeg command construction and execution.
- Create: `internal/worker/handler.go` and `internal/worker/handler_test.go` for Asynq task handling.
- Create: `internal/api/router.go`, `internal/api/handlers.go`, and `internal/api/handlers_test.go` for HTTP routing, upload, status, and static HLS serving.
- Create: `cmd/api/main.go` for API service startup.
- Create: `cmd/worker/main.go` for worker service startup.
- Create: `Dockerfile` and `docker-compose.yml` for local reproducible runtime.
- Create: `README.md` for local run, upload, polling, playback, and test commands.

## Implementation Tasks

### Task 1: Go Module And Local Defaults

**Files:**
- Create: `go.mod`
- Create: `.gitignore`
- Create: `internal/config/config_test.go`
- Create: `internal/config/config.go`

- [ ] **Step 1: Create the module file**

Create `go.mod`:

```go
module go-ffmpeg

go 1.22

require (
	github.com/gin-gonic/gin v1.10.1
	github.com/google/uuid v1.6.0
	github.com/hibiken/asynq v0.25.1
	github.com/redis/go-redis/v9 v9.7.0
)
```

- [ ] **Step 2: Create local ignore rules**

Create `.gitignore`:

```gitignore
/bin/
/data/
*.exe
*.test
coverage.out
```

- [ ] **Step 3: Write the failing config tests**

Create `internal/config/config_test.go`:

```go
package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("REDIS_ADDR", "")
	t.Setenv("RAW_UPLOAD_DIR", "")
	t.Setenv("HLS_OUTPUT_DIR", "")
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("WORKER_CONCURRENCY", "")

	cfg := Load()

	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.RedisAddr != "redis:6379" {
		t.Fatalf("RedisAddr = %q, want redis:6379", cfg.RedisAddr)
	}
	if cfg.RawUploadDir != "/data/raw_uploads" {
		t.Fatalf("RawUploadDir = %q, want /data/raw_uploads", cfg.RawUploadDir)
	}
	if cfg.HLSOutputDir != "/data/hls_streams" {
		t.Fatalf("HLSOutputDir = %q, want /data/hls_streams", cfg.HLSOutputDir)
	}
	if cfg.PublicBaseURL != "" {
		t.Fatalf("PublicBaseURL = %q, want empty", cfg.PublicBaseURL)
	}
	if cfg.WorkerConcurrency != 2 {
		t.Fatalf("WorkerConcurrency = %d, want 2", cfg.WorkerConcurrency)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("REDIS_ADDR", "localhost:6379")
	t.Setenv("RAW_UPLOAD_DIR", "tmp/raw")
	t.Setenv("HLS_OUTPUT_DIR", "tmp/hls")
	t.Setenv("PUBLIC_BASE_URL", "http://localhost:8080")
	t.Setenv("WORKER_CONCURRENCY", "4")

	cfg := Load()

	if cfg.HTTPAddr != ":9090" {
		t.Fatalf("HTTPAddr = %q, want :9090", cfg.HTTPAddr)
	}
	if cfg.RedisAddr != "localhost:6379" {
		t.Fatalf("RedisAddr = %q, want localhost:6379", cfg.RedisAddr)
	}
	if cfg.RawUploadDir != "tmp/raw" {
		t.Fatalf("RawUploadDir = %q, want tmp/raw", cfg.RawUploadDir)
	}
	if cfg.HLSOutputDir != "tmp/hls" {
		t.Fatalf("HLSOutputDir = %q, want tmp/hls", cfg.HLSOutputDir)
	}
	if cfg.PublicBaseURL != "http://localhost:8080" {
		t.Fatalf("PublicBaseURL = %q, want http://localhost:8080", cfg.PublicBaseURL)
	}
	if cfg.WorkerConcurrency != 4 {
		t.Fatalf("WorkerConcurrency = %d, want 4", cfg.WorkerConcurrency)
	}
}

func TestLoadInvalidConcurrencyFallsBackToDefault(t *testing.T) {
	t.Setenv("WORKER_CONCURRENCY", "not-a-number")

	cfg := Load()

	if cfg.WorkerConcurrency != 2 {
		t.Fatalf("WorkerConcurrency = %d, want 2", cfg.WorkerConcurrency)
	}
}
```

- [ ] **Step 4: Run config tests to verify they fail**

Run:

```powershell
go test ./internal/config
```

Expected: FAIL with `undefined: Load`.

- [ ] **Step 5: Implement config loading**

Create `internal/config/config.go`:

```go
package config

import (
	"os"
	"strconv"
)

type Config struct {
	HTTPAddr          string
	RedisAddr         string
	RawUploadDir      string
	HLSOutputDir      string
	PublicBaseURL     string
	WorkerConcurrency int
}

func Load() Config {
	return Config{
		HTTPAddr:          envString("HTTP_ADDR", ":8080"),
		RedisAddr:         envString("REDIS_ADDR", "redis:6379"),
		RawUploadDir:      envString("RAW_UPLOAD_DIR", "/data/raw_uploads"),
		HLSOutputDir:      envString("HLS_OUTPUT_DIR", "/data/hls_streams"),
		PublicBaseURL:     envString("PUBLIC_BASE_URL", ""),
		WorkerConcurrency: envInt("WORKER_CONCURRENCY", 2),
	}
}

func envString(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
```

- [ ] **Step 6: Run config tests to verify they pass**

Run:

```powershell
go test ./internal/config
```

Expected: PASS.

- [ ] **Step 7: Commit**

Run:

```powershell
git add go.mod .gitignore internal/config
git commit -m "chore: initialize go module config"
```

### Task 2: Redis Status Store Contract

**Files:**
- Create: `internal/status/status_test.go`
- Create: `internal/status/status.go`
- Create: `internal/status/fake.go`

- [ ] **Step 1: Write the failing status tests**

Create `internal/status/status_test.go`:

```go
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
```

- [ ] **Step 2: Run status tests to verify they fail**

Run:

```powershell
go test ./internal/status
```

Expected: FAIL with undefined `VideoState`, `Queued`, `Key`, or `NewFakeStore`.

- [ ] **Step 3: Implement status types and Redis store**

Create `internal/status/status.go`:

```go
package status

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type VideoState string

const (
	Queued     VideoState = "queued"
	Processing VideoState = "processing"
	Ready      VideoState = "ready"
	Failed     VideoState = "failed"
)

var ErrNotFound = errors.New("video status not found")

type Record struct {
	VideoID   string
	State     VideoState
	StreamURL string
	Error     string
	UpdatedAt time.Time
}

type Store interface {
	Set(ctx context.Context, record Record) error
	Get(ctx context.Context, videoID string) (Record, error)
}

type RedisStore struct {
	client redis.UniversalClient
}

func NewRedisStore(client redis.UniversalClient) *RedisStore {
	return &RedisStore{client: client}
}

func Key(videoID string) string {
	return "video:" + videoID + ":status"
}

func TruncateError(message string) string {
	if len(message) <= 500 {
		return message
	}
	return message[:500]
}

func (s *RedisStore) Set(ctx context.Context, record Record) error {
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = time.Now().UTC()
	}

	return s.client.HSet(ctx, Key(record.VideoID), map[string]any{
		"video_id":   record.VideoID,
		"status":     string(record.State),
		"stream_url": record.StreamURL,
		"error":      TruncateError(record.Error),
		"updated_at": record.UpdatedAt.Format(time.RFC3339Nano),
	}).Err()
}

func (s *RedisStore) Get(ctx context.Context, videoID string) (Record, error) {
	values, err := s.client.HGetAll(ctx, Key(videoID)).Result()
	if err != nil {
		return Record{}, err
	}
	if len(values) == 0 {
		return Record{}, ErrNotFound
	}

	updatedAtUnix := values["updated_at_unix"]
	if updatedAtUnix != "" {
		if seconds, parseErr := strconv.ParseInt(updatedAtUnix, 10, 64); parseErr == nil {
			return Record{
				VideoID:   values["video_id"],
				State:     VideoState(values["status"]),
				StreamURL: values["stream_url"],
				Error:     values["error"],
				UpdatedAt: time.Unix(seconds, 0).UTC(),
			}, nil
		}
	}

	updatedAt, _ := time.Parse(time.RFC3339Nano, values["updated_at"])
	return Record{
		VideoID:   values["video_id"],
		State:     VideoState(values["status"]),
		StreamURL: values["stream_url"],
		Error:     values["error"],
		UpdatedAt: updatedAt,
	}, nil
}
```

- [ ] **Step 4: Implement fake status store**

Create `internal/status/fake.go`:

```go
package status

import (
	"context"
	"sync"
)

type FakeStore struct {
	mu      sync.Mutex
	records map[string]Record
	setErr  error
	getErr  error
}

func NewFakeStore() *FakeStore {
	return &FakeStore{records: map[string]Record{}}
}

func (s *FakeStore) SetError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setErr = err
}

func (s *FakeStore) GetError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getErr = err
}

func (s *FakeStore) Set(ctx context.Context, record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.setErr != nil {
		return s.setErr
	}
	s.records[record.VideoID] = record
	return nil
}

func (s *FakeStore) Get(ctx context.Context, videoID string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.getErr != nil {
		return Record{}, s.getErr
	}
	record, ok := s.records[videoID]
	if !ok {
		return Record{}, ErrNotFound
	}
	return record, nil
}
```

- [ ] **Step 5: Run status tests to verify they pass**

Run:

```powershell
go test ./internal/status
```

Expected: PASS.

- [ ] **Step 6: Commit**

Run:

```powershell
git add internal/status
git commit -m "feat: add video status store"
```

### Task 3: Asynq Task Payloads

**Files:**
- Create: `internal/tasks/tasks_test.go`
- Create: `internal/tasks/tasks.go`

- [ ] **Step 1: Write the failing task tests**

Create `internal/tasks/tasks_test.go`:

```go
package tasks

import (
	"encoding/json"
	"testing"

	"github.com/hibiken/asynq"
)

func TestNewEncodeHLSTask(t *testing.T) {
	payload := EncodeHLSPayload{
		VideoID:   "video-1",
		InputPath: "/data/raw_uploads/video-1.mp4",
		OutputDir: "/data/hls_streams/video-1",
	}

	task, err := NewEncodeHLSTask(payload)
	if err != nil {
		t.Fatalf("NewEncodeHLSTask() error = %v", err)
	}
	if task.Type() != TypeEncodeHLS {
		t.Fatalf("Type() = %q, want %q", task.Type(), TypeEncodeHLS)
	}

	var got EncodeHLSPayload
	if err := json.Unmarshal(task.Payload(), &got); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if got != payload {
		t.Fatalf("payload = %#v, want %#v", got, payload)
	}
}

func TestDecodeEncodeHLSPayload(t *testing.T) {
	task, err := NewEncodeHLSTask(EncodeHLSPayload{
		VideoID:   "video-2",
		InputPath: "in.mp4",
		OutputDir: "out",
	})
	if err != nil {
		t.Fatalf("NewEncodeHLSTask() error = %v", err)
	}

	got, err := DecodeEncodeHLSPayload(task)
	if err != nil {
		t.Fatalf("DecodeEncodeHLSPayload() error = %v", err)
	}
	if got.VideoID != "video-2" {
		t.Fatalf("VideoID = %q, want video-2", got.VideoID)
	}
}

func TestDecodeEncodeHLSPayloadRejectsInvalidJSON(t *testing.T) {
	task := asynq.NewTask(TypeEncodeHLS, []byte("{"))

	_, err := DecodeEncodeHLSPayload(task)
	if err == nil {
		t.Fatal("DecodeEncodeHLSPayload() error = nil, want error")
	}
}
```

- [ ] **Step 2: Run task tests to verify they fail**

Run:

```powershell
go test ./internal/tasks
```

Expected: FAIL with undefined `EncodeHLSPayload` or `NewEncodeHLSTask`.

- [ ] **Step 3: Implement task helpers**

Create `internal/tasks/tasks.go`:

```go
package tasks

import (
	"context"
	"encoding/json"

	"github.com/hibiken/asynq"
)

const (
	TypeEncodeHLS = "video:encode_hls"
	QueueVideo   = "video_processing"
)

type EncodeHLSPayload struct {
	VideoID   string `json:"video_id"`
	InputPath string `json:"input_path"`
	OutputDir string `json:"output_dir"`
}

type Enqueuer interface {
	Enqueue(ctx context.Context, payload EncodeHLSPayload) error
}

type AsynqEnqueuer struct {
	client *asynq.Client
}

func NewAsynqEnqueuer(client *asynq.Client) *AsynqEnqueuer {
	return &AsynqEnqueuer{client: client}
}

func NewEncodeHLSTask(payload EncodeHLSPayload) (*asynq.Task, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(TypeEncodeHLS, data), nil
}

func DecodeEncodeHLSPayload(task *asynq.Task) (EncodeHLSPayload, error) {
	var payload EncodeHLSPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return EncodeHLSPayload{}, err
	}
	return payload, nil
}

func (e *AsynqEnqueuer) Enqueue(ctx context.Context, payload EncodeHLSPayload) error {
	task, err := NewEncodeHLSTask(payload)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, asynq.Queue(QueueVideo), asynq.MaxRetry(3))
	return err
}
```

- [ ] **Step 4: Run task tests to verify they pass**

Run:

```powershell
go test ./internal/tasks
```

Expected: PASS.

- [ ] **Step 5: Commit**

Run:

```powershell
git add internal/tasks
git commit -m "feat: add encode task payloads"
```

### Task 4: FFmpeg Command Builder And Runner

**Files:**
- Create: `internal/ffmpeg/ffmpeg_test.go`
- Create: `internal/ffmpeg/ffmpeg.go`

- [ ] **Step 1: Write the failing FFmpeg command tests**

Create `internal/ffmpeg/ffmpeg_test.go`:

```go
package ffmpeg

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestBuildHLSArgs(t *testing.T) {
	args := BuildHLSArgs("input.mp4", "/data/hls_streams/video-1")
	joined := strings.Join(args, " ")

	required := []string{
		"-y",
		"-i input.mp4",
		"split=2",
		"scale=-2:360",
		"scale=-2:720",
		"-b:v:0 800k",
		"-maxrate:v:0 856k",
		"-bufsize:v:0 1200k",
		"-b:a:0 96k",
		"-b:v:1 2800k",
		"-maxrate:v:1 2996k",
		"-bufsize:v:1 4200k",
		"-b:a:1 128k",
		"-hls_time 10",
		"-hls_playlist_type vod",
		"-hls_segment_filename /data/hls_streams/video-1/%v/segment_%03d.ts",
		"-master_pl_name master.m3u8",
		"-var_stream_map v:0,a:0,name:360p v:1,a:1,name:720p",
		"/data/hls_streams/video-1/%v/index.m3u8",
	}

	for _, item := range required {
		if !strings.Contains(joined, item) {
			t.Fatalf("args missing %q in %q", item, joined)
		}
	}
}

func TestRunHLSUsesExecutor(t *testing.T) {
	executor := fakeExecutor{}
	runner := Runner{Executor: executor}

	err := runner.RunHLS(context.Background(), "input.mp4", "/data/hls_streams/video-1")
	if err != nil {
		t.Fatalf("RunHLS() error = %v", err)
	}
	if executor.name != "ffmpeg" {
		t.Fatalf("executor name = %q, want ffmpeg", executor.name)
	}
	if len(executor.args) == 0 {
		t.Fatal("executor args empty")
	}
}

func TestRunHLSTruncatesReturnedError(t *testing.T) {
	long := strings.Repeat("x", 700)
	runner := Runner{Executor: fakeExecutor{err: errors.New(long)}}

	err := runner.RunHLS(context.Background(), "input.mp4", "/data/hls_streams/video-1")
	if err == nil {
		t.Fatal("RunHLS() error = nil, want error")
	}
	if len(err.Error()) > 500 {
		t.Fatalf("error length = %d, want <= 500", len(err.Error()))
	}
}

type fakeExecutor struct {
	name string
	args []string
	err  error
}

func (f fakeExecutor) Run(ctx context.Context, name string, args ...string) error {
	f.name = name
	f.args = args
	return f.err
}
```

- [ ] **Step 2: Run FFmpeg tests to verify they fail**

Run:

```powershell
go test ./internal/ffmpeg
```

Expected: FAIL with undefined `BuildHLSArgs` or `Runner`.

- [ ] **Step 3: Implement FFmpeg command builder and runner**

Create `internal/ffmpeg/ffmpeg.go`:

```go
package ffmpeg

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
)

type Executor interface {
	Run(ctx context.Context, name string, args ...string) error
}

type CommandExecutor struct{}

type Runner struct {
	Executor Executor
}

func BuildHLSArgs(inputPath string, outputDir string) []string {
	segmentPattern := filepath.ToSlash(filepath.Join(outputDir, "%v", "segment_%03d.ts"))
	playlistPattern := filepath.ToSlash(filepath.Join(outputDir, "%v", "index.m3u8"))

	return []string{
		"-y",
		"-i", inputPath,
		"-filter_complex", "[0:v]split=2[v360src][v720src];[v360src]scale=-2:360[v360];[v720src]scale=-2:720[v720]",
		"-map", "[v360]",
		"-map", "0:a:0",
		"-c:v:0", "libx264",
		"-b:v:0", "800k",
		"-maxrate:v:0", "856k",
		"-bufsize:v:0", "1200k",
		"-c:a:0", "aac",
		"-b:a:0", "96k",
		"-map", "[v720]",
		"-map", "0:a:0",
		"-c:v:1", "libx264",
		"-b:v:1", "2800k",
		"-maxrate:v:1", "2996k",
		"-bufsize:v:1", "4200k",
		"-c:a:1", "aac",
		"-b:a:1", "128k",
		"-f", "hls",
		"-hls_time", "10",
		"-hls_playlist_type", "vod",
		"-hls_segment_filename", segmentPattern,
		"-master_pl_name", "master.m3u8",
		"-var_stream_map", "v:0,a:0,name:360p v:1,a:1,name:720p",
		playlistPattern,
	}
}

func (r Runner) RunHLS(ctx context.Context, inputPath string, outputDir string) error {
	executor := r.Executor
	if executor == nil {
		executor = CommandExecutor{}
	}
	if err := executor.Run(ctx, "ffmpeg", BuildHLSArgs(inputPath, outputDir)...); err != nil {
		return fmt.Errorf("%s", truncate(err.Error()))
	}
	return nil
}

func (CommandExecutor) Run(ctx context.Context, name string, args ...string) error {
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed: %v: %s", err, string(output))
	}
	return nil
}

func truncate(message string) string {
	if len(message) <= 500 {
		return message
	}
	return message[:500]
}
```

- [ ] **Step 4: Fix fake executor pointer receiver in test**

Replace `fakeExecutor` usage in `internal/ffmpeg/ffmpeg_test.go` with pointer values so captured fields are visible:

```go
executor := &fakeExecutor{}
runner := Runner{Executor: executor}
```

Change the method receiver:

```go
func (f *fakeExecutor) Run(ctx context.Context, name string, args ...string) error {
	f.name = name
	f.args = args
	return f.err
}
```

Use `&fakeExecutor{err: errors.New(long)}` in the error test.

- [ ] **Step 5: Run FFmpeg tests to verify they pass**

Run:

```powershell
go test ./internal/ffmpeg
```

Expected: PASS.

- [ ] **Step 6: Commit**

Run:

```powershell
git add internal/ffmpeg
git commit -m "feat: build hls ffmpeg command"
```

### Task 5: Worker Handler

**Files:**
- Create: `internal/worker/handler_test.go`
- Create: `internal/worker/handler.go`

- [ ] **Step 1: Write the failing worker tests**

Create `internal/worker/handler_test.go`:

```go
package worker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hibiken/asynq"

	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

func TestHandleEncodeHLSSuccess(t *testing.T) {
	ctx := context.Background()
	rawDir := t.TempDir()
	outputDir := t.TempDir()
	inputPath := filepath.Join(rawDir, "video.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store := status.NewFakeStore()
	runner := &fakeRunner{}
	handler := Handler{StatusStore: store, FFmpeg: runner}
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
	if record.Error != "" {
		t.Fatalf("error = %q, want empty", record.Error)
	}
	if _, err := os.Stat(inputPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("raw file still exists or unexpected stat error: %v", err)
	}
	if runner.inputPath != inputPath {
		t.Fatalf("runner inputPath = %q, want %q", runner.inputPath, inputPath)
	}
}

func TestHandleEncodeHLSFailureKeepsRawUpload(t *testing.T) {
	ctx := context.Background()
	rawDir := t.TempDir()
	outputDir := t.TempDir()
	inputPath := filepath.Join(rawDir, "video.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store := status.NewFakeStore()
	handler := Handler{
		StatusStore: store,
		FFmpeg:      &fakeRunner{err: errors.New("ffmpeg failed: exit status 1")},
	}
	task := mustTask(t, tasks.EncodeHLSPayload{
		VideoID:   "video-2",
		InputPath: inputPath,
		OutputDir: outputDir,
	})

	err := handler.HandleEncodeHLS(ctx, task)
	if err == nil {
		t.Fatal("HandleEncodeHLS() error = nil, want error")
	}

	record, getErr := store.Get(ctx, "video-2")
	if getErr != nil {
		t.Fatalf("Get() error = %v", getErr)
	}
	if record.State != status.Failed {
		t.Fatalf("state = %q, want failed", record.State)
	}
	if record.Error == "" {
		t.Fatal("error field empty")
	}
	if _, statErr := os.Stat(inputPath); statErr != nil {
		t.Fatalf("raw file was removed on failure: %v", statErr)
	}
}

func mustTask(t *testing.T, payload tasks.EncodeHLSPayload) *asynq.Task {
	t.Helper()
	task, err := tasks.NewEncodeHLSTask(payload)
	if err != nil {
		t.Fatalf("NewEncodeHLSTask() error = %v", err)
	}
	return task
}

type fakeRunner struct {
	inputPath string
	outputDir string
	err       error
}

func (f *fakeRunner) RunHLS(ctx context.Context, inputPath string, outputDir string) error {
	f.inputPath = inputPath
	f.outputDir = outputDir
	return f.err
}
```

- [ ] **Step 2: Run worker tests to verify they fail**

Run:

```powershell
go test ./internal/worker
```

Expected: FAIL with undefined `Handler`.

- [ ] **Step 3: Implement worker handler**

Create `internal/worker/handler.go`:

```go
package worker

import (
	"context"
	"os"
	"time"

	"github.com/hibiken/asynq"

	"go-ffmpeg/internal/ffmpeg"
	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

type HLSRunner interface {
	RunHLS(ctx context.Context, inputPath string, outputDir string) error
}

type Handler struct {
	StatusStore status.Store
	FFmpeg      HLSRunner
}

func NewHandler(store status.Store) Handler {
	return Handler{
		StatusStore: store,
		FFmpeg:      ffmpeg.Runner{},
	}
}

func (h Handler) HandleEncodeHLS(ctx context.Context, task *asynq.Task) error {
	payload, err := tasks.DecodeEncodeHLSPayload(task)
	if err != nil {
		return err
	}

	streamURL := "/hls/" + payload.VideoID + "/master.m3u8"
	if err := h.StatusStore.Set(ctx, status.Record{
		VideoID:   payload.VideoID,
		State:     status.Processing,
		StreamURL: streamURL,
		Error:     "",
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}

	if err := os.MkdirAll(payload.OutputDir, 0755); err != nil {
		return err
	}

	runner := h.FFmpeg
	if runner == nil {
		runner = ffmpeg.Runner{}
	}

	if err := runner.RunHLS(ctx, payload.InputPath, payload.OutputDir); err != nil {
		_ = h.StatusStore.Set(ctx, status.Record{
			VideoID:   payload.VideoID,
			State:     status.Failed,
			StreamURL: streamURL,
			Error:     status.TruncateError(err.Error()),
			UpdatedAt: time.Now().UTC(),
		})
		return err
	}

	if err := h.StatusStore.Set(ctx, status.Record{
		VideoID:   payload.VideoID,
		State:     status.Ready,
		StreamURL: streamURL,
		Error:     "",
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}

	return os.Remove(payload.InputPath)
}
```

- [ ] **Step 4: Run worker tests to verify they pass**

Run:

```powershell
go test ./internal/worker
```

Expected: PASS.

- [ ] **Step 5: Commit**

Run:

```powershell
git add internal/worker
git commit -m "feat: add encode worker handler"
```

### Task 6: API Router And Handlers

**Files:**
- Create: `internal/api/handlers_test.go`
- Create: `internal/api/handlers.go`
- Create: `internal/api/router.go`

- [ ] **Step 1: Write the failing API tests**

Create `internal/api/handlers_test.go`:

```go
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

	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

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
	if queue.payload.VideoID != response.VideoID {
		t.Fatalf("queued video id = %q, want %q", queue.payload.VideoID, response.VideoID)
	}
	if !strings.HasPrefix(queue.payload.InputPath, rawDir) {
		t.Fatalf("input path = %q, want under %q", queue.payload.InputPath, rawDir)
	}
	if filepath.Ext(queue.payload.InputPath) != ".mp4" {
		t.Fatalf("input ext = %q, want .mp4", filepath.Ext(queue.payload.InputPath))
	}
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
}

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

type fakeQueue struct {
	payload tasks.EncodeHLSPayload
	err     error
}

func (q *fakeQueue) Enqueue(ctx context.Context, payload tasks.EncodeHLSPayload) error {
	q.payload = payload
	return q.err
}
```

- [ ] **Step 2: Run API tests to verify they fail**

Run:

```powershell
go test ./internal/api
```

Expected: FAIL with undefined `NewRouter`.

- [ ] **Step 3: Implement API handlers**

Create `internal/api/handlers.go`:

```go
package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

type Config struct {
	RawUploadDir string
	HLSOutputDir string
	StatusStore  status.Store
	Queue        tasks.Enqueuer
}

type UploadResponse struct {
	VideoID   string `json:"video_id"`
	Status    string `json:"status"`
	StatusURL string `json:"status_url"`
	StreamURL string `json:"stream_url"`
}

type StatusResponse struct {
	VideoID   string `json:"video_id"`
	Status    string `json:"status"`
	StreamURL string `json:"stream_url"`
	Error     string `json:"error"`
}

func uploadHandler(cfg Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := c.FormFile("video")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "video file is required"})
			return
		}

		ext := strings.ToLower(filepath.Ext(file.Filename))
		if !supportedExtension(ext) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported video extension"})
			return
		}

		videoID := uuid.NewString()
		streamURL := "/hls/" + videoID + "/master.m3u8"
		statusURL := "/api/videos/" + videoID + "/status"
		inputPath := filepath.Join(cfg.RawUploadDir, videoID+ext)
		outputDir := filepath.Join(cfg.HLSOutputDir, videoID)

		if err := os.MkdirAll(cfg.RawUploadDir, 0755); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare upload directory"})
			return
		}
		if err := os.MkdirAll(cfg.HLSOutputDir, 0755); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare hls directory"})
			return
		}
		if err := c.SaveUploadedFile(file, inputPath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save upload"})
			return
		}

		record := status.Record{
			VideoID:   videoID,
			State:     status.Queued,
			StreamURL: streamURL,
			Error:     "",
			UpdatedAt: time.Now().UTC(),
		}
		if err := cfg.StatusStore.Set(c.Request.Context(), record); err != nil {
			_ = os.Remove(inputPath)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to write status"})
			return
		}

		err = cfg.Queue.Enqueue(c.Request.Context(), tasks.EncodeHLSPayload{
			VideoID:   videoID,
			InputPath: inputPath,
			OutputDir: outputDir,
		})
		if err != nil {
			_ = os.Remove(inputPath)
			_ = cfg.StatusStore.Set(c.Request.Context(), status.Record{
				VideoID:   videoID,
				State:     status.Failed,
				StreamURL: streamURL,
				Error:     "failed to enqueue encode task",
				UpdatedAt: time.Now().UTC(),
			})
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to enqueue encode task"})
			return
		}

		c.JSON(http.StatusOK, UploadResponse{
			VideoID:   videoID,
			Status:    string(status.Queued),
			StatusURL: statusURL,
			StreamURL: streamURL,
		})
	}
}

func statusHandler(cfg Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		videoID := c.Param("id")
		record, err := cfg.StatusStore.Get(c.Request.Context(), videoID)
		if errors.Is(err, status.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "video status not found"})
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read status"})
			return
		}
		c.JSON(http.StatusOK, StatusResponse{
			VideoID:   record.VideoID,
			Status:    string(record.State),
			StreamURL: record.StreamURL,
			Error:     record.Error,
		})
	}
}

func supportedExtension(ext string) bool {
	switch ext {
	case ".mp4", ".mov", ".mkv", ".webm":
		return true
	default:
		return false
	}
}
```

- [ ] **Step 4: Implement router and static HLS middleware**

Create `internal/api/router.go`:

```go
package api

import (
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

func NewRouter(cfg Config) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(hlsHeaders())

	router.POST("/api/upload", uploadHandler(cfg))
	router.GET("/api/videos/:id/status", statusHandler(cfg))
	router.StaticFS("/hls", http.Dir(cfg.HLSOutputDir))

	return router
}

func hlsHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Range, Content-Type")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		switch filepath.Ext(c.Request.URL.Path) {
		case ".m3u8":
			c.Writer.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		case ".ts":
			c.Writer.Header().Set("Content-Type", "video/mp2t")
		}
		c.Next()
	}
}
```

- [ ] **Step 5: Run API tests to verify they pass**

Run:

```powershell
go test ./internal/api
```

Expected: PASS.

- [ ] **Step 6: Commit**

Run:

```powershell
git add internal/api
git commit -m "feat: add video upload api"
```

### Task 7: API And Worker Entrypoints

**Files:**
- Create: `cmd/api/main.go`
- Create: `cmd/worker/main.go`

- [ ] **Step 1: Create API entrypoint**

Create `cmd/api/main.go`:

```go
package main

import (
	"log"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"go-ffmpeg/internal/api"
	"go-ffmpeg/internal/config"
	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

func main() {
	cfg := config.Load()

	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	statusStore := status.NewRedisStore(redisClient)
	asynqClient := asynq.NewClient(asynq.RedisClientOpt{Addr: cfg.RedisAddr})
	defer asynqClient.Close()

	router := api.NewRouter(api.Config{
		RawUploadDir: cfg.RawUploadDir,
		HLSOutputDir: cfg.HLSOutputDir,
		StatusStore:  statusStore,
		Queue:        tasks.NewAsynqEnqueuer(asynqClient),
	})

	log.Printf("api listening on %s", cfg.HTTPAddr)
	if err := router.Run(cfg.HTTPAddr); err != nil {
		log.Fatalf("api failed: %v", err)
	}
}
```

- [ ] **Step 2: Create worker entrypoint**

Create `cmd/worker/main.go`:

```go
package main

import (
	"log"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"go-ffmpeg/internal/config"
	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
	"go-ffmpeg/internal/worker"
)

func main() {
	cfg := config.Load()

	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	statusStore := status.NewRedisStore(redisClient)
	handler := worker.NewHandler(statusStore)

	server := asynq.NewServer(
		asynq.RedisClientOpt{Addr: cfg.RedisAddr},
		asynq.Config{
			Concurrency: cfg.WorkerConcurrency,
			Queues: map[string]int{
				tasks.QueueVideo: 1,
			},
		},
	)

	mux := asynq.NewServeMux()
	mux.HandleFunc(tasks.TypeEncodeHLS, handler.HandleEncodeHLS)

	log.Printf("worker listening for queue %s with concurrency %d", tasks.QueueVideo, cfg.WorkerConcurrency)
	if err := server.Run(mux); err != nil {
		log.Fatalf("worker failed: %v", err)
	}
}
```

- [ ] **Step 3: Run all Go tests and build commands**

Run:

```powershell
go test ./...
go build ./cmd/api
go build ./cmd/worker
```

Expected: all commands exit 0.

- [ ] **Step 4: Commit**

Run:

```powershell
git add cmd
git commit -m "feat: add api and worker entrypoints"
```

### Task 8: Docker Compose Runtime

**Files:**
- Create: `Dockerfile`
- Create: `docker-compose.yml`

- [ ] **Step 1: Create Dockerfile**

Create `Dockerfile`:

```dockerfile
FROM golang:1.22-bookworm AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/worker ./cmd/worker

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ffmpeg ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=build /out/api /app/api
COPY --from=build /out/worker /app/worker

EXPOSE 8080
```

- [ ] **Step 2: Create Docker Compose file**

Create `docker-compose.yml`:

```yaml
services:
  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"

  api:
    build: .
    command: ["/app/api"]
    environment:
      HTTP_ADDR: ":8080"
      REDIS_ADDR: "redis:6379"
      RAW_UPLOAD_DIR: "/data/raw_uploads"
      HLS_OUTPUT_DIR: "/data/hls_streams"
    ports:
      - "8080:8080"
    volumes:
      - ./data:/data
    depends_on:
      - redis

  worker:
    build: .
    command: ["/app/worker"]
    environment:
      REDIS_ADDR: "redis:6379"
      RAW_UPLOAD_DIR: "/data/raw_uploads"
      HLS_OUTPUT_DIR: "/data/hls_streams"
      WORKER_CONCURRENCY: "2"
    volumes:
      - ./data:/data
    depends_on:
      - redis
```

- [ ] **Step 3: Verify Docker build**

Run:

```powershell
docker compose build
```

Expected: build exits 0 and both `/app/api` and `/app/worker` binaries are copied into the runtime image.

- [ ] **Step 4: Commit**

Run:

```powershell
git add Dockerfile docker-compose.yml
git commit -m "chore: add docker compose runtime"
```

### Task 9: README And Smoke Verification

**Files:**
- Create: `README.md`

- [ ] **Step 1: Create README**

Create `README.md`:

```markdown
# Go FFmpeg HLS MVP

Local MVP for asynchronous video upload and HLS encoding with Go, Redis, Asynq, Docker Compose, and FFmpeg.

## Run

```powershell
docker compose up --build
```

The API listens on `http://localhost:8080`.

## Upload

```powershell
curl.exe -F "video=@sample.mp4" http://localhost:8080/api/upload
```

Example response:

```json
{
  "video_id": "uuid",
  "status": "queued",
  "status_url": "/api/videos/uuid/status",
  "stream_url": "/hls/uuid/master.m3u8"
}
```

## Poll Status

```powershell
curl.exe http://localhost:8080/api/videos/<video_id>/status
```

Statuses are `queued`, `processing`, `ready`, and `failed`.

## Play HLS

When status is `ready`, open:

```text
http://localhost:8080/hls/<video_id>/master.m3u8
```

Generated files are visible in:

```text
data/hls_streams/<video_id>/
```

## Tests

```powershell
go test ./...
```

## Notes

The MVP validates upload extensions only: `.mp4`, `.mov`, `.mkv`, and `.webm`. MIME sniffing, magic-number validation, and `ffprobe` validation are deferred.

Input files without an audio stream may fail because the MVP FFmpeg command maps `0:a:0`.
```

- [ ] **Step 2: Run full test suite**

Run:

```powershell
go test ./...
```

Expected: PASS for all packages.

- [ ] **Step 3: Run Docker Compose build**

Run:

```powershell
docker compose build
```

Expected: exit 0.

- [ ] **Step 4: Commit**

Run:

```powershell
git add README.md
git commit -m "docs: add local mvp usage"
```

### Task 10: Final Verification Checklist

**Files:**
- Read: `docs/superpowers/specs/2026-07-03-go-ffmpeg-mvp-design.md`
- Read: `README.md`
- Verify: all implementation files created in prior tasks

- [ ] **Step 1: Verify spec coverage**

Check each spec requirement:

```text
POST /api/upload -> internal/api/handlers.go
GET /api/videos/:id/status -> internal/api/handlers.go
Static /hls serving -> internal/api/router.go
Redis status hash -> internal/status/status.go
Asynq queue -> internal/tasks/tasks.go and cmd/worker/main.go
FFmpeg ABR 360p/720p -> internal/ffmpeg/ffmpeg.go
Docker Compose bind mount ./data:/data -> docker-compose.yml
README smoke commands -> README.md
```

- [ ] **Step 2: Run final tests**

Run:

```powershell
go test ./...
```

Expected: PASS for all packages.

- [ ] **Step 3: Run final builds**

Run:

```powershell
go build ./cmd/api
go build ./cmd/worker
docker compose build
```

Expected: all commands exit 0.

- [ ] **Step 4: Optional smoke test with a real sample video**

Run services:

```powershell
docker compose up --build
```

In another terminal, upload a file with audio:

```powershell
curl.exe -F "video=@sample.mp4" http://localhost:8080/api/upload
```

Poll status:

```powershell
curl.exe http://localhost:8080/api/videos/<video_id>/status
```

Expected: status eventually becomes `ready`, and these files exist:

```text
data/hls_streams/<video_id>/master.m3u8
data/hls_streams/<video_id>/360p/index.m3u8
data/hls_streams/<video_id>/720p/index.m3u8
```

- [ ] **Step 5: Final commit if verification changes files**

Run only if README or config files changed during verification:

```powershell
git add README.md Dockerfile docker-compose.yml
git commit -m "docs: clarify verification workflow"
```

If no files changed, do not create an empty commit.

## Plan Self-Review

- Spec coverage: upload, status, HLS static serving, Redis hash status, Asynq tasking, FFmpeg ABR 360p/720p, Docker Compose, and README are covered by tasks.
- Placeholder scan: this plan names concrete files, commands, expected outputs, and validation behavior.
- Type consistency: `status.Record`, `status.Store`, `tasks.EncodeHLSPayload`, `tasks.Enqueuer`, `ffmpeg.Runner`, `worker.Handler`, and `api.Config` are introduced before downstream tasks use them.
- Test strategy: each shared package has a failing-test step before implementation; entrypoints and Docker are verified with build commands.
