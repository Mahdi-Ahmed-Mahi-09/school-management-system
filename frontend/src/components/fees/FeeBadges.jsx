import { CATEGORY_TYPE_META, FEE_STATUS_META, FREQUENCY_META, formatBDT } from '../../lib/fees'
import { cn } from '../../lib/utils'
import { Badge } from '../ui/Display'

/** Draft / Published / Archived. */
export function FeeStatusBadge({ status }) {
  const meta = FEE_STATUS_META[status]
  if (!meta) return null
  return (
    <Badge className={meta.badge} dot={meta.dot}>
      {meta.label}
    </Badge>
  )
}

export function FrequencyBadge({ frequency }) {
  const meta = FREQUENCY_META[frequency]
  if (!meta) return null
  return <Badge className={meta.badge}>{meta.label}</Badge>
}

export function CategoryTypeBadge({ type }) {
  const meta = CATEGORY_TYPE_META[type]
  if (!meta) return null
  return <Badge className={meta.badge}>{meta.label}</Badge>
}

export function CompulsoryBadge({ compulsory }) {
  return compulsory ? (
    <Badge className="bg-brand-50 text-brand-700 ring-brand-600/15">Compulsory</Badge>
  ) : (
    <Badge className="bg-white text-slate-600 ring-slate-300">Optional</Badge>
  )
}

/**
 * Totals per billing frequency. Each frequency is its own row — a monthly fee
 * and an annual fee are never added into one misleading total.
 */
export function FrequencySummary({ rows, className, compact }) {
  if (!rows?.length) return <p className={cn('text-sm text-slate-500', className)}>No fee items yet.</p>
  return (
    <div className={cn('overflow-hidden rounded-xl ring-1 ring-slate-200', className)} data-testid="frequency-summary">
      <div className="relative overflow-x-auto">
        <table className="w-full text-sm">
          <thead className="bg-slate-50 text-left text-xs font-medium text-slate-500">
            <tr>
              <th className="px-3 py-2">Billed</th>
              <th className="px-3 py-2 text-right">Compulsory</th>
              <th className="px-3 py-2 text-right">Optional</th>
              {!compact && <th className="px-3 py-2 text-right">Items</th>}
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {rows.map((r) => (
              <tr key={r.billing_frequency} data-frequency={r.billing_frequency}>
                <th scope="row" className="px-3 py-2 text-left font-medium whitespace-nowrap text-slate-900">
                  {FREQUENCY_META[r.billing_frequency]?.label}
                  <span className="block text-xs font-normal text-slate-500">{FREQUENCY_META[r.billing_frequency]?.per}</span>
                </th>
                <td className="px-3 py-2 text-right font-semibold whitespace-nowrap text-slate-900 tabular-nums">{formatBDT(r.compulsory)}</td>
                <td className="px-3 py-2 text-right whitespace-nowrap text-slate-600 tabular-nums">{formatBDT(r.optional)}</td>
                {!compact && <td className="px-3 py-2 text-right text-slate-500 tabular-nums">{r.items}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="border-t border-slate-100 bg-slate-50/60 px-3 py-2 text-xs text-slate-500">
        Amounts are per billing period and are not added across frequencies.
      </p>
    </div>
  )
}
