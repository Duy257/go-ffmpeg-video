# Frontend Video Catalog Integration

## Goal

Hydrate the frontend video list from `GET /api/videos` on app load so the app shows persisted video data (including metadata from the new Redis catalog). Display file size and upload time on each VideoCard.

## Scope

In scope:
- Call `GET /api/videos` on app mount to load all uploaded videos
- Update `Video` type with `uploaded_at`, `updated_at`, `size_bytes`
- Add `listVideos()` to API client
- Add `hydrate` action to `useVideoStore` (replace list on load)
- Show formatted file size (KB/MB/GB) on VideoCard
- Show relative upload time ("3m ago", "2h ago", "Jul 3") on VideoCard
- Keep existing upload → addVideo optimistic prepend (new uploads appear instantly)
- Keep existing status polling (works independently)

Out of scope:
- Sort/filter controls (Approach A — backend returns newest-first, no local sorting needed)
- Pagination, search, delete, edit
- Backend changes
- Player changes

## Data Flow

```
App mount
  → VideoProvider useEffect
    → listVideos()
    → hydrate(videos)  — replace store with server data

Upload success (existing)
  → addVideo(video)    — prepend to store (optimistic)

Status poll (existing)
  → updateStatus()     — mutate in-place
```

Hydrate runs once on mount. After that, the store is kept in sync by:
- `addVideo` for new uploads (prepends to front)
- `updateStatus` for poll updates (mutates in-place)

No periodic refresh needed — poll + optimistic add keep the list current for MVP.

## API Contract

```
GET /api/videos
→ 200 { "videos": [ { video_id, filename, status, status_url, stream_url,
                      error, uploaded_at, updated_at, size_bytes } ] }
→ 500 { "error": "failed to list videos" }
```

Backend returns newest-first. Empty list → `{ "videos": [] }`.

## Type Changes

```typescript
export interface Video {
  video_id: string
  filename: string
  status: VideoStatus
  status_url: string
  stream_url: string
  error?: string
  uploaded_at: string      // NEW — ISO 8601
  updated_at: string       // NEW — ISO 8601
  size_bytes: number       // NEW
}
```

## Store Changes

Add hydrate call in `VideoProvider` — gọi `listVideos()` khi mount, set state trực tiếp (không expose ra context interface):

```typescript
// Trong VideoProvider, thêm useEffect:
useEffect(() => {
  listVideos().then(res => {
    setVideos(res.videos)  // replace với server data
  }).catch(() => {
    // silent — store stays empty, upload still works
  })
}, [])
```

Giữ nguyên `VideoStore` interface — `hydrate` không cần public. Effect chạy 1 lần khi Provider mount.

Swallow network error — nếu `listVideos` fail, store giữ empty, upload vẫn hoạt động.

## Helpers

Hai helper nhỏ, zero dependencies:

```typescript
function formatBytes(bytes: number): string {
  if (bytes === 0) return ''
  const units = ['B', 'KB', 'MB', 'GB']
  const i = Math.floor(Math.log(bytes) / Math.log(1024))
  return (bytes / Math.pow(1024, i)).toFixed(i > 0 ? 1 : 0) + ' ' + units[i]
}

function formatRelativeTime(iso: string): string {
  const diff = Date.now() - new Date(iso).getTime()
  const mins = Math.floor(diff / 60000)
  if (mins < 1) return 'just now'
  if (mins < 60) return mins + 'm ago'
  const hours = Math.floor(mins / 60)
  if (hours < 24) return hours + 'h ago'
  const days = Math.floor(hours / 24)
  if (days < 7) return days + 'd ago'
  return new Date(iso).toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}
```

## UI Changes

### VideoCard

Add two extra info lines below the filename, between filename and the status/actions row:

```
filename (truncate)
📄 12.3 MB • 3m ago
[StatusBadge]           [▶ Play]
```

- File size: use a `formatBytes(bytes)` helper → `"12.3 MB"`, `"1.5 GB"`, `"340 KB"`
- Upload time: use a `formatRelativeTime(isoString)` helper → `"3m ago"`, `"2h ago"`, `"3d ago"`, `"Jul 3"` for older
- Both only render when the field is present (backward compat with old records)

### VideoList

- Keep empty state unchanged
- No structural changes — grid layout stays the same

## Error Handling

| Scenario | Behaviour |
|----------|-----------|
| `listVideos` network error on mount | Store stays empty, user sees empty state, upload still works |
| `listVideos` returns 500 | Store stays empty, silently caught |
| Individual record missing metadata (legacy) | `size_bytes = 0` → don't render size; no uploaded_at → don't render time |

## File Changes

| File | Action |
|------|--------|
| `src/types/index.ts` | Modify — add `uploaded_at`, `updated_at`, `size_bytes` to `Video` |
| `src/api/client.ts` | Modify — add `listVideos()` |
| `src/hooks/useVideoStore.tsx` | Modify — add `useEffect` với `listVideos` khi mount |
| `src/components/VideoCard.tsx` | Modify — add file size + relative time display |
