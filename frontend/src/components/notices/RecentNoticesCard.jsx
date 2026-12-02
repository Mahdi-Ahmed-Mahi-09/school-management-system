import { Link } from 'react-router-dom'
import { BellRing } from 'lucide-react'
import { formatDate } from '../../lib/utils'
import { cn } from '../../lib/utils'
import { Card, CardHeader, EmptyState } from '../ui/Display'
import { PriorityBadge } from './NoticeParts'

/** A dashboard card of the signed-in account's current notices (from the server). */
export function RecentNoticesCard({ section, moreTo = '/notices', className }) {
  const list = section?.status === 'available' ? section.data ?? [] : null
  return (
    <Card className={cn('min-w-0', className)} data-testid="recent-notices">
      <CardHeader title="Notices" action={<Link to={moreTo} className="text-sm font-medium text-brand-700 hover:underline">All notices</Link>} />
      {list === null ? (
        <EmptyState icon={BellRing} title="Notices aren't available" className="py-8" />
      ) : list.length === 0 ? (
        <EmptyState icon={BellRing} title="No current notices" description="Notices the school publishes for you will appear here." className="py-8" />
      ) : (
        <ul className="divide-y divide-slate-100">
          {list.map((n) => (
            <li key={n.id}>
              <Link to={`/notices/${n.id}`} className={cn('block px-5 py-3 hover:bg-slate-50 sm:px-6', n.priority === 'urgent' && 'border-l-4 border-rose-500')}>
                <span className="flex items-center gap-2">
                  {!n.is_read && <span className="size-2 shrink-0 rounded-full bg-brand-500" aria-label="Unread" />}
                  <span className={cn('truncate text-sm', n.is_read ? 'text-slate-700' : 'font-semibold text-slate-900')}>{n.title}</span>
                  {(n.priority === 'urgent' || n.priority === 'high') && <PriorityBadge priority={n.priority} />}
                </span>
                <span className="mt-0.5 block text-xs text-slate-500">{n.category.name} · {formatDate(n.published_at)}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}
