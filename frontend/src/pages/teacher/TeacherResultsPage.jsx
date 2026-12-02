import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, Award } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { Badge, Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { formatDate } from '../../lib/utils'

/** Published results in the teacher's sections: whole results as class teacher, own subjects as subject teacher. */
export default function TeacherResultsPage() {
  const [state, setState] = useState({ loading: true, error: null, list: [] })
  useEffect(() => {
    teacherApi.results().then((list) => setState({ loading: false, error: null, list })).catch((err) => setState({ loading: false, error: getErrorMessage(err), list: [] }))
  }, [])
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Results" description="Results the school has published for your sections. Grades and GPA are calculated by the school's result processing; nothing is changed here." />
      {state.error ? <Card><ErrorState title="Couldn't load results" message={state.error} /></Card> : state.loading ? <Skeleton className="h-48" /> : state.list.length === 0 ? (
        <Card><EmptyState icon={Award} title="No published results yet" description="Results appear here once the school publishes them." /></Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2" data-testid="result-summaries">
          {state.list.map((r) => (
            <Link key={`${r.examination.id}-${r.section.id}`} to={`/teacher/results/${r.examination.id}/${r.section.id}`}
              className="group flex flex-col rounded-xl border border-slate-200/80 bg-white p-5 shadow-card transition hover:border-slate-300 hover:shadow-md" data-testid="result-summary">
              <span className="flex items-start justify-between gap-2">
                <span className="min-w-0">
                  <span className="block font-semibold text-slate-900">{r.examination.name}</span>
                  <span className="text-xs text-slate-500">{r.class.name} – {r.section.name} · {r.examination.academic_year.name} · Published {formatDate(r.published_at)}</span>
                </span>
                <Badge className={r.scope === 'class' ? 'bg-violet-50 text-violet-700 ring-violet-600/15' : 'bg-brand-50 text-brand-700 ring-brand-600/15'}>
                  {r.scope === 'class' ? 'Whole class' : r.subjects.map((s) => s.name).join(', ')}
                </Badge>
              </span>
              <dl className="mt-4 grid grid-cols-3 gap-3 text-center">
                <div><dt className="text-xs text-slate-500">Students</dt><dd className="text-xl font-semibold tabular-nums">{r.students}</dd></div>
                <div><dt className="text-xs text-slate-500">Passed</dt><dd className="text-xl font-semibold text-emerald-700 tabular-nums" data-testid="summary-passed">{r.passed}</dd></div>
                <div><dt className="text-xs text-slate-500">Failed</dt><dd className="text-xl font-semibold text-rose-700 tabular-nums" data-testid="summary-failed">{r.failed}</dd></div>
              </dl>
              <span className="mt-4 inline-flex items-center gap-1 self-start text-sm font-medium text-brand-700">Student results <ArrowRight className="size-3.5" aria-hidden="true" /></span>
            </Link>
          ))}
        </div>
      )}
    </div>
  )
}
