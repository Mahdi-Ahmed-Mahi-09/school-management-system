import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { Check, ChevronLeft, ChevronRight, Save, TriangleAlert } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { feeCategoriesApi, feeStructuresApi } from '../../api/services'
import { CompulsoryBadge, FrequencyBadge, FrequencySummary } from '../../components/fees/FeeBadges'
import { FeeItemsEditor } from '../../components/fees/FeeItemsEditor'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { Alert, Card, CardHeader, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { TextArea } from '../../components/ui/Sections'
import { useToast } from '../../components/ui/Toast'
import { loadYearOptions, yearOptionLabel } from '../../lib/classes'
import { loadAllPages, loadClasses, loadSections } from '../../lib/enrollments'
import { itemErrors, newFeeRow, rowPayload, rowProblems } from '../../lib/feeRows'
import { formatBDT, summarize } from '../../lib/fees'
import { cn } from '../../lib/utils'

const STEPS = ['Basic information', 'Fee items', 'Review']

/** Suggests a code such as "FS-2026-C8" from the year and class. */
function suggestCode(year, cls, section) {
  if (!year || !cls) return ''
  const y = (year.name.match(/\d{4}/g) ?? []).join('-') || year.name
  const c = cls.code || cls.name.replace(/[^A-Za-z0-9]+/g, '')
  return `FS-${y}-${c}${section ? `-${section.name}` : ''}`.toUpperCase().replace(/[^A-Z0-9-]/g, '').slice(0, 30)
}

export default function FeeStructureFormPage() {
  const navigate = useNavigate()
  const toast = useToast()
  const [params] = useSearchParams()
  const [opts, setOpts] = useState({ loading: true, error: null, years: [], classes: [], categories: [] })
  const [sections, setSections] = useState([])
  const [step, setStep] = useState(0)
  const [f, setF] = useState({ name: '', code: '', yearId: '', classId: '', sectionId: '', description: '' })
  const [codeTouched, setCodeTouched] = useState(false)
  const [rows, setRows] = useState(() => [newFeeRow()])
  const [errors, setErrors] = useState({})
  const [rowErrs, setRowErrs] = useState({})
  const [formError, setFormError] = useState(null)
  const [saving, setSaving] = useState(false)
  const [dirty, setDirty] = useState(false)

  useEffect(() => {
    Promise.all([loadYearOptions(), loadClasses(), loadAllPages((p) => feeCategoriesApi.list({ page: p, page_size: 100 }), 'categories')])
      .then(([y, classes, categories]) => {
        const years = y.years.filter((x) => x.status !== 'completed')
        setOpts({ loading: false, error: null, years, classes: classes.filter((c) => c.status === 'active'), categories })
        const wanted = years.find((x) => x.id === params.get('year'))
        const def = wanted ?? (y.defaultYear?.status !== 'completed' ? y.defaultYear : years[0])
        setF((cur) => ({ ...cur, yearId: cur.yearId || def?.id || '' }))
      })
      .catch((err) => setOpts((o) => ({ ...o, loading: false, error: getErrorMessage(err) })))
  }, [params])

  useEffect(() => {
    let cancelled = false
    loadSections(f.yearId, f.classId)
      .then((s) => !cancelled && setSections(s.filter((x) => x.status === 'active')))
      .catch(() => !cancelled && setSections([]))
    return () => {
      cancelled = true
    }
  }, [f.yearId, f.classId])

  // Warn before leaving with unsaved changes.
  useEffect(() => {
    if (!dirty) return
    const h = (e) => {
      e.preventDefault()
      e.returnValue = ''
    }
    window.addEventListener('beforeunload', h)
    return () => window.removeEventListener('beforeunload', h)
  }, [dirty])

  const year = opts.years.find((y) => y.id === f.yearId)
  const cls = opts.classes.find((c) => c.id === f.classId)
  const section = sections.find((s) => s.id === f.sectionId)
  const summary = useMemo(() => summarize(rows), [rows])
  const catById = Object.fromEntries(opts.categories.map((c) => [c.id, c]))

  const set = (patch) => {
    setF((cur) => {
      const next = { ...cur, ...patch }
      if (!codeTouched && ('yearId' in patch || 'classId' in patch || 'sectionId' in patch)) {
        const y = opts.years.find((x) => x.id === next.yearId)
        const c = opts.classes.find((x) => x.id === next.classId)
        const s = sections.find((x) => x.id === next.sectionId)
        next.code = suggestCode(y, c, 'sectionId' in patch ? s : next.sectionId ? s : null)
      }
      return next
    })
    setErrors({})
    setFormError(null)
    setDirty(true)
  }
  const changeRows = (r) => {
    setRows(r)
    setRowErrs({})
    setFormError(null)
    setDirty(true)
  }

  const validateBasics = () => {
    const e = {}
    if (!f.name.trim()) e.name = 'Give the structure a name.'
    if (!f.code.trim()) e.code = 'Give the structure a code.'
    else if (!/^[A-Za-z0-9][A-Za-z0-9-]{0,29}$/.test(f.code.trim())) e.code = 'Use up to 30 letters, digits or hyphens.'
    if (!f.yearId) e.academic_year_id = 'Choose an academic year.'
    if (!f.classId) e.class_id = 'Choose a class.'
    setErrors(e)
    return !Object.keys(e).length
  }
  const validateRows = () => {
    const out = {}
    rows.forEach((r, i) => {
      const p = rowProblems(r, rows, opts.categories)
      if (Object.keys(p).length) out[i] = p
    })
    setRowErrs(out)
    return !Object.keys(out).length
  }
  const next = () => {
    if (step === 0 && !validateBasics()) return
    if (step === 1) {
      if (!rows.length) {
        setFormError('Add at least one fee item.')
        return
      }
      if (!validateRows()) return
    }
    setStep((s) => s + 1)
  }

  const save = async () => {
    setSaving(true)
    try {
      const created = await feeStructuresApi.create({
        name: f.name, code: f.code.trim(), academic_year_id: f.yearId, class_id: f.classId, section_id: f.sectionId, description: f.description,
        items: rows.map(rowPayload),
      })
      setDirty(false)
      toast.success('Fee structure saved as a draft', 'Review it, add installment plans and publish it when ready.')
      navigate(`/fees/structures/${created.id}`, { replace: true })
    } catch (err) {
      const d = getFieldErrors(err)
      setErrors(d)
      setRowErrs(itemErrors(d))
      setFormError(getErrorMessage(err))
      if (d.name || d.code || d.academic_year_id || d.class_id || d.section_id) setStep(0)
      else if (Object.keys(itemErrors(d)).length) setStep(1)
    } finally {
      setSaving(false)
    }
  }
  const cancel = () => {
    if (dirty && !window.confirm('Discard this fee structure? Nothing has been saved.')) return
    navigate('/fees')
  }

  if (opts.error) {
    return (
      <Card>
        <ErrorState title="Couldn't load the form" message={opts.error} />
      </Card>
    )
  }
  return (
    <div className="space-y-6 animate-fade-in">
      <div className="space-y-3">
        <Breadcrumbs items={[{ label: 'Fee structures', to: '/fees' }, { label: 'New fee structure' }]} />
        <PageHeader title="New fee structure" description="Saved as a draft. Nothing is charged to students: billing and payments are handled separately." />
      </div>

      <ol className="flex flex-wrap items-center gap-2" aria-label="Steps">
        {STEPS.map((label, i) => (
          <li key={label} className="flex items-center gap-2">
            <span
              aria-current={step === i ? 'step' : undefined}
              className={cn(
                'inline-flex items-center gap-2 rounded-full px-3 py-1 text-[13px] font-medium ring-1 ring-inset',
                step === i ? 'bg-brand-600 text-white ring-brand-600' : i < step ? 'bg-brand-50 text-brand-700 ring-brand-200' : 'bg-white text-slate-500 ring-slate-200',
              )}
            >
              {i < step ? <Check className="size-3.5" aria-hidden="true" /> : <span className="tabular-nums">{i + 1}</span>}
              {label}
            </span>
            {i < STEPS.length - 1 && <ChevronRight className="size-4 text-slate-300" aria-hidden="true" />}
          </li>
        ))}
      </ol>

      {formError && (
        <Alert tone="danger" icon={TriangleAlert} title="Not saved">
          {formError}
        </Alert>
      )}

      {opts.loading ? (
        <Skeleton className="h-72" />
      ) : step === 0 ? (
        <Card>
          <CardHeader title="Basic information" description="A structure applies to a class in an academic year, or to one section of it as an override." />
          <div className="grid gap-4 p-5 sm:grid-cols-2 sm:p-6">
            <Input label="Structure name" required maxLength={120} placeholder="e.g. Class 8 fees 2026" value={f.name} error={errors.name} onChange={(e) => set({ name: e.target.value })} />
            <Input label="Structure code" required maxLength={30} value={f.code} error={errors.code} inputClassName="uppercase" hint="Unique; revisions keep the same code."
              onChange={(e) => {
                setCodeTouched(true)
                set({ code: e.target.value.toUpperCase() })
              }} />
            <Select label="Academic year" required value={f.yearId} error={errors.academic_year_id} onChange={(e) => set({ yearId: e.target.value, sectionId: '' })}>
              <option value="">Choose a year</option>
              {opts.years.map((y) => (
                <option key={y.id} value={y.id}>{yearOptionLabel(y)}</option>
              ))}
            </Select>
            <Select label="Class" required value={f.classId} error={errors.class_id} onChange={(e) => set({ classId: e.target.value, sectionId: '' })}>
              <option value="">Choose a class</option>
              {opts.classes.map((c) => (
                <option key={c.id} value={c.id}>{c.name}</option>
              ))}
            </Select>
            <Select label="Applies to" value={f.sectionId} error={errors.section_id} disabled={!f.yearId || !f.classId}
              hint="Use a section only when it pays different fees from the rest of the class; its structure then takes precedence."
              onChange={(e) => set({ sectionId: e.target.value })}>
              <option value="">All sections of the class</option>
              {sections.map((s) => (
                <option key={s.id} value={s.id}>Section {s.name} only</option>
              ))}
            </Select>
            <TextArea label="Description" rows={2} maxLength={1000} value={f.description} error={errors.description} onChange={(e) => set({ description: e.target.value })} />
          </div>
        </Card>
      ) : step === 1 ? (
        <div className="grid gap-6 xl:grid-cols-3">
          <Card className="min-w-0 xl:col-span-2">
            <CardHeader title="Fee items" description="Each fee category once. Amounts in BDT; one-time categories are billed once, recurring ones periodically." />
            <div className="p-5 sm:p-6">
              <FeeItemsEditor rows={rows} onChange={changeRows} categories={opts.categories} errors={rowErrs} />
            </div>
          </Card>
          <Card className="h-fit min-w-0">
            <CardHeader title="Summary" description={`${rows.length} fee item${rows.length === 1 ? '' : 's'}`} />
            <div className="p-5 sm:p-6">
              <FrequencySummary rows={summary} compact />
            </div>
          </Card>
        </div>
      ) : (
        <Card data-testid="fee-review">
          <CardHeader title="Review" description="Check everything before saving the draft. You can still change it afterwards; publishing is a separate step." />
          <div className="space-y-6 p-5 sm:p-6">
            <dl className="grid gap-4 text-sm sm:grid-cols-3">
              {[
                ['Name', f.name],
                ['Code', f.code],
                ['Academic year', year?.name],
                ['Class', cls?.name],
                ['Applies to', section ? `Section ${section.name} only` : 'All sections'],
                ['Description', f.description || '—'],
              ].map(([k, v]) => (
                <div key={k}>
                  <dt className="text-xs text-slate-500">{k}</dt>
                  <dd className="font-medium text-slate-900">{v}</dd>
                </div>
              ))}
            </dl>
            <div className="relative overflow-x-auto rounded-xl ring-1 ring-slate-200">
              <table className="w-full text-sm">
                <thead className="bg-slate-50 text-left text-xs font-medium text-slate-500">
                  <tr>
                    <th className="px-3 py-2">Fee category</th>
                    <th className="px-3 py-2 text-right">Amount</th>
                    <th className="px-3 py-2">Billed</th>
                    <th className="px-3 py-2">Type</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {rows.map((r) => (
                    <tr key={r.key}>
                      <td className="px-3 py-2">{catById[r.category_id]?.name}</td>
                      <td className="px-3 py-2 text-right tabular-nums">{formatBDT(r.amount)}</td>
                      <td className="px-3 py-2"><FrequencyBadge frequency={r.billing_frequency} /></td>
                      <td className="px-3 py-2"><CompulsoryBadge compulsory={r.is_compulsory} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <FrequencySummary rows={summary} />
          </div>
        </Card>
      )}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <Button variant="ghost" onClick={cancel} disabled={saving}>
          Cancel
        </Button>
        <div className="flex gap-2">
          {step > 0 && (
            <Button variant="secondary" icon={ChevronLeft} onClick={() => setStep((s) => s - 1)} disabled={saving}>
              Back
            </Button>
          )}
          {step < STEPS.length - 1 ? (
            <Button iconRight={ChevronRight} onClick={next} disabled={opts.loading}>
              {step === 0 ? 'Next: fee items' : 'Next: review'}
            </Button>
          ) : (
            <Button icon={Save} onClick={save} loading={saving}>
              Save as draft
            </Button>
          )}
        </div>
      </div>
    </div>
  )
}
