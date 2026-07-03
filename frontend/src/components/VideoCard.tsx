import { useState } from 'react'
import type { Video } from '../types'
import StatusBadge from './StatusBadge'

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return ''
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
  const value = bytes / Math.pow(1024, i)
  return `${value.toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}

function formatRelativeTime(iso: string): string {
  const now = Date.now()
  const then = new Date(iso).getTime()
  if (isNaN(then)) return iso
  const diffSec = Math.floor((now - then) / 1000)
  if (diffSec < 60) return `${diffSec}s ago`
  const diffMin = Math.floor(diffSec / 60)
  if (diffMin < 60) return `${diffMin}m ago`
  const diffHr = Math.floor(diffMin / 60)
  if (diffHr < 24) return `${diffHr}h ago`
  const diffDay = Math.floor(diffHr / 24)
  if (diffDay < 30) return `${diffDay}d ago`
  // Fall back to short date
  const d = new Date(then)
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
  return `${months[d.getMonth()]} ${d.getDate()}`
}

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
        {(video.size_bytes > 0 || video.uploaded_at) && (
          <p className="text-xs text-slate-500">
            {video.size_bytes > 0 && <>{formatBytes(video.size_bytes)}</>}
            {video.size_bytes > 0 && video.uploaded_at && <span className="mx-1.5">•</span>}
            {video.uploaded_at && <>{formatRelativeTime(video.uploaded_at)}</>}
          </p>
        )}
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
