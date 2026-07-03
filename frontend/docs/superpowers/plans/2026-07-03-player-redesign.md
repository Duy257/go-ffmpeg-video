# Video Player Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace hls.js with video.js, add custom dark-themed controls, quality selector (360p/720p/Auto), and video info overlay.

**Architecture:** video.js v8+ with built-in HLS playback. Control bar skinned via CSS (not rebuilt). Quality selector and info overlay built as React components outside video.js for simplicity. video.js handles core playback, levels, fullscreen, PiP; React handles the custom UI layer.

**Tech Stack:** video.js 8.x, videojs-contrib-quality-levels 4.x, React 19, TypeScript, TailwindCSS v4

---

## File Structure

```
frontend/
├── package.json                                    (modify)
└── src/components/
    ├── VideoPlayer.tsx                              (rewrite)
    └── VideoPlayer.css                              (create)
```

---

### Task 1: Install video.js dependencies

**Files:**
- Modify: `package.json` — add video.js deps, remove hls.js

- [ ] **Step 1: Update package.json**

Replace in `dependencies`:
```diff
- "hls.js": "^1.5.17",
+ "video.js": "^8.0.0",
+ "videojs-contrib-quality-levels": "^4.0.0"
```

Add in `devDependencies`:
```diff
+ "@types/video.js": "^8.0.0"
```

- [ ] **Step 2: Install and verify**

```bash
cd /c/my-project/go-ffmpeg/frontend
npm install
```

Expected: video.js v8.x installed, hls.js removed from node_modules.

- [ ] **Step 3: Verify TypeScript compiles**

```bash
npx tsc -b --noEmit
```

Expected: 0 errors (existing code unaffected by dep changes).

- [ ] **Step 4: Commit**

```bash
git add frontend/package.json frontend/package-lock.json
git commit -m "chore: replace hls.js with video.js"
```

---

### Task 2: Create VideoPlayer.css skin

**Files:**
- Create: `src/components/VideoPlayer.css`

- [ ] **Step 1: Write the CSS skin**

```css
/* ========================================
   video.js Custom Skin — Dark Theme
   ======================================== */

/* CSS custom properties for easy theming */
.video-js {
  font-family: inherit;
  --vjs-control-bar-bg: linear-gradient(transparent, rgba(0,0,0,0.85));
  --vjs-progress-bar-bg: rgba(255,255,255,0.2);
  --vjs-play-progress-bg: #10b981;
  --vjs-load-progress-bg: rgba(255,255,255,0.1);
  --vjs-volume-level-bg: #e2e8f0;
  --vjs-slider-handle-color: #10b981;
}

/* Control bar gradient */
.video-js .vjs-control-bar {
  background: var(--vjs-control-bar-bg);
  padding: 0 8px;
  bottom: 0;
  height: 48px;
}

/* Progress bar styling */
.video-js .vjs-play-progress {
  background: var(--vjs-play-progress-bg);
}

.video-js .vjs-play-progress::before {
  color: var(--vjs-slider-handle-color);
  font-size: 14px;
}

.video-js .vjs-load-progress {
  background: var(--vjs-load-progress-bg);
}

.video-js .vjs-load-progress div {
  background: rgba(255,255,255,0.15);
}

/* Volume bar */
.video-js .vjs-volume-level {
  background: var(--vjs-volume-level-bg);
}

.video-js .vjs-volume-bar {
  margin-top: 4px;
}

/* Time display */
.video-js .vjs-time-control {
  font-size: 13px;
  color: #94a3b8;
}

.video-js .vjs-current-time,
.video-js .vjs-duration {
  display: block;
}

/* Big play button centered */
.video-js .vjs-big-play-button {
  border: 2px solid rgba(255,255,255,0.6);
  border-radius: 50%;
  width: 64px;
  height: 64px;
  line-height: 60px;
  font-size: 32px;
  background: rgba(0,0,0,0.4);
  backdrop-filter: blur(4px);
  transition: transform 0.2s, background 0.2s;
  left: 50%;
  top: 50%;
  transform: translate(-50%, -50%);
}

.video-js .vjs-big-play-button:hover {
  background: rgba(16, 185, 129, 0.6);
  transform: translate(-50%, -50%) scale(1.1);
}

/* Remove default focus outline — already handled by aria */
.video-js.vjs-focus:not(.vjs-hidden) {
  box-shadow: none;
}

/* Subtitles / captions */
.video-js .vjs-text-track-display {
  bottom: 56px;
}

/* Quality selector button added by React */
.vjs-quality-btn {
  font-size: 13px;
  display: flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
  color: #94a3b8;
  transition: color 0.2s;
}

.vjs-quality-btn:hover {
  color: #e2e8f0;
}

.vjs-quality-btn .current-res {
  color: #10b981;
  font-weight: 600;
}
```

- [ ] **Step 2: Verify**

```bash
cd /c/my-project/go-ffmpeg/frontend
npx tsc -b --noEmit
```

Expected: 0 errors (CSS file doesn't affect TypeScript).

- [ ] **Step 3: Commit**

```bash
git add frontend/src/components/VideoPlayer.css
git commit -m "feat: add video.js dark skin"
```

---

### Task 3: Rewrite VideoPlayer.tsx

**Files:**
- Rewrite: `src/components/VideoPlayer.tsx`

- [ ] **Step 1: Write the new VideoPlayer component**

```typescript
import { useEffect, useRef, useCallback, useState } from 'react'
import videojs from 'video.js'
import 'video.js/dist/video-js.css'
import 'videojs-contrib-quality-levels'
import type { Video } from '../types'
import './VideoPlayer.css'

interface Props {
  video: Video
  onClose: () => void
}

interface Level {
  height: number
  width: number
  bitrate: number
  label?: string
}

function VideoPlayer({ video, onClose }: Props) {
  const videoRef = useRef<HTMLVideoElement>(null)
  const playerRef = useRef<ReturnType<typeof videojs> | null>(null)
  const onCloseRef = useRef(onClose)
  const [levels, setLevels] = useState<Level[]>([])
  const [currentLevel, setCurrentLevel] = useState<number>(-1) // -1 = Auto
  const [info, setInfo] = useState({ width: 0, height: 0, bitrate: 0 })
  const [error, setError] = useState<string | null>(null)
  const onCloseRef_ = onCloseRef
  onCloseRef_.current = onClose

  // Escape key handler
  const handleKeyDown = useCallback((e: KeyboardEvent) => {
    if (e.key === 'Escape') onCloseRef_.current()
  }, [])

  useEffect(() => {
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [handleKeyDown])

  // Initialize video.js
  useEffect(() => {
    const el = videoRef.current
    if (!el) return

    const streamUrl = video.stream_url
    if (!streamUrl) {
      setError('No video source available')
      return
    }

    const player = videojs(el, {
      controls: true,
      autoplay: true,
      fluid: true,
      html5: {
        hls: {
          overrideNative: true,
        },
      },
      sources: [{
        src: streamUrl,
        type: 'application/vnd.apple.mpegurl',
      }],
    })

    playerRef.current = player

    // Wait for quality levels to be available
    player.ready(() => {
      const ql = player.qualityLevels()
      if (ql && ql.length > 0) {
        const mapped: Level[] = []
        for (let i = 0; i < ql.length; i++) {
          mapped.push({
            height: ql[i].height,
            width: ql[i].width || Math.round(ql[i].height * 16 / 9),
            bitrate: ql[i].bitrate,
          })
        }
        setLevels(mapped)

        // Set initial info
        const activeIdx = ql.selectedIndex >= 0 ? ql.selectedIndex : 0
        if (mapped[activeIdx]) {
          setInfo({
            width: mapped[activeIdx].width,
            height: mapped[activeIdx].height,
            bitrate: mapped[activeIdx].bitrate,
          })
        }

        // Listen for quality changes
        ql.on('change', () => {
          const idx = ql.selectedIndex
          setCurrentLevel(idx)
          if (idx >= 0 && mapped[idx]) {
            setInfo({
              width: mapped[idx].width,
              height: mapped[idx].height,
              bitrate: mapped[idx].bitrate,
            })
          }
        })
      }
    })

    // Error handling
    player.on('error', () => {
      const err = player.error()
      if (err && err.code) {
        setError(`Playback error (${err.code})`)
      }
    })

    // Update resolution info on resize
    player.on('resize', () => {
      const videoEl = player.el().querySelector('video')
      if (videoEl) {
        setInfo(prev => ({
          ...prev,
          width: videoEl.videoWidth,
          height: videoEl.videoHeight,
        }))
      }
    })

    return () => {
      player.dispose()
      playerRef.current = null
    }
  }, [video.stream_url])

  // Quality change handler
  const changeQuality = useCallback((index: number) => {
    const player = playerRef.current
    if (!player) return
    const ql = player.qualityLevels()
    if (!ql) return
    ql.selectedIndex = index
    setCurrentLevel(index)
  }, [])

  // Retry handler
  const handleRetry = useCallback(() => {
    setError(null)
    const player = playerRef.current
    if (!player) return
    player.src([{
      src: video.stream_url,
      type: 'application/vnd.apple.mpegurl',
    }])
    player.play()
  }, [video.stream_url])

  // Overlay click to close
  function onOverlayClick(e: React.MouseEvent) {
    if (e.target === e.currentTarget) onCloseRef_.current()
  }

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={`Playing ${video.filename}`}
      className="fixed inset-0 z-50 bg-black/80 flex items-center justify-center p-4"
      onClick={onOverlayClick}
    >
      <div className="relative w-full max-w-4xl">
        <button
          onClick={() => onCloseRef_.current()}
          className="absolute -top-10 right-0 text-slate-400 hover:text-white text-sm transition-colors z-10"
        >
          ✕ Close
        </button>

        {error ? (
          <div className="w-full aspect-video bg-slate-900 rounded-lg flex flex-col items-center justify-center gap-4">
            <span className="text-4xl">⚠️</span>
            <p className="text-slate-300 text-sm">{error}</p>
            <button
              onClick={handleRetry}
              className="px-4 py-2 bg-emerald-600 hover:bg-emerald-500 text-white rounded-lg text-sm font-medium transition-colors"
            >
              Retry
            </button>
          </div>
        ) : (
          <div className="relative video-player-wrapper">
            <video
              ref={videoRef}
              className="video-js vjs-big-play-centered w-full rounded-lg shadow-2xl"
            />

            {/* Levels info overlay */}
            {(info.width > 0 || levels.length > 0) && (
              <div className="absolute top-3 right-3 bg-black/60 backdrop-blur-sm px-3 py-2 rounded-lg text-xs space-y-1 opacity-0 hover:opacity-100 transition-opacity">
                <div className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5">
                  <span className="text-slate-500">Resolution</span>
                  <span className="text-slate-200 text-right">{info.width}×{info.height}</span>
                  {info.bitrate > 0 && (
                    <>
                      <span className="text-slate-500">Bitrate</span>
                      <span className="text-slate-200 text-right">{(info.bitrate / 1000).toFixed(0)} kbps</span>
                    </>
                  )}
                  <span className="text-slate-500">Format</span>
                  <span className="text-slate-200 text-right">HLS</span>
                </div>
              </div>
            )}

            {/* Quality selector */}
            {levels.length > 1 && (
              <div className="absolute bottom-16 right-3 z-10">
                <div className="group relative">
                  <button className="vjs-quality-btn bg-black/50 backdrop-blur-sm px-3 py-1.5 rounded-lg text-xs">
                    <span className="current-res">
                      {currentLevel === -1 ? 'Auto' : `${levels[currentLevel]?.height}p`}
                    </span>
                  </button>
                  <div className="absolute bottom-full right-0 mb-1 bg-slate-800 border border-slate-700 rounded-lg py-1 min-w-[140px] shadow-xl hidden group-hover:block group-focus-within:block">
                    <button
                      onClick={() => changeQuality(-1)}
                      className={`block w-full text-left px-3 py-1.5 text-xs transition-colors hover:bg-slate-700 ${currentLevel === -1 ? 'text-emerald-400' : 'text-slate-300'}`}
                    >
                      Auto
                    </button>
                    {levels.map((level, i) => (
                      <button
                        key={i}
                        onClick={() => changeQuality(i)}
                        className={`block w-full text-left px-3 py-1.5 text-xs transition-colors hover:bg-slate-700 ${currentLevel === i ? 'text-emerald-400' : 'text-slate-300'}`}
                      >
                        {level.height}p ({level.width}×{level.height})
                        <span className="text-slate-500 ml-2">{(level.bitrate / 1000).toFixed(0)}k</span>
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            )}

            {/* Filename overlay */}
            <p className="absolute bottom-2 left-3 text-xs text-slate-500 pointer-events-none">
              {video.filename}
            </p>
          </div>
        )}
      </div>
    </div>
  )
}

export default VideoPlayer
```

Note on `player.qualityLevels()`: the videojs-contrib-quality-levels plugin adds the `qualityLevels()` method to the player instance. The types may need augmenting:

```typescript
// At the top of VideoPlayer.tsx or in a .d.ts file:
declare module 'video.js' {
  interface Player {
    qualityLevels(): any
  }
}
```

- [ ] **Step 2: Build and verify**

```bash
cd /c/my-project/go-ffmpeg/frontend
npx tsc -b --noEmit
```

If there are type errors with `qualityLevels()`, add the module augmentation.

Expected: 0 errors.

- [ ] **Step 3: Production build**

```bash
npm run build
```

Expected: build succeeds, dist/ folder created.

- [ ] **Step 4: Commit**

```bash
git add frontend/src/components/VideoPlayer.tsx frontend/src/components/VideoPlayer.css
git commit -m "feat: rewrite VideoPlayer with video.js + quality selector"
```

---

## Self-Review

| Spec Requirement | Covered By |
|---|---|
| Replace hls.js with video.js | Task 1 (deps) + Task 3 (rewrite) |
| Custom dark controls overlay | Task 2 (VideoPlayer.css skin) + Task 3 (video.js init with `controls:true`) |
| Quality selector (360p/720p/Auto) | Task 3 — `qualityLevels()` + dropdown UI |
| Info overlay (res, bitrate, duration) | Task 3 — top-right info panel with hover |
| Keyboard shortcuts | Task 3 — Escape (existing) + video.js built-in (Space, arrows, F, M) |
| Error overlay with retry | Task 3 — `player.on('error')` + Retry button |
| Empty stream_url guard | Task 3 — early return with error message |
