import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { FinancePrintHeading, FinancePrintStyle } from '../../components/finance/FinanceParts'
import { useGuardian } from '../../components/guardian/GuardianPortal'
import { GradeText, PassFailBadge } from '../../components/results/ResultBadges'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Card, ErrorState, Skeleton } from '../../components/ui/Display'
import { formatGpa, formatMarks, formatPct } from '../../lib/results'
import { formatDate, formatDateTime } from '../../lib/utils'

/**
 * A published result with subject-wise marks. On /guardian/results/:resultId
 * it loads the result; on /guardian/report-card/:examId the report card.
 * Both print as the report card.
 */
export default function GuardianReportCardPage() {
  const { resultId, examId } = useParams()
  const { child } = useGuardian()
  const [state, setState] = useState({ loading: true, error: null, r: null })
  const [printedAt] = useState(() => new Date().toISOString())
  useEffect(() => {
    const req = resultId ? guardianApi.result(child.id, resultId) : guardianApi.reportCard(child.id, examId)
    req.then((r) => setState({ loading: false, error: null, r })).catch((err) => setState({ loading: false, error: getErrorMessage(err), r: null }))
  }, [child.id, resultId, examId])
  if (state.error) return <Card><ErrorState title="Result not available" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const r = state.r
  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <FinancePrintStyle />
      <div className="flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Link to="/guardian/results" className={buttonClasses('ghost')}><ArrowLeft className="size-4" aria-hidden="true" /> All results</Link>
        <Button icon={Printer} onClick={() => window.print()}>Print report card</Button>
      </div>
      <Card className="space-y-6 p-6 sm:p-8 print:border-0 print:p-0 print:shadow-none" data-testid="report-card">
        <FinancePrintHeading title="Report card" lines={[r.examination?.name, r.examination?.academic_year.name]} right={<PassFailBadge passed={r.passed} />} />
        <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm sm:grid-cols-4">
          <div><dt className="text-xs text-slate-500">Student</dt><dd className="font-medium text-slate-900">{r.student.full_name}</dd></div>
          <div><dt className="text-xs text-slate-500">Student ID</dt><dd className="font-medium text-slate-900">{r.student.admission_number}</dd></div>
          <div><dt className="text-xs text-slate-500">Class</dt><dd className="font-medium text-slate-900">{r.class.name} – {r.section.name}</dd></div>
          <div><dt className="text-xs text-slate-500">Roll</dt><dd className="font-medium text-slate-900">{r.roll_number}</dd></div>
        </dl>
        <div className="relative overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead className="border-y border-slate-200 text-left text-xs text-slate-500">
              <tr><th className="py-2 pr-3">Subject</th><th className="py-2 pr-3 text-right">Full marks</th><th className="py-2 pr-3 text-right">Obtained</th><th className="py-2 pr-3 text-center">Grade</th><th className="py-2 pr-3 text-right">Grade point</th><th className="py-2 text-right">Result</th></tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {(r.subject_results ?? []).map((s) => (
                <tr key={s.id} data-testid="subject-result">
                  <td className="py-2 pr-3"><span className="font-medium text-slate-900">{s.subject_name}</span> <span className="font-mono text-xs text-slate-500">{s.subject_code}</span></td>
                  <td className="py-2 pr-3 text-right tabular-nums">{formatMarks(s.full_marks)}</td>
                  <td className="py-2 pr-3 text-right tabular-nums">{s.absent ? 'Absent' : formatMarks(s.obtained_marks)}</td>
                  <td className="py-2 pr-3 text-center"><GradeText grade={s.letter_grade} /></td>
                  <td className="py-2 pr-3 text-right tabular-nums">{formatGpa(s.grade_point)}</td>
                  <td className="py-2 text-right">{s.passed ? <span className="text-emerald-700">Pass</span> : <span className="font-medium text-rose-700">Fail</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <dl className="grid grid-cols-2 gap-3 sm:grid-cols-5">
          <div className="rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200/70"><dt className="text-xs text-slate-500">Total</dt><dd className="font-semibold tabular-nums">{formatMarks(r.total_obtained)} / {formatMarks(r.total_full)}</dd></div>
          <div className="rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200/70"><dt className="text-xs text-slate-500">Percentage</dt><dd className="font-semibold tabular-nums">{formatPct(r.percentage)}</dd></div>
          <div className="rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200/70"><dt className="text-xs text-slate-500">GPA</dt><dd className="font-semibold tabular-nums" data-testid="report-gpa">{formatGpa(r.gpa)}</dd></div>
          <div className="rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200/70"><dt className="text-xs text-slate-500">Grade</dt><dd><GradeText grade={r.overall_grade} /></dd></div>
          <div className="rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200/70"><dt className="text-xs text-slate-500">Class position</dt><dd className="font-semibold tabular-nums">{r.class_position ?? '—'}</dd></div>
        </dl>
        {!r.passed && <p className="text-sm text-rose-700">Failed in {r.failed_subjects} subject{r.failed_subjects === 1 ? '' : 's'}: by the grading rules the overall GPA is 0.00 and the grade is F.</p>}
        <p className="text-xs text-slate-400">Published {formatDate(r.published_at)} · Printed {formatDateTime(printedAt)} · Grades and GPA are the school's official published result.</p>
      </Card>
    </div>
  )
}
