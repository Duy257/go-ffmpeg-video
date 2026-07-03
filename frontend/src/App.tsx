import { VideoProvider } from './hooks/useVideoStore'
import Header from './components/Header'
import UploadZone from './components/UploadZone'
import VideoList from './components/VideoList'

function App() {
  return (
    <VideoProvider>
      <div className="min-h-screen flex flex-col">
        <Header />
        <main className="flex-1 space-y-8 py-8">
          <UploadZone />
          <VideoList />
        </main>
        <footer className="text-center text-xs text-slate-700 py-4">
          Go FFmpeg · HLS Video Uploader
        </footer>
      </div>
    </VideoProvider>
  )
}

export default App
