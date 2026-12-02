import { formatGpa, formatMarks } from '../../lib/results'
import { cn } from '../../lib/utils'
import { GradeText } from '../results/ResultBadges'

/** Subject rows of a published result (only the teacher's subjects for subject teachers). */
export function SubjectRows({ rows }) {
  return (
    <div className="relative overflow-x-auto">
      <table className="min-w-full text-sm">
        <thead className="border-y border-slate-100 text-left text-xs text-slate-500">
          <tr><th className="px-4 py-2 sm:pl-6">Subject</th><th className="px-4 py-2 text-right">Full</th><th className="px-4 py-2 text-right">Obtained</th><th className="px-4 py-2 text-center">Grade</th><th className="px-4 py-2 text-right">Point</th><th className="px-4 py-2 text-right sm:pr-6">Result</th></tr>
        </thead>
        <tbody className="divide-y divide-slate-100">
          {rows.map((s) => (
            <tr key={s.id} data-testid="subject-result">
              <td className="px-4 py-2 sm:pl-6">{s.subject_name}</td>
              <td className="px-4 py-2 text-right tabular-nums">{formatMarks(s.full_marks)}</td>
              <td className="px-4 py-2 text-right tabular-nums">{s.absent ? 'Absent' : formatMarks(s.obtained_marks)}</td>
              <td className="px-4 py-2 text-center"><GradeText grade={s.letter_grade} /></td>
              <td className="px-4 py-2 text-right tabular-nums">{formatGpa(s.grade_point)}</td>
              <td className={cn('px-4 py-2 text-right sm:pr-6', s.passed ? 'text-emerald-700' : 'font-medium text-rose-700')}>{s.passed ? 'Pass' : 'Fail'}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
