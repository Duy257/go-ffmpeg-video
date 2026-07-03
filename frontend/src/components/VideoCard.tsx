import { useState } from 'react'
import type { Video } from '../types'
import StatusBadge from './StatusBadge'

interface Props {
  video: Video
  onPlay: (video: Video) => void
}

function VideoCard({ video, onPlay }: Props) {
  const [showTooltip, setShowTooltip] = useState(false)

  return (
    <div className="group relative bg-slate-800 rounded-xl border border-slate-700 overflow-hidden hover:border-slate-600 transition-colors">
      {/* Thumbnail placeholder */}
      <div className="aspect-video bg-slate-700 flex items-center justify-center">
        <span className="text-5xl opacity-40">🎞️</span>
      </div>

      {/* Info */}
      <div className="p-3 space-y-2">
        <p className="text-sm font-medium text-slate-200 truncate" title={video.filename}>
          {video.filename}
        </p>
        <div className="flex items-center justify-between">
          <StatusBadge status={video.status} />

          {video.status === 'ready' && (
            <button
              onClick={() => onPlay(video)}
              className="px-3 py-1.5 text-xs font-semibold rounded-lg bg-emerald-600 hover:bg-emerald-500 text-white transition-colors"
            >
              ▶ Play
            </button>
          )}

          {video.status === 'failed' && (
            <div className="relative">
              <button
                onMouseEnter={() => setShowTooltip(true)}
                onMouseLeave={() => setShowTooltip(false)}
                onFocus={() => setShowTooltip(true)}
                onBlur={() => setShowTooltip(false)}
                aria-label="Show error details"
                aria-describedby={showTooltip ? 'error-tooltip' : undefined}
                className="text-xs text-slate-500 hover:text-slate-400"
              >
                ⓘ
              </button>
              {showTooltip && (
                <div id="error-tooltip" role="tooltip" className="absolute bottom-full right-0 mb-2 w-64 p-2 rounded-lg bg-slate-700 border border-slate-600 text-xs text-red-300 z-10 shadow-xl">
                  {video.error || 'Unknown error'}
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

export default VideoCard
