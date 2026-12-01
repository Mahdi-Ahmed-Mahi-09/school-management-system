import { useEffect, useState } from 'react'
import { Table2 } from 'lucide-react'
import { getErrorCode, getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { useGuardian } from '../../components/guardian/GuardianPortal'
import { DayAgenda, WeeklyTimetable } from '../../components/routines/WeeklyTimetable'
import { Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { DAYS } from '../../lib/routines'
import { formatDate } from '../../lib/utils'

/** The child's published weekly class routine. */
export default function ChildRoutinePage() {
  const { child } = useGuardian()
  const [state, setState] = useState({ loading: true, error: null, none: false, r: null })
  useEffect(() => {
    guardianApi.routine(child.id)
      .then((r) => setState({ loading: false, error: null, none: false, r }))
      .catch((err) => setState({ loading: false, error: getErrorCode(err) === 'NO_ROUTINE' ? null : getErrorMessage(err), none: getErrorCode(err) === 'NO_ROUTINE', r: null }))
  }, [child.id])
  const r = state.r
  // Guardian rows have no ids; give them stable ones (and a colour key per subject).
  const entries = r?.periods.map((p, i) => ({ ...p, id: `${p.day_of_week}-${p.start_time}-${i}`, subject: p.subject && { ...p.subject, id: p.subject.code } })) ?? []
  const todayPeriods = entries.filter((e) => e.day_of_week === r?.today)

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Class routine" description={r ? `${r.class.name} · Section ${r.section}${r.room_number ? ` · Room ${r.room_number}` : ''} · ${r.academic_year.name}` : 'The weekly timetable published by the school.'} />
      {state.error ? <Card><ErrorState title="Couldn't load the routine" message={state.error} /></Card> : state.loading ? <Skeleton className="h-80" /> : state.none ? (
        <Card><EmptyState icon={Table2} title="No class routine published yet" description="The routine appears here once the school publishes it." /></Card>
      ) : (
        <>
          <Card>
            <CardHeader title={`Today · ${DAYS[r.today]}`} description={r.working_days.includes(r.today) ? `${todayPeriods.filter((e) => e.entry_type !== 'break').length} classes` : 'Not a school day'} />
            {todayPeriods.length > 0 && <div className="p-4 sm:p-5"><DayAgenda days={[r.today]} entries={todayPeriods} today={r.today} /></div>}
          </Card>
          <Card data-testid="weekly-routine">
            <CardHeader title="Weekly timetable" description={r.published_at ? `Published ${formatDate(r.published_at)}` : undefined} />
            <div className="hidden md:block"><WeeklyTimetable days={r.working_days} entries={entries} today={r.today} emptyText="No periods" /></div>
            <div className="p-4 md:hidden"><DayAgenda days={r.working_days} entries={entries} today={r.today} /></div>
          </Card>
        </>
      )}
    </div>
  )
}
