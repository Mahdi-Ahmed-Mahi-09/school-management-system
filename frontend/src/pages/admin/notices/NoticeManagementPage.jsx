import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Megaphone, Plus, Search, Tags } from 'lucide-react'
import { getErrorMessage } from '../../../api/client'
import { noticeCategoriesApi, noticesApi } from '../../../api/services'
import { NoticeStatusBadge, PriorityBadge } from '../../../components/notices/NoticeParts'
import { buttonClasses } from '../../../components/ui/buttonStyles'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../../components/ui/Display'
import { Input, Select } from '../../../components/ui/Field'
import { Pagination } from '../../../components/ui/Pagination'
import { SearchInput } from '../../../components/ui/Table'
import { NOTICE_STATUSES, NOTICE_STATUS_META, PRIORITIES, PRIORITY_META, ROLE_PLURAL, targetLabel } from '../../../lib/notices'
import { cn, formatDate, formatDateTime } from '../../../lib/utils'

function StatCard({ label, value, tone, testId, onClick, active }) {
  return (
    <button type="button" onClick={onClick} className={cn('rounded-xl border border-slate-200/80 bg-white p-4 text-left shadow-card transition hover:border-slate-300', active && 'ring-2 ring-brand-500/30')} data-testid={testId}>
      <span className="block text-[13px] font-medium text-slate-500">{label}</span>
      <span className={cn('mt-1 block text-2xl font-semibold tracking-tight tabular-nums text-slate-900', tone)}>{value}</span>
    </button>
  )
}

/** Administrators' notice dashboard: statistics, filters and the list. */
export default function NoticeManagementPage() {
  const [stats, setStats] = useState(null)
  const [categories, setCategories] = useState([])
  const [q, setQ] = useState('')
  const [f, setF] = useState({ status: '', priority: '', category_id: '', role: '', publish_from: '', publish_to: '', search: '', page: 1 })
  const [s, setS] = useState({ loading: true, error: null, list: [], meta: null })
  useEffect(() => {
    noticesApi.stats().then(setStats).catch(() => {})
    noticeCategoriesApi.list().then(setCategories).catch(() => {})
  }, [])
  useEffect(() => {
    const t = setTimeout(() => setF((x) => (x.search === q.trim() ? x : { ...x, search: q.trim(), page: 1 })), 250)
    return () => clearTimeout(t)
  }, [q])
  const params = useMemo(() => Object.fromEntries(Object.entries({ ...f, page_size: 15 }).filter(([, v]) => v !== '')), [f])
  useEffect(() => {
    const c = new AbortController()
    setS((x) => ({ ...x, loading: true, error: null }))
    noticesApi.list(params, { signal: c.signal }).then((r) => setS({ loading: false, error: null, list: r.notices, meta: r.meta }))
      .catch((err) => !c.signal.aborted && setS({ loading: false, error: getErrorMessage(err), list: [], meta: null }))
    return () => c.abort()
  }, [params])
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value, page: 1 })
  const status = (st) => () => setF({ ...f, status: f.status === st ? '' : st, page: 1 })

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Notices" description="School notices and in-app notifications. Notices are delivered inside Classora only."
        actions={<div className="flex gap-2"><Link to="/admin/notice-categories" className={buttonClasses('secondary')}><Tags className="size-4" aria-hidden="true" /> Categories</Link>
          <Link to="/admin/notices/new" className={buttonClasses('primary')}><Plus className="size-4" aria-hidden="true" /> New notice</Link></div>} />
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4 xl:grid-cols-7" data-testid="notice-stats">
        {stats ? (
          <>
            <StatCard label="Total notices" value={stats.total} onClick={status('')} active={!f.status} testId="stat-total" />
            <StatCard label="Published" value={stats.published} tone="text-emerald-700" onClick={status('published')} active={f.status === 'published'} testId="stat-published" />
            <StatCard label="Drafts" value={stats.draft} onClick={status('draft')} active={f.status === 'draft'} testId="stat-draft" />
            <StatCard label="Scheduled" value={stats.scheduled} tone="text-violet-700" onClick={status('scheduled')} active={f.status === 'scheduled'} testId="stat-scheduled" />
            <StatCard label="Archived" value={stats.archived} onClick={status('archived')} active={f.status === 'archived'} testId="stat-archived" />
            <div className="rounded-xl border border-slate-200/80 bg-white p-4 shadow-card" data-testid="stat-recipients"><span className="block text-[13px] font-medium text-slate-500">Notice deliveries</span><span className="mt-1 block text-2xl font-semibold tabular-nums">{stats.recipients}</span></div>
            <div className="rounded-xl border border-slate-200/80 bg-white p-4 shadow-card" data-testid="stat-unread"><span className="block text-[13px] font-medium text-slate-500">Unread notices</span><span className="mt-1 block text-2xl font-semibold tabular-nums text-amber-700">{stats.unread_notices}</span></div>
          </>
        ) : [0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-20" />)}
      </div>
      <Card>
        <div className="space-y-3 border-b border-slate-100 p-4 sm:px-6">
          <SearchInput value={q} onChange={setQ} placeholder="Search title or text" label="Search notices" icon={Search} />
          <div className="grid grid-cols-2 gap-3 md:grid-cols-6">
            <Select label="Status" value={f.status} onChange={set('status')}><option value="">All</option>{NOTICE_STATUSES.map((x) => <option key={x} value={x}>{NOTICE_STATUS_META[x].label}</option>)}</Select>
            <Select label="Priority" value={f.priority} onChange={set('priority')}><option value="">All</option>{PRIORITIES.map((x) => <option key={x} value={x}>{PRIORITY_META[x].label}</option>)}</Select>
            <Select label="Category" value={f.category_id} onChange={set('category_id')}><option value="">All</option>{categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}</Select>
            <Select label="Audience role" value={f.role} onChange={set('role')}><option value="">Any</option>{Object.entries(ROLE_PLURAL).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</Select>
            <Input label="Published from" type="date" value={f.publish_from} onChange={set('publish_from')} />
            <Input label="Published to" type="date" value={f.publish_to} onChange={set('publish_to')} />
          </div>
        </div>
        {s.error ? <ErrorState title="Couldn't load notices" message={s.error} /> : s.loading && !s.list.length ? <div className="p-6"><Skeleton className="h-48" /></div> : s.list.length === 0 ? (
          <EmptyState icon={Megaphone} title="No notices match" description="Create a notice, choose its audience and publish it." className="py-12"
            action={<Link to="/admin/notices/new" className={buttonClasses('primary')}><Plus className="size-4" aria-hidden="true" /> New notice</Link>} />
        ) : (
          <>
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm" data-testid="notice-list">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr><th className="px-4 py-2.5 sm:pl-6">Notice</th><th className="px-4 py-2.5">Audience</th><th className="px-4 py-2.5">Publication</th><th className="px-4 py-2.5 text-right">Recipients</th><th className="px-4 py-2.5 sm:pr-6">Status</th></tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {s.list.map((n) => (
                    <tr key={n.id} className={cn('hover:bg-slate-50', n.priority === 'urgent' && 'bg-rose-50/30')} data-testid="notice-row">
                      <td className="max-w-sm px-4 py-3 sm:pl-6">
                        <Link to={`/admin/notices/${n.id}`} className="font-medium text-slate-900 hover:underline">{n.title}</Link>
                        <span className="mt-0.5 flex flex-wrap items-center gap-2 text-xs text-slate-500">{n.category.name}{n.priority !== 'normal' && <PriorityBadge priority={n.priority} />}</span>
                      </td>
                      <td className="max-w-xs px-4 py-3 text-xs text-slate-600">{n.targets.length ? n.targets.slice(0, 2).map(targetLabel).join('; ') + (n.targets.length > 2 ? ` +${n.targets.length - 2}` : '') : '—'}</td>
                      <td className="px-4 py-3 text-xs whitespace-nowrap text-slate-600">
                        {n.published_at ? formatDateTime(n.published_at) : n.publish_at ? `${n.status === 'scheduled' ? 'Scheduled ' : ''}${formatDateTime(n.publish_at)}` : '—'}
                        {n.expires_at && <span className="block text-slate-400">until {formatDate(n.expires_at)}</span>}
                        {n.created_by && <span className="block text-slate-400">by {n.created_by.name}</span>}
                      </td>
                      <td className="px-4 py-3 text-right tabular-nums">{['published', 'archived'].includes(n.status) ? <>{n.recipient_count}<span className="block text-xs text-slate-400">{n.read_count} read</span></> : '—'}</td>
                      <td className="px-4 py-3 sm:pr-6"><NoticeStatusBadge status={n.status} expired={n.expired} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {s.meta && <Pagination page={s.meta.page} pageSize={s.meta.page_size} total={s.meta.total} totalPages={s.meta.total_pages} onPageChange={(p) => setF({ ...f, page: p })} />}
          </>
        )}
      </Card>
    </div>
  )
}
