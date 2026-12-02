import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Megaphone, Search } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { userNoticesApi } from '../../api/services'
import { formatDate } from '../../lib/utils'
import { cn } from '../../lib/utils'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../ui/Display'
import { Pagination } from '../ui/Pagination'
import { SearchInput } from '../ui/Table'
import { NoticeStatusBadge, PriorityBadge } from './NoticeParts'

/**
 * The notices delivered to the signed-in account (every role and portal).
 * The server decides what each account receives; this lists only those.
 */
export function NoticeBoard({ title = 'Notices', description }) {
  const [q, setQ] = useState('')
  const [search, setSearch] = useState('')
  const [history, setHistory] = useState(false)
  const [page, setPage] = useState(1)
  const [s, setS] = useState({ loading: true, error: null, list: [], meta: null })
  useEffect(() => {
    const t = setTimeout(() => { setSearch(q.trim()); setPage(1) }, 250)
    return () => clearTimeout(t)
  }, [q])
  const params = useMemo(() => ({ history: history || undefined, search: search || undefined, page, page_size: 10 }), [history, search, page])
  useEffect(() => {
    const c = new AbortController()
    setS((x) => ({ ...x, loading: true, error: null }))
    userNoticesApi.list(params, { signal: c.signal })
      .then((r) => setS({ loading: false, error: null, list: r.notices, meta: r.meta }))
      .catch((err) => !c.signal.aborted && setS({ loading: false, error: getErrorMessage(err), list: [], meta: null }))
    return () => c.abort()
  }, [params])
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title={title} description={description ?? 'Notices from the school for you.'} />
      <Card>
        <div className="flex flex-col gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-center sm:px-6">
          <SearchInput value={q} onChange={setQ} placeholder="Search notices" label="Search notices" icon={Search} />
          <label className="flex shrink-0 items-center gap-2 text-sm text-slate-600">
            <input type="checkbox" checked={history} onChange={(e) => { setHistory(e.target.checked); setPage(1) }} className="size-4 rounded border-slate-300 text-brand-600" />
            Include archived and expired
          </label>
        </div>
        {s.error ? <ErrorState title="Couldn't load notices" message={s.error} /> : s.loading && !s.list.length ? <div className="p-6"><Skeleton className="h-40" /></div> : s.list.length === 0 ? (
          <EmptyState icon={Megaphone} title={search ? 'No notices match' : 'No notices right now'} description="Notices the school publishes for you will appear here." className="py-12" />
        ) : (
          <>
            <ul className="divide-y divide-slate-100" data-testid="notice-board">
              {s.list.map((n) => (
                <li key={n.id}>
                  <Link to={`/notices/${n.id}`} className={cn('block px-5 py-4 hover:bg-slate-50 sm:px-6', n.priority === 'urgent' && n.status === 'published' && !n.expired && 'border-l-4 border-rose-500 bg-rose-50/30')} data-testid="board-notice">
                    <span className="flex flex-wrap items-center gap-2">
                      {!n.is_read && <span className="size-2 rounded-full bg-brand-500" aria-label="Unread" />}
                      <span className={cn('text-[15px]', n.is_read ? 'font-medium text-slate-800' : 'font-semibold text-slate-900')}>{n.title}</span>
                      {n.priority !== 'normal' && <PriorityBadge priority={n.priority} />}
                      {(n.status !== 'published' || n.expired) && <NoticeStatusBadge status={n.status} expired={n.expired} />}
                    </span>
                    <span className="mt-1 line-clamp-2 block text-sm text-slate-500">{n.body}</span>
                    <span className="mt-1.5 block text-xs text-slate-400">{n.category.name} · {formatDate(n.published_at)}{n.expires_at ? ` · until ${formatDate(n.expires_at)}` : ''}</span>
                  </Link>
                </li>
              ))}
            </ul>
            {s.meta && <Pagination page={s.meta.page} pageSize={s.meta.page_size} total={s.meta.total} totalPages={s.meta.total_pages} onPageChange={setPage} />}
          </>
        )}
      </Card>
    </div>
  )
}
