import { AlertTriangle } from 'lucide-react'
import { NOTICE_STATUS_META, PRIORITY_META } from '../../lib/notices'
import { cn } from '../../lib/utils'
import { Badge } from '../ui/Display'

/** Low / Normal / High / Urgent. */
export function PriorityBadge({ priority }) {
  const m = PRIORITY_META[priority] ?? PRIORITY_META.normal
  return (
    <Badge className={m.badge} dot={m.dot}>
      {priority === 'urgent' && <AlertTriangle className="size-3" aria-hidden="true" />}
      {m.label}
    </Badge>
  )
}

/** Draft / Scheduled / Published / Archived / Cancelled (and Expired). */
export function NoticeStatusBadge({ status, expired }) {
  if (status === 'published' && expired) return <Badge className="bg-slate-50 text-slate-500 ring-slate-400/15" dot="bg-slate-300">Expired</Badge>
  const m = NOTICE_STATUS_META[status] ?? NOTICE_STATUS_META.draft
  return <Badge className={m.badge} dot={m.dot}>{m.label}</Badge>
}

/**
 * A notice's text. Notices are plain text: line breaks are kept, nothing is
 * interpreted as HTML (React escapes it), so content can't inject markup.
 */
export function NoticeBody({ body, className }) {
  return <div className={cn('text-[15px] leading-relaxed whitespace-pre-line break-words text-slate-800', className)} data-testid="notice-body">{body}</div>
}
