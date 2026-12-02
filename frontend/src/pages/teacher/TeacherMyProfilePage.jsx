import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { Link } from 'react-router-dom'
import { Info, Mail, Phone, Save } from 'lucide-react'
import { applyFieldErrors, getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { OwnPhotoCard } from '../../components/portal/OwnPhotoCard'
import { useTeacher } from '../../components/teacher/TeacherPortal'
import { Button } from '../../components/ui/Button'
import { Alert, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input } from '../../components/ui/Field'
import { TextArea } from '../../components/ui/Sections'
import { useToast } from '../../components/ui/Toast'
import { sectionLink, sectionName, subjectsText } from '../../lib/teacher'
import { formatDate } from '../../lib/utils'
import { rules } from '../../lib/validation'

const GENDER = { male: 'Male', female: 'Female', other: 'Other' }
const EMPLOYMENT = { full_time: 'Full-time', part_time: 'Part-time' }

function Facts({ items }) {
  return (
    <dl className="grid gap-px bg-slate-100 sm:grid-cols-2">
      {items.map(([label, value]) => (
        <div key={label} className="bg-white px-5 py-3 sm:px-6">
          <dt className="text-xs text-slate-500">{label}</dt>
          <dd className="mt-0.5 text-sm font-medium break-words text-slate-900">{value ?? '—'}</dd>
        </div>
      ))}
    </dl>
  )
}

/** Phone, email and address: the only fields a teacher changes themselves. */
function ContactForm({ p, onSaved }) {
  const toast = useToast()
  const { register, handleSubmit, setError, reset, formState: { errors, isSubmitting, isDirty } } = useForm({
    defaultValues: { phone: p.phone, email: p.email ?? '', address: p.address ?? '' },
  })
  const onSubmit = async (v) => {
    try {
      const saved = await teacherApi.updateProfile({ phone: v.phone.trim(), email: v.email.trim(), address: v.address.trim() })
      reset({ phone: saved.phone, email: saved.email ?? '', address: saved.address ?? '' })
      toast.success('Contact details saved')
      onSaved(saved)
    } catch (err) {
      if (!applyFieldErrors(err, setError, ['phone', 'email', 'address'])) toast.error("Couldn't save your details", getErrorMessage(err))
    }
  }
  return (
    <Card>
      <CardHeader title="Contact details" description="You can keep these up to date yourself." />
      <form onSubmit={handleSubmit(onSubmit)} noValidate data-testid="contact-form">
        <div className="grid gap-5 p-5 sm:grid-cols-2 sm:p-6">
          <Input label="Phone" required icon={Phone} autoComplete="tel" error={errors.phone?.message}
            {...register('phone', { required: 'Phone is required.', ...rules.phone })} />
          <Input label="Email" icon={Mail} type="email" autoComplete="email" error={errors.email?.message}
            {...register('email', { validate: (v) => !v.trim() || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v.trim()) || 'Enter a valid email address.' })} />
          <TextArea label="Address" className="sm:col-span-2" rows={2} error={errors.address?.message}
            {...register('address', { maxLength: { value: 500, message: 'Address must be at most 500 characters.' } })} />
        </div>
        <div className="flex justify-end border-t border-slate-100 px-5 py-4 sm:px-6">
          <Button type="submit" icon={Save} loading={isSubmitting} disabled={!isDirty}>Save changes</Button>
        </div>
      </form>
    </Card>
  )
}

/** The teacher's own record: personal and professional details, read-only except contact details and photo. */
export default function TeacherMyProfilePage() {
  const { reload } = useTeacher()
  const [state, setState] = useState({ loading: true, error: null, p: null })
  useEffect(() => {
    teacherApi.profile().then((p) => setState({ loading: false, error: null, p })).catch((err) => setState({ loading: false, error: getErrorMessage(err), p: null }))
  }, [])
  if (state.error) return <Card><ErrorState title="Couldn't load your profile" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const p = state.p
  const saved = (next) => {
    setState({ loading: false, error: null, p: next })
    reload()
  }
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="My profile" description="Your teacher record as the school keeps it." />
      <Alert tone="info" icon={Info} title="Is something wrong?">
        Your name, teacher ID, designation, employment details and teaching assignments are official records. Please ask the school administration to correct them.
      </Alert>
      <div className="grid gap-6 lg:grid-cols-[300px_minmax(0,1fr)]">
        <div className="space-y-6">
          <OwnPhotoCard person={p} api={teacherApi} onSaved={saved} />
          <Card>
            <CardHeader title="Teaching" description="Your active assignments." />
            {p.assigned_sections.length === 0 ? <EmptyState title="No active assignments" className="py-6" /> : (
              <ul className="divide-y divide-slate-100 text-sm" data-testid="profile-sections">
                {p.assigned_sections.map((t) => (
                  <li key={t.section.id} className="px-5 py-2.5">
                    <Link to={sectionLink(t)} className="font-medium text-slate-900 hover:underline">{sectionName(t)}</Link>
                    <span className="block text-xs text-slate-500">{subjectsText(t)}{t.is_class_teacher && t.subjects.length ? ' · Class teacher' : ''} · {t.academic_year.name}</span>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
        <div className="min-w-0 space-y-6">
          <Card data-testid="personal-info">
            <CardHeader title="Personal information" />
            <Facts items={[['Full name', p.full_name], ['Teacher ID', p.employee_id], ['Gender', GENDER[p.gender]], ['Date of birth', p.date_of_birth ? formatDate(p.date_of_birth) : null],
              ['Phone', p.phone], ['Email', p.email], ['Address', p.address]]} />
          </Card>
          <Card data-testid="professional-info">
            <CardHeader title="Professional information" />
            <Facts items={[['Designation', p.designation], ['Qualification', p.qualification], ['Specialization', p.specialization], ['Employment type', EMPLOYMENT[p.employment_type]],
              ['Joining date', formatDate(p.joining_date)], ['Employment status', p.status === 'active' ? 'Active' : 'Inactive'],
              ['Assigned subjects', p.assigned_subjects.map((s) => s.name).join(', ') || '—'], ['Assigned sections', p.assigned_sections.length]]} />
          </Card>
          <ContactForm p={p} onSaved={saved} />
        </div>
      </div>
    </div>
  )
}
