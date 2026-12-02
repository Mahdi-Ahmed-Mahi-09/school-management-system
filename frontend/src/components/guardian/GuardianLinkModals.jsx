import { useEffect, useState } from 'react'
import { Search, ShieldCheck, UserPlus, X } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { guardianLinksApi, studentsApi, usersApi } from '../../api/services'
import { RELATIONSHIPS, RELATIONSHIP_LABEL } from '../../lib/guardian'
import { Button } from '../ui/Button'
import { Alert } from '../ui/Display'
import { Checkbox, Input, Select } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { TextArea } from '../ui/Sections'
import { Spinner } from '../ui/Spinner'
import { useToast } from '../ui/Toast'

/** Searches a list API and picks one record. */
export function Picker({ label, value, onChange, search, render, placeholder, testId }) {
  const [q, setQ] = useState('')
  const [s, setS] = useState({ loading: false, items: [] })
  useEffect(() => {
    if (value || q.trim().length < 2) {
      setS({ loading: false, items: [] })
      return
    }
    const c = new AbortController()
    const t = setTimeout(() => {
      setS((x) => ({ ...x, loading: true }))
      search(q.trim(), c.signal).then((items) => setS({ loading: false, items })).catch(() => !c.signal.aborted && setS({ loading: false, items: [] }))
    }, 250)
    return () => {
      clearTimeout(t)
      c.abort()
    }
  }, [q, value, search])
  if (value) {
    return (
      <div>
        <p className="mb-1.5 text-sm font-medium text-slate-700">{label}</p>
        <div className="flex items-center justify-between gap-3 rounded-lg border border-slate-200 bg-slate-50/60 px-3 py-2" data-testid={`${testId}-picked`}>
          <span className="min-w-0 text-sm">{render(value)}</span>
          <Button size="sm" variant="ghost" icon={X} onClick={() => onChange(null)}>Change</Button>
        </div>
      </div>
    )
  }
  return (
    <div className="relative">
      <label className="mb-1.5 block text-sm font-medium text-slate-700">{label}
        <span className="relative mt-1.5 block">
          <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-slate-400" aria-hidden="true" />
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder={placeholder} autoComplete="off" data-testid={`${testId}-search`}
            className="block w-full rounded-lg border border-slate-300 py-2 pr-9 pl-9 text-sm font-normal focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20 focus:outline-none" />
          {s.loading && <Spinner className="absolute top-1/2 right-3 size-4 -translate-y-1/2" />}
        </span>
      </label>
      {s.items.length > 0 && (
        <ul className="absolute z-20 mt-1 max-h-64 w-full overflow-y-auto rounded-lg border border-slate-200 bg-white py-1 shadow-lg">
          {s.items.map((it) => (
            <li key={it.id}><button type="button" className="w-full px-3 py-2 text-left text-sm hover:bg-slate-50" onClick={() => { setQ(''); onChange(it) }}>{render(it)}</button></li>
          ))}
        </ul>
      )}
      {!s.loading && q.trim().length >= 2 && !s.items.length && <p className="mt-1 text-xs text-slate-500">No matches.</p>}
    </div>
  )
}

const searchGuardians = (q, signal) => usersApi.list({ role: 'guardian', status: 'active', search: q, page_size: 8 }, { signal }).then((r) => r.users)
const searchStudents = (q, signal) => studentsApi.list({ search: q, page_size: 8 }, { signal }).then((r) => r.students)
const guardianLine = (u) => <><span className="font-medium text-slate-900">{u.full_name ?? `${u.first_name} ${u.last_name}`}</span> <span className="text-xs text-slate-500">@{u.username} · {u.email}</span></>
const studentLine = (s) => <><span className="font-medium text-slate-900">{s.full_name}</span> <span className="text-xs text-slate-500">{s.admission_number}{s.status !== 'active' ? ` · ${s.status}` : ''}</span></>

/**
 * Links an existing guardian account to an existing student in two steps:
 * details (with confirmation that the relationship was verified), then a
 * review before anything is saved. Nothing is matched automatically.
 */
export function LinkGuardianModal({ open, onClose, onDone, student: fixedStudent, guardian: fixedGuardian }) {
  const toast = useToast()
  const [guardian, setGuardian] = useState(fixedGuardian ?? null)
  const [student, setStudent] = useState(fixedStudent ?? null)
  const [f, setF] = useState({ relationship: 'father', relationship_note: '', is_primary: false, verified: false, verification_note: '' })
  const [step, setStep] = useState('details')
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (!open) return
    setGuardian(fixedGuardian ?? null)
    setStudent(fixedStudent ?? null)
    setF({ relationship: 'father', relationship_note: '', is_primary: false, verified: false, verification_note: '' })
    setStep('details')
    setErrors({})
  }, [open, fixedGuardian, fixedStudent])
  const ready = guardian && student && f.verified && f.verification_note.trim() && (f.relationship !== 'other' || f.relationship_note.trim())
  const save = async () => {
    setBusy(true)
    setErrors({})
    try {
      await guardianLinksApi.create({ guardian_user_id: guardian.id, student_id: student.id, relationship: f.relationship, relationship_note: f.relationship_note.trim() || undefined,
        is_primary: f.is_primary, verified: f.verified, verification_note: f.verification_note.trim() })
      toast.success('Guardian linked', `${guardian.full_name ?? guardian.first_name} can now see ${student.full_name}'s records.`)
      onDone()
    } catch (err) {
      setErrors(getFieldErrors(err))
      setStep('details')
      toast.error("Couldn't link the guardian", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal open={open} onClose={() => !busy && onClose()} title={step === 'review' ? 'Review the link' : 'Link a guardian to a student'} icon={UserPlus} size="lg"
      description="Only link accounts after checking the guardian's identity and their relationship to the student. The guardian will see this student's attendance, examinations, results, routine and fees."
      footer={step === 'review' ? (
        <><Button variant="secondary" onClick={() => setStep('details')} disabled={busy}>Back</Button><Button icon={ShieldCheck} loading={busy} onClick={save}>Confirm link</Button></>
      ) : (
        <><Button variant="secondary" onClick={onClose}>Cancel</Button><Button disabled={!ready} onClick={() => setStep('review')}>Review</Button></>
      )}>
      {step === 'review' ? (
        <dl className="space-y-3 text-sm" data-testid="link-review">
          <div><dt className="text-xs text-slate-500">Guardian account</dt><dd>{guardianLine(guardian)}</dd></div>
          <div><dt className="text-xs text-slate-500">Student</dt><dd>{studentLine(student)}</dd></div>
          <div><dt className="text-xs text-slate-500">Relationship</dt><dd className="font-medium">{f.relationship === 'other' ? f.relationship_note : RELATIONSHIP_LABEL[f.relationship]}{f.is_primary ? ' · Primary guardian' : ''}</dd></div>
          <div><dt className="text-xs text-slate-500">How it was verified</dt><dd>{f.verification_note}</dd></div>
          {f.is_primary && <Alert tone="info">If the student already has a primary guardian, this guardian becomes the primary one instead.</Alert>}
        </dl>
      ) : (
        <div className="space-y-4">
          {!fixedGuardian ? <Picker label="Guardian account" value={guardian} onChange={setGuardian} search={searchGuardians} render={guardianLine} placeholder="Name, username or email" testId="guardian" /> : null}
          {errors.guardian_user_id && <p className="text-xs text-rose-600">{errors.guardian_user_id}</p>}
          {!fixedStudent ? <Picker label="Student" value={student} onChange={setStudent} search={searchStudents} render={studentLine} placeholder="Name or admission number" testId="student" /> : null}
          {errors.student_id && <p className="text-xs text-rose-600">{errors.student_id}</p>}
          <div className="grid gap-4 sm:grid-cols-2">
            <Select label="Relationship" value={f.relationship} onChange={(e) => setF({ ...f, relationship: e.target.value })} error={errors.relationship}>
              {RELATIONSHIPS.map((r) => <option key={r} value={r}>{RELATIONSHIP_LABEL[r]}</option>)}
            </Select>
            {f.relationship === 'other' && <Input label="Relationship details" required value={f.relationship_note} onChange={(e) => setF({ ...f, relationship_note: e.target.value })} error={errors.relationship_note} maxLength={60} placeholder="e.g. Grandfather" />}
          </div>
          <Checkbox label="Primary guardian" description="The main contact for this student." checked={f.is_primary} onChange={(e) => setF({ ...f, is_primary: e.target.checked })} />
          <TextArea label="How was the relationship verified?" required rows={2} value={f.verification_note} onChange={(e) => setF({ ...f, verification_note: e.target.value })} error={errors.verification_note} maxLength={300} placeholder="e.g. Birth certificate and guardian's NID checked at the office" />
          <Checkbox label="I verified this guardian's identity and relationship to the student" checked={f.verified} onChange={(e) => setF({ ...f, verified: e.target.checked })} />
          {errors.verified && <p className="text-xs text-rose-600">{errors.verified}</p>}
        </div>
      )}
    </Modal>
  )
}

/** Changes a link's relationship and primary flag. */
export function EditLinkModal({ link, onClose, onDone }) {
  const toast = useToast()
  const [f, setF] = useState({ relationship: link.relationship, relationship_note: link.relationship_note ?? '', is_primary: link.is_primary })
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    try {
      await guardianLinksApi.update(link.id, { relationship: f.relationship, relationship_note: f.relationship_note.trim() || undefined, is_primary: f.is_primary, version: link.version })
      toast.success('Link updated', `${link.guardian.full_name} · ${link.student.full_name}`)
      onDone()
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error("Couldn't update the link", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal open onClose={() => !busy && onClose()} title="Edit relationship" description={`${link.guardian.full_name} · ${link.student.full_name}`}
      footer={<><Button variant="secondary" onClick={onClose} disabled={busy}>Cancel</Button><Button loading={busy} onClick={save}>Save</Button></>}>
      <div className="space-y-4">
        <Select label="Relationship" value={f.relationship} onChange={(e) => setF({ ...f, relationship: e.target.value })} error={errors.relationship}>
          {RELATIONSHIPS.map((r) => <option key={r} value={r}>{RELATIONSHIP_LABEL[r]}</option>)}
        </Select>
        {f.relationship === 'other' && <Input label="Relationship details" required value={f.relationship_note} onChange={(e) => setF({ ...f, relationship_note: e.target.value })} error={errors.relationship_note} maxLength={60} />}
        <Checkbox label="Primary guardian" checked={f.is_primary} onChange={(e) => setF({ ...f, is_primary: e.target.checked })} />
      </div>
    </Modal>
  )
}
