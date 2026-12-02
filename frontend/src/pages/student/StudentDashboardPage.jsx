import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Activity, Award, BellRing, CalendarCheck2, CalendarClock, Coffee, GraduationCap, ReceiptText, School, Table2, UserCheck, Wallet } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { studentApi } from '../../api/services'
import { EnrollmentStatusBadge } from '../../components/enrollments/EnrollmentBadges'
import { ChildAvatar } from '../../components/guardian/GuardianPortal'
import { GradeText, PassFailBadge } from '../../components/results/ResultBadges'
import { YearPill } from '../../components/student/StudentPortal'
import { Card, CardHeader, EmptyState, ErrorState, Skeleton } from '../../components/ui/Display'
import { formatPercent } from '../../lib/attendance'
import { ENROLLMENT_STATUS_META } from '../../lib/enrollments'
import { money, paisa } from '../../lib/finance'
import { daysUntil, firstName, inDays } from '../../lib/guardian'
import { formatGpa } from '../../lib/results'
import { cn, formatDate, formatRelative, greeting } from '../../lib/utils'

const TONES = { brand: 'bg-brand-50 text-brand-600', emerald: 'bg-emerald-50 text-emerald-600', amber: 'bg-amber-50 text-amber-600', rose: 'bg-rose-50 text-rose-600', sky: 'bg-sky-50 text-sky-600', slate: 'bg-slate-100 text-slate-600' }

function Tile({ icon: Icon, label, value, hint, to, tone = 'brand', testId }) {
  return (
    <Link to={to} className="group flex min-w-0 flex-col rounded-xl border border-slate-200/80 bg-white p-4 shadow-card transition hover:border-slate-300 hover:shadow-md" data-testid={testId}>
      <span className="flex items-center justify-between gap-2">
        <span className="text-[13px] font-medium text-slate-500">{label}</span>
        <span className={cn('flex size-8 items-center justify-center rounded-lg', TONES[tone])}><Icon className="size-4" aria-hidden="true" /></span>
      </span>
      <span className="mt-2 truncate text-2xl font-semibold tracking-tight text-slate-900 tabular-nums">{value}</span>
      <span className="mt-1 truncate text-xs text-slate-500">{hint}</span>
    </Link>
  )
}

/** "101" → "Room 101"; named rooms ("Hall 2", "Room 101") stay as they are. */
const room = (r) => (/^\d/.test(r) ? `Room ${r}` : r)

const more = (to, label) => <Link to={to} className="text-sm font-medium text-brand-700 hover:underline">{label}</Link>

/** Today's periods; the one in progress is highlighted, breaks are shown. */
function TodayClasses({ routine }) {
  if (!routine) return <EmptyState icon={Table2} title="No class routine published yet" className="py-8" />
  const periods = [...routine.periods].sort((a, b) => a.start_time.localeCompare(b.start_time))
  if (!routine.working_days.includes(routine.today) || !periods.length) return <EmptyState icon={Coffee} title="No classes today" className="py-8" />
  return (
    <ol className="divide-y divide-slate-100" data-testid="today-classes">
      {periods.map((p, i) => {
        const now = p.start_time <= routine.now && routine.now < p.end_time
        const isBreak = p.entry_type === 'break'
        return (
          <li key={i} className={cn('flex items-center gap-3 px-5 py-2.5 text-sm sm:px-6', now && 'bg-brand-50/60')} data-testid="today-period">
            <span className="w-24 shrink-0 text-xs text-slate-500 tabular-nums">{p.start_time}–{p.end_time}</span>
            {isBreak ? (
              <span className="flex items-center gap-1.5 text-slate-500"><Coffee className="size-3.5" aria-hidden="true" />{p.label || 'Break'}</span>
            ) : (
              <span className="min-w-0 flex-1">
                <span className="block truncate font-medium text-slate-900">{p.subject?.name ?? p.label ?? 'Period'}{p.period_number ? <span className="ml-1.5 text-xs font-normal text-slate-400">P{p.period_number}</span> : null}</span>
                <span className="block truncate text-xs text-slate-500">{p.teacher?.full_name ?? 'Teacher not set'}{(p.room_number ?? routine.room_number) ? ` · ${room(p.room_number ?? routine.room_number)}` : ''}</span>
              </span>
            )}
            {now && <span className="ml-auto shrink-0 text-xs font-semibold text-brand-700">Now</span>}
          </li>
        )
      })}
    </ol>
  )
}

/** Monthly attendance as small bars (percentages from Feature 10). */
function MonthBars({ months }) {
  if (!months.length) return null
  return (
    <div className="flex items-end gap-1.5" aria-label="Attendance by month">
      {months.slice(-8).map((m) => (
        <div key={m.month} className="flex flex-1 flex-col items-center gap-1" title={`${m.month}: ${formatPercent(m.percentage)}`}>
          <div className="flex h-16 w-full items-end overflow-hidden rounded bg-slate-100">
            <div className={cn('w-full rounded', m.percentage == null ? 'bg-slate-200' : m.percentage >= 75 ? 'bg-emerald-400' : 'bg-amber-400')} style={{ height: `${m.percentage ?? 0}%` }} />
          </div>
          <span className="text-[10px] text-slate-500">{new Date(`${m.month}-01T00:00:00`).toLocaleString('en', { month: 'short' })}</span>
        </div>
      ))}
    </div>
  )
}

const ACTIVITY_ICON = { result_published: Award, payment: Wallet, invoice: ReceiptText }
const activityLink = (a) => (a.kind === 'result_published' ? `/student/results/${a.ref_id}` : a.kind === 'payment' ? `/student/receipts/${a.ref_id}` : `/student/invoices/${a.ref_id}`)

/** The student's home: their day, attendance, examinations, results and fees. */
export default function StudentDashboardPage() {
  const [state, setState] = useState({ loading: true, error: null, d: null })
  useEffect(() => {
    studentApi.dashboard().then((d) => setState({ loading: false, error: null, d })).catch((err) => setState({ loading: false, error: getErrorMessage(err), d: null }))
  }, [])
  if (state.error) return <Card><ErrorState title="Couldn't load your dashboard" message={state.error} /></Card>
  if (state.loading) return <div className="space-y-4"><Skeleton className="h-32" /><div className="grid gap-4 sm:grid-cols-3">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-28" />)}</div></div>
  const d = state.d
  const me = d.student
  const en = me.enrollment
  const att = d.attendance
  const latest = d.recent_results[0]
  const papers = d.upcoming_exams.flatMap((u) => u.upcoming_papers.map((p) => ({ ...p, exam: u.examination })))
    .sort((a, b) => (a.exam_date + a.start_time).localeCompare(b.exam_date + b.start_time))
  const next = papers[0]

  return (
    <div className="space-y-6 animate-fade-in">
      <Card className="overflow-hidden" data-testid="student-welcome">
        <div className="flex flex-col gap-5 p-5 sm:flex-row sm:items-center sm:p-6">
          <ChildAvatar child={me} size="lg" />
          <div className="min-w-0 flex-1">
            <p className="text-sm text-slate-500">{greeting()},</p>
            <h1 className="truncate text-2xl font-semibold tracking-tight text-slate-900">{firstName(me.full_name)}</h1>
            <p className="mt-1 text-sm text-slate-600">{next ? `Your next exam is ${next.subject.name}, ${inDays(daysUntil(next.exam_date, d.today)).toLowerCase()}.` : 'Here is your day at school.'}</p>
          </div>
          <YearPill enrollment={en} />
        </div>
        <dl className="grid grid-cols-2 gap-px border-t border-slate-100 bg-slate-100 sm:grid-cols-4" data-testid="student-identity">
          {[['Student ID', me.admission_number], ['Class', en?.class.name ?? '—'], ['Section', en?.section.name ?? '—'], ['Roll', en?.roll_number ?? '—']].map(([k, v]) => (
            <div key={k} className="bg-white px-5 py-3 sm:px-6"><dt className="text-xs text-slate-500">{k}</dt><dd className="font-semibold text-slate-900 tabular-nums">{v}</dd></div>
          ))}
        </dl>
      </Card>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" data-testid="student-tiles">
        <Tile icon={CalendarCheck2} label="Attendance" to="/student/attendance" tone="emerald" testId="tile-attendance" value={formatPercent(att.stats.percentage)}
          hint={att.academic_year ? att.academic_year.name : 'No attendance yet'} />
        <Tile icon={UserCheck} label="Days present" to="/student/attendance" tone="sky" testId="tile-present" value={att.stats.present}
          hint={`${att.stats.marked} days recorded`} />
        <Tile icon={CalendarClock} label="Upcoming exams" to="/student/exams" tone="brand" testId="tile-exams" value={d.upcoming_exams.length}
          hint={next ? `${next.subject.name} · ${formatDate(next.exam_date)}` : 'None scheduled'} />
        <Tile icon={Award} label="Latest GPA" to={latest ? `/student/results/${latest.id}` : '/student/results'} tone="amber" testId="tile-gpa"
          value={latest ? formatGpa(latest.gpa) : '—'} hint={latest ? `${latest.examination?.name ?? 'Examination'} · ${latest.overall_grade}` : 'No published results'} />
        <Tile icon={Wallet} label="Outstanding" to="/student/fees" tone={paisa(d.fees.overdue) > 0 ? 'rose' : 'slate'} testId="tile-fees" value={money(d.fees.outstanding)}
          hint={paisa(d.fees.overdue) > 0 ? `${money(d.fees.overdue)} overdue` : 'Nothing overdue'} />
        <Tile icon={School} label="Enrollment" to="/student/academics" tone="slate" testId="tile-enrollment" value={en ? ENROLLMENT_STATUS_META[en.status]?.label ?? en.status : '—'}
          hint={en ? `${en.class.name} · ${en.academic_year.name}` : 'Not enrolled'} />
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="min-w-0 lg:col-span-2">
          <CardHeader title="Today's classes" description={d.today_routine ? `${formatDate(d.today)} · ${d.today_routine.class.name} – Section ${d.today_routine.section}` : formatDate(d.today)} action={more('/student/routine', 'Full week')} />
          <TodayClasses routine={d.today_routine} />
        </Card>
        <Card className="min-w-0">
          <CardHeader title="Upcoming exams" action={more('/student/exams', 'Schedule')} />
          {papers.length === 0 ? <EmptyState icon={CalendarClock} title="No upcoming exams" className="py-8" /> : (
            <ul className="divide-y divide-slate-100" data-testid="upcoming-papers">
              {papers.slice(0, 5).map((p, i) => (
                <li key={i} className="px-5 py-3 text-sm sm:px-6">
                  <span className="flex items-center justify-between gap-2">
                    <span className="truncate font-medium text-slate-900">{p.subject.name}</span>
                    <span className="shrink-0 text-xs font-medium text-sky-700">{inDays(daysUntil(p.exam_date, d.today))}</span>
                  </span>
                  <span className="block truncate text-xs text-slate-500">{p.exam.name} · {formatDate(p.exam_date)} · {p.start_time}{p.room_number ? ` · ${room(p.room_number)}` : ''}</span>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="min-w-0">
          <CardHeader title="Attendance" description={att.academic_year?.name} action={more('/student/attendance', 'Details')} />
          {!att.academic_year ? <EmptyState icon={CalendarCheck2} title="No attendance recorded yet" className="py-8" /> : (
            <div className="space-y-4 p-5 sm:p-6" data-testid="attendance-summary">
              <p className="text-3xl font-semibold tracking-tight text-slate-900 tabular-nums">{formatPercent(att.stats.percentage)}</p>
              <dl className="grid grid-cols-4 gap-2 text-center text-xs">
                {[['Present', att.stats.present, 'text-emerald-700'], ['Absent', att.stats.absent, 'text-rose-700'], ['Late', att.stats.late, 'text-amber-700'], ['Leave', att.stats.leave, 'text-sky-700']].map(([k, v, tone]) => (
                  <div key={k} className="rounded-lg bg-slate-50 py-2 ring-1 ring-slate-200/70"><dt className="text-slate-500">{k}</dt><dd className={cn('text-lg font-semibold tabular-nums', tone)}>{v}</dd></div>
                ))}
              </dl>
              <MonthBars months={att.months} />
            </div>
          )}
        </Card>
        <Card className="min-w-0">
          <CardHeader title="Recent results" action={more('/student/results', 'All results')} />
          {d.recent_results.length === 0 ? <EmptyState icon={Award} title="No published results yet" className="py-8" /> : (
            <ul className="divide-y divide-slate-100" data-testid="recent-results">
              {d.recent_results.map((r) => (
                <li key={r.id}>
                  <Link to={`/student/results/${r.id}`} className="flex items-center justify-between gap-3 px-5 py-3 text-sm hover:bg-slate-50 sm:px-6">
                    <span className="min-w-0">
                      <span className="block truncate font-medium text-slate-900">{r.examination?.name}</span>
                      <span className="block text-xs text-slate-500">GPA <span className="font-semibold tabular-nums text-slate-700">{formatGpa(r.gpa)}</span> · Published {formatDate(r.published_at)}</span>
                    </span>
                    <span className="flex shrink-0 items-center gap-2"><GradeText grade={r.overall_grade} className="text-lg" /><PassFailBadge passed={r.passed} /></span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card className="min-w-0">
          <CardHeader title="Fees" action={more('/student/fees', 'Fees & payments')} />
          <dl className="grid grid-cols-2 gap-px bg-slate-100" data-testid="fee-summary">
            {[['Total invoiced', d.fees.total_invoiced], ['Total paid', d.fees.total_paid], ['Outstanding', d.fees.outstanding], ['Overdue', d.fees.overdue]].map(([k, v]) => (
              <div key={k} className="bg-white px-5 py-3"><dt className="text-xs text-slate-500">{k}</dt><dd className={cn('font-semibold tabular-nums', k === 'Overdue' && paisa(v) > 0 ? 'text-rose-700' : 'text-slate-900')}>{money(v)}</dd></div>
            ))}
          </dl>
          <p className="px-5 py-3 text-xs text-slate-500">Fees are paid at the school office.</p>
        </Card>
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="min-w-0 lg:col-span-2">
          <CardHeader title="Recent activity" description="From your results and fee records." />
          {d.recent_activity.length === 0 ? <EmptyState icon={Activity} title="Nothing new yet" description="Published results, invoices and payments will appear here." className="py-8" /> : (
            <ul className="divide-y divide-slate-100" data-testid="recent-activity">
              {d.recent_activity.map((a, i) => {
                const Icon = ACTIVITY_ICON[a.kind] ?? Activity
                return (
                  <li key={i}>
                    <Link to={activityLink(a)} className="flex items-center gap-3 px-5 py-3 text-sm hover:bg-slate-50 sm:px-6">
                      <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-500"><Icon className="size-4" aria-hidden="true" /></span>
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
          <CardHeader title="Notices" action={more('/student/notices', 'Open')} />
          <EmptyState icon={BellRing} title="Notices aren't available yet" description="School and class notices will appear here once the school starts publishing them." className="py-8" />
        </Card>
      </div>

      {en && (
        <p className="flex items-center gap-2 text-xs text-slate-500"><GraduationCap className="size-3.5" aria-hidden="true" />
          Enrollment status: <EnrollmentStatusBadge status={en.status} /> Something wrong? Please contact the school office.
        </p>
      )}
    </div>
  )
}
