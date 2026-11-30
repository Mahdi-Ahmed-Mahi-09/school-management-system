import { useEffect, useId, useState } from 'react'
import { Search, X } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { academicYearsApi, classesApi, sectionsApi, studentsApi } from '../../api/services'
import {
  ACCOUNT_TYPE_META, EXPENSE_STATUS_META, INVOICE_STATUS_META, PAYMENT_STATUS_META, methodLabel, money,
} from '../../lib/finance'
import { cn } from '../../lib/utils'
import { Badge } from '../ui/Display'
import { Select } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { Button } from '../ui/Button'
import { TextArea } from '../ui/Sections'
import { Spinner } from '../ui/Spinner'

function MetaBadge({ meta }) {
  if (!meta) return null
  return (
    <Badge className={meta.badge} dot={meta.dot}>
      {meta.label}
    </Badge>
  )
}

/** Shows "Overdue" for unpaid invoices past their due date. */
export function InvoiceStatusBadge({ invoice, status }) {
  const s = invoice ? (invoice.overdue ? 'overdue' : invoice.status) : status
  return <MetaBadge meta={INVOICE_STATUS_META[s]} />
}
export const PaymentStatusBadge = ({ status }) => <MetaBadge meta={PAYMENT_STATUS_META[status]} />
export const ExpenseStatusBadge = ({ status }) => <MetaBadge meta={EXPENSE_STATUS_META[status]} />
export const AccountTypeBadge = ({ type }) => {
  const m = ACCOUNT_TYPE_META[type]
  return m ? <Badge className={m.badge}>{m.label}</Badge> : null
}
export const MethodText = ({ method }) => <span className="whitespace-nowrap">{methodLabel(method)}</span>

/** A right-aligned BDT amount. */
export function Amount({ value, className, strong, tone }) {
  const tones = { good: 'text-emerald-700', bad: 'text-rose-700', warn: 'text-amber-700', muted: 'text-slate-400' }
  return <span className={cn('whitespace-nowrap tabular-nums', strong && 'font-semibold text-slate-900', tones[tone], className)}>{money(value)}</span>
}

/** Small labelled totals. */
export function MoneyStat({ label, value, tone = 'slate', hint, testId }) {
  const tones = {
    slate: 'bg-slate-50 ring-slate-200/70', emerald: 'bg-emerald-50/60 ring-emerald-100', amber: 'bg-amber-50/60 ring-amber-100',
    rose: 'bg-rose-50/60 ring-rose-100', sky: 'bg-sky-50/60 ring-sky-100', brand: 'bg-brand-50/60 ring-brand-100',
  }
  return (
    <div className={cn('min-w-0 rounded-lg px-4 py-3 ring-1', tones[tone])} data-testid={testId}>
      <dt className="truncate text-xs font-medium text-slate-600">{label}</dt>
      <dd className="mt-1 text-lg font-semibold text-slate-900 tabular-nums">{money(value)}</dd>
      {hint && <p className="mt-0.5 truncate text-xs text-slate-500">{hint}</p>}
    </div>
  )
}

/** A dialog that asks for a reason (required) before an irreversible action. */
export function ReasonDialog({ open, onClose, title, description, confirmLabel = 'Confirm', tone = 'danger', onConfirm, children }) {
  const [reason, setReason] = useState('')
  const [error, setError] = useState(null)
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (open) {
      setReason('')
      setError(null)
    }
  }, [open])
  const submit = async (e) => {
    e.preventDefault()
    if (!reason.trim()) return setError('Enter a reason. It is kept in the history.')
    setBusy(true)
    try {
      await onConfirm(reason.trim())
    } catch (err) {
      setError(getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal open={open} onClose={() => !busy && onClose()} title={title} description={description} size="md"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={busy}>Cancel</Button>
          <Button type="submit" form="reason-form" variant={tone === 'danger' ? 'danger' : 'primary'} loading={busy}>{confirmLabel}</Button>
        </>
      }>
      <form id="reason-form" onSubmit={submit} className="space-y-4">
        {children}
        <TextArea label="Reason" required value={reason} onChange={(e) => setReason(e.target.value)} error={error} maxLength={500} data-autofocus />
      </form>
    </Modal>
  )
}

/** Searches students by name or admission number and picks one. */
export function StudentSearch({ value, onChange, label = 'Student' }) {
  const id = useId()
  const [query, setQuery] = useState('')
  const [state, setState] = useState({ loading: false, error: null, students: [] })
  useEffect(() => {
    if (value || query.trim().length < 2) {
      setState({ loading: false, error: null, students: [] })
      return
    }
    const controller = new AbortController()
    const t = setTimeout(() => {
      setState((s) => ({ ...s, loading: true }))
      studentsApi
        .list({ search: query.trim(), page_size: 8 }, { signal: controller.signal })
        .then(({ students }) => setState({ loading: false, error: null, students }))
        .catch((err) => !controller.signal.aborted && setState({ loading: false, error: getErrorMessage(err), students: [] }))
    }, 250)
    return () => {
      clearTimeout(t)
      controller.abort()
    }
  }, [query, value])

  if (value) {
    return (
      <div>
        <p className="mb-1.5 text-sm font-medium text-slate-700">{label}</p>
        <div className="flex items-center justify-between gap-3 rounded-lg border border-slate-200 bg-slate-50/60 px-3 py-2.5" data-testid="picked-student">
          <div className="min-w-0">
            <p className="truncate text-sm font-medium text-slate-900">{value.full_name}</p>
            <p className="text-xs text-slate-500">{value.admission_number}</p>
          </div>
          <Button variant="ghost" size="sm" icon={X} onClick={() => onChange(null)}>Change</Button>
        </div>
      </div>
    )
  }
  return (
    <div className="relative">
      <label htmlFor={id} className="mb-1.5 block text-sm font-medium text-slate-700">{label}</label>
      <div className="relative">
        <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-slate-400" aria-hidden="true" />
        <input id={id} value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Name or admission number"
          className="block w-full rounded-lg border border-slate-300 bg-white py-2 pr-9 pl-9 text-sm shadow-xs focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20 focus:outline-none" autoComplete="off" />
        {state.loading && <Spinner className="absolute top-1/2 right-3 size-4 -translate-y-1/2" />}
      </div>
      {state.error && <p className="mt-1 text-xs text-rose-600">{state.error}</p>}
      {state.students.length > 0 && (
        <ul className="absolute z-20 mt-1 max-h-72 w-full overflow-y-auto rounded-lg border border-slate-200 bg-white py-1 shadow-lg" role="listbox">
          {state.students.map((s) => (
            <li key={s.id}>
              <button type="button" className="flex w-full flex-col px-3 py-2 text-left hover:bg-slate-50" onClick={() => { setQuery(''); onChange(s) }}>
                <span className="text-sm font-medium text-slate-900">{s.full_name}</span>
                <span className="text-xs text-slate-500">{s.admission_number}{s.status !== 'active' ? ` · ${s.status}` : ''}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      {!state.loading && query.trim().length >= 2 && state.students.length === 0 && !state.error && (
        <p className="mt-1 text-xs text-slate-500">No students match.</p>
      )}
    </div>
  )
}

/** Academic years, classes and the chosen class's sections for filters and forms. */
export function useSchoolOptions(yearId, classId) {
  const [years, setYears] = useState([])
  const [classes, setClasses] = useState([])
  const [sections, setSections] = useState([])
  useEffect(() => {
    academicYearsApi.list({ page_size: 100 }).then(({ years }) => setYears(years)).catch(() => setYears([]))
    classesApi.list({ page_size: 100 }).then(({ classes }) => setClasses(classes)).catch(() => setClasses([]))
  }, [])
  useEffect(() => {
    if (!classId || !yearId) {
      setSections([])
      return
    }
    sectionsApi.list({ class_id: classId, academic_year_id: yearId, page_size: 100 }).then(({ sections }) => setSections(sections)).catch(() => setSections([]))
  }, [yearId, classId])
  const current = years.find((y) => y.is_current) ?? years.find((y) => y.status === 'active') ?? years[0]
  return { years, classes, sections, current }
}

/** Year / class / section selects bound to list params. */
export function SchoolFilters({ options, year, cls, section, onChange, anyYear = true, className }) {
  return (
    <>
      <Select label="Academic year" value={year} onChange={(e) => onChange({ year: e.target.value, section: '' })} className={cn('sm:w-44', className)}>
        {anyYear && <option value="">Any year</option>}
        {options.years.map((y) => <option key={y.id} value={y.id}>{y.name}</option>)}
      </Select>
      <Select label="Class" value={cls} onChange={(e) => onChange({ class: e.target.value, section: '' })} className={cn('sm:w-40', className)}>
        <option value="">Any class</option>
        {options.classes.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
      </Select>
      <Select label="Section" value={section} onChange={(e) => onChange({ section: e.target.value })} disabled={!cls || !year} className={cn('sm:w-32', className)}>
        <option value="">Any</option>
        {options.sections.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
      </Select>
    </>
  )
}

/** Portrait A4 for printed invoices, receipts and ledgers. */
export function FinancePrintStyle({ landscape }) {
  return <style>{`@page { size: A4 ${landscape ? 'landscape' : 'portrait'}; margin: 14mm; }`}</style>
}

export function FinancePrintHeading({ title, number, lines = [], right }) {
  return (
    <header className="flex items-start justify-between gap-4 border-b border-slate-200 pb-4">
      <div className="min-w-0">
        <p className="text-xs font-semibold tracking-wider text-brand-700 uppercase">Classora</p>
        <h1 className="mt-1 text-xl font-semibold text-slate-900">{title}</h1>
        {number && <p className="font-mono text-sm text-slate-700">{number}</p>}
        {lines.filter(Boolean).map((l) => <p key={l} className="text-sm text-slate-600">{l}</p>)}
      </div>
      {right}
    </header>
  )
}
