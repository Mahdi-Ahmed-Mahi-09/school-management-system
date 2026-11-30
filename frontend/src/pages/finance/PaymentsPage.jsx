import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Download, HandCoins, Search, SearchX, Undo2, X } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { financeApi } from '../../api/services'
import { Amount, MethodText, PaymentStatusBadge } from '../../components/finance/FinanceParts'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Badge, Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { Pagination } from '../../components/ui/Pagination'
import { SearchInput } from '../../components/ui/Table'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { useListParams } from '../../hooks/useListParams'
import { METHOD_META, PAYMENT_METHODS, PAYMENT_STATUS_META, downloadFinanceCsv } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'
import { cn, formatDate } from '../../lib/utils'

export default function PaymentsPage() {
  const { can } = useAuth()
  const toast = useToast()
  const { params, updateParams, searchInput, setSearchInput, clearSearch, page } = useListParams()
  const tab = params.get('tab') === 'refunds' ? 'refunds' : 'payments'
  const method = params.get('method') ?? ''
  const status = params.get('status') ?? ''
  const verification = params.get('verification') ?? ''
  const kind = params.get('kind') ?? ''
  const from = params.get('from') ?? ''
  const to = params.get('to') ?? ''
  const q = params.get('q') ?? ''
  const [list, setList] = useState({ loading: true, error: null, rows: [], meta: null })
  const [reloadKey, setReloadKey] = useState(0)
  const [exporting, setExporting] = useState(false)
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])
  const query = tab === 'payments'
    ? { method: method || undefined, status: status || undefined, verification: verification || undefined, from: from || undefined, to: to || undefined, search: q || undefined }
    : { kind: kind || undefined, from: from || undefined, to: to || undefined, search: q || undefined }
  const key = JSON.stringify(query)

  useEffect(() => {
    const controller = new AbortController()
    setList((s) => ({ ...s, loading: true, error: null }))
    const p = { ...JSON.parse(key), page, page_size: 25 }
    const req = tab === 'payments'
      ? financeApi.payments(p, { signal: controller.signal }).then(({ payments, meta }) => ({ rows: payments, meta }))
      : financeApi.refunds(p, { signal: controller.signal }).then(({ refunds, meta }) => ({ rows: refunds, meta }))
    req.then((r) => setList({ loading: false, error: null, ...r }))
      .catch((err) => !controller.signal.aborted && setList({ loading: false, error: getErrorMessage(err), rows: [], meta: null }))
    return () => controller.abort()
  }, [tab, key, page, reloadKey])

  const exportCsv = async () => {
    setExporting(true)
    try {
      await downloadFinanceCsv({ report: 'payments', ...query })
    } catch (err) {
      toast.error("Couldn't export payments", err.message)
    } finally {
      setExporting(false)
    }
  }
  const hasFilters = Boolean(method || status || verification || kind || from || to || q)
  const clear = () => { clearSearch(); updateParams({ method: '', status: '', verification: '', kind: '', from: '', to: '', q: '' }) }

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader eyebrow="Finance" title="Payments" description="Every payment received, with its receipt. Payments are never deleted — mistakes are reversed and refunds are recorded against the original."
        actions={
          <div className="flex flex-wrap gap-2">
            {tab === 'payments' && can(PERMISSIONS.FINANCE_EXPORT) && <Button variant="secondary" icon={Download} loading={exporting} onClick={exportCsv}>Export CSV</Button>}
            {can(PERMISSIONS.FINANCE_COLLECT) && <Link to="/finance/collect" className={buttonClasses('primary')}><HandCoins className="size-4" aria-hidden="true" /> Collect payment</Link>}
          </div>
        } />
      <div className="flex gap-1 border-b border-slate-200" role="tablist">
        {[['payments', 'Payments'], ['refunds', 'Refunds & reversals']].map(([v, label]) => (
          <button key={v} type="button" role="tab" aria-selected={tab === v} onClick={() => { clear(); updateParams({ tab: v === 'payments' ? '' : v }) }}
            className={cn('-mb-px border-b-2 px-4 py-2 text-sm font-medium', tab === v ? 'border-brand-600 text-brand-700' : 'border-transparent text-slate-500 hover:text-slate-800')}>
            {label}
          </button>
        ))}
      </div>
      <Card>
        <div className="flex flex-col flex-wrap gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-end sm:px-6">
          <SearchInput icon={Search} value={searchInput} onChange={setSearchInput} placeholder="Receipt, payment no., reference or student" label="Search" />
          {tab === 'payments' ? (
            <>
              <Select label="Method" value={method} onChange={(e) => updateParams({ method: e.target.value })} className="sm:w-44">
                <option value="">Any method</option>
                {PAYMENT_METHODS.map((m) => <option key={m} value={m}>{METHOD_META[m].label}</option>)}
              </Select>
              <Select label="Status" value={status} onChange={(e) => updateParams({ status: e.target.value })} className="sm:w-44">
                <option value="">Any status</option>
                {Object.entries(PAYMENT_STATUS_META).map(([v, m]) => <option key={v} value={v}>{m.label}</option>)}
              </Select>
              <Select label="Verification" value={verification} onChange={(e) => updateParams({ verification: e.target.value })} className="sm:w-40">
                <option value="">Any</option>
                <option value="unverified">Not verified</option>
              </Select>
            </>
          ) : (
            <Select label="Kind" value={kind} onChange={(e) => updateParams({ kind: e.target.value })} className="sm:w-40">
              <option value="">Both</option>
              <option value="refund">Refunds</option>
              <option value="reversal">Reversals</option>
            </Select>
          )}
          <Input label="From" type="date" value={from} onChange={(e) => updateParams({ from: e.target.value })} className="sm:w-40" />
          <Input label="To" type="date" value={to} onChange={(e) => updateParams({ to: e.target.value })} className="sm:w-40" />
          {hasFilters && <Button variant="ghost" icon={X} onClick={clear}>Clear</Button>}
        </div>
        {list.error ? (
          <ErrorState title="Couldn't load" message={list.error} onRetry={reload} />
        ) : list.loading ? (
          <div className="space-y-3 p-6">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-10" />)}</div>
        ) : list.rows.length === 0 ? (
          hasFilters ? <EmptyState icon={SearchX} title="Nothing matches" description="Try other filters." />
            : <EmptyState icon={tab === 'payments' ? HandCoins : Undo2} title={tab === 'payments' ? 'No payments yet' : 'No refunds or reversals'} />
        ) : (
          <>
            <div className="relative overflow-x-auto">
              {tab === 'payments' ? (
                <table className="min-w-full text-sm">
                  <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                    <tr><th className="px-4 py-3 sm:pl-6">Receipt</th><th className="px-4 py-3">Student</th><th className="px-4 py-3">Date</th><th className="px-4 py-3">Method</th><th className="px-4 py-3">Account</th><th className="px-4 py-3 text-right">Amount</th><th className="px-4 py-3 sm:pr-6">Status</th></tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {list.rows.map((p) => (
                      <tr key={p.id} className="hover:bg-slate-50/70" data-testid="payment-row">
                        <td className="px-4 py-3 sm:pl-6"><Link to={`/finance/payments/${p.id}`} className="font-mono text-xs font-medium text-brand-700 hover:underline">{p.receipt_number}</Link>
                          <span className="block font-mono text-xs text-slate-400">{p.payment_number}</span></td>
                        <td className="px-4 py-3"><span className="font-medium text-slate-900">{p.student.full_name}</span><span className="block text-xs text-slate-500">{p.student.admission_number}</span></td>
                        <td className="px-4 py-3 whitespace-nowrap text-slate-600">{formatDate(p.payment_date)}</td>
                        <td className="px-4 py-3 text-slate-600"><MethodText method={p.method} />{p.reference && <span className="block font-mono text-xs text-slate-400">{p.reference}</span>}</td>
                        <td className="px-4 py-3 text-slate-600">{p.account.name}</td>
                        <td className="px-4 py-3 text-right"><Amount value={p.amount} strong /></td>
                        <td className="px-4 py-3 sm:pr-6"><span className="flex flex-col items-start gap-1"><PaymentStatusBadge status={p.status} />
                          {!p.verified_at && ['completed', 'partially_refunded'].includes(p.status) && <Badge className="bg-amber-50 text-amber-700 ring-amber-600/20">Not verified</Badge>}</span></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              ) : (
                <table className="min-w-full text-sm">
                  <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                    <tr><th className="px-4 py-3 sm:pl-6">Number</th><th className="px-4 py-3">Student</th><th className="px-4 py-3">Date</th><th className="px-4 py-3">Kind</th><th className="px-4 py-3">Reason</th><th className="px-4 py-3 text-right sm:pr-6">Amount</th></tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {list.rows.map((r) => (
                      <tr key={r.id} className="hover:bg-slate-50/70" data-testid="refund-row">
                        <td className="px-4 py-3 sm:pl-6"><span className="font-mono text-xs font-medium text-slate-900">{r.refund_number}</span>
                          <Link to={`/finance/payments/${r.payment_id}`} className="block font-mono text-xs text-brand-700 hover:underline">{r.receipt_number}</Link></td>
                        <td className="px-4 py-3"><span className="font-medium text-slate-900">{r.student.full_name}</span><span className="block text-xs text-slate-500">{r.student.admission_number}</span></td>
                        <td className="px-4 py-3 whitespace-nowrap text-slate-600">{formatDate(r.refund_date)}</td>
                        <td className="px-4 py-3 text-slate-600">{r.kind === 'reversal' ? 'Reversal' : `Refund · ${METHOD_META[r.method]?.label ?? r.method}`}</td>
                        <td className="max-w-xs px-4 py-3 text-slate-600"><span className="line-clamp-2">{r.reason}</span><span className="block text-xs text-slate-400">{r.processed_by?.name}</span></td>
                        <td className="px-4 py-3 text-right sm:pr-6"><Amount value={r.amount} tone="bad" /></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
            {list.meta && <Pagination page={list.meta.page} pageSize={list.meta.page_size} total={list.meta.total} totalPages={list.meta.total_pages} onPageChange={(p) => updateParams({ page: p }, { resetPage: false })} />}
          </>
        )}
      </Card>
    </div>
  )
}
