import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ArrowLeft, Save } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../../api/client'
import { noticeCategoriesApi, noticesApi } from '../../../api/services'
import { AudienceBuilder, newRule, rulesFromTargets, targetsPayload } from '../../../components/notices/AudienceBuilder'
import { Button } from '../../../components/ui/Button'
import { buttonClasses } from '../../../components/ui/buttonStyles'
import { Alert, Card, CardHeader, ErrorState, PageHeader, Skeleton } from '../../../components/ui/Display'
import { Input, Select } from '../../../components/ui/Field'
import { TextArea } from '../../../components/ui/Sections'
import { useToast } from '../../../components/ui/Toast'
import { fromLocalInput, PRIORITIES, PRIORITY_META, toLocalInput } from '../../../lib/notices'

/**
 * Create or edit a DRAFT notice: content, then audience. Saving never
 * publishes; preview and publication happen on the notice's page.
 */
export default function NoticeFormPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const toast = useToast()
  const [categories, setCategories] = useState([])
  const [state, setState] = useState({ loading: Boolean(id), error: null })
  const [f, setF] = useState({ title: '', body: '', category_id: '', priority: 'normal', publish_at: '', expires_at: '', version: 0 })
  const [rules, setRules] = useState([newRule('role')])
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    noticeCategoriesApi.list({ status: 'active' }).then(setCategories).catch(() => {})
  }, [])
  useEffect(() => {
    if (!id) return
    noticesApi.get(id).then((n) => {
      if (n.status !== 'draft') {
        setState({ loading: false, error: 'Only draft notices can be edited.' })
        return
      }
      setF({ title: n.title, body: n.body, category_id: n.category.id, priority: n.priority, publish_at: toLocalInput(n.publish_at), expires_at: toLocalInput(n.expires_at), version: n.version })
      setRules(rulesFromTargets(n.targets))
      setState({ loading: false, error: null })
    }).catch((err) => setState({ loading: false, error: getErrorMessage(err) }))
  }, [id])
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value })

  const save = async (e) => {
    e.preventDefault()
    setBusy(true)
    setErrors({})
    const payload = { title: f.title, body: f.body, category_id: f.category_id, priority: f.priority, publish_at: fromLocalInput(f.publish_at), expires_at: fromLocalInput(f.expires_at),
      targets: targetsPayload(rules), version: f.version }
    try {
      const n = id ? await noticesApi.update(id, payload) : await noticesApi.create(payload)
      toast.success('Draft saved', 'Preview the audience and publish when ready.')
      navigate(`/admin/notices/${n.id}`)
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error("Couldn't save the notice", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  if (state.error) return <Card><ErrorState title="Notice can't be edited" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  return (
    <form onSubmit={save} noValidate className="space-y-6 animate-fade-in" data-testid="notice-form">
      <Link to={id ? `/admin/notices/${id}` : '/admin/notices'} className={buttonClasses('ghost', 'sm')}><ArrowLeft className="size-4" aria-hidden="true" /> {id ? 'Back to notice' : 'Notices'}</Link>
      <PageHeader title={id ? 'Edit draft notice' : 'New notice'} description="Saved as a draft. Nothing is sent until you preview the audience and publish." />
      <div className="grid gap-6 lg:grid-cols-5">
        <Card className="lg:col-span-3">
          <CardHeader title="1. Notice" />
          <div className="space-y-5 p-5 sm:p-6">
            <Input label="Title" required value={f.title} onChange={set('title')} error={errors.title} maxLength={200} />
            <div className="grid gap-4 sm:grid-cols-2">
              <Select label="Category" required value={f.category_id} onChange={set('category_id')} error={errors.category_id}>
                <option value="">Choose…</option>
                {categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
              </Select>
              <Select label="Priority" value={f.priority} onChange={set('priority')} error={errors.priority}>
                {PRIORITIES.map((p) => <option key={p} value={p}>{PRIORITY_META[p].label}</option>)}
              </Select>
            </div>
            <TextArea label="Notice" required rows={10} value={f.body} onChange={set('body')} error={errors.body}
              hint="Plain text. Line breaks are kept; formatting codes and HTML are shown as typed." />
            <div className="grid gap-4 sm:grid-cols-2">
              <Input label="Publish at (optional)" type="datetime-local" value={f.publish_at} onChange={set('publish_at')} error={errors.publish_at}
                hint="A future time schedules the notice when you publish it." />
              <Input label="Expires at (optional)" type="datetime-local" value={f.expires_at} onChange={set('expires_at')} error={errors.expires_at}
                hint="After this it leaves the notice boards." />
            </div>
            {f.priority === 'urgent' && <Alert tone="warning">Urgent notices are highlighted at the top of every recipient's notice board.</Alert>}
          </div>
        </Card>
        <Card className="lg:col-span-2">
          <CardHeader title="2. Audience" description="Add one or more rules. Someone matched by several rules receives the notice once." />
          <div className="p-5 sm:p-6"><AudienceBuilder rules={rules} onChange={setRules} errors={errors} /></div>
        </Card>
      </div>
      <div className="flex justify-end gap-2">
        <Link to={id ? `/admin/notices/${id}` : '/admin/notices'} className={buttonClasses('secondary')}>Cancel</Link>
        <Button type="submit" icon={Save} loading={busy}>Save draft</Button>
      </div>
    </form>
  )
}
