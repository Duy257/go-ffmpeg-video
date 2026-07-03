import { useState, useRef, useCallback, type DragEvent, type ChangeEvent } from 'react'
import { AxiosError } from 'axios'
import { uploadVideo } from '../api/client'
import { useVideoStore } from '../hooks/useVideoStore'
import { useStatusPoll } from '../hooks/useStatusPoll'
import type { Video } from '../types'

const ALLOWED = ['.mp4', '.mov', '.mkv', '.webm']
const ALLOWED_TYPES = ['video/mp4', 'video/quicktime', 'video/x-matroska', 'video/webm']
const MAX_SIZE_BYTES = 2 * 1024 * 1024 * 1024 // 2 GB

function extOk(name: string) {
  return ALLOWED.some(e => name.toLowerCase().endsWith(e))
}

function UploadZone() {
  const [dragging, setDragging] = useState(false)
  const [progress, setProgress] = useState<number | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [lastUploaded, setLastUploaded] = useState<Video | null>(null)
  const [pendingFiles, setPendingFiles] = useState<Set<string>>(new Set())
  const inputRef = useRef<HTMLInputElement>(null)
  const dragCounter = useRef(0)
  const { uploading, setUploading, addVideo } = useVideoStore()

  useStatusPoll(lastUploaded)

  async function handleFile(file: File) {
    setError(null)
    setProgress(0)

    if (!extOk(file.name)) {
      setError('Only .mp4, .mov, .mkv, .webm files are supported')
      return
    }

    if (!ALLOWED_TYPES.includes(file.type)) {
      setError(`Unsupported file type: ${file.type || 'unknown'}`)
      return
    }

    if (file.size === 0) {
      setError('Cannot upload an empty file')
      return
    }

    if (file.size > MAX_SIZE_BYTES) {
      setError('File exceeds the 2 GB size limit')
      return
    }

    const fileKey = file.name + file.size
    if (pendingFiles.has(fileKey)) {
      setError('This file is already being uploaded')
      return
    }

    setPendingFiles(prev => new Set(prev).add(fileKey))
    setUploading(true)

    try {
      const res = await uploadVideo(file, setProgress)
      const now = new Date().toISOString()
      const video: Video = {
        video_id: res.video_id,
        filename: file.name,
        status: res.status,
        status_url: res.status_url,
        stream_url: res.stream_url,
        uploaded_at: now,
        updated_at: now,
        size_bytes: file.size,
      }
      addVideo(video)
      setLastUploaded(video)
      setProgress(null)
    } catch (err: unknown) {
      const msg =
        err instanceof AxiosError
          ? err.response?.data?.error || err.message
          : err instanceof Error
            ? err.message
            : 'Upload failed'
      setError(msg)
    } finally {
      setUploading(false)
      setPendingFiles(prev => {
        const next = new Set(prev)
        next.delete(fileKey)
        return next
      })
    }
  }

  function onDragEnter(e: DragEvent) {
    e.preventDefault()
    dragCounter.current++
    if (dragCounter.current === 1) setDragging(true)
  }

  function onDragOver(e: DragEvent) {
    e.preventDefault()
  }

  function onDragLeave(e: DragEvent) {
    e.preventDefault()
    dragCounter.current--
    if (dragCounter.current === 0) setDragging(false)
  }

  function onDrop(e: DragEvent) {
    e.preventDefault()
    dragCounter.current = 0
    setDragging(false)
    const file = e.dataTransfer.files[0]
    if (file) handleFile(file)
  }

  function onInputChange(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    if (file) handleFile(file)
  }

  const handleKeyDown = useCallback((e: React.KeyboardEvent) => {
    if ((e.key === 'Enter' || e.key === ' ') && !uploading) {
      e.preventDefault()
      inputRef.current?.click()
    }
  }, [uploading])

  return (
    <div className="max-w-2xl mx-auto w-full px-4">
      <div
        role="button"
        tabIndex={0}
        aria-label="Upload video. Drop a file here or press Enter to browse."
        onKeyDown={handleKeyDown}
        onDragEnter={onDragEnter}
        onDragOver={onDragOver}
        onDragLeave={onDragLeave}
        onDrop={onDrop}
        onClick={() => !uploading && inputRef.current?.click()}
        className={`
          relative border-2 border-dashed rounded-xl p-12 text-center cursor-pointer
          transition-colors duration-200
          ${dragging ? 'border-emerald-400 bg-emerald-400/5' : 'border-slate-600 hover:border-slate-500 bg-slate-800/50'}
          ${uploading ? 'pointer-events-none opacity-60' : ''}
        `}
      >
        <input
          ref={inputRef}
          type="file"
          accept={ALLOWED.join(',')}
          className="hidden"
          onChange={onInputChange}
        />

        {uploading && progress !== null ? (
          <div className="space-y-3">
            <p className="text-slate-300 text-lg font-medium">Uploading… {progress}%</p>
            <div className="w-full bg-slate-700 rounded-full h-2 overflow-hidden">
              <div
                className="h-full bg-emerald-500 rounded-full transition-all duration-300"
                style={{ width: `${progress}%` }}
              />
            </div>
          </div>
        ) : (
          <div className="space-y-2">
            <div className="text-4xl">📁</div>
            <p className="text-slate-300 text-lg font-medium">
              Drop video here or click to browse
            </p>
            <p className="text-sm text-slate-500">.mp4 .mov .mkv .webm</p>
          </div>
        )}
      </div>

      {error && (
        <div className="mt-3 p-3 bg-red-400/10 border border-red-400/30 rounded-lg text-red-300 text-sm">
          {error}
        </div>
      )}
    </div>
  )
}

export default UploadZone
