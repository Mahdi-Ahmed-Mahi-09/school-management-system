import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { HandCoins, Info, Wand2 } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { financeApi } from '../../api/services'
import { Amount, InvoiceStatusBadge, MoneyStat, StudentSearch } from '../../components/finance/FinanceParts'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { Alert, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { TextArea } from '../../components/ui/Sections'
import { useToast } from '../../components/ui/Toast'
import { METHOD_META, PAYMENT_METHODS, autoAllocate, fromPaisa, money, needsReference, newIdempotencyKey, paisa, todayISO, toPaisa } from '../../lib/finance'
import { formatDate } from '../../lib/utils'

const preferredAccount = { cash: 'cash', bank_transfer: 'bank', cheque: 'bank', bkash_manual: 'mfs', nagad_manual: 'mfs', rocket_manual: 'mfs' }

export default function CollectPaymentPage() {
  const toast = useToast()
  const navigate = useNavigate()
  const [search] = useSearchParams()
  const [student, setStudent] = useState(null)
  const [summary, setSummary] = useState({ loading: false, error: null, data: null })
  const [accounts, setAccounts] = useState([])
  const [f, setF] = useState({ method: 'cash', account_id: '', amount: '', reference: '', payment_date: todayISO(), remarks: '' })
  const [alloc, setAlloc] = useState({})
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  const [key, setKey] = useState(newIdempotencyKey)

  useEffect(() => {
    financeApi.accounts().then((list) => setAccounts(list.filter((a) => a.status === 'active'))).catch(() => setAccounts([]))
  }, [])
  // Pre-select from ?student= (and ?invoice=).
  const presetStudent = search.get('student')
  const presetInvoice = search.get('invoice')
  useEffect(() => {
    const id = student?.id ?? presetStudent
    if (!id) {
      setSummary({ loading: false, error: null, data: null })
      return
    }
    setSummary({ loading: true, error: null, data: null })
    financeApi.studentSummary(id)
      .then((data) => {
        setSummary({ loading: false, error: null, data })
        if (!student) setStudent(data.student)
        const inv = presetInvoice && data.open_invoices.find((i) => i.id === presetInvoice)
        if (inv) {
          const avail = paisa(inv.outstanding) - paisa(inv.pending_total)
          setAlloc({ [inv.id]: fromPaisa(avail) })
          setF((x) => ({ ...x, amount: fromPaisa(avail) }))
        }
      })
      .catch((err) => setSummary({ loading: false, error: getErrorMessage(err), data: null }))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [student?.id, presetStudent])
  useEffect(() => {
    const want = preferredAccount[f.method]
    const match = accounts.find((a) => a.account_type === want) ?? accounts[0]
    setF((x) => (x.account_id && accounts.some((a) => a.id === x.account_id && a.account_type === want) ? x : { ...x, account_id: match?.id ?? '' }))
  }, [f.method, accounts])

  const invoices = useMemo(() => summary.data?.open_invoices ?? [], [summary.data])
  const amountP = toPaisa(f.amount)
  const allocTotal = Object.values(alloc).reduce((t, v) => t + (toPaisa(v) ?? 0), 0)
  const mismatch = amountP != null && allocTotal !== amountP
  const pickStudent = (s) => {
    setStudent(s)
    setAlloc({})
    setErrors({})
    setF((x) => ({ ...x, amount: '' }))
    if (!s) navigate('/finance/collect', { replace: true })
  }
  const submit = async (e) => {
    e.preventDefault()
    setBusy(true)
    setErrors({})
    try {
      const allocations = Object.entries(alloc).filter(([, v]) => (toPaisa(v) ?? 0) > 0).map(([invoice_id, amount]) => ({ invoice_id, amount: String(amount).trim() }))
      const p = await financeApi.recordPayment({
        student_id: student.id, method: f.method, account_id: f.account_id, amount: f.amount.trim(), reference: f.reference.trim() || undefined,
        payment_date: f.payment_date || undefined, remarks: f.remarks.trim() || undefined, allocations, idempotency_key: key,
      })
      toast.success(p.duplicate ? 'Already recorded' : p.status === 'pending_clearance' ? 'Cheque recorded — awaiting clearance' : 'Payment recorded', `Receipt ${p.receipt_number} · ${money(p.amount)}`)
      setKey(newIdempotencyKey())
      navigate(`/finance/payments/${p.id}`)
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error("Couldn't record the payment", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  const s = summary.data

  return (
    <div className="space-y-6 animate-fade-in">
      <div className="space-y-3">
        <Breadcrumbs items={[{ label: 'Payments', to: '/finance/payments' }, { label: 'Collect payment' }]} />
        <PageHeader title="Collect payment"
          description="Record money received at the office — cash, bank transfer, cheque or a mobile wallet transfer the student already made. Nothing is charged online; never ask for a PIN or OTP." />
      </div>
      <Card className="p-5 sm:p-6"><StudentSearch value={student} onChange={pickStudent} /></Card>
      {summary.error && <Card><ErrorState title="Couldn't load the student's dues" message={summary.error} /></Card>}
      {summary.loading && <Skeleton className="h-64" />}
      {s && (
        <form onSubmit={submit} className="space-y-6" noValidate>
          <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <MoneyStat label="Outstanding" value={s.outstanding} tone="amber" hint={s.class ? `${s.class.name} – ${s.section?.name ?? ''} · ${s.academic_year?.name ?? ''}` : undefined} />
            <MoneyStat label="Overdue" value={s.overdue} tone="rose" />
            <MoneyStat label="Cheques awaiting clearance" value={s.pending_cheques} tone="sky" />
            <MoneyStat label="Payable now" value={s.available_to_pay} tone="emerald" testId="available-to-pay" />
          </dl>
          <div className="grid gap-6 lg:grid-cols-5">
            <Card className="min-w-0 lg:col-span-3">
              <CardHeader title="Open invoices" description="Enter how much of the payment goes to each invoice. The allocations must add up to the amount received."
                action={amountP > 0 && <Button size="sm" variant="secondary" icon={Wand2} onClick={() => setAlloc(autoAllocate(amountP, invoices))}>Oldest first</Button>} />
              {invoices.length === 0 ? (
                <EmptyState icon={HandCoins} title="Nothing is due" description="This student has no open invoices." />
              ) : (
                <div className="relative overflow-x-auto">
                  <table className="min-w-full text-sm">
                    <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                      <tr><th className="px-4 py-3 sm:pl-6">Invoice</th><th className="px-4 py-3">Due</th><th className="px-4 py-3 text-right">Payable now</th><th className="w-36 px-4 py-3 sm:pr-6">Pay</th></tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {invoices.map((i) => {
                        const avail = paisa(i.outstanding) - paisa(i.pending_total)
                        return (
                          <tr key={i.id} data-testid="open-invoice">
                            <td className="px-4 py-3 sm:pl-6">
                              <Link to={`/finance/invoices/${i.id}`} className="font-mono text-xs font-medium text-brand-700 hover:underline">{i.invoice_number}</Link>
                              <span className="block text-xs text-slate-500">{i.billing_period_label}</span>
                              <InvoiceStatusBadge invoice={i} />
                            </td>
                            <td className="px-4 py-3 whitespace-nowrap text-slate-600">{formatDate(i.due_date)}</td>
                            <td className="px-4 py-3 text-right"><Amount value={avail} strong />{paisa(i.pending_total) > 0 && <span className="block text-xs text-slate-500">{money(i.pending_total)} by cheque pending</span>}</td>
                            <td className="px-4 py-3 sm:pr-6">
                              <input aria-label={`Amount for ${i.invoice_number}`} inputMode="decimal" disabled={avail <= 0} value={alloc[i.id] ?? ''}
                                onChange={(e) => setAlloc((a) => ({ ...a, [i.id]: e.target.value }))} placeholder="0.00"
                                className="block w-full rounded-lg border border-slate-300 px-2 py-1.5 text-right text-sm tabular-nums focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20 focus:outline-none disabled:bg-slate-50" />
                            </td>
                          </tr>
                        )
                      })}
                    </tbody>
                    <tfoot className="border-t border-slate-200">
                      <tr><td colSpan={3} className="px-4 py-3 text-right text-slate-600 sm:pl-6">Allocated</td>
                        <td className="px-4 py-3 text-right font-semibold tabular-nums sm:pr-6" data-testid="allocated-total">{money(allocTotal)}</td></tr>
                    </tfoot>
                  </table>
                </div>
              )}
              {Object.entries(errors).filter(([k]) => k.startsWith('allocations')).map(([k, v]) => (
                <p key={k} className="px-6 pb-4 text-sm text-rose-600">{v}</p>
              ))}
            </Card>
            <Card className="min-w-0 lg:col-span-2">
              <CardHeader title="Payment" />
              <div className="space-y-4 p-5 sm:p-6">
                <Select label="Method" required value={f.method} onChange={(e) => setF({ ...f, method: e.target.value })} error={errors.method}>
                  {PAYMENT_METHODS.map((m) => <option key={m} value={m}>{METHOD_META[m].label}</option>)}
                </Select>
                <Select label="Received into" required value={f.account_id} onChange={(e) => setF({ ...f, account_id: e.target.value })} error={errors.account_id}
                  hint={accounts.length === 0 ? 'Add an account first under Finance → Accounts.' : undefined}>
                  <option value="">Choose…</option>
                  {accounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
                </Select>
                <Input label="Amount received (BDT)" required inputMode="decimal" value={f.amount} onChange={(e) => setF({ ...f, amount: e.target.value })} error={errors.amount}
                  hint={mismatch && allocTotal > 0 ? `Allocated ${money(allocTotal)} — they must match.` : undefined} />
                {needsReference(f.method) && (
                  <Input label={METHOD_META[f.method].reference} required value={f.reference} onChange={(e) => setF({ ...f, reference: e.target.value })} error={errors.reference} maxLength={100}
                    hint="Used to verify the payment and to stop the same transaction being recorded twice." />
                )}
                {!needsReference(f.method) && f.method !== 'cash' && (
                  <Input label="Reference" value={f.reference} onChange={(e) => setF({ ...f, reference: e.target.value })} error={errors.reference} maxLength={100} />
                )}
                <Input label="Payment date" type="date" max={todayISO()} value={f.payment_date} onChange={(e) => setF({ ...f, payment_date: e.target.value })} error={errors.payment_date} />
                <TextArea label="Remarks" rows={2} value={f.remarks} onChange={(e) => setF({ ...f, remarks: e.target.value })} error={errors.remarks} maxLength={500} />
                {f.method === 'cheque' && <Alert tone="info" icon={Info}>A cheque is recorded as pending. It counts as paid only once you mark it cleared.</Alert>}
                {['bkash_manual', 'nagad_manual', 'rocket_manual', 'bank_transfer'].includes(f.method) && (
                  <Alert tone="info" icon={Info}>Check the transaction in the account's statement, then mark the payment verified.</Alert>
                )}
                {errors.idempotency_key && <p className="text-sm text-rose-600">{errors.idempotency_key}</p>}
                <Button type="submit" className="w-full" icon={HandCoins} loading={busy} disabled={!invoices.length || amountP == null || amountP <= 0 || mismatch || !f.account_id}>
                  Record {amountP > 0 ? money(amountP) : 'payment'}
                </Button>
              </div>
            </Card>
          </div>
        </form>
      )}
    </div>
  )
}
