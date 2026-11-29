import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { routinesApi } from '../../api/services'
import { PrintHeading, PrintPageStyle } from '../../components/routines/PrintParts'
import { WeeklyTimetable } from '../../components/routines/WeeklyTimetable'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, ErrorState, Skeleton } from '../../components/ui/Display'
import { DAYS, routineTitle } from '../../lib/routines'
import { formatDate } from '../../lib/utils'

export default function RoutinePrintPage() {
  const { id } = useParams()
  const [state, setState] = useState({ loading: true, error: null, routine: null })
  const [printedAt] = useState(() => new Date().toISOString())

  useEffect(() => {
    routinesApi
      .get(id)
      .then((routine) => setState({ loading: false, error: null, routine }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), routine: null }))
  }, [id])

  const r = state.routine
  if (state.error) {
    return (
      <Card>
        <ErrorState title="Couldn't load the routine" message={state.error} />
      </Card>
    )
  }
  if (state.loading) return <Skeleton className="h-96" />

  const teachers = new Map()
  for (const e of r.entries) if (e.teacher && e.subject) teachers.set(`${e.subject.id}`, { subject: e.subject.name, teacher: e.teacher.full_name })

  return (
    <div className="space-y-6">
      <PrintPageStyle />
      <div className="flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Link to={`/routines/${r.id}`} className={buttonClasses('ghost')}>
          <ArrowLeft className="size-4" aria-hidden="true" />
          Back to the routine
        </Link>
        <Button icon={Printer} onClick={() => window.print()}>
          Print
        </Button>
      </div>
      {r.status !== 'published' && (
        <Alert tone="warning" className="print:hidden">
          This routine is {r.status}. The printout is marked “{r.status}”.
        </Alert>
      )}
      <Card className="space-y-5 p-6 print:border-0 print:p-0 print:shadow-none" data-testid="routine-print">
        <PrintHeading
          title={routineTitle(r)}
          status={r.status}
          lines={[
            `${r.class.name} – Section ${r.section.name}${r.section.room_number ? ` · Room ${r.section.room_number}` : ''}`,
            `Academic year ${r.academic_year.name}`,
            `Working days: ${r.working_days.map((d) => DAYS[d]).join(', ')}`,
          ]}
        />
        <WeeklyTimetable days={r.working_days} entries={r.entries} emptyText="No periods" />
        {teachers.size > 0 && (
          <section className="break-inside-avoid">
            <h2 className="mb-2 text-sm font-semibold text-slate-900">Subject teachers</h2>
            <dl className="grid grid-cols-2 gap-x-6 gap-y-1 text-[13px] sm:grid-cols-3 print:grid-cols-3">
              {[...teachers.values()].map((t) => (
                <div key={t.subject} className="flex justify-between gap-2 border-b border-dotted border-slate-200 py-0.5">
                  <dt className="text-slate-600">{t.subject}</dt>
                  <dd className="font-medium text-slate-900">{t.teacher}</dd>
                </div>
              ))}
            </dl>
          </section>
        )}
        <p className="text-xs text-slate-400">
          {r.published_at ? `Published ${formatDate(r.published_at)}. ` : ''}Printed {formatDate(printedAt)}.
        </p>
      </Card>
    </div>
  )
}
