# Go FFmpeg Frontend Design

## Goal

Build a single-page React frontend for the Go FFmpeg HLS MVP. Users can upload video files, track encode status in real-time via polling, and play back HLS-encoded videos with adaptive bitrate (360p/720p).

## Tech Stack

- React 19 + TypeScript
- Vite 6 (build and dev server)
- TailwindCSS v4 (CSS-first config via `@import "tailwindcss"`)
- Axios (HTTP client with upload progress)
- hls.js (HLS video playback in browser)
- @tailwindcss/vite (Vite plugin for TailwindCSS v4)

## Scope

In scope:
- Upload video via drag-drop or file picker with extension validation
- Display list of uploaded videos with live status (queued → processing → ready | failed)
- Poll status endpoint every 2 seconds while video is queued/processing
- Play HLS video in a modal player when encode is ready
- Basic error states (upload failure, network error, encode error)
- Empty state when no videos uploaded yet

Out of scope (MVP):
- Video deletion
- Authentication / multi-user
- Thumbnail generation
- WebSocket real-time updates (polling sufficient)
- Video search / filter / pagination

## API Contract

Backend runs at `http://localhost:8080` with CORS `Access-Control-Allow-Origin: *`.

### Upload

```
POST /api/upload
Content-Type: multipart/form-data
Body: video=<file>
```

Response:
```json
{
  "video_id": "uuid",
  "status": "queued",
  "status_url": "/api/videos/uuid/status",
  "stream_url": "/hls/uuid/master.m3u8"
}
```

### Status Poll

```
GET /api/videos/{video_id}/status
```

Response:
```json
{
  "video_id": "uuid",
  "status": "queued|processing|ready|failed",
  "stream_url": "/hls/uuid/master.m3u8",
  "error": ""
}
```

### HLS Playback

```
GET /hls/{video_id}/master.m3u8
Content-Type: application/vnd.apple.mpegurl
```

Served as static files from the backend's `/hls/` route.

## Architecture

### Component Tree

```
App
├── Header                    — App title/logo
├── UploadZone                — Drag & drop + file input + extension validation
│   └── ProgressBar           — Upload progress indicator
├── VideoList                 — Responsive grid of VideoCards
│   └── VideoCard * N         — Thumbnail, filename, status badge, play button
│       └── StatusBadge       — Color-coded status indicator
└── VideoPlayer (modal)       — Full-screen hls.js player overlay
```

### Data Flow

1. User drops/picks a file → UploadZone validates extension client-side
2. Axios POST multipart/form-data to `/api/upload` with progress tracking
3. On success: add video to store with status `queued`, start 2s poll
4. `useStatusPoll` hook polls `GET /api/videos/:id/status` every 2s
5. Store updates video status → VideoCard re-renders
6. Status `ready` → Play button appears → click → VideoPlayer modal opens
7. VideoPlayer initialises hls.js with `stream_url`, plays adaptive HLS
8. Status `failed` → show error in VideoCard
9. Poll stops automatically when terminal status (ready/failed) is reached

### State Management

A simple custom hook `useVideoStore` via React context:

```typescript
interface Video {
  video_id: string;
  filename: string;
  status: 'queued' | 'processing' | 'ready' | 'failed';
  status_url: string;
  stream_url: string;
  error?: string;
}

// Context exposes:
//   videos: Video[]
//   uploading: boolean
//   addVideo(video: Video, file?: File): void
//   updateStatus(id: string, status: string, error?: string): void
```

No external state library needed — this is a single-page app with ~2 screens.

### Polling Strategy

```typescript
function useStatusPoll(video: Video | null) {
  useEffect(() => {
    if (!video || video.status === 'ready' || video.status === 'failed') return;
    const id = setInterval(async () => {
      try {
        const res = await api.get(video.status_url);
        updateStatus(video.video_id, res.data.status, res.data.error);
      } catch {
        // network blip — retry next interval
      }
    }, 2000);
    return () => clearInterval(id);
  }, [video?.video_id, video?.status]);
}
```

Key behaviours:
- Auto-cleanup on unmount via `clearInterval` in effect cleanup
- Stops polling when terminal status reached
- Silently swallows network errors (retry on next tick)

### Error Handling Matrix

| Scenario | User Sees |
|----------|-----------|
| Wrong file type | Error message in UploadZone ("Only .mp4, .mov, .mkv, .webm supported") |
| Upload network failure | Error message in UploadZone with retry option |
| Encode failed (status=failed) | Red badge + error tooltip on VideoCard |
| HLS playback error | Error overlay in VideoPlayer modal |
| Status poll network blip | Silently retried (no user-visible error) |

## Component Specifications

### Header
- Fixed top bar with app title "Go FFmpeg Video Uploader"
- Icon or emoji for visual identity
- Clean dark background (slate-900)

### UploadZone
- Full-width dashed border area (`border-dashed border-2 border-slate-600`)
- State: idle (drop hint) → dragover (highlight) → uploading (progress bar)
- Hidden `<input type=file accept=".mp4,.mov,.mkv,.webm">`
- Client-side extension validation before upload
- While uploading: show progress bar (percentage + filename), disable zone
- On error: show red banner with error message, re-enable zone
- On success: clear state, scroll to VideoList
- File size: unlimited client-side (backend may impose limits later)

### StatusBadge
- Pure presentational component
- Maps status string to color + icon:
  - `queued` → yellow/amber (`text-amber-400`, "⏳ Queued")
  - `processing` → blue (`text-blue-400`, "⚙️ Processing") + `animate-spin`
  - `ready` → green (`text-emerald-400`, "✅ Ready")
  - `failed` → red (`text-red-400`, "❌ Failed")

### VideoCard
- Rounded card with dark background (`bg-slate-800`)
- Aspect ratio placeholder (gray rectangle for now — no thumbnails in MVP)
- Filename (truncated with ellipsis via `truncate`)
- StatusBadge in bottom-left
- Play button overlay on hover (only when `ready`)
- Error tooltip on hover (only when `failed`, shows `video.error`)

### VideoList
- Responsive CSS grid: `grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4`
- Empty state when `videos.length === 0`: centered message with upload prompt
- Auto-scroll to latest uploaded video

### VideoPlayer (Modal)
- Full-screen fixed overlay (`fixed inset-0 z-50 bg-black/80`)
- Flex center layout with video element
- `<video>` element with `controls`, `autoplay`
- hls.js integration:
  ```typescript
  if (Hls.isSupported()) {
    const hls = new Hls();
    hls.loadSource(streamUrl);
    hls.attachMedia(videoRef.current);
    // cleanup: onClose → hls.destroy()
  } else if (videoRef.current.canPlayType('application/vnd.apple.mpegurl')) {
    // Native Safari HLS
    videoRef.current.src = streamUrl;
  }
  ```
- Close via: X button, Escape key, click outside video
- On close: destroy hls instance + pause video

## File Structure

```
frontend/
├── index.html
├── vite.config.ts
├── package.json
├── tsconfig.json
├── tsconfig.app.json
├── tsconfig.node.json
├── public/
│   └── favicon.svg
└── src/
    ├── main.tsx
    ├── App.tsx
    ├── index.css                (@import "tailwindcss")
    ├── vite-env.d.ts
    ├── api/
    │   └── client.ts            (axios instance + upload/poll functions)
    ├── hooks/
    │   ├── useStatusPoll.ts     (polling logic)
    │   └── useVideoStore.tsx    (React context + state)
    ├── types/
    │   └── index.ts             (Video, Status, UploadResponse, etc.)
    └── components/
        ├── Header.tsx
        ├── UploadZone.tsx
        ├── VideoList.tsx
        ├── VideoCard.tsx
        ├── StatusBadge.tsx
        └── VideoPlayer.tsx
```

## Styling Approach

- TailwindCSS v4 with `@import "tailwindcss"` (no `tailwind.config.js` for MVP — use CSS-first config if needed)
- Dark theme throughout:
  - Body: `bg-slate-950 text-slate-100`
  - Cards: `bg-slate-800 border-slate-700`
  - Accent: `emerald-500` for ready, `blue-500` for processing, etc.
- Responsive grid for VideoList
- Smooth transitions on card hover / status change
- Custom `@keyframes` for pulse/glow on processing cards if needed

## Dev Server Proxy

Vite dev server proxies backend requests to avoid CORS issues during development:

```typescript
// vite.config.ts
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/hls': 'http://localhost:8080',
    },
  },
});
```

## Build & Run

```bash
cd frontend
npm install
npm run dev          # dev server at :5173
npm run build        # production build to dist/
npm run preview      # serve production build
```

Production build is static HTML/CSS/JS that can be served by any HTTP server or the Go backend itself.
