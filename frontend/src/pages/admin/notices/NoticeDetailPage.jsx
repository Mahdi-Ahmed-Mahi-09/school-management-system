import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { Archive, ArrowLeft, Ban, CalendarClock, Eye, Pencil, Search, Send, Trash2, Users } from 'lucide-react'
import { getErrorMessage } from '../../../api/client'
import { noticesApi } from '../../../api/services'
import { ReasonDialog } from '../../../components/finance/FinanceParts'
import { NoticeBody, NoticeStatusBadge, PriorityBadge } from '../../../components/notices/NoticeParts'
import { Button } from '../../../components/ui/Button'
import { buttonClasses } from '../../../components/ui/buttonStyles'
import { Alert, Badge, Card, CardHeader, EmptyState, ErrorState, Skeleton } from '../../../components/ui/Display'
import { Checkbox, Input, Select } from '../../../components/ui/Field'
import { ConfirmDialog, Modal } from '../../../components/ui/Modal'
import { Pagination } from '../../../components/ui/Pagination'
import { SearchInput } from '../../../components/ui/Table'
import { useToast } from '../../../components/ui/Toast'
import { fromLocalInput, ROLE_PLURAL, targetLabel, toLocalInput } from '../../../lib/notices'
import { cn, formatDateTime, formatRelative } from '../../../lib/utils'

function Stat({ label, value, tone, testId }) {
  return (
    <div className="rounded-lg bg-slate-50 px-4 py-3 ring-1 ring-slate-200/70" data-testid={testId}>
      <dt className="text-xs text-slate-500">{label}</dt>
      <dd className={cn('mt-0.5 text-xl font-semibold tabular-nums text-slate-900', tone)}>{value}</dd>
    </div>
  )
}

const roleCounts = (byRole) => Object.entries(byRole ?? {}).filter(([, n]) => n > 0).map(([r, n]) => `${n} ${n === 1 ? (r === 'admin' ? 'administrator' : r) : ROLE_PLURAL[r] ?? r}`).join(' · ') || 'nobody'

/** Publish now or schedule, after showing the server's recipient count. */
function PublishDialog({ notice, open, onClose, onDone }) {
  const toast = useToast()
  const [preview, setPreview] = useState({ loading: true, error: null, a: null })
  const [mode, setMode] = useState('now')
  const [at, setAt] = useState('')
  const [confirmed, setConfirmed] = useState(false)
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (!open) return
    const future = notice.publish_at && new Date(notice.publish_at) > new Date()
    setMode(future ? 'schedule' : 'now')
    setAt(future ? toLocalInput(notice.publish_at) : '')
    setConfirmed(false)
    setPreview({ loading: true, error: null, a: null })
    noticesApi.previewAudience(notice.id).then((p) => setPreview({ loading: false, error: null, a: p.audience })).catch((err) => setPreview({ loading: false, error: getErrorMessage(err), a: null }))
  }, [open, notice])
  const submit = async () => {
    setBusy(true)
    try {
      const r = await noticesApi.publish(notice.id, { version: notice.version, publish_at: mode === 'schedule' ? fromLocalInput(at) : '' })
      toast.success(r.scheduled ? 'Notice scheduled' : 'Notice published', r.scheduled ? `It will be published on ${formatDateTime(r.notice.publish_at)}.` : `Delivered in-app to ${r.delivered} account${r.delivered === 1 ? '' : 's'}.`)
      onDone()
    } catch (err) {
      toast.error("Couldn't publish", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  const total = preview.a?.total ?? 0
  return (
    <Modal open={open} onClose={() => !busy && onClose()} title="Publish notice" icon={Send} size="md"
      description="The notice is delivered as an in-app notification to every account the audience rules reach. Nothing is sent by email or SMS."
      footer={<><Button variant="secondary" onClick={onClose} disabled={busy}>Cancel</Button>
        <Button icon={mode === 'schedule' ? CalendarClock : Send} loading={busy} disabled={!confirmed || !total || (mode === 'schedule' && !at)} onClick={submit}>
          {mode === 'schedule' ? 'Schedule' : 'Publish now'}</Button></>}>
      <div className="space-y-4">
        <div className="rounded-lg bg-slate-50 p-4 ring-1 ring-slate-200/70" data-testid="audience-preview">
          {preview.loading ? <Skeleton className="h-10" /> : preview.error ? <p className="text-sm text-rose-600">{preview.error}</p> : (
            <>
              <p className="text-sm text-slate-500">Recipients now (calculated by the server)</p>
              <p className="text-3xl font-semibold text-slate-900 tabular-nums" data-testid="preview-total">{total}</p>
              <p className="text-sm text-slate-600">{roleCounts(preview.a.by_role)}</p>
            </>
          )}
        </div>
        {!preview.loading && !preview.error && total === 0 && <Alert tone="warning">These rules reach no active account. Edit the audience first.</Alert>}
        <fieldset className="space-y-2 text-sm">
          <label className="flex items-center gap-2"><input type="radio" name="mode" checked={mode === 'now'} onChange={() => setMode('now')} /> Publish now</label>
          <label className="flex items-center gap-2"><input type="radio" name="mode" checked={mode === 'schedule'} onChange={() => setMode('schedule')} /> Schedule for later</label>
        </fieldset>
        {mode === 'schedule' && <Input label="Publish at" type="datetime-local" value={at} onChange={(e) => setAt(e.target.value)} hint="Recipients are resolved when it is published." />}
        <Checkbox label="I've checked the notice and its audience" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} data-testid="publish-confirm" />
      </div>
    </Modal>
  )
}

function Recipients({ noticeId }) {
  const [f, setF] = useState({ read: '', role: '', q: '', page: 1 })
  const [search, setSearch] = useState('')
  const [s, setS] = useState({ loading: true, error: null, list: [], meta: null })
  useEffect(() => {
    const t = setTimeout(() => setSearch(f.q.trim()), 250)
    return () => clearTimeout(t)
  }, [f.q])
  const params = useMemo(() => ({ read: f.read || undefined, role: f.role || undefined, search: search || undefined, page: f.page, page_size: 15 }), [f.read, f.role, f.page, search])
  useEffect(() => {
    noticesApi.recipients(noticeId, params).then((r) => setS({ loading: false, error: null, list: r.recipients, meta: r.meta })).catch((err) => setS({ loading: false, error: getErrorMessage(err), list: [], meta: null }))
  }, [noticeId, params])
  return (
    <Card>
      <CardHeader title="Recipients" description="Accounts the notice was delivered to in-app, with read status. Contact details are not shown." />
      <div className="flex flex-col gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-end sm:px-6">
        <SearchInput value={f.q} onChange={(q) => setF({ ...f, q, page: 1 })} placeholder="Search by name or username" label="Search recipients" icon={Search} />
        <Select label="Read" value={f.read} onChange={(e) => setF({ ...f, read: e.target.value, page: 1 })} className="sm:w-36"><option value="">All</option><option value="read">Read</option><option value="unread">Unread</option></Select>
        <Select label="Role" value={f.role} onChange={(e) => setF({ ...f, role: e.target.value, page: 1 })} className="sm:w-40"><option value="">All roles</option>{Object.keys(ROLE_PLURAL).map((r) => <option key={r} value={r}>{r}</option>)}</Select>
      </div>
      {s.error ? <ErrorState title="Couldn't load recipients" message={s.error} /> : s.loading ? <div className="p-6"><Skeleton className="h-24" /></div> : s.list.length === 0 ? <EmptyState icon={Users} title="No recipients match" className="py-8" /> : (
        <>
          <ul className="divide-y divide-slate-100" data-testid="recipients">
            {s.list.map((r) => (
              <li key={r.user_id} className="flex items-center justify-between gap-3 px-5 py-2.5 text-sm sm:px-6" data-testid="recipient">
                <span className="min-w-0"><span className="font-medium text-slate-900">{r.full_name}</span> <span className="text-xs text-slate-500">@{r.username} · {r.role}</span></span>
                {r.is_read ? <span className="shrink-0 text-xs text-emerald-700">Read {formatRelative(r.read_at)}</span> : <Badge className="bg-slate-100 text-slate-600 ring-slate-500/15">Unread</Badge>}
              </li>
            ))}
          </ul>
          {s.meta && <Pagination page={s.meta.page} pageSize={s.meta.page_size} total={s.meta.total} totalPages={s.meta.total_pages} onPageChange={(p) => setF({ ...f, page: p })} />}
        </>
      )}
    </Card>
  )
}

/** One notice for administrators: content, audience, lifecycle actions and delivery. */
export default function NoticeDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const toast = useToast()
  const [state, setState] = useState({ loading: true, error: null, n: null })
  const [delivery, setDelivery] = useState(null)
  const [history, setHistory] = useState([])
  const [audience, setAudience] = useState(null)
  const [dialog, setDialog] = useState(null)
  const load = useCallback(() => {
    noticesApi.get(id).then((n) => {
      setState({ loading: false, error: null, n })
      if (['published', 'archived'].includes(n.status)) noticesApi.delivery(id).then(setDelivery).catch(() => {})
      noticesApi.history(id).then(setHistory).catch(() => {})
    }).catch((err) => setState({ loading: false, error: getErrorMessage(err), n: null }))
  }, [id])
  useEffect(load, [load])
  if (state.error) return <Card><ErrorState title="Notice not found" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const n = state.n
  const draft = n.status === 'draft'
  const delivered = ['published', 'archived'].includes(n.status)
  const done = () => { setDialog(null); load() }
  const act = async (fn, message, after = done) => {
    try {
      await fn()
      toast.success(message)
      after()
    } catch (err) {
      setDialog(null)
      toast.error('Action failed', getErrorMessage(err))
    }
  }
  const previewNow = () => noticesApi.previewAudience(id).then((p) => setAudience(p.audience)).catch((err) => toast.error("Couldn't preview", getErrorMessage(err)))

  return (
    <div className="space-y-6 animate-fade-in">
      <Link to="/admin/notices" className={buttonClasses('ghost', 'sm')}><ArrowLeft className="size-4" aria-hidden="true" /> Notices</Link>
      <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2"><NoticeStatusBadge status={n.status} expired={n.expired} /><PriorityBadge priority={n.priority} /><span className="text-sm text-slate-500">{n.category.name}</span></div>
          <h1 className="mt-2 text-2xl font-semibold tracking-tight text-slate-900" data-testid="notice-title">{n.title}</h1>
          <p className="mt-1 text-sm text-slate-500">
            {n.status === 'scheduled' ? `Scheduled for ${formatDateTime(n.publish_at)}` : n.published_at ? `Published ${formatDateTime(n.published_at)}${n.published_by ? ` by ${n.published_by.name}` : ''}` : `Created ${formatDateTime(n.created_at)}${n.created_by ? ` by ${n.created_by.name}` : ''}`}
            {n.expires_at ? ` · expires ${formatDateTime(n.expires_at)}` : ''}
          </p>
        </div>
        <div className="flex flex-wrap gap-2" data-testid="notice-actions">
          {draft && <Link to={`/admin/notices/${id}/edit`} className={buttonClasses('secondary')}><Pencil className="size-4" aria-hidden="true" /> Edit</Link>}
          {draft && <Button variant="secondary" icon={Eye} onClick={previewNow}>Preview audience</Button>}
          {draft && <Button icon={Send} onClick={() => setDialog('publish')}>Publish…</Button>}
          {draft && <Button variant="ghost" icon={Trash2} onClick={() => setDialog('delete')}>Delete</Button>}
          {n.status === 'scheduled' && <Button variant="secondary" icon={Ban} onClick={() => setDialog('cancel')}>Cancel schedule</Button>}
          {n.status === 'published' && <Button variant="secondary" icon={Archive} onClick={() => setDialog('archive')}>Archive</Button>}
        </div>
      </div>
      {n.status === 'cancelled' && <Alert tone="danger">Cancelled {formatDateTime(n.cancelled_at)}: {n.cancel_reason}. It was never delivered.</Alert>}
      {audience && draft && (
        <Alert tone="info" title={`${audience.total} recipient${audience.total === 1 ? '' : 's'} right now`}>{roleCounts(audience.by_role)} — calculated by the server from the audience rules.</Alert>
      )}
      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="p-6 lg:col-span-2"><NoticeBody body={n.body} /></Card>
        <Card>
          <CardHeader title="Audience" />
          <ul className="space-y-2 px-5 pb-5 text-sm text-slate-700 sm:px-6" data-testid="notice-targets">
            {n.targets.length === 0 ? <li className="text-slate-500">No audience rules yet.</li> : n.targets.map((t) => <li key={t.id} className="rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200/70">{targetLabel(t)}</li>)}
          </ul>
        </Card>
      </div>
      {delivered && delivery && (
        <Card>
          <CardHeader title="Delivery" description="In-app delivery: each account gets the notice once in its inbox." />
          <dl className="grid grid-cols-2 gap-3 p-5 sm:grid-cols-4 sm:p-6" data-testid="delivery-summary">
            <Stat label="Eligible recipients" value={delivery.eligible} />
            <Stat label="Notifications created" value={delivery.notifications_created} />
            <Stat label="Read" value={delivery.read} tone="text-emerald-700" testId="delivery-read" />
            <Stat label="Unread" value={delivery.unread} tone="text-amber-700" testId="delivery-unread" />
          </dl>
          <p className="px-5 pb-5 text-xs text-slate-500 sm:px-6">By role: {roleCounts(delivery.by_role)}</p>
        </Card>
      )}
      {delivered && <Recipients noticeId={id} />}
      <Card>
        <CardHeader title="History" />
        {history.length === 0 ? <p className="px-6 pb-5 text-sm text-slate-500">No history yet.</p> : (
          <ul className="divide-y divide-slate-100" data-testid="notice-history">
            {history.map((h) => <li key={h.id} className="px-5 py-2.5 text-sm sm:px-6"><span className="text-slate-800">{h.summary}</span><span className="block text-xs text-slate-400">{h.actor?.name ?? 'System (scheduled)'} · {formatDateTime(h.created_at)}</span></li>)}
          </ul>
        )}
      </Card>
      <PublishDialog notice={n} open={dialog === 'publish'} onClose={() => setDialog(null)} onDone={done} />
      <ReasonDialog open={dialog === 'cancel'} onClose={() => setDialog(null)} title="Cancel this scheduled notice?" confirmLabel="Cancel schedule"
        description="It will not be published or delivered. The cancellation is kept in its history."
        onConfirm={async (reason) => { await noticesApi.cancel(id, reason); toast.success('Schedule cancelled'); done() }} />
      <ConfirmDialog open={dialog === 'archive'} onClose={() => setDialog(null)} title="Archive this notice?" confirmLabel="Archive" tone="brand" icon={Archive}
        description="It leaves every notice board. Recipients keep it in their history and inbox; read status is preserved."
        onConfirm={() => act(() => noticesApi.archive(id), 'Notice archived')} />
      <ConfirmDialog open={dialog === 'delete'} onClose={() => setDialog(null)} title="Delete this draft?" confirmLabel="Delete" tone="danger"
        description="The draft was never published, so nobody has received it."
        onConfirm={() => act(() => noticesApi.remove(id), 'Draft deleted', () => navigate('/admin/notices'))} />
    </div>
  )
}
