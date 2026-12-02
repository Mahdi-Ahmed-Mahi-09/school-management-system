import { displaySetting } from './display'
// Fee structures (Feature 14). Amounts travel as decimal strings ("1500.50")
// and are handled here as integer paisa, so totals are exact. The server
// recalculates and validates everything; these helpers only preview.

export const FREQUENCIES = ['one_time', 'monthly', 'quarterly', 'half_yearly', 'annual']
export const FREQUENCY_META = {
  one_time: { label: 'One-time', per: 'once', badge: 'bg-violet-50 text-violet-700 ring-violet-600/15' },
  monthly: { label: 'Monthly', per: 'per month', badge: 'bg-sky-50 text-sky-700 ring-sky-600/15' },
  quarterly: { label: 'Quarterly', per: 'per quarter', badge: 'bg-teal-50 text-teal-700 ring-teal-600/15' },
  half_yearly: { label: 'Half-yearly', per: 'per half-year', badge: 'bg-amber-50 text-amber-700 ring-amber-600/20' },
  annual: { label: 'Annual', per: 'per year', badge: 'bg-indigo-50 text-indigo-700 ring-indigo-600/15' },
}

export const CATEGORY_TYPE_META = {
  recurring: { label: 'Recurring', badge: 'bg-sky-50 text-sky-700 ring-sky-600/15' },
  one_time: { label: 'One-time', badge: 'bg-violet-50 text-violet-700 ring-violet-600/15' },
}

export const FEE_STATUSES = ['draft', 'published', 'archived']
export const FEE_STATUS_META = {
  draft: { label: 'Draft', badge: 'bg-amber-50 text-amber-700 ring-amber-600/20', dot: 'bg-amber-500' },
  published: { label: 'Published', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15', dot: 'bg-emerald-500' },
  archived: { label: 'Archived', badge: 'bg-slate-100 text-slate-600 ring-slate-500/15', dot: 'bg-slate-400' },
}

/** One-time categories are billed once; recurring ones periodically. */
export const fitsCategory = (freq, type) => (type === 'one_time' ? freq === 'one_time' : freq !== 'one_time')
export const frequenciesFor = (type) => FREQUENCIES.filter((f) => !type || fitsCategory(f, type))
export const defaultFrequency = (type) => (type === 'one_time' ? 'one_time' : 'monthly')
/** Only fees charged once (one-time or annual) are split into installments. */
export const allowsInstallments = (freq) => freq === 'one_time' || freq === 'annual'

const AMOUNT_RE = /^\d{1,10}(\.\d{1,2})?$/

/** "1,500.5" → 150050 paisa; null when not a valid amount. */
export function toPaisa(value) {
  const s = String(value ?? '').replace(/,/g, '').trim()
  if (!AMOUNT_RE.test(s)) return null
  const [whole, frac = ''] = s.split('.')
  return Number(whole) * 100 + Number(frac.padEnd(2, '0'))
}

/** 150050 → "1500.50". */
export function fromPaisa(p) {
  const sign = p < 0 ? '-' : ''
  const v = Math.abs(p)
  return `${sign}${Math.floor(v / 100)}.${String(v % 100).padStart(2, '0')}`
}

/** "1500.5" or 150050 → "BDT 1,500.50" (exact, no floating point). */
export function formatBDT(value, { currency } = {}) {
  const p = typeof value === 'number' ? value : toPaisa(value)
  if (p == null) return '—'
  const [whole, frac] = fromPaisa(p).split('.')
  const neg = whole.startsWith('-')
  const digits = neg ? whole.slice(1) : whole
  // Settings → Financial display: "BDT 1,500.00" (default) or "৳1,500.00".
  const prefix = currency ?? (displaySetting('finance.currency_display') === 'symbol' ? '৳' : 'BDT ')
  const sep = currency ? ' ' : ''
  return `${neg ? '-' : ''}${prefix}${sep}${digits.replace(/\B(?=(\d{3})+(?!\d))/g, ',')}.${frac}`
}

/** "33.33" → 3333 (hundredths of a percent); null when invalid or over 100. */
export function toBasisPoints(value) {
  const s = String(value ?? '').trim()
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(s)) return null
  const [whole, frac = ''] = s.split('.')
  const v = Number(whole) * 100 + Number(frac.padEnd(2, '0'))
  return v <= 10000 ? v : null
}

/**
 * Splits a total by percentages exactly as the server does: every share but
 * the last is rounded down to the paisa, the last takes the remainder.
 */
export function splitByPercent(totalPaisa, basisPoints) {
  let used = 0
  return basisPoints.map((bp, i) => {
    if (i === basisPoints.length - 1) return totalPaisa - used
    const share = Math.floor((totalPaisa * bp) / 10000)
    used += share
    return share
  })
}

/** Totals per billing frequency (only frequencies in use, in display order). */
export function summarize(items) {
  const by = {}
  for (const it of items) {
    const p = toPaisa(it.amount)
    if (p == null || !it.billing_frequency) continue
    by[it.billing_frequency] ??= { billing_frequency: it.billing_frequency, items: 0, compulsory: 0, optional: 0 }
    const t = by[it.billing_frequency]
    t.items += 1
    if (it.is_compulsory) t.compulsory += p
    else t.optional += p
  }
  return FREQUENCIES.filter((f) => by[f]).map((f) => ({ ...by[f], compulsory: fromPaisa(by[f].compulsory), optional: fromPaisa(by[f].optional) }))
}

export function feeActions(s) {
  const open = s.academic_year?.status !== 'completed'
  return {
    edit: s.status === 'draft' && open,
    publish: s.status === 'draft' && open,
    archive: s.status === 'published',
    revise: s.status === 'published' && !s.revised_by_structure_id && open,
    remove: s.status === 'draft',
  }
}

export const scopeLabel = (s) => (s.section ? `Section ${s.section.name} only` : 'All sections')
