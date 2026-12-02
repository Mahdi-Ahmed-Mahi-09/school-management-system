import { useEffect, useState } from 'react'
import { CalendarClock, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { PrintHeading, PrintPageStyle } from '../../components/routines/PrintParts'
import { DayAgenda, WeeklyTimetable } from '../../components/routines/WeeklyTimetable'
import { Button } from '../../components/ui/Button'
import { Alert, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { DAYS, scheduleDays } from '../../lib/routines'

/**
 * The teacher's published weekly teaching schedule (Feature 13), with the
 * break periods of the sections they teach. Read-only.
 */
export default function TeacherRoutinePage() {
  const [state, setState] = useState({ loading: true, error: null, r: null })
  const [today] = useState(() => new Date().getDay())
  useEffect(() => {
    teacherApi.routine().then((r) => setState({ loading: false, error: null, r })).catch((err) => setState({ loading: false, error: getErrorMessage(err), r: null }))
  }, [])
  if (state.error) return <Card><ErrorState title="Couldn't load your routine" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const r = state.r
  const classes = r.items.filter((i) => i.entry_type === 'class')
  const days = scheduleDays(classes)
  const todays = r.items.filter((i) => i.day_of_week === today)
  return (
    <div className="space-y-6 animate-fade-in">
      <PrintPageStyle />
      <div className="print:hidden">
        <PageHeader title="Class routine" description={r.academic_year ? `Your periods in the published class routines of ${r.academic_year.name}, with each section's breaks.` : 'Your periods in published class routines.'}
          actions={classes.length > 0 && <Button variant="secondary" icon={Printer} onClick={() => window.print()}>Print</Button>} />
      </div>
      <div className="hidden print:block">
        <PrintHeading title={`${r.teacher?.full_name ?? ''} — teaching schedule`} lines={[`Academic year ${r.academic_year?.name ?? ''}`]} />
      </div>
      {r.note && <Alert tone="info">{r.note}</Alert>}
      {classes.length === 0 ? (
        <Card><EmptyState icon={CalendarClock} title="No periods in published routines" description="Your periods appear here once the school publishes the class routines you teach in." /></Card>
      ) : (
        <>
          <Card className="print:hidden">
            <CardHeader title={`Today · ${DAYS[today]}`} description={`${todays.filter((i) => i.entry_type === 'class').length} classes`} />
            {todays.length > 0 ? <div className="p-4 sm:p-5"><DayAgenda days={[today]} entries={todays} mode="teacher" today={today} /></div>
              : <p className="px-5 pb-5 text-sm text-slate-500 sm:px-6">No classes today.</p>}
          </Card>
          <Card data-testid="teacher-weekly-routine" className="print:border-0 print:shadow-none">
            <CardHeader title="Weekly timetable" description={`${classes.length} class period${classes.length === 1 ? '' : 's'} a week`} />
            <div className="hidden p-4 md:block"><WeeklyTimetable days={days} entries={r.items} mode="teacher" today={today} emptyText="—" /></div>
            <div className="p-4 md:hidden"><DayAgenda days={days} entries={r.items} mode="teacher" today={today} /></div>
          </Card>
        </>
      )}
    </div>
  )
}
