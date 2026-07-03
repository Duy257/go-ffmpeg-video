import { useState, useCallback } from 'react'
import { useVideoStore } from '../hooks/useVideoStore'
import VideoCard from './VideoCard'
import VideoPlayer from './VideoPlayer'
import type { Video } from '../types'

function VideoList() {
  const { videos } = useVideoStore()
  const [playing, setPlaying] = useState<Video | null>(null)
  const handleClose = useCallback(() => setPlaying(null), [])

  if (videos.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center py-20 text-slate-600">
        <span className="text-6xl mb-4">🎥</span>
        <p className="text-lg font-medium">No videos yet</p>
        <p className="text-sm mt-1">Upload your first video to get started</p>
      </div>
    )
  }

  return (
    <>
      <div className="max-w-7xl mx-auto px-4">
        <h2 className="text-lg font-semibold text-slate-300 mb-4">Videos</h2>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          {videos.map(v => (
            <VideoCard key={v.video_id} video={v} onPlay={setPlaying} />
          ))}
        </div>
      </div>

      {playing && <VideoPlayer video={playing} onClose={handleClose} />}
    </>
  )
}

export default VideoList
