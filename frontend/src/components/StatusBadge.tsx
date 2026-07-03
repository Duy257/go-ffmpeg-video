import type { VideoStatus } from '../types'

const STATUS_CONFIG: Record<VideoStatus, { label: string; className: string }> = {
  queued:    { label: '⏳ Queued',    className: 'text-amber-400 border-amber-400/30 bg-amber-400/10' },
  processing:{ label: '⚙️ Processing',className: 'text-blue-400  border-blue-400/30  bg-blue-400/10'  },
  ready:     { label: '✅ Ready',     className: 'text-emerald-400 border-emerald-400/30 bg-emerald-400/10' },
  failed:    { label: '❌ Failed',    className: 'text-red-400   border-red-400/30   bg-red-400/10'   },
}

function StatusBadge({ status }: { status: VideoStatus }) {
  const cfg = STATUS_CONFIG[status]
  return (
    <span className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-medium border ${cfg.className}`}>
      {status === 'processing' && (
        <span className="inline-block w-3 h-3 border-2 border-current border-t-transparent rounded-full animate-spin" />
      )}
      {cfg.label}
    </span>
  )
}

export default StatusBadge
