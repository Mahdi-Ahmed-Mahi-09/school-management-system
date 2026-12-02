import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ScrollText, Search } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../../api/client'
import { systemApi } from '../../../api/services'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../../components/ui/Display'
import { Input, Select } from '../../../components/ui/Field'
import { Modal } from '../../../components/ui/Modal'
import { Pagination } from '../../../components/ui/Pagination'
import { SearchInput } from '../../../components/ui/Table'
import { displaySetting } from '../../../lib/display'
import { humanize } from '../../../lib/reports'
import { formatDateTime } from '../../../lib/utils'

function MetaValue({ value }) {
  if (value == null) return <span className="text-slate-400">—</span>
  if (typeof value === 'object') return <code className="text-xs break-all">{JSON.stringify(value)}</code>
  return <span className="break-all">{String(value)}</span>
}

function EntryDialog({ id, onClose }) {
  const [s, setS] = useState({ loading: true, error: null, entry: null })
  useEffect(() => {
    if (!id) return
    systemApi.auditLog(id).then((entry) => setS({ loading: false, error: null, entry })).catch((err) => setS({ loading: false, error: getErrorMessage(err), entry: null }))
  }, [id])
  const e = s.entry
  return (
    <Modal open={Boolean(id)} onClose={onClose} title="Activity details" icon={ScrollText} size="md">
      {s.error ? <p className="text-sm text-rose-600">{s.error}</p> : s.loading ? <Skeleton className="h-32" /> : (
        <dl className="space-y-3 text-sm" data-testid="audit-detail">
          <div><dt className="text-xs text-slate-500">What happened</dt><dd className="text-slate-900">{e.summary}</dd></div>
          <div className="grid grid-cols-2 gap-3">
            <div><dt className="text-xs text-slate-500">When</dt><dd>{formatDateTime(e.created_at)}</dd></div>
            <div><dt className="text-xs text-slate-500">Who</dt><dd>{e.actor ? `${e.actor.name} (@${e.actor.username}, ${e.actor.role})` : 'System'}</dd></div>
            <div><dt className="text-xs text-slate-500">Module</dt><dd>{humanize(e.module)}</dd></div>
            <div><dt className="text-xs text-slate-500">Action</dt><dd className="font-mono text-xs">{e.action}</dd></div>
          </div>
          {e.entity_id && <div><dt className="text-xs text-slate-500">Record</dt><dd className="font-mono text-xs">{e.entity_id}</dd></div>}
          {e.metadata && Object.keys(e.metadata).length > 0 && (
            <div>
              <dt className="mb-1 text-xs text-slate-500">Details</dt>
              <dd className="divide-y divide-slate-100 rounded-lg border border-slate-200">
                {Object.entries(e.metadata).map(([k, v]) => (
                  <div key={k} className="flex gap-3 px-3 py-1.5"><span className="w-36 shrink-0 text-xs text-slate-500">{humanize(k)}</span><MetaValue value={v} /></div>
                ))}
              </dd>
            </div>
          )}
        </dl>
      )}
    </Modal>
  )
}

/** The audit trail: every recorded administrative action, read-only. */
export default function AuditLogsPage() {
  const [sp, setSp] = useSearchParams()
  const [options, setOptions] = useState({ modules: [], actions: [], actors: [] })
  const [q, setQ] = useState(sp.get('search') ?? '')
  const [open, setOpen] = useState(null)
  const [s, setS] = useState({ loading: true, error: null, errors: {}, list: [], meta: null })
  const f = useMemo(() => Object.fromEntries(sp.entries()), [sp])
  const setF = (patch) => setSp(Object.fromEntries(Object.entries({ ...f, ...patch, page: patch.page ?? '' }).filter(([, v]) => v !== '' && v != null)))

  useEffect(() => { systemApi.auditOptions().then(setOptions).catch(() => {}) }, [])
  useEffect(() => {
    const t = setTimeout(() => q.trim() !== (f.search ?? '') && setF({ search: q.trim() }), 300)
    return () => clearTimeout(t)
  })
  useEffect(() => {
    const c = new AbortController()
    setS((x) => ({ ...x, loading: true, error: null }))
    systemApi.auditLogs({ ...f, page_size: f.page_size ?? displaySetting('general.page_size') }, { signal: c.signal })
      .then((r) => setS({ loading: false, error: null, errors: {}, list: r.entries, meta: r.meta }))
      .catch((err) => !c.signal.aborted && setS({ loading: false, error: getErrorMessage(err), errors: getFieldErrors(err), list: [], meta: null }))
    return () => c.abort()
  }, [f])

  const actions = options.actions.filter((a) => !f.module || a.startsWith(f.module + '.') || a.split('.')[0] === f.module)
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Audit log" description="Administrative actions recorded by every module. Entries can't be edited or deleted; passwords, tokens and similar values are never shown." />
      <Card>
        <div className="space-y-3 border-b border-slate-100 p-4 sm:px-6">
          <SearchInput value={q} onChange={setQ} placeholder="Search descriptions" label="Search activity" icon={Search} />
          <div className="grid grid-cols-2 gap-3 md:grid-cols-5">
            <Select label="Module" value={f.module ?? ''} onChange={(e) => setF({ module: e.target.value, action: '' })} data-testid="audit-module">
              <option value="">All</option>{options.modules.map((m) => <option key={m} value={m}>{humanize(m)}</option>)}
            </Select>
            <Select label="Action" value={f.action ?? ''} onChange={(e) => setF({ action: e.target.value })} data-testid="audit-action">
              <option value="">All</option>{actions.map((a) => <option key={a} value={a}>{a}</option>)}
            </Select>
            <Select label="User" value={f.actor_id ?? ''} onChange={(e) => setF({ actor_id: e.target.value })}>
              <option value="">Anyone</option>{options.actors.map((a) => <option key={a.id} value={a.id}>{a.name} ({a.role})</option>)}
            </Select>
            <Input label="From" type="date" value={f.from ?? ''} onChange={(e) => setF({ from: e.target.value })} error={s.errors.from} />
            <Input label="To" type="date" value={f.to ?? ''} onChange={(e) => setF({ to: e.target.value })} error={s.errors.to} />
          </div>
        </div>
        {s.error ? <ErrorState title="Couldn't load the audit log" message={s.error} /> : s.loading && !s.list.length ? <div className="p-6"><Skeleton className="h-48" /></div> : s.list.length === 0 ? (
          <EmptyState icon={ScrollText} title="No activity matches" className="py-12" />
        ) : (
          <>
            <div className="overflow-x-auto">
              <table className="min-w-full text-sm" data-testid="audit-table">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr><th className="px-4 py-2.5 sm:pl-6">When</th><th className="px-4 py-2.5">Who</th><th className="px-4 py-2.5">Module</th><th className="px-4 py-2.5">What happened</th></tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {s.list.map((e) => (
                    <tr key={e.id} className="cursor-pointer hover:bg-slate-50" onClick={() => setOpen(e.id)} data-testid="audit-row">
                      <td className="px-4 py-2.5 whitespace-nowrap text-slate-600 sm:pl-6">{formatDateTime(e.created_at)}</td>
                      <td className="px-4 py-2.5 whitespace-nowrap">{e.actor ? e.actor.name : <span className="text-slate-400">System</span>}</td>
                      <td className="px-4 py-2.5 whitespace-nowrap text-slate-600">{humanize(e.module)}</td>
                      <td className="max-w-md px-4 py-2.5"><button type="button" className="text-left text-slate-900 hover:underline" onClick={(ev) => { ev.stopPropagation(); setOpen(e.id) }}>{e.summary}</button></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {s.meta && <Pagination page={s.meta.page} pageSize={s.meta.page_size} total={s.meta.total} totalPages={s.meta.total_pages} onPageChange={(p) => setF({ page: String(p) })} />}
          </>
        )}
      </Card>
      {open && <EntryDialog key={open} id={open} onClose={() => setOpen(null)} />}
    </div>
  )
}
