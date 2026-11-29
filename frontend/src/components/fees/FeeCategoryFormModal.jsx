import { useState } from 'react'
import { Tags } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { feeCategoriesApi } from '../../api/services'
import { Button } from '../ui/Button'
import { Alert } from '../ui/Display'
import { Input, Select } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { TextArea } from '../ui/Sections'
import { useToast } from '../ui/Toast'

/** Create or edit a fee category (fee head). */
export function FeeCategoryFormModal({ category, onClose, onSaved }) {
  const toast = useToast()
  const editing = Boolean(category)
  const locked = (category?.published_count ?? 0) > 0
  const [f, setF] = useState({
    name: category?.name ?? '',
    code: category?.code ?? '',
    category_type: category?.category_type ?? 'recurring',
    description: category?.description ?? '',
  })
  const [errors, setErrors] = useState({})
  const [formError, setFormError] = useState(null)
  const [saving, setSaving] = useState(false)
  const set = (patch) => {
    setF((c) => ({ ...c, ...patch }))
    setErrors({})
    setFormError(null)
  }

  const submit = async (ev) => {
    ev.preventDefault()
    const e = {}
    if (!f.name.trim()) e.name = 'Category name is required.'
    if (!f.code.trim()) e.code = 'Category code is required.'
    else if (!/^[A-Za-z0-9][A-Za-z0-9-]{0,19}$/.test(f.code.trim())) e.code = 'Use up to 20 letters, digits or hyphens.'
    setErrors(e)
    if (Object.keys(e).length) return
    setSaving(true)
    try {
      const saved = editing ? await feeCategoriesApi.update(category.id, f) : await feeCategoriesApi.create(f)
      toast.success(editing ? 'Fee category updated' : 'Fee category created', saved.name)
      onSaved(saved)
    } catch (err) {
      setErrors(getFieldErrors(err))
      setFormError(getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Modal
      open
      onClose={saving ? undefined : onClose}
      dismissible={!saving}
      icon={Tags}
      title={editing ? 'Edit fee category' : 'New fee category'}
      description="Fee categories (fee heads) are used to build fee structures."
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saving}>
            Cancel
          </Button>
          <Button type="submit" form="fee-category-form" loading={saving}>
            {editing ? 'Save changes' : 'Create category'}
          </Button>
        </>
      }
    >
      <form id="fee-category-form" onSubmit={submit} noValidate className="space-y-4">
        {formError && <Alert tone="danger">{formError}</Alert>}
        {locked && (
          <Alert tone="info">Published fee structures use this category, so its name, code and type are kept as they are. You can still edit the description.</Alert>
        )}
        <div className="grid gap-4 sm:grid-cols-3">
          <Input className="sm:col-span-2" label="Category name" required maxLength={80} placeholder="e.g. Tuition Fee" value={f.name} error={errors.name} disabled={locked}
            onChange={(e) => set({ name: e.target.value })} />
          <Input label="Code" required maxLength={20} placeholder="TUITION" value={f.code} error={errors.code} disabled={locked}
            inputClassName="uppercase" onChange={(e) => set({ code: e.target.value.toUpperCase() })} />
        </div>
        <Select label="Type" required value={f.category_type} error={errors.category_type} disabled={locked || (category?.structure_count ?? 0) > 0}
          hint="One-time fees are billed once; recurring fees monthly, quarterly, half-yearly or annually."
          onChange={(e) => set({ category_type: e.target.value })}>
          <option value="recurring">Recurring</option>
          <option value="one_time">One-time</option>
        </Select>
        <TextArea label="Description" rows={2} maxLength={500} value={f.description} error={errors.description} onChange={(e) => set({ description: e.target.value })} />
      </form>
    </Modal>
  )
}
