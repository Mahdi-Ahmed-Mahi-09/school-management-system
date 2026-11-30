import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { BadgeCheck, Ban, CircleCheck, Printer, RotateCcw, Undo2 } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { financeApi } from '../../api/services'
import { Amount, InvoiceStatusBadge, MoneyStat, PaymentStatusBadge, ReasonDialog } from '../../components/finance/FinanceParts'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, CardHeader, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { Modal } from '../../components/ui/Modal'
import { DetailItem, TextArea } from '../../components/ui/Sections'
import { useConfirmAction } from '../../components/ui/useConfirmAction'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { METHOD_META, PAYMENT_METHODS, fromPaisa, methodLabel, money, paisa, todayISO, toPaisa } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate, formatDateTime } from '../../lib/utils'

function RefundModal({ payment, open, onClose, onDone }) {
  const toast = useToast()
  const refundable = payment.allocations.filter((a) => paisa(a.amount) - paisa(a.refunded) > 0)
  const multi = payment.allocations.length > 1
  const [f, setF] = useState({ amount: '', reason: '', method: payment.method === 'cheque' ? 'cash' : payment.method, account_id: '', refund_date: todayISO() })
  const [alloc, setAlloc] = useState({})
  const [accounts, setAccounts] = useState([])
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (!open) return
    setErrors({})
    setAlloc({})
    setF((x) => ({ ...x, amount: '', reason: '' }))
    financeApi.accounts().then((l) => setAccounts(l.filter((a) => a.status === 'active'))).catch(() => setAccounts([]))
  }, [open])
  const allocTotal = Object.values(alloc).reduce((t, v) => t + (toPaisa(v) ?? 0), 0)
  const amount = multi ? fromPaisa(allocTotal) : f.amount
  const submit = async (e) => {
    e.preventDefault()
    setBusy(true)
    setErrors({})
    try {
      await financeApi.refundPayment(payment.id, {
        amount: String(amount).trim(), reason: f.reason, method: f.method, account_id: f.account_id || undefined, refund_date: f.refund_date || undefined,
        allocations: multi ? Object.entries(alloc).filter(([, v]) => (toPaisa(v) ?? 0) > 0).map(([invoice_id, a]) => ({ invoice_id, amount: a.trim() })) : undefined,
      })
      toast.success('Refund recorded', `${money(amount)} returned to ${payment.student.full_name}`)
      onDone()
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error("Couldn't record the refund", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal open={open} onClose={() => !busy && onClose()} title="Refund" icon={RotateCcw} size="lg"
      description={`Money handed back to the student. At most ${money(payment.net_amount)} of ${payment.receipt_number} can be refunded. The invoices it paid will owe that amount again.`}
      footer={<><Button variant="secondary" onClick={onClose} disabled={busy}>Cancel</Button><Button type="submit" form="refund-form" variant="danger" loading={busy}>Refund {money(toPaisa(amount) ?? 0)}</Button></>}>
      <form id="refund-form" onSubmit={submit} className="space-y-4">
        {multi ? (
          <div className="space-y-2">
            <p className="text-sm font-medium text-slate-700">Refund from each invoice</p>
            {refundable.map((a) => (
              <div key={a.invoice_id} className="flex items-center justify-between gap-3 text-sm">
                <span className="min-w-0"><span className="font-mono text-xs">{a.invoice_number}</span> <span className="text-xs text-slate-500">· up to {money(paisa(a.amount) - paisa(a.refunded))}</span></span>
                <input aria-label={`Refund from ${a.invoice_number}`} inputMode="decimal" value={alloc[a.invoice_id] ?? ''} onChange={(e) => setAlloc({ ...alloc, [a.invoice_id]: e.target.value })}
                  className="w-32 rounded-lg border border-slate-300 px-2 py-1.5 text-right text-sm tabular-nums" placeholder="0.00" />
              </div>
            ))}
            {Object.entries(errors).filter(([k]) => k.startsWith('allocations') || k === 'amount').map(([k, v]) => <p key={k} className="text-xs text-rose-600">{v}</p>)}
          </div>
        ) : (
          <Input label="Amount (BDT)" required inputMode="decimal" value={f.amount} onChange={(e) => setF({ ...f, amount: e.target.value })} error={errors.amount} />
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <Select label="Returned by" value={f.method} onChange={(e) => setF({ ...f, method: e.target.value })} error={errors.method}>
            {PAYMENT_METHODS.filter((m) => m !== 'cheque').map((m) => <option key={m} value={m}>{METHOD_META[m].label}</option>)}
          </Select>
          <Select label="Paid from account" value={f.account_id} onChange={(e) => setF({ ...f, account_id: e.target.value })} error={errors.account_id}>
            <option value="">{payment.account.name} (the receiving account)</option>
            {accounts.filter((a) => a.id !== payment.account.id).map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
          </Select>
          <Input label="Refund date" type="date" max={todayISO()} value={f.refund_date} onChange={(e) => setF({ ...f, refund_date: e.target.value })} error={errors.refund_date} />
        </div>
        <TextArea label="Reason" required value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} error={errors.reason} maxLength={500} />
      </form>
    </Modal>
  )
}

export default function PaymentDetailPage() {
  const { id } = useParams()
  const { can } = useAuth()
  const toast = useToast()
  const { confirm, dialog: confirmDialog } = useConfirmAction()
  const [state, setState] = useState({ loading: true, error: null, p: null, receipt: null })
  const [dialog, setDialog] = useState(null)
  const load = useCallback(() => {
    Promise.all([financeApi.payment(id), financeApi.receipt(id)])
      .then(([p, receipt]) => setState({ loading: false, error: null, p, receipt }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), p: null, receipt: null }))
  }, [id])
  useEffect(load, [load])
  const done = () => { setDialog(null); load() }

  if (state.error) return <Card><ErrorState title="Couldn't load the payment" message={state.error} onRetry={load} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const p = state.p
  const refunds = state.receipt?.refunds ?? []
  const collect = can(PERMISSIONS.FINANCE_COLLECT)
  const adjust = can(PERMISSIONS.FINANCE_ADJUST)
  const pending = p.status === 'pending_clearance'
  const collected = ['completed', 'partially_refunded'].includes(p.status)
  const canVerify = collect && collected && !p.verified_at && p.method !== 'cheque'
  const canRefund = adjust && collected && paisa(p.net_amount) > 0
  const canReverse = adjust && (pending || collected)

  return (
    <div className="space-y-6 animate-fade-in">
      <div className="space-y-3">
        <Breadcrumbs items={[{ label: 'Payments', to: '/finance/payments' }, { label: p.receipt_number }]} />
        <PageHeader
          title={<span className="flex flex-wrap items-center gap-3"><span className="font-mono">{p.receipt_number}</span><PaymentStatusBadge status={p.status} /></span>}
          description={`${p.student.full_name} (${p.student.admission_number}) · ${methodLabel(p.method)} · ${formatDate(p.payment_date)}`}
          actions={
            <div className="flex flex-wrap gap-2">
              <Link to={`/finance/payments/${p.id}/receipt`} className={buttonClasses('secondary')}><Printer className="size-4" aria-hidden="true" /> Receipt</Link>
              {canVerify && (
                <Button variant="secondary" icon={BadgeCheck} onClick={() => confirm({
                  title: 'Mark this payment verified?', tone: 'brand', icon: BadgeCheck, confirmLabel: 'Verify',
                  description: `Confirm that ${money(p.amount)} with reference ${p.reference ?? '—'} has arrived in ${p.account.name}.`,
                  run: () => financeApi.verifyPayment(p.id), success: ['Payment verified', p.receipt_number], onDone: load,
                })}>Verify</Button>
              )}
              {pending && collect && (
                <>
                  <Button variant="success" icon={CircleCheck} onClick={() => confirm({
                    title: 'Mark the cheque cleared?', tone: 'brand', icon: CircleCheck, confirmLabel: 'Cheque cleared',
                    description: `${money(p.amount)} is then counted as received today in ${p.account.name} and settles the invoices.`,
                    run: () => financeApi.clearCheque(p.id), success: ['Cheque cleared', p.receipt_number], onDone: load,
                  })}>Cleared</Button>
                  <Button variant="secondary" icon={Ban} onClick={() => setDialog('bounce')}>Bounced</Button>
                </>
              )}
              {canRefund && <Button variant="secondary" icon={RotateCcw} onClick={() => setDialog('refund')}>Refund</Button>}
              {canReverse && <Button variant="danger" icon={Undo2} onClick={() => setDialog('reverse')}>Reverse</Button>}
            </div>
          }
        />
      </div>
      {pending && <Alert tone="warning" title="Cheque awaiting clearance">This payment isn't counted as received until the cheque clears.</Alert>}
      {p.status_reason && <Alert tone={p.status === 'bounced' || p.status === 'reversed' ? 'danger' : 'info'} title={p.status === 'bounced' ? 'Cheque bounced' : p.status === 'reversed' ? 'Payment reversed' : 'Note'}>{p.status_reason}</Alert>}
      {state.receipt && (
        <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <MoneyStat label="Amount" value={p.amount} />
          <MoneyStat label="Refunded or reversed" value={p.refunded_total} tone="rose" />
          <MoneyStat label="Net received" value={p.net_amount} tone="emerald" testId="payment-net" />
          <MoneyStat label="Student's balance on these invoices" value={state.receipt.remaining_balance} tone="amber" />
        </dl>
      )}
      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="min-w-0 lg:col-span-2">
          <CardHeader title="Allocated to invoices" />
          <div className="relative overflow-x-auto">
            <table className="min-w-full text-sm">
              <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                <tr><th className="px-4 py-3 sm:pl-6">Invoice</th><th className="px-4 py-3 text-right">Paid</th><th className="px-4 py-3 text-right">Refunded</th><th className="px-4 py-3 text-right">Invoice now owes</th><th className="px-4 py-3 sm:pr-6">Invoice status</th></tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {p.allocations.map((a) => (
                  <tr key={a.id} data-testid="allocation-row">
                    <td className="px-4 py-3 sm:pl-6"><Link to={`/finance/invoices/${a.invoice_id}`} className="font-mono text-xs font-medium text-brand-700 hover:underline">{a.invoice_number}</Link><span className="block text-xs text-slate-500">{a.billing_period_label}</span></td>
                    <td className="px-4 py-3 text-right"><Amount value={a.amount} strong /></td>
                    <td className="px-4 py-3 text-right"><Amount value={a.refunded} tone={paisa(a.refunded) ? 'bad' : 'muted'} /></td>
                    <td className="px-4 py-3 text-right"><Amount value={a.invoice_outstanding} /></td>
                    <td className="px-4 py-3 sm:pr-6"><InvoiceStatusBadge status={a.invoice_status} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {refunds.length > 0 && (
            <>
              <CardHeader title="Refunds and reversals" className="border-t" />
              <ul className="divide-y divide-slate-100">
                {refunds.map((r) => (
                  <li key={r.id} className="flex items-start justify-between gap-3 px-6 py-3 text-sm" data-testid="payment-refund">
                    <span className="min-w-0"><span className="font-medium text-slate-900">{r.kind === 'reversal' ? 'Reversal' : 'Refund'} {r.refund_number}</span>
                      <span className="block text-xs text-slate-500">{formatDate(r.refund_date)} · {methodLabel(r.method)} from {r.account.name} · {r.processed_by?.name}</span>
                      <span className="block text-xs text-slate-600">{r.reason}</span></span>
                    <Amount value={r.amount} tone="bad" />
                  </li>
                ))}
              </ul>
            </>
          )}
        </Card>
        <Card className="min-w-0">
          <CardHeader title="Details" />
          <dl className="grid gap-5 p-5 sm:p-6">
            <DetailItem label="Payment number" value={p.payment_number} mono />
            <DetailItem label="Received into" value={p.account.name} />
            <DetailItem label={METHOD_META[p.method]?.reference ?? 'Reference'} value={p.reference} mono />
            <DetailItem label="Verified" value={p.verified_at ? `${formatDateTime(p.verified_at)} by ${p.verified_by?.name ?? '—'}` : collected ? 'Not yet' : null} />
            {p.cleared_at && <DetailItem label="Cheque cleared" value={formatDateTime(p.cleared_at)} />}
            {p.bounced_at && <DetailItem label="Cheque bounced" value={formatDateTime(p.bounced_at)} />}
            {p.reversed_at && <DetailItem label="Reversed" value={formatDateTime(p.reversed_at)} />}
            <DetailItem label="Recorded by" value={`${p.recorded_by?.name ?? '—'} · ${formatDateTime(p.created_at)}`} />
            <DetailItem label="Remarks" value={p.remarks} />
          </dl>
        </Card>
      </div>
      {canRefund && <RefundModal payment={p} open={dialog === 'refund'} onClose={() => setDialog(null)} onDone={done} />}
      <ReasonDialog open={dialog === 'bounce'} onClose={() => setDialog(null)} title="Mark the cheque bounced?" confirmLabel="Cheque bounced"
        description={`No money was received. The invoices will owe ${money(p.amount)} again. The payment stays on record as bounced.`}
        onConfirm={async (reason) => { await financeApi.bounceCheque(p.id, reason); toast.success('Cheque marked bounced', p.receipt_number); done() }} />
      <ReasonDialog open={dialog === 'reverse'} onClose={() => setDialog(null)} title={`Reverse ${p.receipt_number}?`} confirmLabel="Reverse payment"
        description={pending ? 'The cheque is withdrawn. No money was counted, so no ledger entry is made.'
          : `For a payment recorded by mistake. ${money(p.net_amount)} is taken back out of ${p.account.name} and the invoices owe it again. The payment and its receipt number stay on record.`}
        onConfirm={async (reason) => { await financeApi.reversePayment(p.id, reason); toast.success('Payment reversed', p.receipt_number); done() }} />
      {confirmDialog}
    </div>
  )
}
