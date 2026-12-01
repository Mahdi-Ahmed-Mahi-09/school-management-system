import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { FinancePrintHeading, FinancePrintStyle, InvoiceStatusBadge } from '../../components/finance/FinanceParts'
import { useGuardian } from '../../components/guardian/GuardianPortal'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, ErrorState, Skeleton } from '../../components/ui/Display'
import { DISCOUNT_META, methodLabel, money, paisa } from '../../lib/finance'
import { formatDate, formatDateTime } from '../../lib/utils'

/** One of the child's invoices, as the school issued it. */
export default function GuardianInvoicePage() {
  const { invoiceId } = useParams()
  const { child } = useGuardian()
  const [state, setState] = useState({ loading: true, error: null, inv: null })
  const [printedAt] = useState(() => new Date().toISOString())
  useEffect(() => {
    guardianApi.invoice(child.id, invoiceId).then((inv) => setState({ loading: false, error: null, inv })).catch((err) => setState({ loading: false, error: getErrorMessage(err), inv: null }))
  }, [child.id, invoiceId])
  if (state.error) return <Card><ErrorState title="Invoice not available" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const inv = state.inv
  const items = inv.items.filter((i) => i.active || inv.status === 'cancelled')
  const discounts = inv.discounts.filter((d) => !d.reversed_at)
  const payments = inv.payments.filter((p) => ['completed', 'partially_refunded', 'refunded'].includes(p.status))
  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <FinancePrintStyle />
      <div className="flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Link to="/guardian/fees" className={buttonClasses('ghost')}><ArrowLeft className="size-4" aria-hidden="true" /> Fees & payments</Link>
        <Button icon={Printer} onClick={() => window.print()}>Print</Button>
      </div>
      {inv.status === 'cancelled' && <Alert tone="warning" className="print:hidden">This invoice was cancelled by the school.</Alert>}
      <Card className="space-y-6 p-6 sm:p-8 print:border-0 print:p-0 print:shadow-none" data-testid="guardian-invoice-detail">
        <FinancePrintHeading title="Fee invoice" number={inv.invoice_number} lines={[`Issued ${formatDate(inv.issue_date)} · Due ${formatDate(inv.due_date)}`, inv.billing_period_label]} right={<InvoiceStatusBadge invoice={inv} />} />
        <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm">
          <div><dt className="text-xs text-slate-500">Student</dt><dd className="font-medium text-slate-900">{inv.student.full_name}</dd></div>
          <div><dt className="text-xs text-slate-500">Student ID</dt><dd className="font-medium text-slate-900">{inv.student.admission_number}</dd></div>
          <div><dt className="text-xs text-slate-500">Class</dt><dd className="font-medium text-slate-900">{inv.class.name} – Section {inv.section.name}</dd></div>
          <div><dt className="text-xs text-slate-500">Academic year</dt><dd className="font-medium text-slate-900">{inv.academic_year.name}</dd></div>
        </dl>
        <table className="w-full text-sm">
          <thead className="border-y border-slate-200 text-left text-xs text-slate-500"><tr><th className="py-2">Fee</th><th className="py-2 text-right">Amount</th></tr></thead>
          <tbody className="divide-y divide-slate-100">
            {items.map((it) => <tr key={it.id}><td className="py-2">{it.description}</td><td className="py-2 text-right tabular-nums">{money(it.amount)}</td></tr>)}
          </tbody>
          <tfoot className="border-t border-slate-300">
            <tr><td className="py-1.5 text-right text-slate-600">Subtotal</td><td className="py-1.5 text-right tabular-nums">{money(inv.subtotal)}</td></tr>
            {discounts.map((d) => <tr key={d.id}><td className="py-1.5 text-right text-slate-600">{DISCOUNT_META[d.discount_type]?.label} — {d.reason}</td><td className="py-1.5 text-right tabular-nums">−{money(d.amount)}</td></tr>)}
            <tr className="font-semibold"><td className="py-1.5 text-right">Net payable</td><td className="py-1.5 text-right tabular-nums">{money(inv.net_payable)}</td></tr>
            {payments.map((p) => <tr key={p.payment_id}><td className="py-1.5 text-right text-slate-600">Paid {formatDate(p.payment_date)} ({methodLabel(p.method)}, {p.receipt_number})</td><td className="py-1.5 text-right tabular-nums">−{money(paisa(p.amount) - paisa(p.refunded))}</td></tr>)}
            <tr className="text-base font-semibold"><td className="py-2 text-right">Balance due</td><td className="py-2 text-right tabular-nums" data-testid="guardian-invoice-balance">{money(inv.outstanding)}</td></tr>
          </tfoot>
        </table>
        <p className="text-xs text-slate-400">Printed {formatDateTime(printedAt)}. Please pay at the school office.</p>
      </Card>
    </div>
  )
}
