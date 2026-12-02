import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { notificationsApi, userNoticesApi } from '../../api/services'
import { NoticeBody, NoticeStatusBadge, PriorityBadge } from '../../components/notices/NoticeParts'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, ErrorState, Skeleton } from '../../components/ui/Display'
import { inboxChanged } from '../../lib/notices'
import { formatDate, formatDateTime } from '../../lib/utils'

/** A notice delivered to the signed-in account (opening it marks it read). */
export default function NoticeViewPage() {
  const { id } = useParams()
  const [state, setState] = useState({ loading: true, error: null, n: null })
  useEffect(() => {
    userNoticesApi.get(id)
      .then((n) => {
        setState({ loading: false, error: null, n })
        if (!n.is_read) notificationsApi.markRead(n.notification_id).then(inboxChanged).catch(() => {})
      })
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), n: null }))
  }, [id])
  if (state.error) return <Card><ErrorState title="Notice not available" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-80" />
  const n = state.n
  return (
    <div className="mx-auto max-w-3xl space-y-6 animate-fade-in">
      <div className="flex items-center justify-between gap-3 print:hidden">
        <Link to="/notices" className={buttonClasses('ghost', 'sm')}><ArrowLeft className="size-4" aria-hidden="true" /> Notices</Link>
        <Button variant="secondary" icon={Printer} onClick={() => window.print()}>Print</Button>
      </div>
      {(n.status === 'archived' || n.expired) && <Alert tone="info" className="print:hidden">This notice is {n.status === 'archived' ? 'archived' : 'no longer current (it has expired)'}. It is kept here for your records.</Alert>}
      <Card className="space-y-5 p-6 sm:p-8 print:border-0 print:shadow-none" data-testid="notice-view">
        <div className="flex flex-wrap items-center gap-2 text-sm text-slate-500">
          <span className="font-medium text-brand-700">{n.category.name}</span>
          {n.priority !== 'normal' && <PriorityBadge priority={n.priority} />}
          {(n.status !== 'published' || n.expired) && <NoticeStatusBadge status={n.status} expired={n.expired} />}
        </div>
        <h1 className="text-2xl font-semibold tracking-tight text-slate-900">{n.title}</h1>
        <p className="text-xs text-slate-500">Published {formatDateTime(n.published_at)}{n.expires_at ? ` · valid until ${formatDate(n.expires_at)}` : ''}</p>
        <NoticeBody body={n.body} />
      </Card>
    </div>
  )
}
