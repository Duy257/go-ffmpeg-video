# Frontend Catalog Integration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Hydrate frontend video list from `GET /api/videos` on app load and display file size + upload time on VideoCard.

**Architecture:** Single-page React app. On mount, `VideoProvider` calls `listVideos()` and replaces the store with server data (newest-first). Uploads still optimistically prepend via `addVideo`. VideoCard shows formatted bytes and relative time below the filename.

**Tech Stack:** React 19, TypeScript, Vite 6, TailwindCSS v4, Axios, zero new dependencies.

---

## File Structure

- Modify: `frontend/src/types/index.ts` — add `uploaded_at`, `updated_at`, `size_bytes` to `Video`
- Modify: `frontend/src/api/client.ts` — add `listVideos()` + `ListVideosResponse` type
- Modify: `frontend/src/hooks/useVideoStore.tsx` — add `useEffect` with `listVideos` on mount
- Modify: `frontend/src/components/VideoCard.tsx` — add `formatBytes` + `formatRelativeTime` helpers and render metadata

### Task 1: Update Video Type With Catalog Fields

**Files:**
- Modify: `frontend/src/types/index.ts`

- [ ] **Step 1: Add new fields to Video interface**

In `frontend/src/types/index.ts`, add `uploaded_at`, `updated_at`, `size_bytes`:

```typescript
export interface Video {
  video_id: string
  filename: string
  status: VideoStatus
  status_url: string
  stream_url: string
  error?: string
  uploaded_at: string      // ISO 8601 from server
  updated_at: string       // ISO 8601 from server
  size_bytes: number       // file size in bytes
}
```

- [ ] **Step 2: Verify TypeScript compiles**

Run:

```bash
cd frontend
npx tsc --noEmit
```

Expected: no type errors.

- [ ] **Step 3: Commit**

```bash
git add frontend/src/types/index.ts
git commit -m "feat: add catalog fields to Video type"
```

### Task 2: Add listVideos API Function

**Files:**
- Modify: `frontend/src/api/client.ts`

- [ ] **Step 1: Add ListVideosResponse + listVideos**

In `frontend/src/api/client.ts`, after `getVideoStatus`, add:

```typescript
import type { UploadResponse, StatusResponse, Video } from '../types'

export interface ListVideosResponse {
  videos: Video[]
}

/** Fetch all uploaded videos, newest first. */
export async function listVideos(): Promise<ListVideosResponse> {
  const res = await api.get<ListVideosResponse>('/api/videos')
  return res.data
}
```

- [ ] **Step 2: Verify TypeScript compiles**

Run:

```bash
cd frontend
npx tsc --noEmit
```

Expected: no type errors.

- [ ] **Step 3: Commit**

```bash
git add frontend/src/api/client.ts
git commit -m "feat: add listVideos api client"
```

### Task 3: Hydrate Video List On App Mount

**Files:**
- Modify: `frontend/src/hooks/useVideoStore.tsx`

- [ ] **Step 1: Add useEffect with listVideos on mount**

In `frontend/src/hooks/useVideoStore.tsx`, add import:

```typescript
import { useEffect } from 'react'
import { listVideos } from '../api/client'
```

Inside `VideoProvider`, before the `return`, add:

```typescript
// Hydrate from server on mount
useEffect(() => {
  listVideos().then(res => {
    setVideos(res.videos)
  }).catch(() => {
    // silent — store stays empty, upload still works
  })
}, [])
```

- [ ] **Step 2: Verify TypeScript compiles**

Run:

```bash
cd frontend
npx tsc --noEmit
```

Expected: no type errors.

- [ ] **Step 3: Commit**

```bash
git add frontend/src/hooks/useVideoStore.tsx
git commit -m "feat: hydrate video list from server on mount"
```

### Task 4: Show File Size And Upload Time On VideoCard

**Files:**
- Modify: `frontend/src/components/VideoCard.tsx`

- [ ] **Step 1: Add helpers and metadata display**

Replace the info div in `frontend/src/components/VideoCard.tsx` to add helpers and extra lines.

Before the component function, add two helper functions:

```typescript
function formatBytes(bytes: number): string {
  if (!bytes || bytes === 0) return ''
  const units = ['B', 'KB', 'MB', 'GB']
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
  return (bytes / Math.pow(1024, i)).toFixed(i > 0 ? 1 : 0) + ' ' + units[i]
}

function formatRelativeTime(iso: string): string {
  if (!iso) return ''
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

Inside the component, after the filename `p` tag, add metadata line:

```typescript
{/* Info */}
<div className="p-3 space-y-2">
  <p className="text-sm font-medium text-slate-200 truncate" title={video.filename}>
    {video.filename}
  </p>
  {/* metadata row */}
  {(video.size_bytes > 0 || video.uploaded_at) && (
    <p className="text-xs text-slate-500">
      {video.size_bytes > 0 && <>{formatBytes(video.size_bytes)}</>}
      {video.size_bytes > 0 && video.uploaded_at && <span className="mx-1.5">•</span>}
      {video.uploaded_at && <>{formatRelativeTime(video.uploaded_at)}</>}
    </p>
  )}
  <div className="flex items-center justify-between">
```

- [ ] **Step 2: Verify TypeScript compiles**

Run:

```bash
cd frontend
npx tsc --noEmit
```

Expected: no type errors.

- [ ] **Step 3: Verify build**

Run:

```bash
cd frontend
npm run build
```

Expected: build succeeds, output in `dist/`.

- [ ] **Step 4: Commit**

```bash
git add frontend/src/components/VideoCard.tsx
git commit -m "feat: show file size and upload time on VideoCard"
```

### Task 5: Final Verification

- [ ] **Step 1: Run TypeScript check**

```bash
cd frontend
npx tsc --noEmit
```

Expected: no errors.

- [ ] **Step 2: Run production build**

```bash
cd frontend
npm run build
```

Expected: build successful.

- [ ] **Step 3: Verify git log**

```bash
git log --oneline --not main
```

Expected: 4 new commits on feature branch.

## Plan Self-Review

- **Spec coverage:** types, api client, store hydration, UI metadata — all 4 files covered in Tasks 1-4. Verification in Task 5.
- **Placeholder scan:** no TBD/TODO, no vague "handle errors" without code, all code blocks complete.
- **Type consistency:** `Video.uploaded_at` (string), `Video.updated_at` (string), `Video.size_bytes` (number) match backend JSON. `ListVideosResponse.videos` is `Video[]`.
- **Scope check:** frontend-only, no backend changes, no new deps, no player changes. Fits one plan.
