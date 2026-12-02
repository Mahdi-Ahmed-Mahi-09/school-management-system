import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { Bell, CheckCheck } from 'lucide-react'
import { notificationsApi } from '../../api/services'
import { useAuth } from '../../hooks/useAuth'
import { displaySetting } from '../../lib/display'
import { inboxChanged, notificationLink, NOTIFICATIONS_CHANGED, NOTIFICATION_TYPE_LABEL } from '../../lib/notices'
import { cn, formatRelative } from '../../lib/utils'
import { Spinner } from '../ui/Spinner'


/**
 * The header bell: unread count from the server and the latest notifications.
 * The count refreshes on navigation, when the tab regains focus, every minute
 * while the tab is visible, and whenever the inbox changes — no aggressive
 * polling and no external service.
 */
export function NotificationBell({ align = 'start' }) {
  const { user } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [unread, setUnread] = useState(0)
  const [open, setOpen] = useState(false)
  const [items, setItems] = useState({ loading: false, list: [] })
  const ref = useRef(null)

  const refresh = useCallback(() => {
    notificationsApi.unreadCount().then(setUnread).catch(() => {})
  }, [])
  useEffect(refresh, [refresh, location.pathname])
  useEffect(() => {
    const onFocus = () => document.visibilityState === 'visible' && refresh()
    // Settings → Notifications: how often an open page refreshes the count.
    const t = setInterval(onFocus, Number(displaySetting('notifications.refresh_seconds')) * 1000 || 60_000)
    window.addEventListener('focus', onFocus)
    window.addEventListener(NOTIFICATIONS_CHANGED, refresh)
    return () => {
      clearInterval(t)
      window.removeEventListener('focus', onFocus)
      window.removeEventListener(NOTIFICATIONS_CHANGED, refresh)
    }
  }, [refresh])

  const load = () => {
    setItems((s) => ({ ...s, loading: true }))
    notificationsApi.list({ page_size: 6 })
      .then(({ notifications, unread: u }) => {
        setItems({ loading: false, list: notifications })
        setUnread(u)
      })
      .catch(() => setItems({ loading: false, list: [] }))
  }
  const toggle = () => {
    if (!open) load()
    setOpen(!open)
  }
  useEffect(() => {
    if (!open) return
    const onDoc = (e) => ref.current && !ref.current.contains(e.target) && setOpen(false)
    const onKey = (e) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('mousedown', onDoc)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDoc)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])
  useEffect(() => setOpen(false), [location.pathname])

  const openItem = async (n) => {
    if (!n.is_read) await notificationsApi.markRead(n.id).catch(() => {})
    inboxChanged()
    setOpen(false)
    navigate(notificationLink(n, user.role))
  }
  const markAll = async () => {
    await notificationsApi.markAllRead().catch(() => {})
    inboxChanged()
    load()
  }

  return (
    <div className="relative" ref={ref}>
      <button type="button" onClick={toggle} aria-haspopup="dialog" aria-expanded={open}
        aria-label={unread ? `Notifications, ${unread} unread` : 'Notifications'}
        className="relative flex size-9 items-center justify-center rounded-lg text-slate-600 hover:bg-slate-100 focus-visible:ring-2 focus-visible:ring-brand-500/40" data-testid="notification-bell">
        <Bell className="size-5" aria-hidden="true" />
        {unread > 0 && displaySetting('notifications.show_badge') !== false && (
          <span className="absolute -top-0.5 -right-0.5 flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-rose-600 px-1 text-[10px] font-semibold text-white ring-2 ring-white tabular-nums" data-testid="unread-badge">
            {unread > 99 ? '99+' : unread}
          </span>
        )}
      </button>
      {open && (
        <div role="dialog" aria-label="Recent notifications"
          className={cn('absolute z-50 mt-2 w-[min(22rem,calc(100vw-2rem))] overflow-hidden rounded-xl border border-slate-200 bg-white shadow-overlay animate-fade-in', align === 'end' ? 'right-0' : 'left-0')}
          data-testid="notification-dropdown">
          <div className="flex items-center justify-between border-b border-slate-100 px-4 py-3">
            <p className="text-sm font-semibold text-slate-900">Notifications{unread ? <span className="ml-1.5 text-xs font-medium text-slate-500">{unread} unread</span> : null}</p>
            {unread > 0 && (
              <button type="button" onClick={markAll} className="inline-flex items-center gap-1 text-xs font-medium text-brand-700 hover:underline">
                <CheckCheck className="size-3.5" aria-hidden="true" /> Mark all read
              </button>
            )}
          </div>
          {items.loading && !items.list.length ? (
            <div className="flex justify-center p-6"><Spinner className="size-5 text-brand-600" /></div>
          ) : items.list.length === 0 ? (
            <p className="px-4 py-8 text-center text-sm text-slate-500">You're all caught up.</p>
          ) : (
            <ul className="max-h-96 divide-y divide-slate-100 overflow-y-auto">
              {items.list.map((n) => (
                <li key={n.id}>
                  <button type="button" onClick={() => openItem(n)} className={cn('flex w-full gap-3 px-4 py-3 text-left hover:bg-slate-50', !n.is_read && 'bg-brand-50/40')} data-testid="bell-item">
                    <span className={cn('mt-1.5 size-2 shrink-0 rounded-full', n.is_read ? 'bg-transparent' : n.priority === 'urgent' ? 'bg-rose-500' : 'bg-brand-500')} aria-hidden="true" />
                    <span className="min-w-0 flex-1">
                      <span className={cn('block truncate text-sm', n.is_read ? 'text-slate-700' : 'font-semibold text-slate-900')}>{n.title}</span>
                      <span className="line-clamp-2 text-xs text-slate-500">{n.message}</span>
                      <span className="mt-0.5 block text-[11px] text-slate-400">{NOTIFICATION_TYPE_LABEL[n.type]} · {formatRelative(n.created_at)}</span>
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )}
          <Link to="/notifications" className="block border-t border-slate-100 px-4 py-2.5 text-center text-sm font-medium text-brand-700 hover:bg-slate-50">View all notifications</Link>
        </div>
      )}
    </div>
  )
}
