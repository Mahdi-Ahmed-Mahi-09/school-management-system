// Payments and financial management (Feature 15). Amounts arrive as decimal
// strings and are handled as integer paisa (see lib/fees.js), so sums are
// exact. The server validates and recalculates everything; these helpers only
// format and preview.
import { getErrorMessage } from '../api/client'
import { financeApi } from '../api/services'
import { formatBDT, fromPaisa, toPaisa } from './fees'

export { formatBDT, fromPaisa, toPaisa }

/** Paisa of a server amount ("1500.50"); 0 when missing. */
export const paisa = (v) => (typeof v === 'number' ? v : toPaisa(v) ?? 0)
export const money = (v) => formatBDT(paisa(v))
/** Sums server amounts exactly. */
export const sumMoney = (list, pick = (x) => x) => list.reduce((t, x) => t + paisa(pick(x)), 0)

export const INVOICE_STATUSES = ['unpaid', 'partially_paid', 'paid', 'overdue', 'cancelled']
export const INVOICE_STATUS_META = {
  unpaid: { label: 'Unpaid', badge: 'bg-amber-50 text-amber-700 ring-amber-600/20', dot: 'bg-amber-500' },
  partially_paid: { label: 'Partially paid', badge: 'bg-sky-50 text-sky-700 ring-sky-600/15', dot: 'bg-sky-500' },
  paid: { label: 'Paid', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15', dot: 'bg-emerald-500' },
  overdue: { label: 'Overdue', badge: 'bg-rose-50 text-rose-700 ring-rose-600/15', dot: 'bg-rose-500' },
  cancelled: { label: 'Cancelled', badge: 'bg-slate-100 text-slate-500 ring-slate-500/15', dot: 'bg-slate-400' },
}

export const PAYMENT_METHODS = ['cash', 'bank_transfer', 'cheque', 'bkash_manual', 'nagad_manual', 'rocket_manual', 'other']
export const METHOD_META = {
  cash: { label: 'Cash', reference: null },
  bank_transfer: { label: 'Bank transfer', reference: 'Bank transaction reference' },
  cheque: { label: 'Cheque', reference: 'Cheque number' },
  bkash_manual: { label: 'bKash (manual)', reference: 'bKash transaction ID' },
  nagad_manual: { label: 'Nagad (manual)', reference: 'Nagad transaction ID' },
  rocket_manual: { label: 'Rocket (manual)', reference: 'Rocket transaction ID' },
  other: { label: 'Other', reference: null },
}
/** Every method but cash and "other" needs a reference; mobile and bank payments are verified afterwards. */
export const needsReference = (m) => Boolean(METHOD_META[m]?.reference)
export const methodLabel = (m) => METHOD_META[m]?.label ?? m

export const PAYMENT_STATUS_META = {
  completed: { label: 'Completed', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15', dot: 'bg-emerald-500' },
  pending_clearance: { label: 'Cheque pending', badge: 'bg-amber-50 text-amber-700 ring-amber-600/20', dot: 'bg-amber-500' },
  bounced: { label: 'Bounced', badge: 'bg-rose-50 text-rose-700 ring-rose-600/15', dot: 'bg-rose-500' },
  partially_refunded: { label: 'Partly refunded', badge: 'bg-sky-50 text-sky-700 ring-sky-600/15', dot: 'bg-sky-500' },
  refunded: { label: 'Refunded', badge: 'bg-slate-100 text-slate-600 ring-slate-500/15', dot: 'bg-slate-400' },
  reversed: { label: 'Reversed', badge: 'bg-slate-100 text-slate-600 ring-slate-500/15', dot: 'bg-slate-500' },
}

export const ACCOUNT_TYPES = ['cash', 'bank', 'mfs', 'other']
export const ACCOUNT_TYPE_META = {
  cash: { label: 'Cash', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15' },
  bank: { label: 'Bank', badge: 'bg-indigo-50 text-indigo-700 ring-indigo-600/15' },
  mfs: { label: 'Mobile financial service', badge: 'bg-pink-50 text-pink-700 ring-pink-600/15' },
  other: { label: 'Other', badge: 'bg-slate-100 text-slate-600 ring-slate-500/15' },
}

export const DISCOUNT_TYPES = ['fixed', 'percentage', 'scholarship', 'waiver', 'concession']
export const DISCOUNT_META = {
  fixed: { label: 'Fixed discount', hint: 'A fixed amount off the invoice.' },
  percentage: { label: 'Percentage discount', hint: 'A percentage of the invoice subtotal.' },
  scholarship: { label: 'Scholarship', hint: 'An amount covered by a scholarship.' },
  waiver: { label: 'Waiver', hint: 'Waives what remains (or an amount you enter).' },
  concession: { label: 'Concession', hint: 'A special reduction, such as for siblings or staff.' },
}

export const EXPENSE_STATUS_META = {
  draft: { label: 'Draft', badge: 'bg-amber-50 text-amber-700 ring-amber-600/20', dot: 'bg-amber-500' },
  recorded: { label: 'Recorded', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15', dot: 'bg-emerald-500' },
  reversed: { label: 'Reversed', badge: 'bg-slate-100 text-slate-600 ring-slate-500/15', dot: 'bg-slate-400' },
}

export const TXN_META = {
  payment: { label: 'Fee payment', in: true },
  refund: { label: 'Refund', in: false },
  payment_reversal: { label: 'Payment reversal', in: false },
  expense: { label: 'Expense', in: false },
  expense_reversal: { label: 'Expense reversal', in: true },
}

export const LEDGER_META = {
  invoice: 'Invoice',
  discount: 'Discount',
  discount_reversal: 'Discount reversed',
  payment: 'Payment',
  refund: 'Refund',
  reversal: 'Payment reversed',
  cancellation: 'Invoice cancelled',
  cheque_pending: 'Cheque received',
  cheque_bounced: 'Cheque bounced',
}

export const PERIOD_TYPES = [
  { value: 'month', label: 'Monthly', hint: 'Monthly fees for one month', placeholder: '2026-01' },
  { value: 'quarter', label: 'Quarterly', hint: 'Quarterly fees for one quarter', placeholder: '2026-Q1' },
  { value: 'half_year', label: 'Half-yearly', hint: 'Half-yearly fees for one half', placeholder: '2026-H1' },
  { value: 'annual', label: 'Annual', hint: 'Annual fees for the academic year' },
  { value: 'one_time', label: 'One-time', hint: 'One-time fees such as admission' },
  { value: 'installment', label: 'Installment', hint: 'One installment of fees with an installment plan', placeholder: '1' },
]

/** Periods offered in the generation wizard for a year (YYYY-MM-DD bounds). */
export function periodOptions(type, year) {
  if (!year) return []
  const start = new Date(`${year.start_date}T00:00:00Z`)
  const end = new Date(`${year.end_date}T00:00:00Z`)
  const out = []
  const seen = new Set()
  for (let d = new Date(start); d <= end; d.setUTCMonth(d.getUTCMonth() + 1, 1)) {
    const y = d.getUTCFullYear()
    const m = d.getUTCMonth() + 1
    let value
    let label
    if (type === 'month') {
      value = `${y}-${String(m).padStart(2, '0')}`
      label = d.toLocaleString('en-GB', { month: 'long', year: 'numeric', timeZone: 'UTC' })
    } else if (type === 'quarter') {
      const q = Math.ceil(m / 3)
      value = `${y}-Q${q}`
      label = `Quarter ${q}, ${y}`
    } else if (type === 'half_year') {
      const h = m <= 6 ? 1 : 2
      value = `${y}-H${h}`
      label = `${h === 1 ? 'First' : 'Second'} half, ${y}`
    } else return []
    if (!seen.has(value)) {
      seen.add(value)
      out.push({ value, label })
    }
  }
  return out
}

export const studentLabel = (s) => (s ? `${s.full_name} (${s.admission_number})` : '—')
export const classLabel = (x) => (x?.class ? `${x.class.name}${x.section?.name ? ` – ${x.section.name}` : ''}` : '—')

/** A fresh key per form, so resubmitting the same form never records twice. */
export const newIdempotencyKey = () =>
  globalThis.crypto?.randomUUID?.() ??
  'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0
    return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16)
  })

/** Today in the browser as YYYY-MM-DD. */
export const todayISO = () => {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
export const monthStartISO = () => `${todayISO().slice(0, 8)}01`

/** Downloads a finance CSV export and saves it with the server's file name. */
export async function downloadFinanceCsv(params) {
  let res
  try {
    res = await financeApi.export(params)
  } catch (err) {
    const data = err?.response?.data
    if (data instanceof Blob) {
      let parsed
      try {
        parsed = JSON.parse(await data.text())
      } catch {
        throw new Error('The export failed.')
      }
      throw new Error(parsed?.error?.message ?? 'The export failed.')
    }
    throw new Error(getErrorMessage(err, 'The export failed.'))
  }
  const disposition = res.headers['content-disposition'] ?? ''
  const name = /filename="([^"]+)"/.exec(disposition)?.[1] ?? `${params.report}.csv`
  const url = URL.createObjectURL(res.data)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

/** Spreads an amount over open invoices, oldest due first (an editable suggestion). */
export function autoAllocate(amountPaisa, invoices) {
  let left = amountPaisa
  const out = {}
  for (const inv of [...invoices].sort((a, b) => a.due_date.localeCompare(b.due_date) || a.invoice_number.localeCompare(b.invoice_number))) {
    const avail = paisa(inv.outstanding) - paisa(inv.pending_total)
    const take = Math.max(0, Math.min(avail, left))
    if (take > 0) out[inv.id] = fromPaisa(take)
    left -= take
  }
  return out
}
