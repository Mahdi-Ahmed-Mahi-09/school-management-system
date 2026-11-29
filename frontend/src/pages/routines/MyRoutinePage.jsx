import { useEffect, useState } from 'react'
import { CalendarClock, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { routinesApi } from '../../api/services'
import { PrintHeading, PrintPageStyle } from '../../components/routines/PrintParts'
import { TeacherScheduleView } from '../../components/routines/TeacherScheduleView'
import { EntryCard } from '../../components/routines/WeeklyTimetable'
import { Button } from '../../components/ui/Button'
import { Alert, Card, CardHeader, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { DAYS } from '../../lib/routines'

/** The signed-in teacher's own teaching schedule (published routines only, read-only). */
export default function MyRoutinePage() {
  const [state, setState] = useState({ loading: true, error: null, data: null })
  const [reloadKey, setReloadKey] = useState(0)
  const [today] = useState(() => new Date().getDay())
  useEffect(() => {
    routinesApi
      .mine()
      .then((data) => setState({ loading: false, error: null, data }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), data: null }))
  }, [reloadKey])

  const data = state.data
  const todays = (data?.items ?? []).filter((i) => i.day_of_week === today && i.entry_type === 'class')
  return (
    <div className="space-y-6 animate-fade-in">
      <PrintPageStyle />
      <div className="print:hidden">
        <PageHeader
          title="My routine"
          description={data?.academic_year ? `Your periods in published class routines of ${data.academic_year.name}.` : 'Your periods in published class routines.'}
          actions={data?.items.length > 0 && <Button variant="secondary" icon={Printer} onClick={() => window.print()}>Print</Button>}
        />
      </div>
      {state.error ? (
        <Card>
          <ErrorState title="Couldn't load your routine" message={state.error} onRetry={() => setReloadKey((k) => k + 1)} />
        </Card>
      ) : state.loading ? (
        <Skeleton className="h-72" />
      ) : (
        <>
          {data.note && (
            <Alert tone="info" icon={CalendarClock} className="print:hidden">
              {data.note}
            </Alert>
          )}
          {data.teacher && data.items.length > 0 && (
            <>
              <div className="hidden print:block">
                <PrintHeading title={`${data.teacher.full_name} — teaching schedule`} lines={[`Academic year ${data.academic_year?.name ?? ''}`]} />
              </div>
              <Card className="print:hidden">
                <CardHeader title={`Today · ${DAYS[today]}`} description={todays.length ? `${todays.length} period${todays.length === 1 ? '' : 's'} today.` : 'No periods today.'} />
                {todays.length > 0 && (
                  <div className="grid gap-2 px-5 pb-5 sm:grid-cols-2 sm:px-6 lg:grid-cols-4" data-testid="today-periods">
                    {todays.map((i) => (
                      <EntryCard key={i.id} e={i} mode="teacher" />
                    ))}
                  </div>
                )}
              </Card>
            </>
          )}
          {data.teacher && <TeacherScheduleView items={data.items} today={today} showStatus={false} emptyTitle="No periods yet" emptyDescription="Periods appear here once a routine that includes you is published." />}
        </>
      )}
    </div>
  )
}
