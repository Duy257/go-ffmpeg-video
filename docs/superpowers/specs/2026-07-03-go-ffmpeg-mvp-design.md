# Go FFmpeg MVP Design

## Goal

Build a local, reproducible MVP for asynchronous video upload and HLS encoding using Go, Redis, Asynq, Docker Compose, and FFmpeg. The MVP accepts a video upload, queues an encode job, produces an adaptive HLS output with 360p and 720p renditions, and exposes a status API so clients can know when playback is ready.

## Scope

This spec covers a local Docker Compose deployment with API, worker, and Redis services. It stores raw uploads and HLS outputs on a shared local Docker volume mounted at `/data`.

In scope:

- `POST /api/upload` for multipart video upload.
- `GET /api/videos/:id/status` for job status lookup.
- Static serving of generated HLS assets from `/hls`.
- Redis-backed status metadata.
- Asynq queue for background video encode jobs.
- Worker-side FFmpeg encoding to 360p and 720p HLS renditions.
- A generated `master.m3u8` playlist.
- Dockerfile, Docker Compose, README, and focused tests.

Out of scope for this MVP:

- S3, MinIO, Cloudflare R2, or CDN storage.
- Authentication, authorization, per-user video ownership, or signed URLs.
- Dynamic bitrate ladder generation based on source metadata.
- WebSocket, SSE, webhook notification, or frontend player UI.
- Production observability stack.

## Architecture

The system has three runtime services:

- API service: Gin HTTP server that accepts uploads, writes raw files, stores initial status, enqueues jobs, serves status, and exposes HLS static files.
- Worker service: Asynq worker that consumes encode jobs, updates status, invokes FFmpeg, and marks jobs ready or failed.
- Redis service: shared backend for Asynq queue data and video status metadata.

The codebase should keep API, worker, status storage, task payloads, config, and FFmpeg command construction in separate packages so each unit can be tested independently.

## Components

### `cmd/api`

Starts the Gin server. It loads environment config, creates Redis and Asynq clients, wires handlers, mounts static HLS serving, and listens on the configured port.

### `cmd/worker`

Starts the Asynq worker. It loads environment config, creates the status store, registers the `video:encode_hls` handler, and runs with a small default concurrency suitable for local development.

### `internal/config`

Reads environment variables with local defaults:

- `HTTP_ADDR`, default `:8080`.
- `REDIS_ADDR`, default `redis:6379` in Docker.
- `RAW_UPLOAD_DIR`, default `/data/raw_uploads`.
- `HLS_OUTPUT_DIR`, default `/data/hls_streams`.
- `PUBLIC_BASE_URL`, optional, default empty string for relative URLs.
- `WORKER_CONCURRENCY`, default `2`.

### `internal/api`

Owns HTTP handlers and response DTOs:

- Upload handler validates the multipart file, writes it to disk, creates status, enqueues work, and returns URLs.
- Status handler reads Redis metadata by `video_id`.
- Static HLS setup applies MIME types for `.m3u8` and `.ts` and allows `Range` headers for playback.

### `internal/tasks`

Defines the task type and payload:

- Type: `video:encode_hls`.
- Payload fields: `video_id`, `input_path`, `output_dir`.

This package also contains the enqueue helper used by the API.

### `internal/status`

Stores and reads video metadata in Redis. The status document is keyed by `video:{video_id}:status` and contains:

- `video_id`.
- `status`: one of `queued`, `processing`, `ready`, `failed`.
- `stream_url`.
- `error`.
- `updated_at`.

The package should expose an interface so API handler tests can use a fake store.

### `internal/worker`

Owns Asynq task handling. It decodes the payload, sets status to `processing`, creates output directories, runs FFmpeg through `internal/ffmpeg`, marks status `ready` on success, and marks status `failed` with a short error message on failure.

Raw upload cleanup should happen only after successful encoding. Failed uploads should remain available for debugging during local development.

### `internal/ffmpeg`

Builds and runs the FFmpeg command for a fixed ABR ladder:

- 360p video with a bandwidth entry suitable for low bitrate playback.
- 720p video with a bandwidth entry suitable for HD playback.
- Segment duration of 10 seconds.
- Variant playlists at `360p/index.m3u8` and `720p/index.m3u8`.
- Master playlist at `master.m3u8`.

The package should separate command construction from command execution so tests can verify arguments without requiring FFmpeg.

## Storage Layout

Raw uploads:

```text
/data/raw_uploads/{video_id}{ext}
```

HLS outputs:

```text
/data/hls_streams/{video_id}/master.m3u8
/data/hls_streams/{video_id}/360p/index.m3u8
/data/hls_streams/{video_id}/360p/segment_000.ts
/data/hls_streams/{video_id}/720p/index.m3u8
/data/hls_streams/{video_id}/720p/segment_000.ts
```

The API returns `/hls/{video_id}/master.m3u8` as the stream URL.

## API Contract

### Upload

Request:

```http
POST /api/upload
Content-Type: multipart/form-data
```

Form field:

- `video`: uploaded video file.

Supported extensions for MVP:

- `.mp4`
- `.mov`
- `.mkv`
- `.webm`

Successful response:

```json
{
  "video_id": "uuid",
  "status": "queued",
  "status_url": "/api/videos/uuid/status",
  "stream_url": "/hls/uuid/master.m3u8"
}
```

Error responses:

- `400` when the request has no `video` file.
- `400` when the extension is not supported.
- `500` when saving the file, writing status, or enqueueing the task fails.

### Status

Request:

```http
GET /api/videos/{video_id}/status
```

Successful response:

```json
{
  "video_id": "uuid",
  "status": "ready",
  "stream_url": "/hls/uuid/master.m3u8",
  "error": ""
}
```

Error responses:

- `404` when no metadata exists for `video_id`.
- `500` when Redis cannot be read.

## Data Flow

1. Client uploads a video with `POST /api/upload`.
2. API validates the request and supported extension.
3. API creates a UUID `video_id`.
4. API saves the file to `/data/raw_uploads/{video_id}{ext}`.
5. API writes Redis status `queued`.
6. API enqueues an Asynq task with the input path and output directory.
7. API returns `video_id`, `status_url`, and `stream_url`.
8. Worker consumes the task and sets status `processing`.
9. Worker runs FFmpeg and writes HLS outputs under `/data/hls_streams/{video_id}`.
10. Worker sets status `ready` and clears the error field.
11. If FFmpeg fails, worker sets status `failed` and stores a shortened stderr message.
12. Client polls the status endpoint and starts playback from `stream_url` after status becomes `ready`.

## FFmpeg Strategy

The MVP uses a fixed two-rendition ABR ladder. The worker should prefer a single FFmpeg invocation that generates both variants and the master playlist when practical.

Expected characteristics:

- H.264 video output with AAC audio.
- 360p scale preserving aspect ratio.
- 720p scale preserving aspect ratio.
- HLS segment time of 10 seconds.
- Independent segment paths for each rendition.
- Master playlist referencing both variant playlists.

The implementation plan should define exact FFmpeg arguments in `internal/ffmpeg` tests first, then implement the command builder.

## Error Handling

API errors should return clear JSON messages and avoid leaking filesystem internals beyond what is needed for local debugging.

Worker errors should:

- Include FFmpeg stderr in logs.
- Store a shortened error string in Redis.
- Return an error to Asynq so retry behavior works.
- Avoid deleting the raw upload when encoding fails.

Asynq should use a small retry count for MVP, such as three attempts.

## Testing

Unit tests:

- `internal/ffmpeg`: verify command arguments, rendition paths, segment patterns, and master playlist output path.
- `internal/status`: verify status serialization and Redis key behavior through a fake or isolated Redis-backed test.
- `internal/tasks`: verify payload marshaling and task type.
- `internal/api`: verify upload validation, successful upload response with fake queue and status store, and status response behavior.

Smoke verification:

1. Run `docker compose up --build`.
2. Upload a local sample video with `curl -F "video=@sample.mp4" http://localhost:8080/api/upload`.
3. Poll `GET /api/videos/{video_id}/status`.
4. Confirm `master.m3u8`, `360p/index.m3u8`, and `720p/index.m3u8` are created under `data/hls_streams/{video_id}`.
5. Open `http://localhost:8080/hls/{video_id}/master.m3u8` in a compatible HLS player.

## Delivery Files

The implementation plan should create or update:

- `go.mod`
- `go.sum`
- `cmd/api/main.go`
- `cmd/worker/main.go`
- `internal/api/*`
- `internal/config/*`
- `internal/ffmpeg/*`
- `internal/status/*`
- `internal/tasks/*`
- `internal/worker/*`
- `Dockerfile`
- `docker-compose.yml`
- `.gitignore`
- `README.md`

## Open Decisions Resolved

- Deployment target: local MVP.
- Runtime model: Docker Compose.
- Queue and status backend: Redis.
- Encode output: fixed ABR ladder with 360p and 720p.
- Status endpoint: included in MVP.
- Storage backend: local shared `/data` volume.

