import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowLeft, Pencil, Plus, Tags } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../../api/client'
import { noticeCategoriesApi } from '../../../api/services'
import { Button } from '../../../components/ui/Button'
import { buttonClasses } from '../../../components/ui/buttonStyles'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton, StatusBadge } from '../../../components/ui/Display'
import { Input } from '../../../components/ui/Field'
import { Modal } from '../../../components/ui/Modal'
import { TextArea } from '../../../components/ui/Sections'
import { useToast } from '../../../components/ui/Toast'

function CategoryModal({ open, category, onClose, onDone }) {
  const toast = useToast()
  const [f, setF] = useState({ name: '', code: '', description: '' })
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (open) {
      setF({ name: category?.name ?? '', code: category?.code ?? '', description: category?.description ?? '' })
      setErrors({})
    }
  }, [open, category])
  const save = async () => {
    setBusy(true)
    try {
      await (category ? noticeCategoriesApi.update(category.id, f) : noticeCategoriesApi.create(f))
      toast.success(category ? 'Category updated' : 'Category added')
      onDone()
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error("Couldn't save the category", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal open={open} onClose={() => !busy && onClose()} title={category ? 'Edit category' : 'New category'} icon={Tags} size="md"
      footer={<><Button variant="secondary" onClick={onClose} disabled={busy}>Cancel</Button><Button loading={busy} onClick={save}>Save</Button></>}>
      <div className="space-y-4">
        <Input label="Name" required value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} error={errors.name} />
        <Input label="Code" required value={f.code} onChange={(e) => setF({ ...f, code: e.target.value.toUpperCase() })} error={errors.code}
          hint={category?.notice_count ? 'In use by notices, so the code stays the same.' : 'Capital letters, numbers, dashes or underscores.'} disabled={category?.notice_count > 0} />
        <TextArea label="Description" rows={2} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} error={errors.description} />
      </div>
    </Modal>
  )
}

/** Notice categories: add, edit, activate and deactivate (never deleted, so history keeps them). */
export default function NoticeCategoriesPage() {
  const toast = useToast()
  const [s, setS] = useState({ loading: true, error: null, list: [] })
  const [modal, setModal] = useState(null)
  const load = useCallback(() => {
    noticeCategoriesApi.list().then((list) => setS({ loading: false, error: null, list })).catch((err) => setS({ loading: false, error: getErrorMessage(err), list: [] }))
  }, [])
  useEffect(load, [load])
  const toggle = async (c) => {
    try {
      await noticeCategoriesApi.setStatus(c.id, c.status === 'active' ? 'inactive' : 'active')
      load()
    } catch (err) {
      toast.error("Couldn't change the status", getErrorMessage(err))
    }
  }
  return (
    <div className="space-y-6 animate-fade-in">
      <Link to="/admin/notices" className={buttonClasses('ghost', 'sm')}><ArrowLeft className="size-4" aria-hidden="true" /> Notices</Link>
      <PageHeader title="Notice categories" description="Inactive categories can't be used for new notices; existing notices keep theirs."
        actions={<Button icon={Plus} onClick={() => setModal({ category: null })}>New category</Button>} />
      <Card>
        {s.error ? <ErrorState title="Couldn't load categories" message={s.error} onRetry={load} /> : s.loading ? <div className="p-6"><Skeleton className="h-40" /></div> : s.list.length === 0 ? (
          <EmptyState icon={Tags} title="No categories" className="py-10" />
        ) : (
          <ul className="divide-y divide-slate-100" data-testid="category-list">
            {s.list.map((c) => (
              <li key={c.id} className="flex flex-col gap-2 px-5 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-6" data-testid="category-row">
                <span className="min-w-0">
                  <span className="font-medium text-slate-900">{c.name}</span> <span className="font-mono text-xs text-slate-500">{c.code}</span>
                  <span className="block text-xs text-slate-500">{c.description ?? 'No description'} · {c.notice_count} notice{c.notice_count === 1 ? '' : 's'}</span>
                </span>
                <span className="flex items-center gap-2">
                  <StatusBadge status={c.status} />
                  <Button size="sm" variant="ghost" icon={Pencil} onClick={() => setModal({ category: c })}>Edit</Button>
                  <Button size="sm" variant="secondary" onClick={() => toggle(c)}>{c.status === 'active' ? 'Deactivate' : 'Activate'}</Button>
                </span>
              </li>
            ))}
          </ul>
        )}
      </Card>
      <CategoryModal open={Boolean(modal)} category={modal?.category} onClose={() => setModal(null)} onDone={() => { setModal(null); load() }} />
    </div>
  )
}
