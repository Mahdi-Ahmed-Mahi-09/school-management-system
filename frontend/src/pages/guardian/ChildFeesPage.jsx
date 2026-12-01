import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { ReceiptText, Wallet } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { Amount, InvoiceStatusBadge, MethodText, MoneyStat, PaymentStatusBadge } from '../../components/finance/FinanceParts'
import { useGuardian } from '../../components/guardian/GuardianPortal'
import { Alert, Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Pagination } from '../../components/ui/Pagination'
import { LEDGER_META, money, paisa } from '../../lib/finance'
import { cn, formatDate } from '../../lib/utils'

const TABS = [['invoices', 'Invoices'], ['payments', 'Payments'], ['ledger', 'Statement']]

function Invoices({ childId }) {
  const [page, setPage] = useState(1)
  const [s, setS] = useState({ loading: true, error: null, invoices: [], meta: null })
  useEffect(() => {
    guardianApi.invoices(childId, { page, page_size: 10 }).then((r) => setS({ loading: false, error: null, ...r })).catch((err) => setS({ loading: false, error: getErrorMessage(err), invoices: [], meta: null }))
  }, [childId, page])
  if (s.error) return <ErrorState title="Couldn't load invoices" message={s.error} />
  if (s.loading) return <div className="p-6"><Skeleton className="h-32" /></div>
  if (!s.invoices.length) return <EmptyState icon={ReceiptText} title="No invoices yet" className="py-10" />
  return (
    <>
      <ul className="divide-y divide-slate-100" data-testid="guardian-invoices">
        {s.invoices.map((i) => (
          <li key={i.id}>
            <Link to={`/guardian/invoices/${i.id}`} className="flex flex-col gap-2 px-5 py-3 hover:bg-slate-50 sm:flex-row sm:items-center sm:justify-between sm:px-6" data-testid="guardian-invoice">
              <span className="min-w-0">
                <span className="block font-medium text-slate-900">{i.billing_period_label}</span>
                <span className="text-xs text-slate-500">{i.invoice_number} · Issued {formatDate(i.issue_date)} · Due {formatDate(i.due_date)}</span>
              </span>
              <span className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
                <span className="text-right"><span className="block text-xs text-slate-500">Amount</span><Amount value={i.net_payable} /></span>
                <span className="text-right"><span className="block text-xs text-slate-500">Paid</span><Amount value={i.paid_total} tone="good" /></span>
                <span className="text-right"><span className="block text-xs text-slate-500">Due</span><Amount value={i.outstanding} strong /></span>
                <InvoiceStatusBadge invoice={i} />
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {s.meta && <Pagination page={s.meta.page} pageSize={s.meta.page_size} total={s.meta.total} totalPages={s.meta.total_pages} onPageChange={setPage} />}
    </>
  )
}

function Payments({ childId }) {
  const [page, setPage] = useState(1)
  const [s, setS] = useState({ loading: true, error: null, payments: [], meta: null })
  useEffect(() => {
    guardianApi.payments(childId, { page, page_size: 10 }).then((r) => setS({ loading: false, error: null, ...r })).catch((err) => setS({ loading: false, error: getErrorMessage(err), payments: [], meta: null }))
  }, [childId, page])
  if (s.error) return <ErrorState title="Couldn't load payments" message={s.error} />
  if (s.loading) return <div className="p-6"><Skeleton className="h-32" /></div>
  if (!s.payments.length) return <EmptyState icon={Wallet} title="No payments recorded yet" className="py-10" />
  return (
    <>
      <ul className="divide-y divide-slate-100" data-testid="guardian-payments">
        {s.payments.map((p) => (
          <li key={p.id} className="flex flex-col gap-2 px-5 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-6" data-testid="guardian-payment">
            <span className="min-w-0">
              <span className="block font-medium text-slate-900"><Amount value={p.amount} strong /> · <MethodText method={p.method} /></span>
              <span className="text-xs text-slate-500">{formatDate(p.payment_date)} · Receipt {p.receipt_number}{p.reference ? ` · Ref ${p.reference}` : ''}</span>
            </span>
            <span className="flex flex-wrap items-center gap-3">
              <PaymentStatusBadge status={p.status} />
              <Link to={`/guardian/receipts/${p.id}`} className="text-sm font-medium text-brand-700 hover:underline">Receipt</Link>
            </span>
          </li>
        ))}
      </ul>
      {s.meta && <Pagination page={s.meta.page} pageSize={s.meta.page_size} total={s.meta.total} totalPages={s.meta.total_pages} onPageChange={setPage} />}
    </>
  )
}

function Ledger({ childId }) {
  const [s, setS] = useState({ loading: true, error: null, l: null })
  useEffect(() => {
    guardianApi.ledger(childId).then((l) => setS({ loading: false, error: null, l })).catch((err) => setS({ loading: false, error: getErrorMessage(err), l: null }))
  }, [childId])
  if (s.error) return <ErrorState title="Couldn't load the statement" message={s.error} />
  if (s.loading) return <div className="p-6"><Skeleton className="h-32" /></div>
  if (!s.l.entries.length) return <EmptyState icon={ReceiptText} title="Nothing to show yet" className="py-10" />
  return (
    <div className="relative overflow-x-auto">
      <table className="min-w-full text-sm">
        <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
          <tr><th className="px-4 py-2.5 sm:pl-6">Date</th><th className="px-4 py-2.5">Entry</th><th className="px-4 py-2.5 text-right">Charge</th><th className="px-4 py-2.5 text-right">Paid / discount</th><th className="px-4 py-2.5 text-right sm:pr-6">Balance</th></tr>
        </thead>
        <tbody className="divide-y divide-slate-100">
          {s.l.entries.map((e, i) => (
            <tr key={i}>
              <td className="px-4 py-2 whitespace-nowrap text-slate-600 sm:pl-6">{e.date ? formatDate(e.date) : ''}</td>
              <td className="px-4 py-2"><span className="font-medium text-slate-800">{LEDGER_META[e.type] ?? e.type}</span><span className="block text-xs text-slate-500">{e.description}</span></td>
              <td className="px-4 py-2 text-right tabular-nums">{paisa(e.charge) ? money(e.charge) : ''}</td>
              <td className="px-4 py-2 text-right tabular-nums">{paisa(e.payment) + paisa(e.discount) ? money(paisa(e.payment) + paisa(e.discount)) : ''}</td>
              <td className="px-4 py-2 text-right font-medium tabular-nums sm:pr-6">{money(e.balance)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/** Read-only fees: what was charged, paid and is still due. Payments are made at the school office. */
export default function ChildFeesPage() {
  const { child } = useGuardian()
  const [params, setParams] = useSearchParams()
  const tab = TABS.some(([k]) => k === params.get('tab')) ? params.get('tab') : 'invoices'
  const [sum, setSum] = useState({ loading: true, error: null, s: null })
  useEffect(() => {
    guardianApi.feeSummary(child.id).then((s) => setSum({ loading: false, error: null, s })).catch((err) => setSum({ loading: false, error: getErrorMessage(err), s: null }))
  }, [child.id])
  const s = sum.s
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Fees & payments" description="Invoices and payments recorded by the school. Payments are made at the school office; this page never takes payments." />
      {sum.error ? <Card><ErrorState title="Couldn't load fees" message={sum.error} /></Card> : sum.loading ? <Skeleton className="h-24" /> : (
        <>
          <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4" data-testid="guardian-fee-summary">
            <MoneyStat label="Total invoiced" value={s.total_invoiced} hint={paisa(s.total_discounts) ? `${money(s.total_discounts)} in discounts` : undefined} />
            <MoneyStat label="Total paid" value={s.total_paid} tone="emerald" />
            <MoneyStat label="Outstanding" value={s.outstanding} tone="amber" testId="guardian-outstanding" />
            <MoneyStat label="Overdue" value={s.overdue} tone={paisa(s.overdue) ? 'rose' : 'slate'} />
          </dl>
          {paisa(s.pending_cheques) > 0 && <Alert tone="info">{money(s.pending_cheques)} paid by cheque is waiting for the bank to clear it.</Alert>}
        </>
      )}
      <Card>
        <div className="flex gap-1 border-b border-slate-200 px-3" role="tablist">
          {TABS.map(([k, label]) => (
            <button key={k} type="button" role="tab" aria-selected={tab === k} onClick={() => setParams({ tab: k }, { replace: true })}
              className={cn('-mb-px border-b-2 px-3 py-3 text-sm font-medium', tab === k ? 'border-brand-600 text-brand-700' : 'border-transparent text-slate-500 hover:text-slate-800')}>{label}</button>
          ))}
        </div>
        {tab === 'invoices' && <Invoices childId={child.id} />}
        {tab === 'payments' && <Payments childId={child.id} />}
        {tab === 'ledger' && <Ledger childId={child.id} />}
      </Card>
    </div>
  )
}
