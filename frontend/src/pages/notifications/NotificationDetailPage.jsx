import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, ArrowRight, Mail } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { notificationsApi } from '../../api/services'
import { PriorityBadge } from '../../components/notices/NoticeParts'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Card, ErrorState, Skeleton } from '../../components/ui/Display'
import { useAuth } from '../../hooks/useAuth'
import { inboxChanged, notificationLink, NOTIFICATION_TYPE_LABEL } from '../../lib/notices'
import { formatDateTime } from '../../lib/utils'

/** One of the signed-in user's notifications (opening it marks it read). */
export default function NotificationDetailPage() {
  const { id } = useParams()
  const { user } = useAuth()
  const [state, setState] = useState({ loading: true, error: null, n: null })
  useEffect(() => {
    notificationsApi.get(id)
      .then(async (n) => {
        if (!n.is_read) {
          n = await notificationsApi.markRead(n.id).catch(() => n)
          inboxChanged()
        }
        setState({ loading: false, error: null, n })
      })
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), n: null }))
  }, [id])
  if (state.error) return <Card><ErrorState title="Notification not available" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-64" />
  const n = state.n
  const target = notificationLink(n, user.role)
  const markUnread = async () => {
    const u = await notificationsApi.markUnread(n.id)
    inboxChanged()
    setState({ loading: false, error: null, n: u })
  }
  return (
    <div className="mx-auto max-w-2xl space-y-6 animate-fade-in">
      <Link to="/notifications" className={buttonClasses('ghost', 'sm')}><ArrowLeft className="size-4" aria-hidden="true" /> Notifications</Link>
      <Card className="space-y-4 p-6" data-testid="notification-detail">
        <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
          <span className="font-medium text-slate-700">{NOTIFICATION_TYPE_LABEL[n.type]}</span>·<span>{formatDateTime(n.created_at)}</span>
          <PriorityBadge priority={n.priority} />
        </div>
        <h1 className="text-xl font-semibold text-slate-900">{n.title}</h1>
        <p className="text-sm whitespace-pre-line text-slate-700">{n.message}</p>
        <div className="flex flex-wrap gap-2 border-t border-slate-100 pt-4">
          {target !== `/notifications/${n.id}` && <Link to={target} className={buttonClasses('primary')}>{n.type === 'notice' ? 'Read the notice' : 'Open'} <ArrowRight className="size-4" aria-hidden="true" /></Link>}
          {n.is_read && <Button variant="secondary" icon={Mail} onClick={markUnread}>Mark as unread</Button>}
        </div>
      </Card>
    </div>
  )
}
