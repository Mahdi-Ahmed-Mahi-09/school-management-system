import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Activity, Award, BellRing, BookOpen, CalendarCheck2, CalendarClock, ClipboardCheck, Clock3, Coffee, LayoutGrid, NotebookPen, Rows3, UsersRound } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { DayStateBadge } from '../../components/attendance/AttendanceBadges'
import { SheetStatusBadge } from '../../components/results/ResultBadges'
import { Card, CardHeader, EmptyState, ErrorState, Skeleton } from '../../components/ui/Display'
import { PersonAvatar } from '../../components/ui/PersonAvatar'
import { daysUntil, firstName, inDays } from '../../lib/guardian'
import { DAYS } from '../../lib/routines'
import { attendanceLink, markSheetLink, roomText } from '../../lib/teacher'
import { cn, formatDate, formatRelative, greeting } from '../../lib/utils'

const TONES = { brand: 'bg-brand-50 text-brand-600', emerald: 'bg-emerald-50 text-emerald-600', amber: 'bg-amber-50 text-amber-600', sky: 'bg-sky-50 text-sky-600', violet: 'bg-violet-50 text-violet-600', slate: 'bg-slate-100 text-slate-600' }

function Tile({ icon: Icon, label, value, hint, to, tone = 'brand', testId }) {
  return (
    <Link to={to} className="group flex min-w-0 flex-col rounded-xl border border-slate-200/80 bg-white p-4 shadow-card transition hover:border-slate-300 hover:shadow-md" data-testid={testId}>
      <span className="flex items-center justify-between gap-2">
        <span className="text-[13px] font-medium text-slate-500">{label}</span>
        <span className={cn('flex size-8 items-center justify-center rounded-lg', TONES[tone])}><Icon className="size-4" aria-hidden="true" /></span>
      </span>
      <span className="mt-2 text-2xl font-semibold tracking-tight text-slate-900 tabular-nums">{value}</span>
      <span className="mt-1 truncate text-xs text-slate-500">{hint}</span>
    </Link>
  )
}

const more = (to, label) => <Link to={to} className="text-sm font-medium text-brand-700 hover:underline">{label}</Link>

/** One period of the teacher's schedule. */
function PeriodRow({ p, now, showDay }) {
  const isBreak = p.entry_type === 'break'
  return (
    <li className={cn('flex items-center gap-3 px-5 py-2.5 text-sm sm:px-6', now && 'bg-brand-50/60')} data-testid="schedule-period">
      <span className="w-24 shrink-0 text-xs text-slate-500 tabular-nums">{showDay && <span className="block font-medium text-slate-700">{DAYS[p.day_of_week].slice(0, 3)}</span>}{p.start_time}–{p.end_time}</span>
      {isBreak ? (
        <span className="flex items-center gap-1.5 text-slate-500"><Coffee className="size-3.5" aria-hidden="true" />{p.label || 'Break'}</span>
      ) : (
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium text-slate-900">{p.subject?.name ?? p.label ?? 'Period'}{p.period_number ? <span className="ml-1.5 text-xs font-normal text-slate-400">P{p.period_number}</span> : null}</span>
          <span className="block truncate text-xs text-slate-500">{p.class.name} – {p.section.name}{(p.room_number ?? p.section.room_number) ? ` · ${roomText(p.room_number ?? p.section.room_number)}` : ''}</span>
        </span>
      )}
      {now && <span className="ml-auto shrink-0 text-xs font-semibold text-brand-700">Now</span>}
    </li>
  )
}

const ACTIVITY_ICON = { attendance_saved: ClipboardCheck, marks_submitted: NotebookPen, marks_returned: NotebookPen, result_published: Award }
const activityLink = (a) => {
  if (a.kind === 'result_published') {
    const [exam, section] = a.ref_id.split('/')
    return `/teacher/results/${exam}/${section}`
  }
  return a.kind === 'attendance_saved' ? '/attendance' : '/teacher/marks'
}

/** The teacher's workspace home: today, attendance, marks and results. */
export default function TeacherDashboardPage() {
  const [state, setState] = useState({ loading: true, error: null, d: null })
  useEffect(() => {
    teacherApi.dashboard().then((d) => setState({ loading: false, error: null, d })).catch((err) => setState({ loading: false, error: getErrorMessage(err), d: null }))
  }, [])
  if (state.error) return <Card><ErrorState title="Couldn't load your dashboard" message={state.error} /></Card>
  if (state.loading) return <div className="space-y-4"><Skeleton className="h-32" /><div className="grid gap-4 sm:grid-cols-4">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-28" />)}</div></div>
  const d = state.d
  const t = d.teacher
  const c = d.counts
  const classesToday = d.today_schedule.filter((p) => p.entry_type !== 'break')
  const nextClass = classesToday.find((p) => p.end_time > d.now)
  const attendanceLeft = d.attendance_today.filter((s) => s.state !== 'complete' && s.state !== 'no_students')

  return (
    <div className="space-y-6 animate-fade-in">
      <Card data-testid="teacher-welcome">
        <div className="flex flex-col gap-5 p-5 sm:flex-row sm:items-center sm:p-6">
          <PersonAvatar person={t} size="lg" />
          <div className="min-w-0 flex-1">
            <p className="text-sm text-slate-500">{greeting()},</p>
            <h1 className="truncate text-2xl font-semibold tracking-tight text-slate-900">{firstName(t.full_name)}</h1>
            <p className="mt-1 text-sm text-slate-600">
              {nextClass ? `Next: ${nextClass.subject?.name ?? 'a period'} with ${nextClass.class.name} – ${nextClass.section.name} at ${nextClass.start_time}.` : classesToday.length ? 'You have finished today\'s classes.' : 'No classes on your routine today.'}
              {attendanceLeft.length > 0 && ` ${attendanceLeft.length} section${attendanceLeft.length === 1 ? ' still needs' : 's still need'} attendance.`}
            </p>
          </div>
          {d.academic_year && <span className="self-start rounded-full bg-brand-50 px-2.5 py-1 text-xs font-medium text-brand-700 ring-1 ring-brand-600/10 sm:self-center" data-testid="current-year">{d.academic_year.name}</span>}
        </div>
        <dl className="grid grid-cols-2 gap-px border-t border-slate-100 bg-slate-100 sm:grid-cols-4" data-testid="teacher-identity">
          {[['Teacher ID', t.employee_id], ['Designation', t.designation], ['Specialization', t.specialization ?? '—'], ['Today', `${DAYS[d.weekday]}, ${formatDate(d.today)}`]].map(([k, v]) => (
            <div key={k} className="min-w-0 bg-white px-5 py-3 sm:px-6"><dt className="text-xs text-slate-500">{k}</dt><dd className="truncate font-semibold text-slate-900">{v}</dd></div>
          ))}
        </dl>
      </Card>

      <div className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4" data-testid="teacher-tiles">
        <Tile icon={LayoutGrid} label="Classes" to="/teacher/classes" tone="brand" testId="tile-classes" value={c.classes} hint={`${c.sections} section${c.sections === 1 ? '' : 's'} this year`} />
        <Tile icon={BookOpen} label="Subjects" to="/teacher/assignments" tone="violet" testId="tile-subjects" value={c.subjects} hint="Taught this year" />
        <Tile icon={UsersRound} label="Students" to="/teacher/students" tone="sky" testId="tile-students" value={c.students} hint="Enrolled in your sections" />
        <Tile icon={Clock3} label="Classes today" to="/teacher/routine" tone="slate" testId="tile-today" value={c.today_periods} hint={DAYS[d.weekday]} />
        <Tile icon={CalendarCheck2} label="Attendance today" to="/attendance" tone="emerald" testId="tile-attendance" value={`${c.attendance_done_today}/${c.attendance_sections_today}`} hint="Sections complete" />
        <Tile icon={NotebookPen} label="Marks to submit" to="/teacher/marks" tone="amber" testId="tile-marks" value={c.pending_marks} hint="Draft or not started" />
        <Tile icon={CalendarClock} label="Upcoming exams" to="/exam-timetables" tone="sky" testId="tile-exams" value={d.upcoming_exams.length} hint={d.upcoming_exams[0] ? `${d.upcoming_exams[0].name} · ${inDays(daysUntil(d.upcoming_exams[0].start_date, d.today))}` : 'None scheduled'} />
        <Tile icon={Award} label="Published results" to="/teacher/results" tone="emerald" testId="tile-results" value={d.recent_results.length} hint="In your sections" />
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="min-w-0 lg:col-span-2">
          <CardHeader title="Today's teaching schedule" description={`${DAYS[d.weekday]} · published routines`} action={more('/teacher/routine', 'Full week')} />
          {d.today_schedule.length === 0 ? <EmptyState icon={Coffee} title="No classes on your routine today" className="py-8" /> : (
            <ol className="divide-y divide-slate-100" data-testid="today-schedule">
              {d.today_schedule.map((p) => <PeriodRow key={p.id} p={p} now={p.start_time <= d.now && d.now < p.end_time} />)}
            </ol>
          )}
        </Card>
        <Card className="min-w-0">
          <CardHeader title="Coming up" description="Your next periods this week" />
          {d.upcoming_periods.length === 0 ? <EmptyState icon={CalendarClock} title="Nothing else this week" className="py-8" /> : (
            <ol className="divide-y divide-slate-100" data-testid="upcoming-periods">
              {d.upcoming_periods.map((p) => <PeriodRow key={`u${p.id}`} p={p} showDay />)}
            </ol>
          )}
        </Card>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card className="min-w-0">
          <CardHeader title="Attendance today" description={formatDate(d.today)} action={more('/attendance', 'Attendance')} />
          {d.attendance_today.length === 0 ? <EmptyState icon={Rows3} title="No sections to take attendance for today" className="py-8" /> : (
            <ul className="divide-y divide-slate-100" data-testid="attendance-today">
              {d.attendance_today.map((s) => (
                <li key={s.section.id} className="flex flex-wrap items-center justify-between gap-2 px-5 py-3 text-sm sm:px-6">
                  <span className="min-w-0">
                    <span className="block font-medium text-slate-900">{s.class.name} – {s.section.name}</span>
                    <span className="text-xs text-slate-500">{s.enrolled} students · {s.present + s.late} present · {s.absent} absent · {s.unmarked} unmarked</span>
                  </span>
                  <span className="flex items-center gap-2">
                    <DayStateBadge state={s.state} />
                    {s.state !== 'no_students' && <Link to={attendanceLink({ academic_year: d.academic_year, class: s.class, section: s.section }, d.today)} className="text-sm font-medium text-brand-700 hover:underline">{s.state === 'complete' ? 'Review' : 'Take'}</Link>}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card className="min-w-0">
          <CardHeader title="Marks to submit" action={more('/teacher/marks', 'All mark sheets')} />
          {d.pending_marks.length === 0 ? <EmptyState icon={NotebookPen} title="Nothing waiting" description="Mark sheets you still need to complete appear here." className="py-8" /> : (
            <ul className="divide-y divide-slate-100" data-testid="pending-marks">
              {d.pending_marks.slice(0, 6).map(({ examination, sheet }) => (
                <li key={`${sheet.paper.schedule_id}-${sheet.section.id}`}>
                  <Link to={markSheetLink(sheet)} className="flex items-center justify-between gap-3 px-5 py-3 text-sm hover:bg-slate-50 sm:px-6">
                    <span className="min-w-0">
                      <span className="block truncate font-medium text-slate-900">{sheet.paper.subject.name} · {sheet.paper.class.name} – {sheet.section.name}</span>
                      <span className="block truncate text-xs text-slate-500">{examination.name} · {sheet.marked}/{sheet.students} entered{sheet.reopen_reason ? ` · Returned: ${sheet.reopen_reason}` : ''}</span>
                    </span>
                    <SheetStatusBadge status={sheet.status} started={sheet.started} />
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="min-w-0 lg:col-span-2">
          <CardHeader title="Recent activity" description="From your attendance, marks and results." />
          {d.recent_activity.length === 0 ? <EmptyState icon={Activity} title="Nothing yet" description="Saved attendance, submitted marks and published results will appear here." className="py-8" /> : (
            <ul className="divide-y divide-slate-100" data-testid="recent-activity">
              {d.recent_activity.map((a, i) => {
                const Icon = ACTIVITY_ICON[a.kind] ?? Activity
                return (
                  <li key={i}>
                    <Link to={activityLink(a)} className="flex items-center gap-3 px-5 py-3 text-sm hover:bg-slate-50 sm:px-6">
                      <span className={cn('flex size-8 shrink-0 items-center justify-center rounded-lg', a.kind === 'marks_returned' ? 'bg-amber-50 text-amber-600' : 'bg-slate-100 text-slate-500')}><Icon className="size-4" aria-hidden="true" /></span>
                      <span className="min-w-0 flex-1"><span className="block truncate font-medium text-slate-900">{a.title}</span><span className="block truncate text-xs text-slate-500">{a.detail}</span></span>
                      <span className="shrink-0 text-xs text-slate-400">{formatRelative(a.at)}</span>
                    </Link>
                  </li>
                )
              })}
            </ul>
          )}
        </Card>
        <Card className="min-w-0">
          <CardHeader title="Notices" action={more('/teacher/notices', 'Open')} />
          <EmptyState icon={BellRing} title="Notices aren't available yet" description="School and class notices will appear here once the school starts publishing them." className="py-8" />
        </Card>
      </div>
    </div>
  )
}
