import { ArrowDown, ArrowUp, Plus, Trash2 } from 'lucide-react'
import { defaultFrequency, FREQUENCY_META, frequenciesFor } from '../../lib/fees'
import { newFeeRow } from '../../lib/feeRows'
import { cn } from '../../lib/utils'
import { Button } from '../ui/Button'

const cellInput =
  'h-9 w-full rounded-md bg-white px-2 text-sm text-slate-900 ring-1 ring-inset ring-slate-200 focus:ring-2 focus:ring-brand-500 focus:outline-none disabled:bg-slate-50 disabled:text-slate-400 aria-invalid:ring-rose-300'

/**
 * Editable table of fee items: category, amount (BDT), billing frequency,
 * compulsory/optional and a note; rows can be added, reordered and removed.
 */
export function FeeItemsEditor({ rows, onChange, categories, errors = {}, disabledCategoryIds = [] }) {
  const update = (key, patch) => onChange(rows.map((r) => (r.key === key ? { ...r, ...patch } : r)))
  const move = (i, d) => {
    const next = [...rows]
    ;[next[i], next[i + d]] = [next[i + d], next[i]]
    onChange(next)
  }
  return (
    <div className="space-y-3">
      <div className="relative overflow-x-auto rounded-xl ring-1 ring-slate-200">
        <table className="w-full min-w-[820px] text-sm" data-testid="fee-items-editor">
          <thead className="bg-slate-50 text-left text-xs font-medium text-slate-500">
            <tr>
              <th className="px-2 py-2">#</th>
              <th className="px-1.5 py-2">Fee category</th>
              <th className="px-1.5 py-2">Amount (BDT)</th>
              <th className="px-1.5 py-2">Billed</th>
              <th className="px-1.5 py-2">Type</th>
              <th className="px-1.5 py-2">Note</th>
              <th className="px-1.5 py-2">
                <span className="sr-only">Row actions</span>
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {rows.map((r, i) => {
              const e = errors[i] ?? {}
              const cat = categories.find((c) => c.id === r.category_id)
              return (
                <tr key={r.key} className={cn('align-top', Object.keys(e).length && 'bg-rose-50/40')} data-testid="fee-row">
                  <td className="px-2 py-2 text-xs text-slate-400 tabular-nums">{i + 1}</td>
                  <td className="px-1.5 py-1.5">
                    <select
                      aria-label={`Row ${i + 1} fee category`}
                      aria-invalid={!!e.category_id || undefined}
                      className={cellInput}
                      value={r.category_id}
                      onChange={(ev) => {
                        const c = categories.find((x) => x.id === ev.target.value)
                        const keep = c && r.billing_frequency && frequenciesFor(c.category_type).includes(r.billing_frequency)
                        update(r.key, { category_id: ev.target.value, billing_frequency: keep ? r.billing_frequency : c ? defaultFrequency(c.category_type) : '' })
                      }}
                    >
                      <option value="">Choose a category</option>
                      {categories.map((c) => (
                        <option key={c.id} value={c.id} disabled={c.status !== 'active' || disabledCategoryIds.includes(c.id)}>
                          {c.name} ({c.code}){c.status !== 'active' ? ' · inactive' : ''}
                        </option>
                      ))}
                    </select>
                    {e.category_id && <p className="mt-1 text-xs text-rose-600" role="alert">{e.category_id}</p>}
                  </td>
                  <td className="px-1.5 py-1.5">
                    <input
                      aria-label={`Row ${i + 1} amount`}
                      aria-invalid={!!e.amount || undefined}
                      inputMode="decimal"
                      placeholder="0.00"
                      className={cn(cellInput, 'text-right tabular-nums')}
                      value={r.amount}
                      onChange={(ev) => update(r.key, { amount: ev.target.value })}
                    />
                    {e.amount && <p className="mt-1 text-xs text-rose-600" role="alert">{e.amount}</p>}
                  </td>
                  <td className="px-1.5 py-1.5">
                    <select
                      aria-label={`Row ${i + 1} billing frequency`}
                      aria-invalid={!!e.billing_frequency || undefined}
                      className={cellInput}
                      value={r.billing_frequency}
                      disabled={!cat}
                      onChange={(ev) => update(r.key, { billing_frequency: ev.target.value })}
                    >
                      <option value="">{cat ? 'Choose' : 'Category first'}</option>
                      {frequenciesFor(cat?.category_type).map((f) => (
                        <option key={f} value={f}>
                          {FREQUENCY_META[f].label}
                        </option>
                      ))}
                    </select>
                    {e.billing_frequency && <p className="mt-1 text-xs text-rose-600" role="alert">{e.billing_frequency}</p>}
                  </td>
                  <td className="px-1.5 py-1.5">
                    <select
                      aria-label={`Row ${i + 1} compulsory or optional`}
                      className={cellInput}
                      value={r.is_compulsory ? 'compulsory' : 'optional'}
                      onChange={(ev) => update(r.key, { is_compulsory: ev.target.value === 'compulsory' })}
                    >
                      <option value="compulsory">Compulsory</option>
                      <option value="optional">Optional</option>
                    </select>
                  </td>
                  <td className="px-1.5 py-1.5">
                    <input aria-label={`Row ${i + 1} note`} className={cellInput} maxLength={300} placeholder="Optional" value={r.description}
                      onChange={(ev) => update(r.key, { description: ev.target.value })} />
                  </td>
                  <td className="px-1.5 py-1.5 whitespace-nowrap">
                    <button type="button" aria-label={`Move row ${i + 1} up`} disabled={i === 0} onClick={() => move(i, -1)}
                      className="inline-flex size-8 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30">
                      <ArrowUp className="size-4" aria-hidden="true" />
                    </button>
                    <button type="button" aria-label={`Move row ${i + 1} down`} disabled={i === rows.length - 1} onClick={() => move(i, 1)}
                      className="inline-flex size-8 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30">
                      <ArrowDown className="size-4" aria-hidden="true" />
                    </button>
                    <button type="button" aria-label={`Remove row ${i + 1}`} onClick={() => onChange(rows.filter((x) => x.key !== r.key))}
                      className="inline-flex size-8 items-center justify-center rounded-lg text-slate-400 hover:bg-rose-50 hover:text-rose-600">
                      <Trash2 className="size-4" aria-hidden="true" />
                    </button>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      <Button variant="secondary" size="sm" icon={Plus} onClick={() => onChange([...rows, newFeeRow()])}>
        Add fee item
      </Button>
    </div>
  )
}
