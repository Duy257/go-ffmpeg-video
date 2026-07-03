import { useEffect } from 'react'
import { getVideoStatus } from '../api/client'
import { useVideoStore } from './useVideoStore'
import type { Video } from '../types'

export function useStatusPoll(video: Video | null) {
  const { updateStatus } = useVideoStore()

  useEffect(() => {
    if (!video) return
    if (video.status === 'ready' || video.status === 'failed') return

    const id = setInterval(async () => {
      try {
        const res = await getVideoStatus(video.status_url)
        updateStatus(video.video_id, res.status, res.error || undefined)
        if (res.status === 'ready' || res.status === 'failed') {
          clearInterval(id)
        }
      } catch {
        // network blip — retry next interval
      }
    }, 2000)

    return () => clearInterval(id)
  }, [video?.video_id, video?.status_url, updateStatus])
}
