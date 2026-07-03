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
}

function VideoPlayer({ video, onClose }: Props) {
  const videoRef = useRef<HTMLVideoElement>(null)
  const playerRef = useRef<ReturnType<typeof videojs> | null>(null)
  const onCloseRef = useRef(onClose)
  const [levels, setLevels] = useState<Level[]>([])
  const [currentLevel, setCurrentLevel] = useState<number>(-1)
  const [info, setInfo] = useState({ width: 0, height: 0, bitrate: 0 })
  const [error, setError] = useState<string | null>(null)
  const mountedRef = useRef(true)
  onCloseRef.current = onClose

  const handleKeyDown = useCallback((e: KeyboardEvent) => {
    if (e.key === 'Escape') onCloseRef.current()
  }, [])

  useEffect(() => {
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [handleKeyDown])

  useEffect(() => {
    const videoEl = videoRef.current
    if (!videoEl) return

    const streamUrl = video.stream_url
    if (!streamUrl) {
      setError('No video source available')
      return
    }

    const player = videojs(videoEl, {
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

    function safeSet(fn: () => void) {
      if (mountedRef.current) fn()
    }

    player.ready(() => {
      const ql = (player as any).qualityLevels?.()
      if (ql && ql.length > 0) {
        const mapped: Level[] = []
        for (let i = 0; i < ql.length; i++) {
          mapped.push({
            height: ql[i].height,
            width: ql[i].width || Math.round(ql[i].height * 16 / 9),
            bitrate: ql[i].bitrate,
          })
        }
        safeSet(() => setLevels(mapped))

        const activeIdx = ql.selectedIndex >= 0 ? ql.selectedIndex : 0
        if (mapped[activeIdx]) {
          safeSet(() => setInfo({
            width: mapped[activeIdx].width,
            height: mapped[activeIdx].height,
            bitrate: mapped[activeIdx].bitrate,
          }))
        }

        const onChange = () => {
          const idx = ql.selectedIndex
          safeSet(() => setCurrentLevel(idx))
          if (idx >= 0 && mapped[idx]) {
            safeSet(() => setInfo({
              width: mapped[idx].width,
              height: mapped[idx].height,
              bitrate: mapped[idx].bitrate,
            }))
          }
        }
        ql.on('change', onChange)

        // Cleanup listener when player disposes
        player.on('dispose', () => {
          ql.off('change', onChange)
        })
      }
    })

    player.on('error', () => {
      const err = player.error()
      if (err && (err.code === 1 || err.code === 2 || err.code === 4)) {
        safeSet(() => setError(`Playback error (${err.code})`))
      }
    })

    player.on('resize', () => {
      const ve = player.el().querySelector('video')
      if (ve) {
        safeSet(() => setInfo(prev => ({
          ...prev,
          width: (ve as HTMLVideoElement).videoWidth,
          height: (ve as HTMLVideoElement).videoHeight,
        })))
      }
    })

    return () => {
      mountedRef.current = false
      player.dispose()
      playerRef.current = null
    }
  }, [video.stream_url])

  const changeQuality = useCallback((index: number) => {
    const player = playerRef.current
    if (!player) return
    const ql = (player as any).qualityLevels?.()
    if (!ql) return
    ql.selectedIndex = index
    setCurrentLevel(index)
  }, [])

  const handleRetry = useCallback(() => {
    setError(null)
    const player = playerRef.current
    if (!player) return
    player.src([{
      src: video.stream_url,
      type: 'application/vnd.apple.mpegurl',
    }])
    player.play()?.catch(() => {
      // Browser may reject play() before user interaction — ignore
    })
  }, [video.stream_url])

  function onOverlayClick(e: React.MouseEvent) {
    if (e.target === e.currentTarget) onCloseRef.current()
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
          onClick={() => onCloseRef.current()}
          className="absolute -top-10 right-0 text-slate-400 hover:text-white text-sm transition-colors z-10"
          aria-label="Close player"
        >
          ✕ Close
        </button>

        {error ? (
          <div className="w-full aspect-video bg-slate-900 rounded-lg flex flex-col items-center justify-center gap-4">
            <span className="text-4xl" aria-hidden="true">⚠️</span>
            <p className="text-slate-300 text-sm">{error}</p>
            <button
              onClick={handleRetry}
              className="px-4 py-2 bg-emerald-600 hover:bg-emerald-500 text-white rounded-lg text-sm font-medium transition-colors"
            >
              Retry
            </button>
          </div>
        ) : (
          <div className="relative">
            <video
              ref={videoRef}
              className="video-js vjs-big-play-centered w-full rounded-lg shadow-2xl"
            />

            {/* Info overlay */}
            {(info.width > 0 || levels.length > 0) && (
              <div
                className="absolute top-3 right-3 bg-black/60 backdrop-blur-sm px-3 py-2 rounded-lg text-xs space-y-1 opacity-0 hover:opacity-100 transition-opacity pointer-events-none"
                aria-hidden="true"
              >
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

            {/* Quality selector — keyboard accessible */}
            {levels.length > 1 && (
              <div className="absolute bottom-16 right-3 z-10">
                <div className="group relative">
                  <button
                    className="vjs-quality-btn bg-black/50 backdrop-blur-sm px-3 py-1.5 rounded-lg text-xs"
                    aria-haspopup="listbox"
                    aria-expanded="false"
                    aria-label="Select video quality"
                  >
                    <span className="current-res">
                      {currentLevel === -1 ? 'Auto' : `${levels[currentLevel]?.height}p`}
                    </span>
                  </button>
                  <div
                    className="absolute bottom-full right-0 mb-1 bg-slate-800 border border-slate-700 rounded-lg py-1 min-w-[160px] shadow-xl hidden group-hover:block group-focus-within:block"
                    role="listbox"
                    aria-label="Quality levels"
                  >
                    <button
                      onClick={() => changeQuality(-1)}
                      role="option"
                      aria-selected={currentLevel === -1}
                      className={`block w-full text-left px-3 py-1.5 text-xs transition-colors hover:bg-slate-700 focus:bg-slate-700 focus:outline-none ${currentLevel === -1 ? 'text-emerald-400' : 'text-slate-300'}`}
                    >
                      Auto
                    </button>
                    {levels.map((level, i) => (
                      <button
                        key={i}
                        onClick={() => changeQuality(i)}
                        role="option"
                        aria-selected={currentLevel === i}
                        className={`block w-full text-left px-3 py-1.5 text-xs transition-colors hover:bg-slate-700 focus:bg-slate-700 focus:outline-none ${currentLevel === i ? 'text-emerald-400' : 'text-slate-300'}`}
                      >
                        {level.height}p ({level.width}×{level.height})
                        <span className="text-slate-500 ml-2">{(level.bitrate / 1000).toFixed(0)}k</span>
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            )}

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
