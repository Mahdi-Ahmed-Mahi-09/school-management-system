import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Award, CalendarCheck2 } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { AttendanceStatusBadge } from '../../components/attendance/AttendanceBadges'
import { EnrollmentStatusBadge } from '../../components/enrollments/EnrollmentBadges'
import { GradeText, PassFailBadge } from '../../components/results/ResultBadges'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Card, CardHeader, EmptyState, ErrorState, Skeleton } from '../../components/ui/Display'
import { PersonAvatar } from '../../components/ui/PersonAvatar'
import { SubjectRows } from '../../components/teacher/SubjectRows'
import { formatPercent } from '../../lib/attendance'
import { formatGpa, formatPct } from '../../lib/results'
import { sectionLink } from '../../lib/teacher'
import { cn, formatDate } from '../../lib/utils'

/** A student of one of the teacher's sections: academic details, attendance and published results (no fees or private contacts). */
export default function TeacherStudentPage() {
  const { studentId } = useParams()
  const [state, setState] = useState({ loading: true, error: null, s: null })
  useEffect(() => {
    teacherApi.student(studentId).then((s) => setState({ loading: false, error: null, s })).catch((err) => setState({ loading: false, error: getErrorMessage(err), s: null }))
  }, [studentId])
  if (state.error) return <Card><ErrorState title="Student not available" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const s = state.s
  const a = s.attendance
  return (
    <div className="space-y-6 animate-fade-in">
      <Link to={sectionLink(s.teaching)} className={buttonClasses('ghost', 'sm')}><ArrowLeft className="size-4" aria-hidden="true" /> {s.class.name} – {s.section.name}</Link>
      <Card data-testid="student-header">
        <div className="flex flex-col gap-4 p-5 sm:flex-row sm:items-center sm:p-6">
          <PersonAvatar person={s} size="lg" />
          <div className="min-w-0 flex-1">
            <h1 className="truncate text-xl font-semibold text-slate-900">{s.full_name}</h1>
            <p className="text-sm text-slate-500">{s.admission_number} · {s.class.name} – Section {s.section.name} · Roll {s.roll_number} · {s.academic_year.name}</p>
          </div>
          <EnrollmentStatusBadge status={s.enrollment_status} />
        </div>
      </Card>
      <div className="grid gap-6 lg:grid-cols-5">
        <Card className="min-w-0 lg:col-span-2">
          <CardHeader title="Attendance" description={a.academic_year?.name} />
          {!a.academic_year || a.stats.marked === 0 ? <EmptyState icon={CalendarCheck2} title="No attendance recorded yet" className="py-8" /> : (
            <div className="space-y-4 p-5 sm:p-6" data-testid="student-attendance">
              <p className="text-3xl font-semibold tracking-tight text-slate-900 tabular-nums">{formatPercent(a.stats.percentage)}</p>
              <dl className="grid grid-cols-4 gap-2 text-center text-xs">
                {[['Present', a.stats.present, 'text-emerald-700'], ['Absent', a.stats.absent, 'text-rose-700'], ['Late', a.stats.late, 'text-amber-700'], ['Leave', a.stats.leave, 'text-sky-700']].map(([k, v, tone]) => (
                  <div key={k} className="rounded-lg bg-slate-50 py-2 ring-1 ring-slate-200/70"><dt className="text-slate-500">{k}</dt><dd className={cn('text-lg font-semibold tabular-nums', tone)}>{v}</dd></div>
                ))}
              </dl>
              {a.recent.length > 0 && (
                <ul className="divide-y divide-slate-100 rounded-lg ring-1 ring-slate-200/70">
                  {a.recent.slice(0, 6).map((r) => (
                    <li key={r.date} className="flex items-center justify-between px-3 py-2 text-sm"><span className="text-slate-700">{formatDate(r.date)}</span><AttendanceStatusBadge status={r.status} /></li>
                  ))}
                </ul>
              )}
            </div>
          )}
        </Card>
        <Card className="min-w-0 lg:col-span-3">
          <CardHeader title="Published results" description={s.teaching.is_class_teacher ? 'All subjects (you are the class teacher)' : 'Your subjects only'} />
          {s.results.length === 0 ? <EmptyState icon={Award} title="No published results yet" className="py-8" /> : (
            <div className="divide-y divide-slate-100" data-testid="student-results">
              {s.results.map((r) => (
                <section key={r.id} className="py-3">
                  <div className="flex flex-wrap items-center justify-between gap-2 px-5 pb-2 sm:px-6">
                    <span className="min-w-0">
                      <span className="block font-medium text-slate-900">{r.examination?.name ?? 'Examination'}</span>
                      <span className="text-xs text-slate-500">Published {formatDate(r.published_at)}</span>
                    </span>
                    {r.scope === 'class' && (
                      <span className="flex items-center gap-3 text-sm">
                        <span>GPA <span className="font-semibold tabular-nums" data-testid="student-gpa">{formatGpa(r.gpa)}</span></span>
                        <GradeText grade={r.overall_grade} />
                        <span className="text-slate-500 tabular-nums">{formatPct(r.percentage)}</span>
                        <PassFailBadge passed={r.passed} />
                      </span>
                    )}
                  </div>
                  <SubjectRows rows={r.subject_results} />
                </section>
              ))}
            </div>
          )}
        </Card>
      </div>
    </div>
  )
}
