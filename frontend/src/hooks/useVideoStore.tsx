import { createContext, useContext, useState, useCallback, useEffect, type ReactNode } from 'react'
import type { Video, VideoStatus } from '../types'
import { listVideos } from '../api/client'

interface VideoStore {
  videos: Video[]
  uploading: boolean
  setUploading: (v: boolean) => void
  addVideo: (video: Video) => void
  updateStatus: (videoId: string, status: VideoStatus, error?: string) => void
}

const VideoContext = createContext<VideoStore | null>(null)

export function VideoProvider({ children }: { children: ReactNode }) {
  const [videos, setVideos] = useState<Video[]>([])
  const [uploading, setUploading] = useState(false)

  const addVideo = useCallback((video: Video) => {
    setVideos(prev => [video, ...prev])
  }, [])

  const updateStatus = useCallback((videoId: string, status: VideoStatus, error?: string) => {
    setVideos(prev =>
      prev.map(v =>
        v.video_id === videoId ? { ...v, status, error } : v
      )
    )
  }, [])

  useEffect(() => {
    listVideos().then(res => setVideos(res.videos)).catch(() => {})
  }, [])

  return (
    <VideoContext.Provider value={{ videos, uploading, setUploading, addVideo, updateStatus }}>
      {children}
    </VideoContext.Provider>
  )
}

export function useVideoStore(): VideoStore {
  const ctx = useContext(VideoContext)
  if (!ctx) throw new Error('useVideoStore must be inside <VideoProvider>')
  return ctx
}
