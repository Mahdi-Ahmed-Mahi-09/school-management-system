import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { CalendarClock, Info } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { ExamStatusBadge } from '../../components/examinations/ExamStatusBadge'
import { TimetableTable } from '../../components/examinations/TimetableView'
import { useGuardian } from '../../components/guardian/GuardianPortal'
import { Alert, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { cn, formatDate } from '../../lib/utils'

/** The child's examinations and the timetable of their class. */
export default function ChildExamsPage() {
  const { child } = useGuardian()
  const [params, setParams] = useSearchParams()
  const [list, setList] = useState({ loading: true, error: null, exams: [] })
  const [tt, setTt] = useState({ loading: false, error: null, t: null })
  useEffect(() => {
    guardianApi.examinations(child.id, { page_size: 50 })
      .then(({ exams }) => setList({ loading: false, error: null, exams }))
      .catch((err) => setList({ loading: false, error: getErrorMessage(err), exams: [] }))
  }, [child.id])
  const [today] = useState(() => new Date().toLocaleDateString('en-CA'))
  const upcoming = list.exams.filter((x) => x.end_date >= today && x.status !== 'cancelled')
  const selected = params.get('exam') || upcoming[upcoming.length - 1]?.id || list.exams[0]?.id
  useEffect(() => {
    if (!selected) return
    setTt({ loading: true, error: null, t: null })
    guardianApi.timetable(child.id, selected).then((t) => setTt({ loading: false, error: null, t })).catch((err) => setTt({ loading: false, error: getErrorMessage(err), t: null }))
  }, [child.id, selected])
  const pick = (id) => setParams((p) => { const n = new URLSearchParams(p); n.set('exam', id); return n }, { replace: true })

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Examination schedule" description="Examinations published by the school for your child's class." />
      {list.error ? <Card><ErrorState title="Couldn't load examinations" message={list.error} /></Card> : list.loading ? <Skeleton className="h-64" /> : list.exams.length === 0 ? (
        <Card><EmptyState icon={CalendarClock} title="No examinations published yet" /></Card>
      ) : (
        <div className="grid gap-6 lg:grid-cols-3">
          <Card className="min-w-0">
            <CardHeader title="Examinations" />
            <ul className="divide-y divide-slate-100" data-testid="exam-list">
              {list.exams.map((x) => (
                <li key={x.id}>
                  <button type="button" onClick={() => pick(x.id)} aria-current={x.id === selected}
                    className={cn('flex w-full flex-col gap-1 px-5 py-3 text-left text-sm hover:bg-slate-50', x.id === selected && 'bg-brand-50/60')}>
                    <span className="flex items-center justify-between gap-2"><span className="font-medium text-slate-900">{x.name}</span><ExamStatusBadge status={x.status} /></span>
                    <span className="text-xs text-slate-500">{x.exam_type?.name} · {formatDate(x.start_date)} – {formatDate(x.end_date)}</span>
                    {x.end_date >= today && x.status === 'published' && <span className="text-xs font-medium text-sky-700">Upcoming</span>}
                  </button>
                </li>
              ))}
            </ul>
          </Card>
          <Card className="min-w-0 lg:col-span-2">
            {tt.error ? <ErrorState title="Couldn't load the timetable" message={tt.error} /> : tt.loading || !tt.t ? <div className="p-6"><Skeleton className="h-48" /></div> : (
              <div data-testid="exam-timetable">
                <CardHeader title={tt.t.examination.name} description={`${tt.t.class.name} · ${tt.t.examination.academic_year.name} · ${formatDate(tt.t.examination.start_date)} – ${formatDate(tt.t.examination.end_date)}`} />
                {tt.t.examination.status === 'cancelled' && <Alert tone="danger" className="m-5">This examination was cancelled{tt.t.examination.cancel_reason ? `: ${tt.t.examination.cancel_reason}` : '.'}</Alert>}
                {tt.t.examination.instructions && <Alert tone="info" icon={Info} className="m-5" title="Instructions">{tt.t.examination.instructions}</Alert>}
                <TimetableTable schedules={tt.t.papers.map((p, i) => ({ ...p, id: `${p.exam_date}-${i}` }))} />
              </div>
            )}
          </Card>
        </div>
      )}
    </div>
  )
}
