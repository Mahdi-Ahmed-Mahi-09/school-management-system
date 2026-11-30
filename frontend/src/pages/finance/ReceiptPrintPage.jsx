import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { financeApi } from '../../api/services'
import { FinancePrintHeading, FinancePrintStyle, PaymentStatusBadge } from '../../components/finance/FinanceParts'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, ErrorState, Skeleton } from '../../components/ui/Display'
import { methodLabel, money, paisa } from '../../lib/finance'
import { formatDate, formatDateTime } from '../../lib/utils'

/** A printable money receipt; reprints always show the payment's current state. */
export default function ReceiptPrintPage() {
  const { id } = useParams()
  const [state, setState] = useState({ loading: true, error: null, r: null })
  const [printedAt] = useState(() => new Date().toISOString())
  useEffect(() => {
    financeApi.receipt(id).then((r) => setState({ loading: false, error: null, r })).catch((err) => setState({ loading: false, error: getErrorMessage(err), r: null }))
  }, [id])
  if (state.error) return <Card><ErrorState title="Couldn't load the receipt" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const r = state.r
  const void_ = ['reversed', 'bounced'].includes(r.status)

  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <FinancePrintStyle />
      <div className="flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Link to={`/finance/payments/${r.id}`} className={buttonClasses('ghost')}><ArrowLeft className="size-4" aria-hidden="true" /> Back to the payment</Link>
        <Button icon={Printer} onClick={() => window.print()}>Print receipt</Button>
      </div>
      {r.status === 'pending_clearance' && <Alert tone="warning" className="print:hidden">This cheque hasn't cleared yet. The receipt says so.</Alert>}
      <Card className="space-y-6 p-8 print:border-0 print:p-0 print:shadow-none" data-testid="receipt-print">
        <FinancePrintHeading title={void_ ? `Money receipt (${r.status.toUpperCase()})` : 'Money receipt'} number={r.receipt_number}
          lines={[`Payment ${r.payment_number} · ${formatDate(r.payment_date)}`]} right={<PaymentStatusBadge status={r.status} />} />
        <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm">
          <div><dt className="text-xs text-slate-500">Received from</dt><dd className="font-medium text-slate-900">{r.student.full_name}</dd></div>
          <div><dt className="text-xs text-slate-500">Admission number</dt><dd className="font-medium text-slate-900">{r.student.admission_number}</dd></div>
          {r.class && <div><dt className="text-xs text-slate-500">Class</dt><dd className="font-medium text-slate-900">{r.class.name}{r.section ? ` – Section ${r.section.name}` : ''}{r.roll_number ? `, roll ${r.roll_number}` : ''}</dd></div>}
          {r.academic_year && <div><dt className="text-xs text-slate-500">Academic year</dt><dd className="font-medium text-slate-900">{r.academic_year.name}</dd></div>}
          <div><dt className="text-xs text-slate-500">Method</dt><dd className="font-medium text-slate-900">{methodLabel(r.method)}{r.reference ? ` · ${r.reference}` : ''}</dd></div>
          <div><dt className="text-xs text-slate-500">Received into</dt><dd className="font-medium text-slate-900">{r.account.name}</dd></div>
        </dl>
        <table className="w-full text-sm">
          <thead className="border-y border-slate-200 text-left text-xs text-slate-500">
            <tr><th className="py-2">Invoice</th><th className="py-2">Period</th><th className="py-2 text-right">Paid</th></tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {r.allocations.map((a) => (
              <tr key={a.id}><td className="py-2 font-mono text-xs">{a.invoice_number}</td><td className="py-2">{a.billing_period_label}</td><td className="py-2 text-right tabular-nums">{money(a.amount)}</td></tr>
            ))}
          </tbody>
          <tfoot className="border-t border-slate-300 font-semibold">
            <tr><td colSpan={2} className="py-2 text-right">Amount received</td><td className="py-2 text-right text-base tabular-nums" data-testid="receipt-amount">{money(r.amount)}</td></tr>
            {r.refunds.map((x) => (
              <tr key={x.id} className="font-normal text-slate-600"><td colSpan={2} className="py-1 text-right">{x.kind === 'reversal' ? 'Reversed' : 'Refunded'} {formatDate(x.refund_date)} ({x.refund_number})</td><td className="py-1 text-right tabular-nums">−{money(x.amount)}</td></tr>
            ))}
            {paisa(r.refunded_total) > 0 && <tr><td colSpan={2} className="py-1 text-right">Net received</td><td className="py-1 text-right tabular-nums">{money(r.net_amount)}</td></tr>}
          </tfoot>
        </table>
        <p className="text-sm text-slate-700">Remaining balance on the student's account: <span className="font-semibold tabular-nums">{money(r.remaining_balance)}</span></p>
        <div className="flex items-end justify-between gap-6 pt-8 text-xs text-slate-500">
          <p>Received by {r.recorded_by?.name ?? '—'} · {formatDateTime(r.created_at)}<br />Printed {formatDateTime(printedAt)}</p>
          <p className="w-48 border-t border-slate-400 pt-1 text-center">Authorised signature</p>
        </div>
      </Card>
    </div>
  )
}
