import { Fragment, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, ChevronDown, ChevronRight, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { GradeText, PassFailBadge } from '../../components/results/ResultBadges'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Card, CardHeader, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { formatGpa, formatMarks, formatPct } from '../../lib/results'
import { cn, formatDate } from '../../lib/utils'
import { SubjectRows } from '../../components/teacher/SubjectRows'

/** One examination's published results in one of the teacher's sections. */
export default function TeacherSectionResultsPage() {
  const { examId, sectionId } = useParams()
  const [state, setState] = useState({ loading: true, error: null, r: null })
  const [open, setOpen] = useState(null)
  useEffect(() => {
    teacherApi.sectionResults(examId, sectionId).then((r) => setState({ loading: false, error: null, r })).catch((err) => setState({ loading: false, error: getErrorMessage(err), r: null }))
  }, [examId, sectionId])
  if (state.error) return <Card><ErrorState title="Results not available" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const r = state.r
  const whole = r.scope === 'class'
  const subjects = whole ? [] : r.subjects
  return (
    <div className="space-y-6 animate-fade-in">
      <div className="flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Link to="/teacher/results" className={buttonClasses('ghost', 'sm')}><ArrowLeft className="size-4" aria-hidden="true" /> Results</Link>
        <Button variant="secondary" icon={Printer} onClick={() => window.print()}>Print</Button>
      </div>
      <PageHeader title={`${r.examination.name} · ${r.class.name} – ${r.section.name}`}
        description={`${r.examination.academic_year.name} · Published ${formatDate(r.published_at)} · ${whole ? 'Whole results (class teacher)' : `Your subjects: ${r.subjects.map((s) => s.name).join(', ')}`}`} />
      <dl className="grid grid-cols-3 gap-3 sm:max-w-md">
        {[['Students', r.students, ''], ['Passed', r.passed, 'text-emerald-700'], ['Failed', r.failed, 'text-rose-700']].map(([k, v, tone]) => (
          <div key={k} className="rounded-lg bg-slate-50 px-4 py-3 ring-1 ring-slate-200/70"><dt className="text-xs text-slate-500">{k}</dt><dd className={cn('text-xl font-semibold tabular-nums', tone)}>{v}</dd></div>
        ))}
      </dl>
      <Card>
        <CardHeader title="Students" description={whole ? 'Overall result from the school\'s result processing (one failed subject makes the GPA 0.00, grade F).' : 'Marks and grades in the subjects you teach.'} />
        <div className="relative overflow-x-auto">
          <table className="min-w-full text-sm" data-testid="section-results">
            <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-2.5 sm:pl-6">Roll</th><th className="px-4 py-2.5">Student</th>
                {whole ? (<><th className="px-4 py-2.5 text-right">Marks</th><th className="px-4 py-2.5 text-right">%</th><th className="px-4 py-2.5 text-right">GPA</th><th className="px-4 py-2.5 text-center">Grade</th><th className="px-4 py-2.5">Result</th><th className="px-4 py-2.5 text-right sm:pr-6">Position</th></>)
                  : subjects.map((s) => <th key={s.id} className="px-4 py-2.5 text-right sm:pr-6">{s.name}</th>)}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {r.results.map((x) => {
                const bySubject = Object.fromEntries(x.subject_results.map((s) => [s.subject_id, s]))
                return (
                  <Fragment key={x.id}>
                    <tr data-testid="section-result-row" className={cn(whole && 'cursor-pointer hover:bg-slate-50')} onClick={whole ? () => setOpen(open === x.id ? null : x.id) : undefined}>
                      <td className="px-4 py-2.5 tabular-nums sm:pl-6">{x.roll_number}</td>
                      <td className="px-4 py-2.5"><Link to={`/teacher/students/${x.student.id}`} onClick={(e) => e.stopPropagation()} className="font-medium text-slate-900 hover:underline">{x.student.full_name}</Link>
                        <span className="block text-xs text-slate-500">{x.student.admission_number}</span></td>
                      {whole ? (
                        <>
                          <td className="px-4 py-2.5 text-right tabular-nums">{formatMarks(x.total_obtained)} / {formatMarks(x.total_full)}</td>
                          <td className="px-4 py-2.5 text-right tabular-nums">{formatPct(x.percentage)}</td>
                          <td className="px-4 py-2.5 text-right font-semibold tabular-nums" data-testid="row-gpa">{formatGpa(x.gpa)}</td>
                          <td className="px-4 py-2.5 text-center"><GradeText grade={x.overall_grade} /></td>
                          <td className="px-4 py-2.5"><PassFailBadge passed={x.passed} /></td>
                          <td className="px-4 py-2.5 text-right tabular-nums sm:pr-6"><span className="inline-flex items-center gap-2">{x.section_position ?? '—'}{open === x.id ? <ChevronDown className="size-4 text-slate-400" /> : <ChevronRight className="size-4 text-slate-400" />}</span></td>
                        </>
                      ) : subjects.map((s) => {
                        const sr = bySubject[s.id]
                        return (
                          <td key={s.id} className="px-4 py-2.5 text-right whitespace-nowrap tabular-nums sm:pr-6" data-testid="row-subject">
                            {sr ? <>{sr.absent ? 'Absent' : formatMarks(sr.obtained_marks)} <GradeText grade={sr.letter_grade} className="ml-1" /> <span className="text-xs text-slate-500">({formatGpa(sr.grade_point)})</span></> : '—'}
                          </td>
                        )
                      })}
                    </tr>
                    {whole && open === x.id && (
                      <tr><td colSpan={8} className="bg-slate-50/60 p-0"><SubjectRows rows={x.subject_results} /></td></tr>
                    )}
                  </Fragment>
                )
              })}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  )
}
