import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { Ban, BadgePercent, HandCoins, Printer, Undo2 } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { financeApi } from '../../api/services'
import { Amount, InvoiceStatusBadge, MoneyStat, PaymentStatusBadge, ReasonDialog } from '../../components/finance/FinanceParts'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Badge, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { Modal } from '../../components/ui/Modal'
import { TextArea } from '../../components/ui/Sections'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { DISCOUNT_META, DISCOUNT_TYPES, methodLabel, money, paisa, toPaisa } from '../../lib/finance'
import { FREQUENCY_META } from '../../lib/fees'
import { PERMISSIONS } from '../../lib/roles'
import { cn, formatDate, formatDateTime } from '../../lib/utils'

function DiscountModal({ invoice, open, onClose, onDone }) {
  const toast = useToast()
  const [f, setF] = useState({ discount_type: 'fixed', amount: '', percentage: '', reason: '' })
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (open) {
      setF({ discount_type: 'fixed', amount: '', percentage: '', reason: '' })
      setErrors({})
    }
  }, [open])
  const available = paisa(invoice.outstanding) - paisa(invoice.pending_total)
  const pct = f.discount_type === 'percentage'
  const preview = pct ? (toPaisa(f.percentage) != null ? Math.floor((paisa(invoice.subtotal) * toPaisa(f.percentage)) / 10000) : null) : toPaisa(f.amount)
  const submit = async (e) => {
    e.preventDefault()
    setBusy(true)
    setErrors({})
    try {
      await financeApi.applyDiscount(invoice.id, {
        discount_type: f.discount_type, reason: f.reason,
        amount: pct ? undefined : f.amount.trim() || undefined, percentage: pct ? f.percentage.trim() : undefined,
      })
      toast.success('Discount applied', invoice.invoice_number)
      onDone()
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error("Couldn't apply the discount", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal open={open} onClose={() => !busy && onClose()} title="Discount, scholarship or waiver" icon={BadgePercent}
      description={`Reduces what ${invoice.student.full_name} owes on ${invoice.invoice_number}. The original charge is kept; the reduction is recorded with its reason and your name.`}
      footer={<><Button variant="secondary" onClick={onClose} disabled={busy}>Cancel</Button><Button type="submit" form="discount-form" loading={busy}>Apply</Button></>}>
      <form id="discount-form" onSubmit={submit} className="space-y-4">
        <Select label="Type" value={f.discount_type} onChange={(e) => setF({ ...f, discount_type: e.target.value })} hint={DISCOUNT_META[f.discount_type].hint} error={errors.discount_type}>
          {DISCOUNT_TYPES.map((t) => <option key={t} value={t}>{DISCOUNT_META[t].label}</option>)}
        </Select>
        {pct ? (
          <Input label="Percentage of the subtotal" required inputMode="decimal" value={f.percentage} onChange={(e) => setF({ ...f, percentage: e.target.value })} error={errors.percentage}
            hint={preview != null ? `${money(preview)} of ${money(invoice.subtotal)}` : 'Up to 100, with at most two decimals.'} />
        ) : (
          <Input label="Amount (BDT)" required={f.discount_type !== 'waiver'} inputMode="decimal" value={f.amount} onChange={(e) => setF({ ...f, amount: e.target.value })} error={errors.amount}
            hint={f.discount_type === 'waiver' && !f.amount ? `Leave empty to waive everything still due (${money(available)}).` : `At most ${money(available)}.`} />
        )}
        <TextArea label="Reason" required value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} error={errors.reason} maxLength={500} />
      </form>
    </Modal>
  )
}

export default function InvoiceDetailPage() {
  const { id } = useParams()
  const { can } = useAuth()
  const toast = useToast()
  const [state, setState] = useState({ loading: true, error: null, inv: null })
  const [dialog, setDialog] = useState(null) // 'discount' | 'cancel' | {reverse: discount}
  const load = useCallback(() => {
    financeApi.invoice(id).then((inv) => setState({ loading: false, error: null, inv })).catch((err) => setState({ loading: false, error: getErrorMessage(err), inv: null }))
  }, [id])
  useEffect(load, [load])
  const done = () => {
    setDialog(null)
    load()
  }

  if (state.error) return <Card><ErrorState title="Couldn't load the invoice" message={state.error} onRetry={load} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const inv = state.inv
  const open = inv.status !== 'cancelled'
  const hasMoney = paisa(inv.paid_total) > 0 || paisa(inv.pending_total) > 0
  const canDiscount = open && can(PERMISSIONS.FINANCE_ADJUST) && paisa(inv.outstanding) - paisa(inv.pending_total) > 0
  const activeItems = inv.items.filter((i) => i.active || !open)

  return (
    <div className="space-y-6 animate-fade-in">
      <div className="space-y-3">
        <Breadcrumbs items={[{ label: 'Invoices', to: '/finance/invoices' }, { label: inv.invoice_number }]} />
        <PageHeader
          title={<span className="flex flex-wrap items-center gap-3"><span className="font-mono">{inv.invoice_number}</span><InvoiceStatusBadge invoice={inv} /></span>}
          description={`${inv.student.full_name} (${inv.student.admission_number}) · ${inv.class.name} – ${inv.section.name}${inv.roll_number ? `, roll ${inv.roll_number}` : ''} · ${inv.academic_year.name}`}
          actions={
            <div className="flex flex-wrap gap-2">
              <Link to={`/finance/invoices/${inv.id}/print`} className={buttonClasses('secondary')}><Printer className="size-4" aria-hidden="true" /> Print</Link>
              {canDiscount && <Button variant="secondary" icon={BadgePercent} onClick={() => setDialog('discount')}>Discount</Button>}
              {open && !hasMoney && can(PERMISSIONS.FINANCE_INVOICE) && <Button variant="secondary" icon={Ban} onClick={() => setDialog('cancel')}>Cancel invoice</Button>}
              {open && paisa(inv.outstanding) > 0 && can(PERMISSIONS.FINANCE_COLLECT) && (
                <Link to={`/finance/collect?student=${inv.student.id}&invoice=${inv.id}`} className={buttonClasses('primary')}><HandCoins className="size-4" aria-hidden="true" /> Collect payment</Link>
              )}
            </div>
          }
        />
      </div>
      {inv.status === 'cancelled' && (
        <Alert tone="warning" icon={Ban} title={`Cancelled ${formatDateTime(inv.cancelled_at)}`}>{inv.cancel_reason}</Alert>
      )}
      {paisa(inv.pending_total) > 0 && (
        <Alert tone="info" title={`${money(inv.pending_total)} by cheque is awaiting clearance`}>It counts as paid only once the cheque clears.</Alert>
      )}
      <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4" data-testid="invoice-totals">
        <MoneyStat label="Subtotal" value={inv.subtotal} hint={`${inv.billing_period_label} · due ${formatDate(inv.due_date)}`} />
        <MoneyStat label="Discounts" value={inv.discount_total} tone="sky" />
        <MoneyStat label="Paid" value={inv.paid_total} tone="emerald" />
        <MoneyStat label="Outstanding" value={inv.outstanding} tone={inv.overdue ? 'rose' : 'amber'} hint={inv.overdue ? 'Overdue' : undefined} testId="invoice-outstanding" />
      </dl>
      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="min-w-0 lg:col-span-2">
          <CardHeader title="Fee items" description={`Snapshot of ${inv.fee_structure.name} (${inv.fee_structure.code}, revision ${inv.fee_structure.revision}) at issue on ${formatDate(inv.issue_date)}.`} />
          <div className="relative overflow-x-auto">
            <table className="min-w-full text-sm">
              <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                <tr><th className="px-4 py-3 sm:pl-6">Fee</th><th className="px-4 py-3">Frequency</th><th className="px-4 py-3 text-right sm:pr-6">Amount</th></tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {activeItems.map((it) => (
                  <tr key={it.id} data-testid="invoice-item">
                    <td className="px-4 py-3 sm:pl-6"><span className="font-medium text-slate-900">{it.description}</span><span className="block text-xs text-slate-500">{it.category_name} · {it.category_code}</span></td>
                    <td className="px-4 py-3 text-slate-600">{FREQUENCY_META[it.billing_frequency]?.label ?? it.billing_frequency}</td>
                    <td className="px-4 py-3 text-right sm:pr-6"><Amount value={it.amount} /></td>
                  </tr>
                ))}
              </tbody>
              <tfoot className="border-t border-slate-200 text-sm">
                <tr><td colSpan={2} className="px-4 py-2 text-right text-slate-500 sm:pl-6">Subtotal</td><td className="px-4 py-2 text-right sm:pr-6"><Amount value={inv.subtotal} /></td></tr>
                <tr><td colSpan={2} className="px-4 py-2 text-right text-slate-500 sm:pl-6">Discounts</td><td className="px-4 py-2 text-right sm:pr-6">− <Amount value={inv.discount_total} /></td></tr>
                <tr><td colSpan={2} className="px-4 py-2 text-right font-medium text-slate-700 sm:pl-6">Net payable</td><td className="px-4 py-2 text-right sm:pr-6"><Amount value={inv.net_payable} strong /></td></tr>
              </tfoot>
            </table>
          </div>
          {inv.notes && <p className="border-t border-slate-100 px-6 py-3 text-sm text-slate-600">{inv.notes}</p>}
        </Card>
        <div className="min-w-0 space-y-6">
          <Card>
            <CardHeader title="Payments" />
            {inv.payments.length === 0 ? (
              <EmptyState icon={HandCoins} title="No payments yet" className="py-8" />
            ) : (
              <ul className="divide-y divide-slate-100">
                {inv.payments.map((p) => (
                  <li key={p.payment_id} className="flex items-center justify-between gap-3 px-5 py-3 text-sm">
                    <Link to={`/finance/payments/${p.payment_id}`} className="min-w-0">
                      <span className="block font-mono text-xs font-medium text-brand-700 hover:underline">{p.receipt_number}</span>
                      <span className="text-xs text-slate-500">{formatDate(p.payment_date)} · {methodLabel(p.method)}</span>
                    </Link>
                    <span className="flex shrink-0 flex-col items-end gap-1">
                      <Amount value={p.amount} strong />
                      {paisa(p.refunded) > 0 && <span className="text-xs text-rose-600">−{money(p.refunded)} refunded</span>}
                      <PaymentStatusBadge status={p.status} />
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </Card>
          <Card>
            <CardHeader title="Discounts" />
            {inv.discounts.length === 0 ? (
              <EmptyState icon={BadgePercent} title="No discounts" className="py-8" />
            ) : (
              <ul className="divide-y divide-slate-100">
                {inv.discounts.map((d) => (
                  <li key={d.id} className={cn('space-y-1 px-5 py-3 text-sm', d.reversed_at && 'opacity-60')} data-testid="discount-row">
                    <div className="flex items-center justify-between gap-3">
                      <span className="font-medium text-slate-900">{DISCOUNT_META[d.discount_type]?.label}{d.percentage ? ` · ${(Number(d.percentage)).toString()}%` : ''}</span>
                      <Amount value={d.amount} className={d.reversed_at ? 'line-through' : undefined} />
                    </div>
                    <p className="text-xs text-slate-600">{d.reason}</p>
                    <p className="text-xs text-slate-400">{d.approved_by?.name ?? 'Unknown'} · {formatDateTime(d.applied_at)}</p>
                    {d.reversed_at ? (
                      <Badge className="bg-slate-100 text-slate-600 ring-slate-500/15">Reversed: {d.reversal_reason}</Badge>
                    ) : open && can(PERMISSIONS.FINANCE_ADJUST) && (
                      <Button size="sm" variant="ghost" icon={Undo2} onClick={() => setDialog({ reverse: d })}>Reverse</Button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
      </div>
      {canDiscount && <DiscountModal invoice={inv} open={dialog === 'discount'} onClose={() => setDialog(null)} onDone={done} />}
      <ReasonDialog open={dialog === 'cancel'} onClose={() => setDialog(null)} title={`Cancel ${inv.invoice_number}?`} confirmLabel="Cancel invoice"
        description="The invoice stays on record, marked cancelled, and its fees can be billed again. Only invoices without payments can be cancelled."
        onConfirm={async (reason) => { await financeApi.cancelInvoice(inv.id, reason); toast.success('Invoice cancelled', inv.invoice_number); done() }} />
      <ReasonDialog open={Boolean(dialog?.reverse)} onClose={() => setDialog(null)} title="Reverse this discount?" confirmLabel="Reverse discount"
        description={dialog?.reverse ? `${money(dialog.reverse.amount)} will be owed again. The discount stays in the history as reversed.` : ''}
        onConfirm={async (reason) => { await financeApi.reverseDiscount(dialog.reverse.id, reason); toast.success('Discount reversed', inv.invoice_number); done() }} />
    </div>
  )
}
