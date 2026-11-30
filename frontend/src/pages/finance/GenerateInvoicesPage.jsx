import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { CheckCircle2, Eye, FilePlus2, Info } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { feeCategoriesApi, financeApi } from '../../api/services'
import { Amount, useSchoolOptions } from '../../components/finance/FinanceParts'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { Alert, Badge, Card, CardHeader, PageHeader } from '../../components/ui/Display'
import { Checkbox, Input, Select } from '../../components/ui/Field'
import { ConfirmDialog } from '../../components/ui/Modal'
import { TextArea } from '../../components/ui/Sections'
import { useToast } from '../../components/ui/Toast'
import { PERIOD_TYPES, money, periodOptions, sumMoney } from '../../lib/finance'
import { cn } from '../../lib/utils'

const ROW_META = {
  ready: { label: 'Ready', badge: 'bg-brand-50 text-brand-700 ring-brand-600/15' },
  created: { label: 'Created', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15' },
  already_billed: { label: 'Already billed', badge: 'bg-slate-100 text-slate-600 ring-slate-500/15' },
  nothing_to_bill: { label: 'Nothing to bill', badge: 'bg-slate-100 text-slate-500 ring-slate-500/15' },
  no_structure: { label: 'No published structure', badge: 'bg-amber-50 text-amber-700 ring-amber-600/20' },
  not_eligible: { label: 'Not eligible', badge: 'bg-rose-50 text-rose-700 ring-rose-600/15' },
}

export default function GenerateInvoicesPage() {
  const toast = useToast()
  const navigate = useNavigate()
  const [form, setForm] = useState({ year: '', cls: '', section: '', periodType: 'month', period: '', issueDate: '', dueDate: '', notes: '', categories: [] })
  const options = useSchoolOptions(form.year, form.cls)
  const [categories, setCategories] = useState([])
  const [preview, setPreview] = useState(null)
  const [selected, setSelected] = useState(null) // Set of enrollment ids, null = all
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [result, setResult] = useState(null)

  const currentYearId = options.current?.id
  useEffect(() => {
    if (currentYearId) setForm((f) => (f.year ? f : { ...f, year: currentYearId }))
  }, [currentYearId])
  useEffect(() => {
    feeCategoriesApi.list({ status: 'active', page_size: 100 }).then(({ categories }) => setCategories(categories)).catch(() => setCategories([]))
  }, [])
  const year = options.years.find((y) => y.id === form.year)
  const periods = useMemo(() => periodOptions(form.periodType, year), [form.periodType, year])
  const set = (changes) => {
    setForm((f) => ({ ...f, ...changes }))
    setPreview(null)
    setSelected(null)
    setResult(null)
  }
  const periodMeta = PERIOD_TYPES.find((p) => p.value === form.periodType)
  const needsPeriod = ['month', 'quarter', 'half_year', 'installment'].includes(form.periodType)

  const payload = (dryRun) => ({
    academic_year_id: form.year, class_id: form.cls, section_id: form.section || undefined,
    period_type: form.periodType, period: needsPeriod ? form.period : undefined,
    issue_date: form.issueDate || undefined, due_date: form.periodType === 'installment' ? form.dueDate || undefined : form.dueDate,
    notes: form.notes.trim() || undefined, category_ids: form.categories.length ? form.categories : undefined,
    enrollment_ids: !dryRun && selected ? [...selected] : undefined, dry_run: dryRun,
  })
  const run = async (dryRun) => {
    setBusy(true)
    setErrors({})
    try {
      const res = await financeApi.generateInvoices(payload(dryRun))
      if (dryRun) {
        setPreview(res)
        setSelected(null)
      } else {
        setResult(res)
        setPreview(null)
        toast.success(res.invoices ? `${res.invoices} invoices generated` : 'Nothing new to bill', `${res.class.name} · ${res.billing_period_label}`)
      }
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error(dryRun ? "Couldn't preview" : "Couldn't generate invoices", getErrorMessage(err))
    } finally {
      setBusy(false)
      setConfirming(false)
    }
  }

  const ready = preview?.rows.filter((r) => r.status === 'ready') ?? []
  const chosen = selected ? ready.filter((r) => selected.has(r.enrollment_id)) : ready
  const chosenTotal = sumMoney(chosen, (r) => r.subtotal)
  const toggle = (id) => setSelected((s) => {
    const next = new Set(s ?? ready.map((r) => r.enrollment_id))
    if (next.has(id)) next.delete(id)
    else next.add(id)
    return next
  })
  const shown = result ?? preview

  return (
    <div className="space-y-6 animate-fade-in">
      <div className="space-y-3">
        <Breadcrumbs items={[{ label: 'Invoices', to: '/finance/invoices' }, { label: 'Generate' }]} />
        <PageHeader title="Generate invoices"
          description="Bills a class or section from its published fee structure. A section's own structure takes precedence over the class-wide one. Preview first — nothing is created until you confirm." />
      </div>
      <Card>
        <CardHeader title="1. What to bill" />
        <div className="grid gap-4 p-5 sm:grid-cols-2 sm:p-6 lg:grid-cols-3">
          <Select label="Academic year" required value={form.year} onChange={(e) => set({ year: e.target.value, section: '', period: '' })} error={errors.academic_year_id}>
            <option value="">Choose…</option>
            {options.years.map((y) => <option key={y.id} value={y.id} disabled={y.status === 'completed'}>{y.name}{y.status === 'completed' ? ' (completed)' : ''}</option>)}
          </Select>
          <Select label="Class" required value={form.cls} onChange={(e) => set({ cls: e.target.value, section: '' })} error={errors.class_id}>
            <option value="">Choose…</option>
            {options.classes.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </Select>
          <Select label="Section" value={form.section} onChange={(e) => set({ section: e.target.value })} disabled={!form.cls} hint="Leave empty for every section." error={errors.section_id}>
            <option value="">All sections</option>
            {options.sections.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </Select>
          <Select label="Billing period" required value={form.periodType} onChange={(e) => set({ periodType: e.target.value, period: '' })} hint={periodMeta?.hint}>
            {PERIOD_TYPES.map((p) => <option key={p.value} value={p.value}>{p.label}</option>)}
          </Select>
          {needsPeriod && (form.periodType === 'installment' ? (
            <Input label="Installment number" required type="number" min={1} max={24} value={form.period} onChange={(e) => set({ period: e.target.value })} error={errors.period} />
          ) : (
            <Select label="Period" required value={form.period} onChange={(e) => set({ period: e.target.value })} error={errors.period}>
              <option value="">Choose…</option>
              {periods.map((p) => <option key={p.value} value={p.value}>{p.label}</option>)}
            </Select>
          ))}
          <Input label="Due date" type="date" required={form.periodType !== 'installment'} value={form.dueDate} onChange={(e) => set({ dueDate: e.target.value })}
            hint={form.periodType === 'installment' ? "Each installment's own due date applies." : undefined} error={errors.due_date} disabled={form.periodType === 'installment'} />
          <Input label="Issue date" type="date" value={form.issueDate} onChange={(e) => set({ issueDate: e.target.value })} hint="Defaults to today." error={errors.issue_date} />
        </div>
        <div className="border-t border-slate-100 p-5 sm:p-6">
          <p className="text-sm font-medium text-slate-700">Fee categories</p>
          <p className="mb-3 text-xs text-slate-500">Leave all unticked to bill every compulsory fee. Tick categories to bill only those — including optional fees.</p>
          <div className="flex flex-wrap gap-x-6 gap-y-2">
            {categories.map((k) => (
              <Checkbox key={k.id} label={k.name} checked={form.categories.includes(k.id)}
                onChange={(e) => set({ categories: e.target.checked ? [...form.categories, k.id] : form.categories.filter((c) => c !== k.id) })} />
            ))}
          </div>
          {errors.category_ids && <p className="mt-2 text-xs text-rose-600">{errors.category_ids}</p>}
          <TextArea label="Note on the invoices" className="mt-4" rows={2} value={form.notes} onChange={(e) => set({ notes: e.target.value })} maxLength={500} />
        </div>
        <div className="flex justify-end border-t border-slate-100 px-5 py-4 sm:px-6">
          <Button icon={Eye} loading={busy && !confirming} disabled={!form.year || !form.cls} onClick={() => run(true)}>Preview</Button>
        </div>
      </Card>

      {shown && (
        <Card data-testid={result ? 'generation-result' : 'generation-preview'}>
          <CardHeader title={result ? 'Result' : '2. Review and confirm'}
            description={`${shown.class.name} · ${shown.academic_year.name} · ${shown.billing_period_label} — ${shown.students} students`}
            action={result ? (
              <Link to={`/finance/invoices?year=${form.year}&class=${form.cls}`} className="text-sm font-medium text-brand-700 hover:underline">View invoices</Link>
            ) : null} />
          {result ? (
            <Alert tone="success" icon={CheckCircle2} className="m-5 sm:m-6" title={`${result.invoices} invoices created for ${money(result.expected_amount)}`}>
              {result.skipped > 0 && `${result.skipped} students were skipped (already billed, nothing to bill, no published structure or not eligible).`}
            </Alert>
          ) : (
            <Alert tone="info" icon={Info} className="m-5 sm:m-6" title={`${chosen.length} invoices · ${money(chosenTotal)}`}>
              Students already billed for these fees are never billed twice. Untick students to leave them out.
            </Alert>
          )}
          <div className="relative overflow-x-auto">
            <table className="min-w-full text-sm">
              <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                <tr>
                  {!result && <th className="w-10 px-4 py-3 sm:pl-6"><span className="sr-only">Include</span></th>}
                  <th className="px-4 py-3">Student</th>
                  <th className="px-4 py-3">Fee structure</th>
                  <th className="px-4 py-3">Fees</th>
                  <th className="px-4 py-3">Due</th>
                  <th className="px-4 py-3 text-right">Amount</th>
                  <th className="px-4 py-3 sm:pr-6">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {shown.rows.map((r) => {
                  const meta = ROW_META[r.status] ?? ROW_META.ready
                  const on = r.status === 'ready' && (!selected || selected.has(r.enrollment_id))
                  return (
                    <tr key={r.enrollment_id} className={cn(r.status !== 'ready' && r.status !== 'created' && 'text-slate-500')} data-testid="generation-row">
                      {!result && (
                        <td className="px-4 py-3 sm:pl-6">
                          {r.status === 'ready' && <input type="checkbox" className="size-4 rounded border-slate-300 text-brand-600" checked={on} onChange={() => toggle(r.enrollment_id)} aria-label={`Include ${r.student?.full_name}`} />}
                        </td>
                      )}
                      <td className="px-4 py-3">
                        <span className="font-medium text-slate-900">{r.student?.full_name ?? 'Unknown enrollment'}</span>
                        <span className="block text-xs text-slate-500">{r.student?.admission_number}{r.section ? ` · Section ${r.section.name}` : ''}{r.roll_number ? ` · Roll ${r.roll_number}` : ''}</span>
                      </td>
                      <td className="px-4 py-3 text-xs">
                        {r.fee_structure ? <>{r.fee_structure.name}<span className="block text-slate-500">{r.structure_scope === 'section' ? 'Section structure' : 'Class structure'} · rev. {r.fee_structure.revision}</span></> : '—'}
                      </td>
                      <td className="px-4 py-3 text-xs">
                        {r.items.length ? r.items.map((it) => (
                          <span key={`${it.code}-${it.description}`} className={cn('block whitespace-nowrap', it.status === 'already_billed' && 'text-slate-400 line-through')}>
                            {it.description} · {money(it.amount)}{it.status === 'already_billed' && it.invoice_number ? ` (${it.invoice_number})` : ''}
                          </span>
                        )) : r.message || '—'}
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap text-xs">{r.due_date || '—'}</td>
                      <td className="px-4 py-3 text-right"><Amount value={r.subtotal} strong={on || r.status === 'created'} /></td>
                      <td className="px-4 py-3 sm:pr-6">
                        <Badge className={meta.badge}>{meta.label}</Badge>
                        {r.invoice_number && <span className="mt-1 block font-mono text-xs text-slate-500">{r.invoice_number}</span>}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          {!result && (
            <div className="flex flex-wrap items-center justify-end gap-3 border-t border-slate-100 px-5 py-4 sm:px-6">
              <Button variant="secondary" onClick={() => navigate('/finance/invoices')}>Cancel</Button>
              <Button icon={FilePlus2} disabled={!chosen.length} onClick={() => setConfirming(true)}>Generate {chosen.length} invoices</Button>
            </div>
          )}
        </Card>
      )}
      <ConfirmDialog open={confirming} onClose={() => !busy && setConfirming(false)} onConfirm={() => run(false)} loading={busy} tone="brand" icon={FilePlus2}
        title={`Generate ${chosen.length} invoices?`} confirmLabel="Generate invoices"
        description={`${money(chosenTotal)} will be billed for ${preview?.billing_period_label}. Invoices can be cancelled only while no money has been received on them.`} />
    </div>
  )
}
