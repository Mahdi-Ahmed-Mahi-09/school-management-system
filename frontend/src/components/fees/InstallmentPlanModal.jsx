import { useMemo, useState } from 'react'
import { CalendarClock, Plus, Trash2, TriangleAlert } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { feeStructuresApi } from '../../api/services'
import { formatBDT, fromPaisa, splitByPercent, toBasisPoints, toPaisa } from '../../lib/fees'
import { cn } from '../../lib/utils'
import { Button } from '../ui/Button'
import { Alert } from '../ui/Display'
import { Modal } from '../ui/Modal'
import { useToast } from '../ui/Toast'

let nextKey = 1
const row = (patch) => ({ key: nextKey++, name: '', amount: '', percentage: '', due_date: '', ...patch })
const ORDINAL = ['1st', '2nd', '3rd']
const ordinal = (n) => `${ORDINAL[n - 1] ?? `${n}th`} installment`

/** Dates spread through the academic year: the 10th of evenly spaced months. */
function spreadDates(year, n) {
  const start = new Date(`${year.start_date}T00:00:00Z`)
  const end = new Date(`${year.end_date}T00:00:00Z`)
  const months = (end.getUTCFullYear() - start.getUTCFullYear()) * 12 + end.getUTCMonth() - start.getUTCMonth() + 1
  const step = Math.max(1, Math.floor(months / n))
  return Array.from({ length: n }, (_, i) => {
    const d = new Date(Date.UTC(start.getUTCFullYear(), start.getUTCMonth() + i * step, 10))
    const clamped = d < start ? start : d > end ? end : d
    return clamped.toISOString().slice(0, 10)
  })
}

function equalRows(item, year, mode, n) {
  const total = toPaisa(item.amount)
  const dates = spreadDates(year, n)
  const pct = Array.from({ length: n }, (_, i) => (i === n - 1 ? 10000 - Math.floor(10000 / n) * (n - 1) : Math.floor(10000 / n)))
  const amounts = Array.from({ length: n }, (_, i) => (i === n - 1 ? total - Math.floor(total / n) * (n - 1) : Math.floor(total / n)))
  return dates.map((due, i) =>
    row({ name: ordinal(i + 1), due_date: due, amount: mode === 'amount' ? fromPaisa(amounts[i]) : '', percentage: mode === 'percent' ? fromPaisa(pct[i]) : '' }),
  )
}

/**
 * Splits a one-time or annual fee into installments, by fixed amounts or by
 * percentages. Totals are checked live (exactly, in paisa) and again by the
 * server; percentage plans round every share down except the last, which
 * keeps the total exact.
 */
export function InstallmentPlanModal({ item, year, onClose, onSaved }) {
  const toast = useToast()
  const [mode, setMode] = useState(item.installment_mode ?? 'amount')
  const [rows, setRows] = useState(() =>
    item.installments.length
      ? item.installments.map((n) => row({ name: n.name, due_date: n.due_date, amount: item.installment_mode === 'amount' ? n.amount : '', percentage: n.percentage ?? '' }))
      : equalRows(item, year, 'amount', 2),
  )
  const [count, setCount] = useState(String(item.installments.length || 4))
  const [errors, setErrors] = useState({})
  const [formError, setFormError] = useState(null)
  const [saving, setSaving] = useState(false)
  const total = toPaisa(item.amount)

  const live = useMemo(() => {
    if (mode === 'amount') {
      const parts = rows.map((r) => toPaisa(r.amount))
      const sum = parts.reduce((a, p) => a + (p ?? 0), 0)
      return { amounts: parts, sum, ok: parts.every((p) => p != null && p > 0) && sum === total }
    }
    const bps = rows.map((r) => toBasisPoints(r.percentage))
    const pctSum = bps.reduce((a, b) => a + (b ?? 0), 0)
    const valid = bps.every((b) => b != null && b > 0) && pctSum === 10000
    const amounts = valid ? splitByPercent(total, bps) : bps.map(() => null)
    return { amounts, pctSum, sum: valid ? total : null, ok: valid && amounts.every((a) => a > 0) }
  }, [rows, mode, total])

  const update = (key, patch) => {
    setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...patch } : r)))
    setErrors({})
    setFormError(null)
  }
  const switchMode = (m) => {
    setMode(m)
    setRows((rs) => equalRows(item, year, m, rs.length || 2).map((r, i) => ({ ...r, name: rs[i]?.name || r.name, due_date: rs[i]?.due_date || r.due_date })))
    setErrors({})
  }
  const save = async () => {
    setSaving(true)
    try {
      const detail = await feeStructuresApi.setInstallments(item.id, {
        mode,
        installments: rows.map((r, i) => ({
          installment_number: i + 1,
          name: r.name,
          due_date: r.due_date,
          ...(mode === 'amount' ? { amount: r.amount.replace(/,/g, '').trim() } : { percentage: r.percentage.trim() }),
        })),
      })
      toast.success('Installment plan saved', `${rows.length} installments for ${item.category.name}.`)
      onSaved(detail)
    } catch (err) {
      const d = getFieldErrors(err)
      const out = {}
      for (const [k, v] of Object.entries(d)) {
        const m = /^installments\[(\d+)\]\.(.+)$/.exec(k)
        if (m) out[m[1]] = { ...(out[m[1]] ?? {}), [m[2]]: v }
      }
      setErrors(out)
      setFormError(d.installments ?? getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }
  const clear = async () => {
    setSaving(true)
    try {
      const detail = await feeStructuresApi.clearInstallments(item.id)
      toast.success('Installment plan removed', `${item.category.name} is charged in full.`)
      onSaved(detail)
    } catch (err) {
      setFormError(getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  const diff = mode === 'amount' ? total - live.sum : null
  return (
    <Modal
      open
      size="lg"
      onClose={saving ? undefined : onClose}
      dismissible={!saving}
      icon={CalendarClock}
      title={`Installments · ${item.category.name}`}
      description={`${formatBDT(item.amount)} ${item.billing_frequency === 'annual' ? 'per year' : 'once'}, due within ${year.name} (${year.start_date} to ${year.end_date}).`}
      footer={
        <>
          {item.installments.length > 0 && (
            <Button variant="ghost" className="mr-auto text-rose-600" onClick={clear} disabled={saving}>
              Remove plan
            </Button>
          )}
          <Button variant="secondary" onClick={onClose} disabled={saving}>
            Cancel
          </Button>
          <Button onClick={save} loading={saving} disabled={!live.ok}>
            Save plan
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {formError && (
          <Alert tone="danger" icon={TriangleAlert} title="Couldn't save the plan">
            {formError}
          </Alert>
        )}
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div role="radiogroup" aria-label="Split by" className="inline-flex rounded-xl bg-slate-100 p-1">
            {[
              ['amount', 'Fixed amounts'],
              ['percent', 'Percentages'],
            ].map(([k, label]) => (
              <button key={k} type="button" role="radio" aria-checked={mode === k} onClick={() => switchMode(k)}
                className={cn('rounded-lg px-3 py-1.5 text-sm font-medium', mode === k ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600')}>
                {label}
              </button>
            ))}
          </div>
          <div className="flex items-center gap-2">
            <label htmlFor="inst-count" className="text-[13px] text-slate-600">
              Split equally into
            </label>
            <input id="inst-count" type="number" min={2} max={24} value={count} onChange={(e) => setCount(e.target.value)}
              className="h-9 w-16 rounded-md bg-white px-2 text-sm ring-1 ring-slate-200 ring-inset focus:ring-2 focus:ring-brand-500 focus:outline-none" />
            <Button variant="secondary" size="sm" onClick={() => {
              const n = Math.min(24, Math.max(2, Number(count) || 2))
              setRows(equalRows(item, year, mode, n))
              setErrors({})
            }}>
              Apply
            </Button>
          </div>
        </div>

        <div className="relative overflow-x-auto rounded-xl ring-1 ring-slate-200">
          <table className="w-full min-w-[560px] text-sm" data-testid="installment-rows">
            <thead className="bg-slate-50 text-left text-xs font-medium text-slate-500">
              <tr>
                <th className="px-2 py-2">#</th>
                <th className="px-1.5 py-2">Name</th>
                {mode === 'percent' && <th className="px-1.5 py-2">Share (%)</th>}
                <th className="px-1.5 py-2">Amount (BDT)</th>
                <th className="px-1.5 py-2">Due date</th>
                <th className="px-1.5 py-2">
                  <span className="sr-only">Remove</span>
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {rows.map((r, i) => {
                const e = errors[i] ?? {}
                const cell = 'h-9 w-full rounded-md bg-white px-2 text-sm ring-1 ring-slate-200 ring-inset focus:ring-2 focus:ring-brand-500 focus:outline-none'
                return (
                  <tr key={r.key} className="align-top">
                    <td className="px-2 py-2 text-xs text-slate-400 tabular-nums">{i + 1}</td>
                    <td className="px-1.5 py-1.5">
                      <input aria-label={`Installment ${i + 1} name`} className={cell} maxLength={60} value={r.name} onChange={(ev) => update(r.key, { name: ev.target.value })} />
                      {e.name && <p className="mt-1 text-xs text-rose-600">{e.name}</p>}
                    </td>
                    {mode === 'percent' && (
                      <td className="px-1.5 py-1.5">
                        <input aria-label={`Installment ${i + 1} percentage`} inputMode="decimal" className={cn(cell, 'text-right tabular-nums')} value={r.percentage}
                          onChange={(ev) => update(r.key, { percentage: ev.target.value })} />
                        {e.percentage && <p className="mt-1 text-xs text-rose-600">{e.percentage}</p>}
                      </td>
                    )}
                    <td className="px-1.5 py-1.5">
                      {mode === 'amount' ? (
                        <input aria-label={`Installment ${i + 1} amount`} inputMode="decimal" className={cn(cell, 'text-right tabular-nums')} value={r.amount}
                          onChange={(ev) => update(r.key, { amount: ev.target.value })} />
                      ) : (
                        <p className="py-2 text-right text-slate-700 tabular-nums" data-testid="computed-amount">
                          {live.amounts[i] != null ? formatBDT(live.amounts[i]) : '—'}
                        </p>
                      )}
                      {e.amount && <p className="mt-1 text-xs text-rose-600">{e.amount}</p>}
                    </td>
                    <td className="px-1.5 py-1.5">
                      <input aria-label={`Installment ${i + 1} due date`} type="date" min={year.start_date} max={year.end_date} className={cell} value={r.due_date}
                        onChange={(ev) => update(r.key, { due_date: ev.target.value })} />
                      {e.due_date && <p className="mt-1 text-xs text-rose-600">{e.due_date}</p>}
                    </td>
                    <td className="px-1.5 py-1.5">
                      <button type="button" aria-label={`Remove installment ${i + 1}`} disabled={rows.length <= 2} onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))}
                        className="inline-flex size-8 items-center justify-center rounded-lg text-slate-400 hover:bg-rose-50 hover:text-rose-600 disabled:opacity-30">
                        <Trash2 className="size-4" aria-hidden="true" />
                      </button>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Button variant="secondary" size="sm" icon={Plus} disabled={rows.length >= 24}
            onClick={() => setRows((rs) => [...rs, row({ name: ordinal(rs.length + 1) })])}>
            Add installment
          </Button>
          <p className={cn('text-sm tabular-nums', live.ok ? 'text-emerald-700' : 'text-amber-700')} data-testid="plan-total" aria-live="polite">
            {mode === 'amount'
              ? diff === 0
                ? `Adds up to ${formatBDT(total)} exactly.`
                : `${formatBDT(live.sum)} of ${formatBDT(total)} — ${formatBDT(Math.abs(diff))} ${diff > 0 ? 'left to allocate' : 'too much'}.`
              : live.pctSum === 10000
                ? `100% = ${formatBDT(total)}; the last installment takes any rounding remainder.`
                : `${fromPaisa(live.pctSum)}% allocated — the shares must add up to 100%.`}
          </p>
        </div>
      </div>
    </Modal>
  )
}
