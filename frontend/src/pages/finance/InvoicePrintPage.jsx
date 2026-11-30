import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { financeApi } from '../../api/services'
import { FinancePrintHeading, FinancePrintStyle, InvoiceStatusBadge } from '../../components/finance/FinanceParts'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Card, ErrorState, Skeleton } from '../../components/ui/Display'
import { DISCOUNT_META, methodLabel, money } from '../../lib/finance'
import { formatDate, formatDateTime } from '../../lib/utils'

export default function InvoicePrintPage() {
  const { id } = useParams()
  const [state, setState] = useState({ loading: true, error: null, inv: null })
  const [printedAt] = useState(() => new Date().toISOString())
  useEffect(() => {
    financeApi.invoice(id).then((inv) => setState({ loading: false, error: null, inv })).catch((err) => setState({ loading: false, error: getErrorMessage(err), inv: null }))
  }, [id])
  if (state.error) return <Card><ErrorState title="Couldn't load the invoice" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const inv = state.inv
  const items = inv.items.filter((i) => i.active || inv.status === 'cancelled')
  const discounts = inv.discounts.filter((d) => !d.reversed_at)
  const payments = inv.payments.filter((p) => ['completed', 'partially_refunded', 'refunded'].includes(p.status))

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <FinancePrintStyle />
      <div className="flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Link to={`/finance/invoices/${inv.id}`} className={buttonClasses('ghost')}><ArrowLeft className="size-4" aria-hidden="true" /> Back to the invoice</Link>
        <Button icon={Printer} onClick={() => window.print()}>Print</Button>
      </div>
      <Card className="space-y-6 p-8 print:border-0 print:p-0 print:shadow-none" data-testid="invoice-print">
        <FinancePrintHeading title={inv.status === 'cancelled' ? 'Invoice (cancelled)' : 'Fee invoice'} number={inv.invoice_number}
          lines={[`Issued ${formatDate(inv.issue_date)} · Due ${formatDate(inv.due_date)}`, inv.billing_period_label]}
          right={<InvoiceStatusBadge invoice={inv} />} />
        <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm">
          <div><dt className="text-xs text-slate-500">Student</dt><dd className="font-medium text-slate-900">{inv.student.full_name}</dd></div>
          <div><dt className="text-xs text-slate-500">Admission number</dt><dd className="font-medium text-slate-900">{inv.student.admission_number}</dd></div>
          <div><dt className="text-xs text-slate-500">Class</dt><dd className="font-medium text-slate-900">{inv.class.name} – Section {inv.section.name}{inv.roll_number ? `, roll ${inv.roll_number}` : ''}</dd></div>
          <div><dt className="text-xs text-slate-500">Academic year</dt><dd className="font-medium text-slate-900">{inv.academic_year.name}</dd></div>
        </dl>
        <table className="w-full text-sm">
          <thead className="border-y border-slate-200 text-left text-xs text-slate-500">
            <tr><th className="py-2">Fee</th><th className="py-2 text-right">Amount</th></tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {items.map((it) => <tr key={it.id}><td className="py-2">{it.description}</td><td className="py-2 text-right tabular-nums">{money(it.amount)}</td></tr>)}
          </tbody>
          <tfoot className="border-t border-slate-300">
            <tr><td className="py-1.5 text-right text-slate-600">Subtotal</td><td className="py-1.5 text-right tabular-nums">{money(inv.subtotal)}</td></tr>
            {discounts.map((d) => (
              <tr key={d.id}><td className="py-1.5 text-right text-slate-600">{DISCOUNT_META[d.discount_type]?.label} — {d.reason}</td><td className="py-1.5 text-right tabular-nums">−{money(d.amount)}</td></tr>
            ))}
            <tr className="font-semibold"><td className="py-1.5 text-right">Net payable</td><td className="py-1.5 text-right tabular-nums">{money(inv.net_payable)}</td></tr>
            {payments.map((p) => (
              <tr key={p.payment_id}><td className="py-1.5 text-right text-slate-600">Paid {formatDate(p.payment_date)} ({methodLabel(p.method)}, {p.receipt_number})</td><td className="py-1.5 text-right tabular-nums">−{money(p.amount)}</td></tr>
            ))}
            <tr className="text-base font-semibold"><td className="py-2 text-right">Balance due</td><td className="py-2 text-right tabular-nums" data-testid="print-balance">{money(inv.outstanding)}</td></tr>
          </tfoot>
        </table>
        {inv.notes && <p className="text-sm text-slate-600">{inv.notes}</p>}
        <p className="text-xs text-slate-400">Printed {formatDateTime(printedAt)}. Fee structure {inv.fee_structure.code}, revision {inv.fee_structure.revision}.</p>
      </Card>
    </div>
  )
}
