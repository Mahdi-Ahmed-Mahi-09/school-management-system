import { useCallback, useEffect, useState } from 'react'
import { Link, Outlet, useMatch, useOutletContext } from 'react-router-dom'
import { CalendarRange, KeyRound, UserRoundX } from 'lucide-react'
import { getErrorCode, getErrorMessage } from '../../api/client'
import { enrollmentLine } from '../../lib/guardian'
import { studentApi } from '../../api/services'
import { ChildAvatar } from '../guardian/GuardianPortal'
import { PortalProvider, studentPortal } from '../portal/PortalContext'
import { buttonClasses } from '../ui/buttonStyles'
import { Card, EmptyState, ErrorState, Skeleton } from '../ui/Display'

/** The academic year the student is enrolled in, as a small pill. */
export function YearPill({ enrollment }) {
  if (!enrollment) return null
  return (
    <span className="inline-flex shrink-0 items-center gap-1.5 self-start rounded-full bg-brand-50 px-2.5 py-1 text-xs font-medium text-brand-700 ring-1 ring-brand-600/10 sm:self-center" data-testid="current-year">
      <CalendarRange className="size-3.5" aria-hidden="true" />
      {enrollment.academic_year.name}{enrollment.is_current_year ? '' : ' (latest)'}
    </span>
  )
}

/**
 * Layout of the student portal. Loads the signed-in student's own record
 * (resolved by the server from the account, never from the browser) and
 * gives pages `{ me, account, reload }` through the outlet context. The
 * shared record pages read through the portal context.
 */
export default function StudentPortal() {
  const [state, setState] = useState({ loading: true, error: null, code: null, account: null })
  const onDashboard = useMatch({ path: '/student', end: true })
  const load = useCallback(() => {
    studentApi.account()
      .then((account) => setState({ loading: false, error: null, code: null, account }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), code: getErrorCode(err), account: null }))
  }, [])
  useEffect(load, [load])

  if (state.code === 'STUDENT_RECORD_NOT_LINKED' || state.code === 'STUDENT_RECORD_INACTIVE') {
    return (
      <Card>
        <EmptyState icon={UserRoundX} title={state.code === 'STUDENT_RECORD_INACTIVE' ? 'Your student record is inactive' : 'Your account isn\'t linked to a student record yet'}
          description="The school office links student accounts to student records after checking them. Please contact the school office."
          action={<Link to="/profile?tab=security" className={buttonClasses('secondary')}><KeyRound className="size-4" aria-hidden="true" /> Change password</Link>} />
      </Card>
    )
  }
  if (state.error) return <Card><ErrorState title="Couldn't load your student record" message={state.error} onRetry={load} /></Card>
  if (state.loading) return <div className="space-y-4"><Skeleton className="h-16" /><Skeleton className="h-64" /></div>
  const me = state.account.student
  return (
    <PortalProvider value={studentPortal}>
      <div className="space-y-6">
        {!onDashboard && (
          <Card className="px-4 py-3 sm:px-5 print:hidden" data-testid="student-strip">
            <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex min-w-0 items-center gap-3">
                <ChildAvatar child={me} size="sm" />
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold text-slate-900">{me.full_name}</p>
                  <p className="truncate text-xs text-slate-500">{me.admission_number} · {enrollmentLine(me.enrollment)}</p>
                </div>
              </div>
              <YearPill enrollment={me.enrollment} />
            </div>
          </Card>
        )}
        <Outlet context={{ me, account: state.account, reload: load }} />
      </div>
    </PortalProvider>
  )
}

/** The student portal context: `{ me, account, reload }`. */
export const useStudent = () => useOutletContext()
