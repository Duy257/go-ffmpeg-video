# Backend Video Catalog Design

## Goal

Extend the existing Go FFmpeg backend so every uploaded video is stored as metadata in Redis and the frontend can fetch a list of uploaded videos for display and playback.

The feature keeps the current MVP architecture: Gin API, Redis, Asynq, worker, local raw uploads, and local HLS output. Redis remains the database for this step.

## Scope

In scope:

- Save video metadata when `POST /api/upload` accepts a video.
- Keep metadata available while the video moves through `queued`, `processing`, `ready`, and `failed`.
- Add `GET /api/videos` so the frontend can retrieve uploaded videos newest-first.
- Return enough data for the existing frontend card/player flow: filename, status, status URL, stream URL, error, timestamps, and file size.
- Keep existing upload and status endpoint contracts compatible.

Out of scope:

- SQL database, migrations, or a new persistence service.
- Pagination, filtering, search, auth, thumbnails, deletion, or retry APIs.
- Exposing server filesystem paths such as raw upload path or HLS output path.

## Data Model

Extend `status.Record` into the canonical video record used by the API, worker, and Redis store.

Fields:

- `VideoID`: UUID generated at upload time.
- `Filename`: original uploaded filename.
- `SizeBytes`: uploaded file size in bytes.
- `State`: `queued`, `processing`, `ready`, or `failed`.
- `StatusURL`: relative URL for status polling.
- `StreamURL`: relative HLS master playlist URL.
- `Error`: failed encode or queue error, truncated to 500 characters.
- `UploadedAt`: UTC timestamp from successful upload handling.
- `UpdatedAt`: UTC timestamp of the latest status change.

Redis keys:

- `video:{video_id}:status`: hash containing the record fields.
- `videos:index`: sorted set where member is `video_id` and score is `uploaded_at` as Unix nanoseconds.

The sorted set lets `GET /api/videos` return videos newest-first without scanning Redis keys.

Store contract:

- `Set(ctx, record)` upserts the hash. When `record.UploadedAt` is present, it also adds the video ID to `videos:index` using `uploaded_at` as the score.
- `Get(ctx, videoID)` reads one record and returns `ErrNotFound` when the hash does not exist.
- `List(ctx)` reads `videos:index` newest-first and fetches each referenced hash.

This keeps upload-created records in the catalog while allowing worker fallback status records to remain unlisted if they do not have upload metadata.

## API Design

### Upload

`POST /api/upload` remains backward compatible.

Response stays:

```json
{
  "video_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "queued",
  "status_url": "/api/videos/550e8400-e29b-41d4-a716-446655440000/status",
  "stream_url": "/hls/550e8400-e29b-41d4-a716-446655440000/master.m3u8"
}
```

Internally, upload writes a full Redis record with filename, size, status URL, stream URL, `uploaded_at`, and `updated_at`.

### Status

`GET /api/videos/:id/status` remains backward compatible.

Response stays:

```json
{
  "video_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "ready",
  "stream_url": "/hls/550e8400-e29b-41d4-a716-446655440000/master.m3u8",
  "error": ""
}
```

### List Videos

Add `GET /api/videos`.

Response:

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

Ordering: newest uploaded videos first.

Empty state:

```json
{
  "videos": []
}
```

Error behavior:

- Return `500` with `{"error":"failed to list videos"}` when Redis cannot read the index or records.
- If an indexed video hash is missing, skip that stale entry instead of failing the whole response. This keeps the API usable if Redis data is partially inconsistent.

## Data Flow

Upload flow:

1. Validate multipart field and file extension.
2. Generate `video_id`, `status_url`, and `stream_url`.
3. Save the raw file to disk.
4. Write a full Redis record with state `queued`; the store also adds the video ID to `videos:index`.
5. Enqueue the HLS encode task.
6. Return the existing upload response.

Redis writes for the hash and sorted-set index should run through one store call. The Redis implementation should use a pipeline or transaction pipeline so API handlers have one success or failure result for metadata persistence.

Worker flow:

1. Decode Asynq payload.
2. Read the existing record when possible.
3. Preserve upload metadata while updating `State`, `Error`, and `UpdatedAt`.
4. Set `processing`, run FFmpeg, then set `ready` or `failed`.

If the worker cannot read existing metadata, it may still write a status-only fallback record with `video_id`, `stream_url`, and timestamps. That fallback record should not be added to `videos:index` because it lacks filename, size, and upload time. Normal upload-created records should keep complete metadata and remain listed.

## Error Handling

Upload:

- If saving the file fails, return `500`.
- If writing Redis metadata fails after saving the file, remove the raw file and return `500`.
- If enqueue fails after metadata is written, remove the raw file, update the record to `failed`, keep it in the list, and return `500`. Keeping the failed record lets the frontend show the attempted upload and error once listing is refreshed.
- If the Redis hash write succeeds but index write fails, treat the store call as failed. The handler should still remove the raw file and return `500`; exact cleanup of a partial Redis hash is best effort and not required for the MVP.

List:

- Return an empty list when no videos have been uploaded.
- Return `500` on Redis read errors.
- Skip stale index entries whose hash no longer exists.

Worker:

- Preserve filename, size, status URL, stream URL, and uploaded timestamp when changing status.
- Truncate error strings using the existing `status.TruncateError` behavior.

## Testing

Backend unit tests should cover:

- Upload writes metadata fields into the fake store.
- Upload preserves the current response contract.
- `GET /api/videos` returns videos newest-first with frontend-ready fields.
- `GET /api/videos` returns an empty array for no videos.
- `GET /api/videos` skips stale index entries whose hash is missing.
- Worker status updates preserve upload metadata.
- Worker fallback status records without `UploadedAt` are not listed in the catalog.
- Failed enqueue marks the stored record failed and keeps the video list entry.

Existing tests for upload validation, status lookup, task creation, config, and FFmpeg command construction should continue to pass.

## Compatibility Notes

The frontend can use `GET /api/videos` on app load to hydrate its existing `Video[]` store. The existing upload flow can continue optimistically adding newly uploaded videos from `POST /api/upload`; a later refresh from `GET /api/videos` will include server metadata such as `uploaded_at`, `updated_at`, and `size_bytes`.

The current Docker Compose setup does not need a new service because Redis remains the persistence backend.
