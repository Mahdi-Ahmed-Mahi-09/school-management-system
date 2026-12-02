import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { KeyRound, Link2, ShieldCheck, Unlink, UserRoundX } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { studentAccountsApi, studentsApi, usersApi } from '../../api/services'
import { useAuth } from '../../hooks/useAuth'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate, formatRelative } from '../../lib/utils'
import { ReasonDialog } from '../finance/FinanceParts'
import { Picker } from '../guardian/GuardianLinkModals'
import { Button } from '../ui/Button'
import { Alert, Card, CardHeader, EmptyState, ErrorState, Skeleton, StatusBadge } from '../ui/Display'
import { Checkbox } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { TextArea } from '../ui/Sections'
import { useToast } from '../ui/Toast'

const searchAccounts = (q, signal) => usersApi.list({ role: 'student', status: 'active', search: q, page_size: 8 }, { signal }).then((r) => r.users)
const searchStudents = (q, signal) => studentsApi.list({ search: q, status: 'active', page_size: 8 }, { signal }).then((r) => r.students)
const accountLine = (u) => <><span className="font-medium text-slate-900">{u.full_name ?? `${u.first_name} ${u.last_name}`}</span> <span className="text-xs text-slate-500">@{u.username} · {u.email}</span></>
const studentLine = (s) => <><span className="font-medium text-slate-900">{s.full_name}</span> <span className="text-xs text-slate-500">{s.admission_number}</span></>

/**
 * Links a student account to a student record: pick the account (or the
 * record), confirm it was verified and how, review, then save. Nothing is
 * matched automatically by name, email or phone.
 */
function LinkAccountModal({ open, onClose, onDone, student: fixedStudent, account: fixedAccount }) {
  const toast = useToast()
  const [account, setAccount] = useState(fixedAccount ?? null)
  const [student, setStudent] = useState(fixedStudent ?? null)
  const [f, setF] = useState({ verified: false, verification_note: '' })
  const [step, setStep] = useState('details')
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (!open) return
    setAccount(fixedAccount ?? null)
    setStudent(fixedStudent ?? null)
    setF({ verified: false, verification_note: '' })
    setStep('details')
    setErrors({})
  }, [open, fixedAccount, fixedStudent])
  const ready = account && student && f.verified && f.verification_note.trim()
  const save = async () => {
    setBusy(true)
    setErrors({})
    try {
      await studentAccountsApi.link(student.id, { user_id: account.id, verified: true, verification_note: f.verification_note.trim() })
      toast.success('Account linked', `@${account.username} can now open ${student.full_name}'s student portal.`)
      onDone()
    } catch (err) {
      setErrors(getFieldErrors(err))
      setStep('details')
      toast.error("Couldn't link the account", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal open={open} onClose={() => !busy && onClose()} title={step === 'review' ? 'Review the link' : 'Link a student account'} icon={Link2} size="lg"
      description="Only link an account after checking that it belongs to this student. The account will see this student's own records in the student portal."
      footer={step === 'review' ? (
        <><Button variant="secondary" onClick={() => setStep('details')} disabled={busy}>Back</Button><Button icon={ShieldCheck} loading={busy} onClick={save}>Confirm link</Button></>
      ) : (
        <><Button variant="secondary" onClick={onClose}>Cancel</Button><Button disabled={!ready} onClick={() => setStep('review')}>Review</Button></>
      )}>
      {step === 'review' ? (
        <dl className="space-y-3 text-sm" data-testid="account-link-review">
          <div><dt className="text-xs text-slate-500">Student account</dt><dd>{accountLine(account)}</dd></div>
          <div><dt className="text-xs text-slate-500">Student record</dt><dd>{studentLine(student)}</dd></div>
          <div><dt className="text-xs text-slate-500">Verified</dt><dd className="text-slate-800">{f.verification_note}</dd></div>
        </dl>
      ) : (
        <div className="space-y-5">
          {fixedStudent ? (
            <Picker label="Student account" value={account} onChange={setAccount} search={searchAccounts} render={accountLine} placeholder="Search active student accounts by name, username or email" testId="account-picker" />
          ) : (
            <Picker label="Student record" value={student} onChange={setStudent} search={searchStudents} render={studentLine} placeholder="Search students by name or student ID" testId="record-picker" />
          )}
          {errors.user_id && <p className="text-sm text-rose-600" role="alert">{errors.user_id}</p>}
          <Checkbox label="I verified that this account belongs to this student" description="For example by checking the admission records or the student's ID card at the office."
            checked={f.verified} onChange={(e) => setF({ ...f, verified: e.target.checked })} data-testid="account-verified" />
          <TextArea label="How it was verified" required rows={2} value={f.verification_note} error={errors.verification_note}
            onChange={(e) => setF({ ...f, verification_note: e.target.value })} placeholder="e.g. Student ID card checked at the office" data-testid="account-verification-note" />
        </div>
      )}
    </Modal>
  )
}

/** A student record's portal account (on the student's page) or an account's student record (on the user's page). */
export function StudentAccountCard({ student, user }) {
  const { can } = useAuth()
  const toast = useToast()
  const manage = can(PERMISSIONS.STUDENT_ACCOUNTS_MANAGE)
  const [state, setState] = useState({ loading: true, error: null, link: null })
  const [linking, setLinking] = useState(false)
  const [unlinking, setUnlinking] = useState(false)
  const studentId = student?.id
  const userId = user?.id
  const load = useCallback(() => {
    const req = studentId ? studentAccountsApi.get(studentId) : studentAccountsApi.forUser(userId)
    req.then((link) => setState({ loading: false, error: null, link })).catch((err) => setState({ loading: false, error: getErrorMessage(err), link: null }))
  }, [studentId, userId])
  useEffect(load, [load])
  const l = state.link
  const linked = Boolean(l?.account)
  const studentRef = student ?? l?.student

  return (
    <Card data-testid="student-account-card">
      <CardHeader title={student ? 'Student portal account' : 'Student record'}
        description={student ? 'The sign-in account that opens this student\'s portal.' : 'The student record this account opens in the student portal.'}
        action={manage && !linked && <Button size="sm" variant="secondary" icon={Link2} onClick={() => setLinking(true)}>{student ? 'Link account' : 'Link record'}</Button>} />
      {state.error ? <ErrorState title="Couldn't load the link" message={state.error} onRetry={load} /> : state.loading ? <div className="p-6"><Skeleton className="h-12" /></div> : !linked ? (
        <EmptyState icon={UserRoundX} title={student ? 'No portal account linked' : 'Not linked to a student record'} className="py-8"
          description={student ? 'Create a user with the student role, then link it here after checking it belongs to this student.' : 'Link this account to its student record after checking it.'} />
      ) : (
        <div className="space-y-3 px-5 py-4 text-sm sm:px-6" data-testid="student-account-linked">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <span className="min-w-0">
              {student ? (
                <Link to={`/users/${l.account.id}`} className="font-medium text-slate-900 hover:underline">{l.account.full_name}</Link>
              ) : (
                <Link to={`/students/${l.student.id}`} className="font-medium text-slate-900 hover:underline">{l.student.full_name}</Link>
              )}
              <span className="ml-2 text-xs text-slate-500">{student ? `@${l.account.username} · ${l.account.email}` : l.student.admission_number}</span>
            </span>
            <span className="flex items-center gap-2">
              <StatusBadge status={student ? l.account.status : l.student.status} />
              {manage && <Button size="sm" variant="ghost" icon={Unlink} onClick={() => setUnlinking(true)}>Remove link</Button>}
            </span>
          </div>
          <p className="text-xs text-slate-500">
            Linked {formatDate(l.linked_at)}{l.linked_by ? ` by ${l.linked_by.name}` : ''} · Verified: {l.verification_note}
            {student && <> · <KeyRound className="inline size-3" aria-hidden="true" /> Last sign-in {formatRelative(l.account.last_login_at).toLowerCase()}</>}
          </p>
          {student && l.account.status !== 'active' && <Alert tone="warning">This account is inactive, so it can't sign in to the portal.</Alert>}
        </div>
      )}
      {manage && (
        <LinkAccountModal open={linking} onClose={() => setLinking(false)} onDone={() => { setLinking(false); load() }}
          student={student} account={student ? null : user} />
      )}
      <ReasonDialog open={unlinking} onClose={() => setUnlinking(false)} title="Remove this account link?" confirmLabel="Remove link"
        description={linked ? `@${l.account.username} will immediately stop seeing ${studentRef?.full_name}'s records. The change is kept in the activity log; the account can be linked again after verification.` : ''}
        onConfirm={async (reason) => {
          await studentAccountsApi.unlink(studentRef.id, reason)
          toast.success('Link removed', `@${l.account.username} · ${studentRef.full_name}`)
          setUnlinking(false)
          load()
        }} />
    </Card>
  )
}
