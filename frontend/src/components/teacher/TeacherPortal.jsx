import { useCallback, useEffect, useState } from 'react'
import { Link, Outlet, useMatch, useOutletContext } from 'react-router-dom'
import { BriefcaseBusiness, KeyRound, UserRoundX } from 'lucide-react'
import { getErrorCode, getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { buttonClasses } from '../ui/buttonStyles'
import { Card, EmptyState, ErrorState, Skeleton } from '../ui/Display'
import { PersonAvatar } from '../ui/PersonAvatar'

/**
 * Layout of the teacher portal's own pages. Loads the signed-in teacher's
 * record (resolved by the server from the account, never from the browser)
 * and gives pages `{ me, account, reload }` through the outlet context.
 */
export default function TeacherPortal() {
  const [state, setState] = useState({ loading: true, error: null, code: null, account: null })
  const onDashboard = useMatch({ path: '/teacher', end: true })
  const load = useCallback(() => {
    teacherApi.account()
      .then((account) => setState({ loading: false, error: null, code: null, account }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), code: getErrorCode(err), account: null }))
  }, [])
  useEffect(load, [load])

  if (state.code === 'TEACHER_RECORD_NOT_LINKED' || state.code === 'TEACHER_RECORD_INACTIVE') {
    return (
      <Card>
        <EmptyState icon={UserRoundX} title={state.code === 'TEACHER_RECORD_INACTIVE' ? 'Your teacher record is inactive' : 'Your account isn\'t linked to a teacher record yet'}
          description="An administrator links teacher accounts to teacher records. Please contact the school administration."
          action={<Link to="/profile?tab=security" className={buttonClasses('secondary')}><KeyRound className="size-4" aria-hidden="true" /> Change password</Link>} />
      </Card>
    )
  }
  if (state.error) return <Card><ErrorState title="Couldn't load your teacher record" message={state.error} onRetry={load} /></Card>
  if (state.loading) return <div className="space-y-4"><Skeleton className="h-16" /><Skeleton className="h-64" /></div>
  const me = state.account.teacher
  return (
    <div className="space-y-6">
      {!onDashboard && (
        <Card className="px-4 py-3 sm:px-5 print:hidden" data-testid="teacher-strip">
          <div className="flex min-w-0 items-center gap-3">
            <PersonAvatar person={me} size="sm" />
            <div className="min-w-0">
              <p className="truncate text-sm font-semibold text-slate-900">{me.full_name}</p>
              <p className="flex items-center gap-1 truncate text-xs text-slate-500"><BriefcaseBusiness className="size-3" aria-hidden="true" />{me.designation} · {me.employee_id}</p>
            </div>
          </div>
        </Card>
      )}
      <Outlet context={{ me, account: state.account, reload: load }} />
    </div>
  )
}

/** The teacher portal context: `{ me, account, reload }`. */
export const useTeacher = () => useOutletContext()
