import axios from 'axios'
import type { UploadResponse, StatusResponse, Video } from '../types'

const api = axios.create({
  baseURL: import.meta.env.VITE_API_URL || '',
})

/** Upload a video file. Returns the upload response with status_url for polling. */
export async function uploadVideo(file: File, onProgress?: (pct: number) => void): Promise<UploadResponse> {
  const formData = new FormData()
  formData.append('video', file)

  const res = await api.post<UploadResponse>('/api/upload', formData, {
    onUploadProgress(progressEvent) {
      if (onProgress && progressEvent.total) {
        onProgress(Math.round((progressEvent.loaded / progressEvent.total) * 100))
      }
    },
  })
  return res.data
}

/** Poll encode status for a video. */
export async function getVideoStatus(statusUrl: string): Promise<StatusResponse> {
  const res = await api.get<StatusResponse>(statusUrl)
  return res.data
}

export interface ListVideosResponse {
  videos: Video[]
}

/** Fetch the list of all videos. */
export async function listVideos(): Promise<ListVideosResponse> {
  const res = await api.get<ListVideosResponse>('/api/videos')
  return res.data
}
