# Video Player Redesign — video.js

## Goal

Replace the current hls.js-based VideoPlayer with video.js, adding a custom dark-themed controls overlay, quality selector (360p/720p/Auto), and video info display (resolution, bitrate, duration). Keep existing UI components unchanged.

## Tech Stack

- **video.js ^8.x** — core player with built-in HLS playback
- **videojs-contrib-quality-levels ^4.x** — HLS quality levels enumeration
- **@types/video.js** — TypeScript types (devDep)

## Scope

In scope:
- Replace hls.js with video.js in VideoPlayer component
- Custom controls overlay: play/pause, progress bar, time display, volume, fullscreen, PiP
- Quality selector dropdown: 360p / 720p / Auto
- Info overlay: resolution, bitrate, duration
- Keyboard shortcuts: Space/K (play/pause), ←/→ (seek), ↑/↓ (volume), F (fullscreen), M (mute)
- Dark theme matching existing app (slate-950, emerald accent)
- Error overlay with retry for fatal HLS errors
- Empty/undefined stream_url guard

Out of scope:
- Upload zone changes
- Video list/card changes
- Status polling changes
- Backend changes

## Architecture

video.js v8+ bundles `@videojs/http-streaming` for HLS playback. The component lifecycle:

```
Mount → create video.js instance with HLS source
       ↓
Load master.m3u8 → parse levels (360p, 720p)
       ↓
Quality Levels plugin → populate dropdown
       ↓
User plays → custom controls overlay handles interaction
       ↓
On unmount → player.dispose() cleanup
```

## Component Tree

```
VideoPlayer (refactored)
├── <video> element (video.js attached)
├── Controls (custom skin via CSS)
│   ├── PlayPause button
│   ├── ProgressBar (scrub + click seek)
│   ├── TimeDisplay (current / duration)
│   ├── VolumeControl (slider + mute toggle)
│   ├── QualitySelector dropdown
│   │   ├── Auto (default)
│   │   ├── 720p (1280×720)
│   │   └── 360p (640×360)
│   └── Fullscreen + PiP buttons
├── InfoOverlay (top-right, hover/focus)
│   ├── Resolution
│   ├── Bitrate
│   ├── Duration
│   └── Format
└── ErrorOverlay (fatal HLS error → retry)
```

## Data Flow

### Quality Selection

```typescript
// video.js provides levels via plugin
const levels = player.qualityLevels()
// levels.length = 2 (360p, 720p)
// levels[0] = { height: 360, bitrate: 800000 }
// levels[1] = { height: 720, bitrate: 2800000 }

// Switch quality:
levels.selectedIndex = 0 | 1  // or -1 for Auto
```

### Info Overlay

```typescript
const videoEl = player.el().querySelector('video')
// Resolution: videoEl.videoWidth × videoEl.videoHeight
// Bitrate: levels[levels.selectedIndex]?.bitrate
// Duration: player.duration()
// Format: "HLS (H.264 + AAC)"
```

### Error Handling

```typescript
player.on('error', () => {
  const err = player.error()
  // Fatal → show ErrorOverlay with retry button
  // player.src(streamUrl) to retry
})
```

## Component Specifications

### video.js Initialization

```typescript
import videojs from 'video.js'
import 'video.js/dist/video-js.css'
import 'videojs-contrib-quality-levels'
import './VideoPlayer.css'

// Create player instance
const player = videojs(videoRef.current, {
  controls: true,       // use built-in controls
  autoplay: true,
  fluid: true,          // responsive aspect ratio
  html5: {
    hls: {
      overrideNative: true, // use @videojs/http-streaming even if native HLS exists
    },
  },
  // Quality selector is added as a custom component
})

// Access HLS quality levels
const qualityLevels = player.qualityLevels()
```

### Custom Controls Overlay

The built-in video.js control bar is restyled via CSS (not rebuilt). Custom additions:

| Control | Implementation |
|---------|---------------|
| Play/Pause | Built-in, styled via CSS |
| Progress Bar | Built-in, styled via CSS |
| Time Display | Built-in, styled via CSS |
| Volume | Built-in, styled via CSS |
| **Quality** | **Custom** — register as video.js component using `videojs.registerComponent()` or a standalone React overlay |
| Fullscreen | Built-in, styled via CSS |
| PiP | Built-in video.js 8+ supports PiP |

### Quality Selector

- Dropdown button in control bar right side
- Options: "Auto" (default), "720p 1280×720", "360p 640×360"
- Active option highlighted with emerald-500
- Changes trigger `levels.selectedIndex`
- Show current resolution in the button label

### Info Overlay

- Small badge top-right of player, visible on hover
- Grid layout with label/value pairs
- Values update on quality change / time update
- Auto-hides after 3s on mouse leave

### Error Overlay

- Full player overlay when fatal error occurs
- Shows error icon + "Playback error" message
- "Retry" button calls `player.src(streamUrl)` + `player.play()`

## Theming / Skin

Override video.js CSS classes to match the dark theme. The built-in control bar is kept but restyled — no need to rebuild from scratch.

video.js v8 supports CSS custom properties for easy theming:

```css
.video-js {
  font-family: inherit;
  /* CSS custom properties for skin */
  --vjs-control-bar-bg: linear-gradient(transparent, rgba(0,0,0,0.85));
  --vjs-progress-bar-bg: rgba(255,255,255,0.2);
  --vjs-play-progress-bg: #10b981;
  --vjs-volume-level-bg: #e2e8f0;
}
```

Additional class overrides for deeper customization:
- `.vjs-control-bar` — gradient background, padding
- `.vjs-play-progress` — emerald-500 accent
- `.vjs-slider` — custom handle styling
- `.vjs-time-display` — font size, color

Maintain consistency with existing app:
- Background: `#0f172a` (slate-900) for control bar
- Accent: `#10b981` (emerald-500) for progress
- Text: `#e2e8f0` (slate-200) for labels
- Border: `#1e293b` (slate-800) for dropdown

## Keyboard Shortcuts

| Key | Action |
|-----|--------|
| Space / K | Play / Pause |
| ← | Seek backward 5s |
| → | Seek forward 5s |
| ↑ | Volume +10% |
| ↓ | Volume -10% |
| F | Toggle fullscreen |
| M | Toggle mute |
| Escape | Close player (existing) |

All shortcuts are active only when the player modal is open.

## Dependencies

```json
{
  "dependencies": {
    "video.js": "^8.0.0",
    "videojs-contrib-quality-levels": "^4.0.0"
  },
  "devDependencies": {
    "@types/video.js": "^8.0.0"
  }
}
```

## File Changes

| File | Action |
|------|--------|
| `package.json` | Modify — add video.js deps, remove hls.js |
| `src/components/VideoPlayer.tsx` | Rewrite — video.js + custom controls |
| `src/components/VideoPlayer.css` | Create — video.js skin overrides |

No other files need changing.

## Edge Cases

| Scenario | Behaviour |
|----------|-----------|
| Empty stream_url | Player shows "No video source" message, no video.js init |
| HLS load fails (404) | Fatal error → ErrorOverlay with Retry |
| Network drop during playback | video.js auto-reconnect on non-fatal errors |
| Single quality level (360p only) | Quality selector shows only Auto + 360p |
| Browser doesn't support HLS | video.js falls back to native HLS via `<video>` |
| User rapidly switches quality | video.js handles buffering + seamless transition |
| Mobile / touch | Controls respond to touch events (video.js built-in) |
