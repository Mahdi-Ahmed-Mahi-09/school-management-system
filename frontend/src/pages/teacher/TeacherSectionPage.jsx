import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Award, ClipboardCheck } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { DayStateBadge } from '../../components/attendance/AttendanceBadges'
import { TeacherStudentList } from '../../components/teacher/TeacherStudentList'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Badge, Card, CardHeader, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { formatPercent } from '../../lib/attendance'
import { attendanceLink, sectionName, subjectsText } from '../../lib/teacher'

function Fact({ label, value, testId }) {
  return (
    <div className="rounded-lg bg-slate-50 px-4 py-3 ring-1 ring-slate-200/70" data-testid={testId}>
      <dt className="text-xs text-slate-500">{label}</dt>
      <dd className="mt-0.5 text-lg font-semibold text-slate-900 tabular-nums">{value}</dd>
    </div>
  )
}

/** One of the teacher's sections: what they teach there, attendance and the student list. */
export default function TeacherSectionPage() {
  const { classId, sectionId } = useParams()
  const [state, setState] = useState({ loading: true, error: null, s: null })
  useEffect(() => {
    teacherApi.section(classId, sectionId).then((s) => setState({ loading: false, error: null, s })).catch((err) => setState({ loading: false, error: getErrorMessage(err), s: null }))
  }, [classId, sectionId])
  if (state.error) return <Card><ErrorState title="Section not available" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-96" />
  const s = state.s
  return (
    <div className="space-y-6 animate-fade-in">
      <Link to="/teacher/classes" className={buttonClasses('ghost', 'sm')}><ArrowLeft className="size-4" aria-hidden="true" /> My classes</Link>
      <PageHeader title={sectionName(s)} description={`${s.academic_year.name} · ${subjectsText(s)}`}
        actions={
          <div className="flex flex-wrap gap-2">
            {s.academic_year.is_current && <Link to={attendanceLink(s)} className={buttonClasses('primary')}><ClipboardCheck className="size-4" aria-hidden="true" /> Take attendance</Link>}
            <Link to="/teacher/results" className={buttonClasses('secondary')}><Award className="size-4" aria-hidden="true" /> Results</Link>
          </div>
        } />
      <dl className="grid grid-cols-2 gap-3 lg:grid-cols-4" data-testid="section-facts">
        <Fact label="Your role" value={s.is_class_teacher ? (s.subjects.length ? 'Class & subject teacher' : 'Class teacher') : 'Subject teacher'} />
        <Fact label="Enrolled students" value={s.enrolled} testId="section-enrolled" />
        <Fact label="Attendance this year" value={s.attendance ? formatPercent(s.attendance.percentage) : 'N/A'} testId="section-attendance" />
        <div className="rounded-lg bg-slate-50 px-4 py-3 ring-1 ring-slate-200/70">
          <dt className="text-xs text-slate-500">Today</dt>
          <dd className="mt-1">{s.today ? <DayStateBadge state={s.today.state} /> : <span className="text-sm text-slate-500">—</span>}</dd>
        </div>
      </dl>
      {s.subjects.length > 0 && (
        <div className="flex flex-wrap gap-2" data-testid="section-subjects">
          {s.subjects.map((sub) => <Badge key={sub.id} className="bg-brand-50 text-brand-700 ring-brand-600/15">{sub.name}</Badge>)}
          {s.is_class_teacher && <Badge className="bg-violet-50 text-violet-700 ring-violet-600/15">Class teacher</Badge>}
        </div>
      )}
      <Card>
        <CardHeader title="Students" description="Enrolled in this section, by roll number." />
        <TeacherStudentList sectionId={s.section.id} />
      </Card>
    </div>
  )
}
