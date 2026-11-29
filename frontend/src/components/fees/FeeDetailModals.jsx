import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { History, ListPlus, Pencil, Settings2, TriangleAlert } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { feeStructuresApi } from '../../api/services'
import { loadSections } from '../../lib/enrollments'
import { itemErrors, newFeeRow, rowPayload, rowProblems } from '../../lib/feeRows'
import { FREQUENCY_META, frequenciesFor, toPaisa } from '../../lib/fees'
import { formatRelative } from '../../lib/utils'
import { Button } from '../ui/Button'
import { Alert, Skeleton } from '../ui/Display'
import { Input, Select } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { TextArea } from '../ui/Sections'
import { useToast } from '../ui/Toast'
import { FeeStatusBadge } from './FeeBadges'
import { FeeItemsEditor } from './FeeItemsEditor'

/** Name, code, description and section scope of a draft. */
export function EditBasicsModal({ structure: s, onClose, onSaved }) {
  const toast = useToast()
  const [f, setF] = useState({ name: s.name, code: s.code, description: s.description ?? '', section_id: s.section?.id ?? '' })
  const [sections, setSections] = useState([])
  const [errors, setErrors] = useState({})
  const [formError, setFormError] = useState(null)
  const [saving, setSaving] = useState(false)
  useEffect(() => {
    loadSections(s.academic_year.id, s.class.id)
      .then((list) => setSections(list.filter((x) => x.status === 'active')))
      .catch(() => setSections([]))
  }, [s.academic_year.id, s.class.id])
  const submit = async (ev) => {
    ev.preventDefault()
    setSaving(true)
    try {
      const saved = await feeStructuresApi.update(s.id, { ...f, version: s.version })
      toast.success('Fee structure updated', saved.name)
      onSaved(saved)
    } catch (err) {
      setErrors(getFieldErrors(err))
      setFormError(getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }
  return (
    <Modal open size="lg" onClose={saving ? undefined : onClose} dismissible={!saving} icon={Settings2} title="Edit details"
      description={`${s.class.name} · ${s.academic_year.name}. The academic year and class can't change; create a new structure for another class.`}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saving}>Cancel</Button>
          <Button type="submit" form="fee-basics-form" loading={saving}>Save details</Button>
        </>
      }>
      <form id="fee-basics-form" onSubmit={submit} noValidate className="space-y-4">
        {formError && <Alert tone="danger">{formError}</Alert>}
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Structure name" required maxLength={120} value={f.name} error={errors.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
          <Input label="Structure code" required maxLength={30} value={f.code} error={errors.code} disabled={s.revision > 1} inputClassName="uppercase"
            hint={s.revision > 1 ? 'Revisions keep the code of the structure they revise.' : undefined} onChange={(e) => setF({ ...f, code: e.target.value.toUpperCase() })} />
        </div>
        <Select label="Applies to" value={f.section_id} error={errors.section_id} onChange={(e) => setF({ ...f, section_id: e.target.value })}>
          <option value="">All sections of {s.class.name}</option>
          {sections.map((x) => (
            <option key={x.id} value={x.id}>Section {x.name} only</option>
          ))}
        </Select>
        <TextArea label="Description" rows={2} maxLength={1000} value={f.description} error={errors.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
      </form>
    </Modal>
  )
}

/** Several new fee items at once (saved together). */
export function AddItemsModal({ structure, categories, onClose, onSaved }) {
  const toast = useToast()
  const used = structure.items.map((i) => i.category.id)
  const [rows, setRows] = useState(() => [newFeeRow()])
  const [errors, setErrors] = useState({})
  const [formError, setFormError] = useState(null)
  const [saving, setSaving] = useState(false)
  const save = async () => {
    const local = {}
    rows.forEach((r, i) => {
      const p = rowProblems(r, rows, categories)
      if (used.includes(r.category_id)) p.category_id = 'Already in this structure.'
      if (Object.keys(p).length) local[i] = p
    })
    setErrors(local)
    if (!rows.length || Object.keys(local).length) return
    setSaving(true)
    try {
      const saved = await feeStructuresApi.addItems(structure.id, rows.map(rowPayload))
      toast.success(`Added ${rows.length} fee item${rows.length === 1 ? '' : 's'}`, structure.name)
      onSaved(saved)
    } catch (err) {
      setErrors(itemErrors(getFieldErrors(err)))
      setFormError(getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }
  return (
    <Modal open size="xl" onClose={saving ? undefined : onClose} dismissible={!saving} icon={ListPlus} title="Add fee items" description="All rows are saved together, or none are."
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saving}>Cancel</Button>
          <Button onClick={save} loading={saving} disabled={!rows.length}>Save {rows.length} item{rows.length === 1 ? '' : 's'}</Button>
        </>
      }>
      <div className="space-y-4">
        {formError && <Alert tone="danger" icon={TriangleAlert}>{formError}</Alert>}
        <FeeItemsEditor rows={rows} onChange={(r) => { setRows(r); setErrors({}); setFormError(null) }} categories={categories} errors={errors} disabledCategoryIds={used} />
      </div>
    </Modal>
  )
}

/** One fee item of a draft. */
export function EditItemModal({ item, categories, onClose, onSaved }) {
  const toast = useToast()
  const [f, setF] = useState({
    category_id: item.category.id, amount: item.amount, billing_frequency: item.billing_frequency,
    is_compulsory: item.is_compulsory, description: item.description ?? '',
  })
  const [errors, setErrors] = useState({})
  const [formError, setFormError] = useState(null)
  const [saving, setSaving] = useState(false)
  const cat = categories.find((c) => c.id === f.category_id) ?? item.category
  const hasPlan = item.installments.length > 0
  const submit = async (ev) => {
    ev.preventDefault()
    const p = toPaisa(f.amount)
    if (p == null || p <= 0) {
      setErrors({ amount: 'Enter an amount greater than zero with at most two decimals.' })
      return
    }
    setSaving(true)
    try {
      const saved = await feeStructuresApi.updateItem(item.id, { ...f, amount: f.amount.replace(/,/g, '').trim(), version: item.version })
      toast.success('Fee item updated', cat.name)
      onSaved(saved)
    } catch (err) {
      setErrors(getFieldErrors(err))
      setFormError(getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }
  return (
    <Modal open onClose={saving ? undefined : onClose} dismissible={!saving} icon={Pencil} title={`Edit ${item.category.name}`}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saving}>Cancel</Button>
          <Button type="submit" form="fee-item-form" loading={saving}>Save item</Button>
        </>
      }>
      <form id="fee-item-form" onSubmit={submit} noValidate className="space-y-4">
        {formError && <Alert tone="danger">{formError}</Alert>}
        {hasPlan && (
          <Alert tone="info">
            This fee has a {item.installment_mode === 'percent' ? 'percentage' : 'fixed-amount'} installment plan.{' '}
            {item.installment_mode === 'percent' ? 'A new amount re-splits it automatically.' : 'Update the plan before changing the amount.'}
          </Alert>
        )}
        <Select label="Fee category" value={f.category_id} error={errors.category_id}
          onChange={(e) => {
            const c = categories.find((x) => x.id === e.target.value)
            setF({ ...f, category_id: e.target.value, billing_frequency: c && !frequenciesFor(c.category_type).includes(f.billing_frequency) ? frequenciesFor(c.category_type)[0] : f.billing_frequency })
          }}>
          {categories.map((c) => (
            <option key={c.id} value={c.id} disabled={c.id !== item.category.id && c.status !== 'active'}>
              {c.name} ({c.code})
            </option>
          ))}
        </Select>
        <div className="grid gap-4 sm:grid-cols-3">
          <Input label="Amount (BDT)" inputMode="decimal" required value={f.amount} error={errors.amount} inputClassName="text-right tabular-nums" onChange={(e) => setF({ ...f, amount: e.target.value })} />
          <Select label="Billed" value={f.billing_frequency} error={errors.billing_frequency} onChange={(e) => setF({ ...f, billing_frequency: e.target.value })}>
            {frequenciesFor(cat.category_type).map((x) => (
              <option key={x} value={x}>{FREQUENCY_META[x].label}</option>
            ))}
          </Select>
          <Select label="Type" value={f.is_compulsory ? 'compulsory' : 'optional'} onChange={(e) => setF({ ...f, is_compulsory: e.target.value === 'compulsory' })}>
            <option value="compulsory">Compulsory</option>
            <option value="optional">Optional</option>
          </Select>
        </div>
        <Input label="Note" maxLength={300} value={f.description} error={errors.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
      </form>
    </Modal>
  )
}

/** Every revision of a structure and its audit trail. */
export function FeeHistoryModal({ structureId, onClose }) {
  const [state, setState] = useState({ loading: true, error: null, data: null })
  useEffect(() => {
    feeStructuresApi
      .history(structureId)
      .then((data) => setState({ loading: false, error: null, data }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), data: null }))
  }, [structureId])
  const d = state.data
  return (
    <Modal open size="lg" onClose={onClose} icon={History} title="Fee structure history" description="Every revision is kept, with who created and published it.">
      {state.loading ? (
        <Skeleton className="h-40" />
      ) : state.error ? (
        <Alert tone="danger">{state.error}</Alert>
      ) : (
        <div className="space-y-5" data-testid="fee-history">
          <section>
            <h3 className="mb-2 text-sm font-semibold text-slate-900">Revisions</h3>
            <ol className="space-y-2">
              {d.revisions.map((r) => (
                <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200/70">
                  <span>
                    <Link to={`/fees/structures/${r.id}`} onClick={onClose} className="font-medium text-slate-900 hover:text-brand-700 hover:underline">
                      Revision {r.revision}: {r.name}
                    </Link>
                    <span className="block text-xs text-slate-500">
                      Created {formatRelative(r.created_at)}{r.created_by ? ` by ${r.created_by.name}` : ''}
                      {r.published_at && ` · published ${formatRelative(r.published_at)}${r.published_by ? ` by ${r.published_by.name}` : ''}`}
                      {r.archive_reason && ` · ${r.archive_reason}`}
                    </span>
                  </span>
                  <FeeStatusBadge status={r.status} />
                </li>
              ))}
            </ol>
          </section>
          <section>
            <h3 className="mb-2 text-sm font-semibold text-slate-900">Activity</h3>
            <ol className="space-y-2">
              {d.activity.map((h) => (
                <li key={h.id} className="text-sm">
                  <p className="text-slate-800">{h.summary}</p>
                  {h.metadata?.reason && <p className="text-[13px] text-slate-600">Reason: {h.metadata.reason}</p>}
                  <p className="text-xs text-slate-500">{h.actor?.name ?? 'System'} · {formatRelative(h.created_at)}</p>
                </li>
              ))}
            </ol>
          </section>
        </div>
      )}
    </Modal>
  )
}
