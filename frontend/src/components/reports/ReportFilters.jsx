import { useEffect, useState } from 'react'
import { Search, X } from 'lucide-react'
import {
  academicYearsApi, classesApi, examinationsApi, financeApi, noticeCategoriesApi, sectionsApi, studentsApi, subjectsApi, teachersApi,
} from '../../api/services'
import { Input, Select } from '../ui/Field'

// Option lists are loaded once per page view and shared by every filter.
const cache = new Map()
function cached(key, load) {
  if (!cache.has(key)) cache.set(key, load().catch((e) => { cache.delete(key); throw e }))
  return cache.get(key)
}

const loaders = {
  year: () => cached('years', () => academicYearsApi.list({ page_size: 100 }).then((r) => r.years.map((y) => ({ value: y.id, label: y.name + (y.is_current ? ' (current)' : '') })))),
  class: () => cached('classes', () => classesApi.list({ page_size: 100, sort: 'display_order' }).then((r) => r.classes.map((c) => ({ value: c.id, label: c.name })))),
  teacher: () => cached('teachers', () => teachersApi.list({ page_size: 100 }).then((r) => r.teachers.map((t) => ({ value: t.id, label: `${t.full_name} (${t.employee_id})` })))),
  subject: () => cached('subjects', () => subjectsApi.list({ page_size: 100 }).then((r) => r.subjects.map((s) => ({ value: s.id, label: s.name })))),
  account: () => cached('accounts', () => financeApi.accounts().then((l) => l.map((a) => ({ value: a.id, label: a.name })))),
  notice_category: () => cached('noticeCats', () => noticeCategoriesApi.list().then((l) => l.map((c) => ({ value: c.id, label: c.name })))),
  expense_category: () => cached('expenseCats', () => financeApi.expenseCategories().then((l) => l.map((c) => ({ value: c.id, label: c.name })))),
}

function useOptions(type, deps = {}) {
  const [options, setOptions] = useState([])
  const { year, cls } = deps
  useEffect(() => {
    let live = true
    let load = loaders[type]
    if (type === 'section') {
      load = cls ? () => sectionsApi.list({ class_id: cls, academic_year_id: year || undefined, page_size: 100 }).then((r) => r.sections.map((s) => ({ value: s.id, label: s.name }))) : null
    }
    if (type === 'exam') {
      load = () => examinationsApi.list({ academic_year_id: year || undefined, page_size: 100 }).then((r) => r.exams.map((e) => ({ value: e.id, label: e.name })))
    }
    if (!load) {
      Promise.resolve().then(() => live && setOptions([]))
      return () => { live = false }
    }
    load().then((o) => live && setOptions(o)).catch(() => live && setOptions([]))
    return () => { live = false }
  }, [type, year, cls])
  return options
}

function OptionSelect({ def, value, onChange, deps, error }) {
  const options = useOptions(def.type, deps)
  const disabled = def.type === 'section' && !deps.cls
  return (
    <Select label={def.label} required={def.required} value={value ?? ''} onChange={(e) => onChange(e.target.value)} disabled={disabled} error={error}
      data-testid={`filter-${def.key}`}>
      <option value="">{def.type === 'year' && !def.required ? 'Current year' : disabled ? 'Choose a class first' : def.required ? 'Choose…' : 'All'}</option>
      {options.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
    </Select>
  )
}

function StudentPicker({ def, value, label, onChange, error }) {
  const [q, setQ] = useState('')
  const [results, setResults] = useState([])
  useEffect(() => {
    if (q.trim().length < 2) return undefined
    const c = new AbortController()
    const t = setTimeout(() => {
      studentsApi.list({ search: q.trim(), page_size: 8 }, { signal: c.signal }).then((r) => setResults(r.students)).catch(() => {})
    }, 250)
    return () => { clearTimeout(t); c.abort() }
  }, [q])
  if (value) {
    return (
      <div>
        <span className="mb-1.5 block text-sm font-medium text-slate-700">{def.label}</span>
        <span className="flex h-10 items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3 text-sm">
          <span className="truncate">{label || 'Selected student'}</span>
          <button type="button" onClick={() => onChange('', '')} aria-label="Clear student" className="text-slate-400 hover:text-slate-600"><X className="size-4" /></button>
        </span>
      </div>
    )
  }
  return (
    <div className="relative">
      <Input label={def.label} required={def.required} icon={Search} placeholder="Name or student ID" value={q} onChange={(e) => setQ(e.target.value)} error={error}
        data-testid={`filter-${def.key}`} />
      {q.trim().length >= 2 && results.length > 0 && (
        <ul className="absolute z-20 mt-1 max-h-60 w-full overflow-auto rounded-lg border border-slate-200 bg-white shadow-overlay">
          {results.map((s) => (
            <li key={s.id}>
              <button type="button" className="block w-full px-3 py-2 text-left text-sm hover:bg-slate-50" onClick={() => { onChange(s.id, `${s.full_name} (${s.admission_number})`); setQ('') }}>
                {s.full_name} <span className="text-slate-400">{s.admission_number}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

/** The filters a report accepts, rendered from its catalogue definition. */
export function ReportFilters({ defs, values, onChange, errors = {} }) {
  const set = (key) => (v) => {
    const next = { ...values, [key]: v }
    if (key === 'class_id' || key === 'academic_year_id') delete next.section_id
    if (key === 'academic_year_id') delete next.examination_id
    onChange(next)
  }
  const deps = { year: values.academic_year_id, cls: values.class_id }
  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4" data-testid="report-filters">
      {defs.map((def) => {
        const err = errors[def.key]
        switch (def.type) {
          case 'date':
            return <Input key={def.key} type="date" label={def.label} required={def.required} value={values[def.key] ?? ''} onChange={(e) => set(def.key)(e.target.value)} error={err} data-testid={`filter-${def.key}`} />
          case 'month':
            return <Input key={def.key} type="month" label={def.label} required={def.required} value={values[def.key] ?? ''} onChange={(e) => set(def.key)(e.target.value)} error={err} data-testid={`filter-${def.key}`} />
          case 'select':
            return (
              <Select key={def.key} label={def.label} required={def.required} value={values[def.key] ?? def.default ?? ''} onChange={(e) => set(def.key)(e.target.value)} error={err} data-testid={`filter-${def.key}`}>
                {!def.default && <option value="">All</option>}
                {def.options.map((o) => <option key={String(o.value)} value={String(o.value)}>{o.label}</option>)}
              </Select>
            )
          case 'search':
          case 'text':
            return <Input key={def.key} label={def.label} value={values[def.key] ?? ''} onChange={(e) => set(def.key)(e.target.value)} error={err} maxLength={100} data-testid={`filter-${def.key}`} />
          case 'student':
            return (
              <StudentPicker key={def.key} def={def} value={values[def.key]} label={values.__student_label} error={err}
                onChange={(id, label) => onChange({ ...values, [def.key]: id, __student_label: label })} />
            )
          default:
            return <OptionSelect key={def.key} def={def} value={values[def.key]} onChange={set(def.key)} deps={deps} error={err} />
        }
      })}
    </div>
  )
}
