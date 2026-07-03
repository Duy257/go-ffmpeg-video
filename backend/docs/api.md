# Go FFmpeg API Documentation

Base URL: `http://localhost:8080`

## Overview

Hệ thống gồm 4 endpoints chính: upload video, danh sách video, tra cứu trạng thái, và phục vụ HLS (phát video).

Flow dữ liệu:
```
Upload → queued → processing → ready (hoặc failed)
                                     ↓
                           Phát video HLS
```

---

## 1. Upload Video

Upload file video, system tự động sinh ID và đưa vào hàng đợi encode HLS.

**Endpoint:** `POST /api/upload`

**Request:** `multipart/form-data`

| Field | Type | Description |
|-------|------|-------------|
| `video` | file | File video (`.mp4`, `.mov`, `.mkv`, `.webm`) |

**Response `200` — Upload thành công:**

```json
{
  "video_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "queued",
  "status_url": "/api/videos/550e8400-e29b-41d4-a716-446655440000/status",
  "stream_url": "/hls/550e8400-e29b-41d4-a716-446655440000/master.m3u8"
}
```

| Field | Type | Description |
|-------|------|-------------|
| `video_id` | string | UUID v4 định danh video |
| `status` | string | `"queued"` — video đang chờ xử lý |
| `status_url` | string | URL để poll trạng thái (relative) |
| `stream_url` | string | URL master.m3u8 khi encode hoàn tất (relative) |

**Response `400` — Lỗi request:**

```json
{
  "error": "video file is required"
}
```

```json
{
  "error": "unsupported video extension"
}
```

**Response `500` — Lỗi server:**

```json
{
  "error": "failed to save upload"
}
```

```json
{
  "error": "failed to write status"
}
```

```json
{
  "error": "failed to enqueue encode task"
}
```

### Upload với curl

```powershell
curl.exe -F "video=@sample.mp4" http://localhost:8080/api/upload
```

### Upload với JavaScript (fetch)

```javascript
const formData = new FormData();
formData.append('video', fileInput.files[0]);

const res = await fetch('/api/upload', { method: 'POST', body: formData });
const data = await res.json();
// data.video_id, data.status_url, data.stream_url
```

---

## 2. List Uploaded Videos

Frontend dùng endpoint này để hydrate danh sách video khi app load.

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

| Field | Type | Description |
|-------|------|-------------|
| `video_id` | string | UUID v4 định danh video |
| `filename` | string | Tên file gốc lúc upload |
| `status` | string | `queued` \| `processing` \| `ready` \| `failed` |
| `status_url` | string | URL để poll trạng thái (relative) |
| `stream_url` | string | URL master.m3u8 khi ready (relative) |
| `error` | string | Thông báo lỗi (rỗng nếu không lỗi) |
| `uploaded_at` | string | Thời gian upload (ISO 8601) |
| `updated_at` | string | Thời gian cập nhật cuối (ISO 8601) |
| `size_bytes` | integer | Kích thước file gốc (bytes) |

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

### List với curl

```powershell
curl.exe http://localhost:8080/api/videos
```

### List với JavaScript

```javascript
const res = await fetch('/api/videos');
const data = await res.json();
// data.videos.forEach(v => console.log(v.filename, v.status))
```

---

## 3. Tra cứu trạng thái

Poll endpoint để kiểm tra trạng thái encode của video.

**Endpoint:** `GET /api/videos/:id/status`

**Parameters:**

| Param | Type | Description |
|-------|------|-------------|
| `id` | string | `video_id` nhận từ response upload |

**Response `200` — Các trạng thái:**

### Queued — Đang chờ xử lý
```json
{
  "video_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "queued",
  "stream_url": "/hls/550e8400-e29b-41d4-a716-446655440000/master.m3u8",
  "error": ""
}
```

### Processing — Đang encode
```json
{
  "video_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "processing",
  "stream_url": "/hls/550e8400-e29b-41d4-a716-446655440000/master.m3u8",
  "error": ""
}
```

### Ready — Encode hoàn tất, sẵn sàng phát
```json
{
  "video_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "ready",
  "stream_url": "/hls/550e8400-e29b-41d4-a716-446655440000/master.m3u8",
  "error": ""
}
```

### Failed — Encode thất bại
```json
{
  "video_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "failed",
  "stream_url": "/hls/550e8400-e29b-41d4-a716-446655440000/master.m3u8",
  "error": "ffmpeg failed: exit status 1: ..."
}
```

**Response `404` — Video ID không tồn tại:**

```json
{
  "error": "video status not found"
}
```

**Response `500` — Lỗi server:**

```json
{
  "error": "failed to read status"
}
```

### Poll với curl

```powershell
curl.exe http://localhost:8080/api/videos/<video_id>/status
```

### Poll với JavaScript

```javascript
async function waitForReady(statusUrl) {
  while (true) {
    const res = await fetch(statusUrl);
    const data = await res.json();
    if (data.status === 'ready' || data.status === 'failed') return data;
    await new Promise(r => setTimeout(r, 2000)); // poll mỗi 2s
  }
}
```

---

## 4. Phát HLS

Sau khi status = `ready`, frontend có thể phát video bằng HLS player.

**Master playlist URL:** `GET /hls/{video_id}/master.m3u8`

```
http://localhost:8080/hls/<video_id>/master.m3u8
```

File structure trên server:
```
/hls/{video_id}/
├── master.m3u8          ← Master playlist (chuẩn HLS)
├── 360p/
│   ├── index.m3u8       ← Variant playlist 360p
│   └── segment_000.ts   ← Segment TS
└── 720p/
    ├── index.m3u8       ← Variant playlist 720p
    └── segment_000.ts   ← Segment TS
```

| Content-Type | File |
|---|---|
| `application/vnd.apple.mpegurl` | `.m3u8` |
| `video/mp2t` | `.ts` |

### HLS Player (hls.js)

```html
<video id="video" controls></video>
<script src="https://cdn.jsdelivr.net/npm/hls.js@latest"></script>
<script>
  const video = document.getElementById('video');
  if (Hls.isSupported()) {
    const hls = new Hls();
    hls.loadSource('/hls/' + videoId + '/master.m3u8');
    hls.attachMedia(video);
  }
</script>
```

### HLS Player (native — Safari/iOS)

```html
<video controls>
  <source src="/hls/<video_id>/master.m3u8" type="application/vnd.apple.mpegurl">
</video>
```

---

## 5. CORS

All endpoints hỗ trợ CORS:
- `Access-Control-Allow-Origin: *`
- `Access-Control-Allow-Methods: GET, OPTIONS`
- `Access-Control-Allow-Headers: Range, Content-Type`

---

## 6. Error codes

| HTTP Status | Ý nghĩa |
|-------------|---------|
| `200` | OK |
| `400` | Bad request (thiếu file, sai extension) |
| `404` | Video ID không tồn tại |
| `500` | Lỗi server (lưu file, ghi Redis, enqueue, đọc catalog) |

---

## 7. Encode Specs

ABR ladder cố định:

| Rendition | Resolution | Video Bitrate | Audio Bitrate |
|-----------|-----------|---------------|---------------|
| 360p | 640×360 | 800 kbps | 96 kbps |
| 720p | 1280×720 | 2800 kbps | 128 kbps |

Codec: H.264 + AAC.
