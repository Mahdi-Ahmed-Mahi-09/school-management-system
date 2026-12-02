import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { Info, Mail, MapPin, Phone, Save } from 'lucide-react'
import { applyFieldErrors, getErrorMessage } from '../../api/client'
import { studentApi } from '../../api/services'
import { EnrollmentStatusBadge } from '../../components/enrollments/EnrollmentBadges'
import { useStudent } from '../../components/student/StudentPortal'
import { Button } from '../../components/ui/Button'
import { Alert, Card, CardHeader, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input } from '../../components/ui/Field'
import { PhotoPicker } from '../../components/ui/PhotoPicker'
import { TextArea } from '../../components/ui/Sections'
import { useToast } from '../../components/ui/Toast'
import { formatDate } from '../../lib/utils'
import { rules } from '../../lib/validation'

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

const GENDER = { male: 'Male', female: 'Female', other: 'Other' }

/** Contact details the student may change: phone, email and address only. */
function ContactForm({ p, onSaved }) {
  const toast = useToast()
  const { register, handleSubmit, setError, reset, formState: { errors, isSubmitting, isDirty } } = useForm({
    defaultValues: { phone: p.phone ?? '', email: p.email ?? '', address: p.address },
  })
  const onSubmit = async (v) => {
    try {
      const saved = await studentApi.updateProfile({ phone: v.phone.trim(), email: v.email.trim(), address: v.address.trim() })
      reset({ phone: saved.phone ?? '', email: saved.email ?? '', address: saved.address })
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
          <Input label="Phone" icon={Phone} autoComplete="tel" error={errors.phone?.message} {...register('phone', rules.phone)} />
          <Input label="Email" icon={Mail} type="email" autoComplete="email" error={errors.email?.message}
            {...register('email', { validate: (v) => !v.trim() || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v.trim()) || 'Enter a valid email address.' })} />
          <TextArea label="Address" required className="sm:col-span-2" rows={2} error={errors.address?.message}
            {...register('address', { validate: (v) => v.trim() !== '' || 'Address is required.', maxLength: { value: 500, message: 'Address must be at most 500 characters.' } })} />
        </div>
        <div className="flex justify-end border-t border-slate-100 px-5 py-4 sm:px-6">
          <Button type="submit" icon={Save} loading={isSubmitting} disabled={!isDirty}>Save changes</Button>
        </div>
      </form>
    </Card>
  )
}

/** Uploads or removes the student's own photo (resized in the browser). */
function PhotoCard({ p, onSaved }) {
  const toast = useToast()
  const [photo, setPhoto] = useState({ blob: null, remove: false })
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    try {
      const saved = photo.blob ? await studentApi.uploadPhoto(photo.blob) : await studentApi.removePhoto()
      setPhoto({ blob: null, remove: false })
      toast.success(photo.blob ? 'Photo updated' : 'Photo removed')
      onSaved(saved)
    } catch (err) {
      toast.error("Couldn't update your photo", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Card className="p-5 sm:p-6">
      <PhotoPicker record={p} fullName={p.full_name} label="Profile photo" value={photo} onChange={setPhoto} disabled={busy} />
      {(photo.blob || photo.remove) && (
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="secondary" size="sm" onClick={() => setPhoto({ blob: null, remove: false })} disabled={busy}>Cancel</Button>
          <Button size="sm" loading={busy} onClick={save}>{photo.blob ? 'Save photo' : 'Remove photo'}</Button>
        </div>
      )}
    </Card>
  )
}

/** The student's own record: personal, academic and guardian details. */
export default function StudentMyProfilePage() {
  const { reload } = useStudent()
  const [state, setState] = useState({ loading: true, error: null, p: null })
  useEffect(() => {
    studentApi.profile().then((p) => setState({ loading: false, error: null, p })).catch((err) => setState({ loading: false, error: getErrorMessage(err), p: null }))
  }, [])
  if (state.error) return <Card><ErrorState title="Couldn't load your profile" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const p = state.p
  const en = p.enrollment
  const saved = (next) => {
    setState({ loading: false, error: null, p: next })
    reload()
  }
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="My profile" description="Your student record as the school keeps it." />
      <Alert tone="info" icon={Info} title="Is something wrong?">
        Your name, student ID, date of birth, class, section, roll number and enrollment are official records. If any of them is incorrect, please contact the school office to have it corrected.
      </Alert>
      <div className="grid gap-6 lg:grid-cols-[300px_minmax(0,1fr)]">
        <div className="space-y-6">
          <PhotoCard p={p} onSaved={saved} />
          <Card>
            <CardHeader title="Guardian" description="As recorded by the school." />
            <Facts items={[['Name', p.guardian.name], ['Relationship', p.guardian.relation], ['Phone', p.guardian.phone], ["Father's name", p.father_name], ["Mother's name", p.mother_name]]} />
          </Card>
        </div>
        <div className="min-w-0 space-y-6">
          <Card data-testid="personal-info">
            <CardHeader title="Personal information" />
            <Facts items={[['Full name', p.full_name], ['Student ID', p.admission_number], ['Date of birth', formatDate(p.date_of_birth)], ['Gender', GENDER[p.gender]],
              ['Blood group', p.blood_group], ['Phone', p.phone], ['Email', p.email], ['Address', <span key="a" className="inline-flex items-start gap-1"><MapPin className="mt-0.5 size-3.5 shrink-0 text-slate-400" aria-hidden="true" />{p.address}</span>]]} />
          </Card>
          <Card data-testid="academic-info">
            <CardHeader title="Academic information" />
            <Facts items={[['Admission date', formatDate(p.admission_date)], ['Academic year', en?.academic_year.name], ['Class', en?.class.name], ['Section', en?.section.name],
              ['Roll number', en?.roll_number], ['Enrollment status', en ? <EnrollmentStatusBadge key="s" status={en.status} /> : 'Not enrolled']]} />
          </Card>
          <ContactForm p={p} onSaved={saved} />
        </div>
      </div>
    </div>
  )
}
