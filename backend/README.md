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

## List Uploaded Videos

```powershell
curl.exe http://localhost:8080/api/videos
```

The response is sorted newest-first and includes `stream_url` for videos that are ready to play.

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
