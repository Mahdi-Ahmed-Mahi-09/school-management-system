import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, Award } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { useGuardian } from '../../components/guardian/GuardianPortal'
import { GradeText, PassFailBadge } from '../../components/results/ResultBadges'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Select } from '../../components/ui/Field'
import { formatGpa, formatPct } from '../../lib/results'
import { formatDate } from '../../lib/utils'

/** The child's published results, newest examination first. */
export default function ChildResultsPage() {
  const { child } = useGuardian()
  const [state, setState] = useState({ loading: true, error: null, results: [] })
  const [year, setYear] = useState('')
  useEffect(() => {
    guardianApi.results(child.id).then((results) => setState({ loading: false, error: null, results })).catch((err) => setState({ loading: false, error: getErrorMessage(err), results: [] }))
  }, [child.id])
  const years = [...new Map(state.results.filter((r) => r.examination).map((r) => [r.examination.academic_year.id, r.examination.academic_year])).values()]
  const shown = state.results.filter((r) => !year || r.examination?.academic_year.id === year)

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Results" description="Only results the school has verified and published are shown."
        actions={years.length > 1 && (
          <Select label="Academic year" value={year} onChange={(e) => setYear(e.target.value)} className="sm:w-48">
            <option value="">All years</option>
            {years.map((y) => <option key={y.id} value={y.id}>{y.name}</option>)}
          </Select>
        )} />
      {state.error ? <Card><ErrorState title="Couldn't load results" message={state.error} /></Card> : state.loading ? <Skeleton className="h-48" /> : shown.length === 0 ? (
        <Card><EmptyState icon={Award} title="No published results yet" description="Results appear here once the school publishes them." /></Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2" data-testid="result-list">
          {shown.map((r) => (
            <Card key={r.id} className="flex flex-col p-5" data-testid="result-card">
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <p className="font-semibold text-slate-900">{r.examination?.name}</p>
                  <p className="text-xs text-slate-500">{r.examination?.academic_year.name} · {r.class.name} – {r.section.name} · Published {formatDate(r.published_at)}</p>
                </div>
                <PassFailBadge passed={r.passed} />
              </div>
              <dl className="mt-4 grid grid-cols-4 gap-3 text-center">
                <div><dt className="text-xs text-slate-500">Grade</dt><dd><GradeText grade={r.overall_grade} className="text-2xl" /></dd></div>
                <div><dt className="text-xs text-slate-500">GPA</dt><dd className="text-2xl font-semibold tabular-nums" data-testid="result-gpa">{formatGpa(r.gpa)}</dd></div>
                <div><dt className="text-xs text-slate-500">Marks</dt><dd className="text-lg font-semibold tabular-nums">{formatPct(r.percentage)}</dd></div>
                <div><dt className="text-xs text-slate-500">Position</dt><dd className="text-lg font-semibold tabular-nums">{r.class_position ?? '—'}</dd></div>
              </dl>
              {r.failed_subjects > 0 && <p className="mt-3 text-xs text-rose-700">Failed in {r.failed_subjects} subject{r.failed_subjects === 1 ? '' : 's'} — the overall GPA is 0.00 (grade F) by the grading rules.</p>}
              <Link to={`/guardian/results/${r.id}`} className="mt-4 inline-flex items-center gap-1 self-start text-sm font-medium text-brand-700 hover:underline">Subject-wise marks and report card <ArrowRight className="size-3.5" aria-hidden="true" /></Link>
            </Card>
          ))}
        </div>
      )}
    </div>
  )
}
