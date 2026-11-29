// Rows of the fee item editor and their payloads.
import { frequenciesFor, toPaisa } from './fees'

let nextKey = 1
export const newFeeRow = (patch) => ({ key: nextKey++, category_id: '', amount: '', billing_frequency: '', is_compulsory: true, description: '', ...patch })

/** Client-side checks for one row (the server checks again). */
export function rowProblems(row, rows, categories) {
  const e = {}
  const cat = categories.find((c) => c.id === row.category_id)
  if (!row.category_id) e.category_id = 'Choose a category.'
  else if (rows.some((r) => r.key !== row.key && r.category_id === row.category_id)) e.category_id = 'This category is already listed.'
  const p = toPaisa(row.amount)
  if (row.amount === '') e.amount = 'Enter an amount.'
  else if (p == null) e.amount = 'Use a number with at most two decimals.'
  else if (p <= 0) e.amount = 'Must be greater than zero.'
  if (!row.billing_frequency) e.billing_frequency = 'Choose how often.'
  else if (cat && !frequenciesFor(cat.category_type).includes(row.billing_frequency)) e.billing_frequency = 'Not valid for this category.'
  return e
}

/** Row → API payload. */
export const rowPayload = (r) => ({
  category_id: r.category_id,
  amount: r.amount.replace(/,/g, '').trim(),
  billing_frequency: r.billing_frequency,
  is_compulsory: r.is_compulsory,
  description: r.description,
})

/** Server details "items[i].field" → { i: { field } }. */
export function itemErrors(details) {
  const out = {}
  for (const [k, v] of Object.entries(details ?? {})) {
    const m = /^items\[(\d+)\]\.(.+)$/.exec(k)
    if (m) out[m[1]] = { ...(out[m[1]] ?? {}), [m[2]]: v }
  }
  return out
}
