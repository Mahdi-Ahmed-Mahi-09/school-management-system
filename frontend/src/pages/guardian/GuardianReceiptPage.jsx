import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { FinancePrintHeading, FinancePrintStyle, PaymentStatusBadge } from '../../components/finance/FinanceParts'
import { useGuardian } from '../../components/guardian/GuardianPortal'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, ErrorState, Skeleton } from '../../components/ui/Display'
import { methodLabel, money, paisa } from '../../lib/finance'
import { formatDate, formatDateTime } from '../../lib/utils'

/** A receipt of the child's payment (the school's original receipt, reprinted). */
export default function GuardianReceiptPage() {
  const { receiptId } = useParams()
  const { child } = useGuardian()
  const [state, setState] = useState({ loading: true, error: null, r: null })
  const [printedAt] = useState(() => new Date().toISOString())
  useEffect(() => {
    guardianApi.receipt(child.id, receiptId).then((r) => setState({ loading: false, error: null, r })).catch((err) => setState({ loading: false, error: getErrorMessage(err), r: null }))
  }, [child.id, receiptId])
  if (state.error) return <Card><ErrorState title="Receipt not available" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const r = state.r
  const voided = ['reversed', 'bounced'].includes(r.status)
  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <FinancePrintStyle />
      <div className="flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Link to="/guardian/fees?tab=payments" className={buttonClasses('ghost')}><ArrowLeft className="size-4" aria-hidden="true" /> Payments</Link>
        <Button icon={Printer} onClick={() => window.print()}>Print receipt</Button>
      </div>
      {r.status === 'pending_clearance' && <Alert tone="warning" className="print:hidden">This cheque hasn't cleared yet.</Alert>}
      <Card className="space-y-6 p-6 sm:p-8 print:border-0 print:p-0 print:shadow-none" data-testid="guardian-receipt">
        <FinancePrintHeading title={voided ? `Money receipt (${r.status.toUpperCase()})` : 'Money receipt'} number={r.receipt_number} lines={[`Payment ${r.payment_number} · ${formatDate(r.payment_date)}`]} right={<PaymentStatusBadge status={r.status} />} />
        <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm">
          <div><dt className="text-xs text-slate-500">Received for</dt><dd className="font-medium text-slate-900">{r.student.full_name}</dd></div>
          <div><dt className="text-xs text-slate-500">Student ID</dt><dd className="font-medium text-slate-900">{r.student.admission_number}</dd></div>
          {r.class && <div><dt className="text-xs text-slate-500">Class</dt><dd className="font-medium text-slate-900">{r.class.name}{r.section ? ` – Section ${r.section.name}` : ''}</dd></div>}
          <div><dt className="text-xs text-slate-500">Method</dt><dd className="font-medium text-slate-900">{methodLabel(r.method)}{r.reference ? ` · ${r.reference}` : ''}</dd></div>
        </dl>
        <table className="w-full text-sm">
          <thead className="border-y border-slate-200 text-left text-xs text-slate-500"><tr><th className="py-2">Invoice</th><th className="py-2">Period</th><th className="py-2 text-right">Paid</th></tr></thead>
          <tbody className="divide-y divide-slate-100">
            {r.allocations.map((a) => <tr key={a.id}><td className="py-2 font-mono text-xs">{a.invoice_number}</td><td className="py-2">{a.billing_period_label}</td><td className="py-2 text-right tabular-nums">{money(a.amount)}</td></tr>)}
          </tbody>
          <tfoot className="border-t border-slate-300 font-semibold">
            <tr><td colSpan={2} className="py-2 text-right">Amount received</td><td className="py-2 text-right text-base tabular-nums" data-testid="guardian-receipt-amount">{money(r.amount)}</td></tr>
            {r.refunds.map((x) => <tr key={x.id} className="font-normal text-slate-600"><td colSpan={2} className="py-1 text-right">{x.kind === 'reversal' ? 'Reversed' : 'Refunded'} {formatDate(x.refund_date)}</td><td className="py-1 text-right tabular-nums">−{money(x.amount)}</td></tr>)}
            {paisa(r.refunded_total) > 0 && <tr><td colSpan={2} className="py-1 text-right">Net received</td><td className="py-1 text-right tabular-nums">{money(r.net_amount)}</td></tr>}
          </tfoot>
        </table>
        <p className="text-sm text-slate-700">Balance still due on these invoices: <span className="font-semibold tabular-nums">{money(r.remaining_balance)}</span></p>
        <p className="text-xs text-slate-400">Recorded {formatDateTime(r.created_at)} · Printed {formatDateTime(printedAt)}</p>
      </Card>
    </div>
  )
}
