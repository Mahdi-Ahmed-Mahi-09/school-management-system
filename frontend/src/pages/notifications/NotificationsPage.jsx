import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Bell, CheckCheck, Mail, MailOpen } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { notificationsApi } from '../../api/services'
import { PriorityBadge } from '../../components/notices/NoticeParts'
import { Button } from '../../components/ui/Button'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { Pagination } from '../../components/ui/Pagination'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { inboxChanged, notificationLink, NOTIFICATION_TYPES, NOTIFICATION_TYPE_LABEL, NOTIFICATIONS_CHANGED } from '../../lib/notices'
import { cn, formatDateTime } from '../../lib/utils'

const TABS = [['all', 'All'], ['unread', 'Unread'], ['read', 'Read']]

/** The signed-in user's own in-app notifications. */
export default function NotificationsPage() {
  const { user } = useAuth()
  const toast = useToast()
  const navigate = useNavigate()
  const [f, setF] = useState({ status: 'all', type: '', from: '', to: '', page: 1 })
  const [s, setS] = useState({ loading: true, error: null, list: [], meta: null, unread: 0 })
  const params = useMemo(() => ({ status: f.status, type: f.type || undefined, from: f.from || undefined, to: f.to || undefined, page: f.page, page_size: 15 }), [f])
  const load = useCallback(() => {
    notificationsApi.list(params)
      .then((r) => setS({ loading: false, error: null, list: r.notifications, meta: r.meta, unread: r.unread }))
      .catch((err) => setS((x) => ({ ...x, loading: false, error: getErrorMessage(err) })))
  }, [params])
  useEffect(load, [load])
  useEffect(() => {
    window.addEventListener(NOTIFICATIONS_CHANGED, load)
    return () => window.removeEventListener(NOTIFICATIONS_CHANGED, load)
  }, [load])
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value, page: 1 })

  const toggle = async (n) => {
    try {
      await (n.is_read ? notificationsApi.markUnread(n.id) : notificationsApi.markRead(n.id))
      inboxChanged()
    } catch (err) {
      toast.error("Couldn't update the notification", getErrorMessage(err))
    }
  }
  const open = async (n) => {
    if (!n.is_read) await notificationsApi.markRead(n.id).catch(() => {})
    inboxChanged()
    navigate(notificationLink(n, user.role))
  }
  const markAll = async () => {
    const r = await notificationsApi.markAllRead().catch((err) => toast.error("Couldn't mark all read", getErrorMessage(err)))
    if (r) toast.success('All caught up', `${r.marked} notification${r.marked === 1 ? '' : 's'} marked read.`)
    inboxChanged()
  }

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Notifications" description="Your in-app notifications: school notices and updates about examinations, results, routines and fees."
        actions={s.unread > 0 && <Button variant="secondary" icon={CheckCheck} onClick={markAll}>Mark all as read</Button>} />
      <Card>
        <div className="flex flex-col gap-3 border-b border-slate-100 p-4 sm:px-6 lg:flex-row lg:items-end lg:justify-between">
          <div className="flex gap-1 rounded-lg bg-slate-100 p-1" role="tablist" aria-label="Read status">
            {TABS.map(([k, label]) => (
              <button key={k} type="button" role="tab" aria-selected={f.status === k} onClick={() => setF({ ...f, status: k, page: 1 })}
                className={cn('rounded-md px-3 py-1.5 text-sm font-medium', f.status === k ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700')}>
                {label}{k === 'unread' && s.unread > 0 ? ` (${s.unread})` : ''}
              </button>
            ))}
          </div>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <Select label="Type" value={f.type} onChange={set('type')}><option value="">All types</option>{NOTIFICATION_TYPES.map((t) => <option key={t} value={t}>{NOTIFICATION_TYPE_LABEL[t]}</option>)}</Select>
            <Input label="From" type="date" value={f.from} onChange={set('from')} />
            <Input label="To" type="date" value={f.to} onChange={set('to')} />
          </div>
        </div>
        {s.error ? <ErrorState title="Couldn't load notifications" message={s.error} onRetry={load} /> : s.loading ? <div className="p-6"><Skeleton className="h-40" /></div> : s.list.length === 0 ? (
          <EmptyState icon={Bell} title={f.status === 'unread' ? 'No unread notifications' : 'No notifications yet'} description="Notices from the school and updates about your records will appear here." className="py-12" />
        ) : (
          <>
            <ul className="divide-y divide-slate-100" data-testid="inbox">
              {s.list.map((n) => (
                <li key={n.id} className={cn('flex items-start gap-3 px-5 py-3.5 sm:px-6', !n.is_read && 'bg-brand-50/40')} data-testid="inbox-item" data-read={n.is_read}>
                  <span className={cn('mt-2 size-2 shrink-0 rounded-full', n.is_read ? 'bg-slate-200' : n.priority === 'urgent' ? 'bg-rose-500' : 'bg-brand-500')} aria-label={n.is_read ? 'Read' : 'Unread'} />
                  <button type="button" onClick={() => open(n)} className="min-w-0 flex-1 text-left">
                    <span className={cn('block text-sm', n.is_read ? 'text-slate-700' : 'font-semibold text-slate-900')}>{n.title}</span>
                    <span className="mt-0.5 line-clamp-2 block text-[13px] text-slate-500">{n.message}</span>
                    <span className="mt-1 flex flex-wrap items-center gap-2 text-xs text-slate-400">
                      <span>{NOTIFICATION_TYPE_LABEL[n.type]}</span>·<span>{formatDateTime(n.created_at)}</span>
                      {n.priority !== 'normal' && <PriorityBadge priority={n.priority} />}
                    </span>
                  </button>
                  <span className="flex shrink-0 items-center gap-1">
                    <Link to={`/notifications/${n.id}`} className="hidden rounded-md px-2 py-1 text-xs font-medium text-slate-500 hover:bg-slate-100 sm:inline">Details</Link>
                    <Button size="icon" variant="ghost" onClick={() => toggle(n)} aria-label={n.is_read ? `Mark "${n.title}" as unread` : `Mark "${n.title}" as read`}>
                      {n.is_read ? <Mail className="size-4" /> : <MailOpen className="size-4" />}
                    </Button>
                  </span>
                </li>
              ))}
            </ul>
            {s.meta && <Pagination page={s.meta.page} pageSize={s.meta.page_size} total={s.meta.total} totalPages={s.meta.total_pages} onPageChange={(p) => setF({ ...f, page: p })} />}
          </>
        )}
      </Card>
    </div>
  )
}
