export type VideoStatus = 'queued' | 'processing' | 'ready' | 'failed'

export interface UploadResponse {
  video_id: string
  status: VideoStatus
  status_url: string
  stream_url: string
}

export interface StatusResponse {
  video_id: string
  status: VideoStatus
  stream_url: string
  error?: string
}

export interface ApiError {
  error: string
}

export interface Video {
  video_id: string
  filename: string
  status: VideoStatus
  status_url: string
  stream_url: string
  uploaded_at: string
  updated_at: string
  size_bytes: number
  error?: string
}
