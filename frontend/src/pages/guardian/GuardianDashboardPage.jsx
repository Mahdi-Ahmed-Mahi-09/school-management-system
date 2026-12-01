import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, Award, BellRing, CalendarCheck2, CalendarClock, Clock3, Coffee, Wallet } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { AttendanceStatusBadge } from '../../components/attendance/AttendanceBadges'
import { PaymentStatusBadge } from '../../components/finance/FinanceParts'
import { ChildAvatar, useGuardian } from '../../components/guardian/GuardianPortal'
import { GradeText, PassFailBadge } from '../../components/results/ResultBadges'
import { Card, CardHeader, EmptyState, ErrorState, Skeleton } from '../../components/ui/Display'
import { useAuth } from '../../hooks/useAuth'
import { formatPercent } from '../../lib/attendance'
import { methodLabel, money, paisa } from '../../lib/finance'
import { daysUntil, enrollmentLine, inDays } from '../../lib/guardian'
import { formatGpa } from '../../lib/results'
import { cn, formatDate, greeting } from '../../lib/utils'

function Tile({ icon: Icon, label, value, hint, to, tone = 'brand', testId }) {
  const tones = { brand: 'bg-brand-50 text-brand-600', emerald: 'bg-emerald-50 text-emerald-600', amber: 'bg-amber-50 text-amber-600', rose: 'bg-rose-50 text-rose-600', sky: 'bg-sky-50 text-sky-600' }
  return (
    <Link to={to} className="group flex min-w-0 flex-col rounded-xl border border-slate-200/80 bg-white p-4 shadow-card transition hover:border-slate-300 hover:shadow-md" data-testid={testId}>
      <span className="flex items-center justify-between gap-2">
        <span className="text-[13px] font-medium text-slate-500">{label}</span>
        <span className={cn('flex size-8 items-center justify-center rounded-lg', tones[tone])}><Icon className="size-4" aria-hidden="true" /></span>
      </span>
      <span className="mt-2 truncate text-2xl font-semibold tracking-tight text-slate-900 tabular-nums">{value}</span>
      <span className="mt-1 truncate text-xs text-slate-500">{hint}</span>
    </Link>
  )
}

export default function GuardianDashboardPage() {
  const { user } = useAuth()
  const { children, child, select } = useGuardian()
  const [state, setState] = useState({ loading: true, error: null, o: null })
  const [dash, setDash] = useState(null)
  const [localToday] = useState(() => new Date().toLocaleDateString('en-CA'))
  useEffect(() => {
    let live = true
    guardianApi.overview(child.id)
      .then((o) => live && setState({ loading: false, error: null, o }))
      .catch((err) => live && setState({ loading: false, error: getErrorMessage(err), o: null }))
    guardianApi.dashboard().then((d) => live && setDash(d)).catch(() => {})
    return () => { live = false }
  }, [child.id])
  const o = state.o
  const notices = dash?.notices
  const today = dash?.today ?? localToday

  return (
    <div className="space-y-6 animate-fade-in">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight text-slate-900">{greeting()}, {user.first_name}</h1>
        <p className="mt-1 text-sm text-slate-500">
          {children.length === 1 ? 'Here is how your child is doing at school.' : `You have ${children.length} children at the school. Choose one above to see their day.`}
        </p>
      </div>

      {children.length > 1 && (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3" data-testid="children-cards">
          {children.map((c) => (
            <Card key={c.id} className={cn('flex items-center gap-3 p-4', c.id === child.id && 'ring-2 ring-brand-500/30')}>
              <ChildAvatar child={c} />
              <div className="min-w-0 flex-1">
                <p className="truncate font-semibold text-slate-900">{c.full_name}</p>
                <p className="truncate text-xs text-slate-500">{c.admission_number} · {c.enrollment?.academic_year.name ?? 'No current enrollment'}</p>
                <p className="truncate text-xs text-slate-500">{enrollmentLine(c.enrollment)}</p>
              </div>
              {c.id === child.id ? (
                <span className="text-xs font-medium text-brand-700">Showing</span>
              ) : (
                <button type="button" onClick={() => select(c.id)} className="text-sm font-medium text-brand-700 hover:underline">View</button>
              )}
            </Card>
          ))}
        </div>
      )}

      {state.error ? (
        <Card><ErrorState title="Couldn't load the overview" message={state.error} /></Card>
      ) : state.loading ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-28" />)}</div>
      ) : (
        <>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4" data-testid="child-tiles">
            <Tile icon={CalendarCheck2} label="Attendance" to="/guardian/attendance" tone="emerald" testId="tile-attendance"
              value={formatPercent(o.attendance.stats.percentage)}
              hint={o.attendance.academic_year ? `${o.attendance.stats.present} present · ${o.attendance.stats.absent} absent · ${o.attendance.academic_year.name}` : 'No attendance recorded yet'} />
            <Tile icon={Award} label="Latest result" to={o.latest_result ? `/guardian/results/${o.latest_result.id}` : '/guardian/results'} tone="brand" testId="tile-result"
              value={o.latest_result ? `GPA ${formatGpa(o.latest_result.gpa)}` : '—'}
              hint={o.latest_result ? `${o.latest_result.examination?.name ?? 'Examination'} · Grade ${o.latest_result.overall_grade}` : 'No published results yet'} />
            <Tile icon={CalendarClock} label="Next examination" to="/guardian/exams" tone="sky" testId="tile-exam"
              value={o.upcoming_exams[0]?.next_paper ? inDays(daysUntil(o.upcoming_exams[0].next_paper.exam_date, today)) : '—'}
              hint={o.upcoming_exams[0] ? `${o.upcoming_exams[0].examination.name}${o.upcoming_exams[0].next_paper ? ` · ${o.upcoming_exams[0].next_paper.subject.name}` : ''}` : 'No upcoming examinations'} />
            <Tile icon={Wallet} label="Fees due" to="/guardian/fees" tone={paisa(o.fees.overdue) > 0 ? 'rose' : 'amber'} testId="tile-fees"
              value={money(o.fees.outstanding)}
              hint={paisa(o.fees.overdue) > 0 ? `${money(o.fees.overdue)} overdue` : paisa(o.fees.outstanding) > 0 ? 'Nothing overdue' : 'All paid'} />
          </div>

          <div className="grid gap-6 lg:grid-cols-3">
            <Card className="min-w-0 lg:col-span-2">
              <CardHeader title="Today's classes" description={o.today_routine ? `${o.today_routine.class.name} · Section ${o.today_routine.section}` : undefined}
                action={<Link to="/guardian/routine" className="text-sm font-medium text-brand-700 hover:underline">Full week</Link>} />
              {!o.today_routine ? (
                <EmptyState icon={Clock3} title="No class routine published yet" className="py-8" />
              ) : o.today_routine.periods.length === 0 ? (
                <EmptyState icon={Coffee} title="No classes today" description="Today isn't a school day for this class." className="py-8" />
              ) : (
                <ol className="divide-y divide-slate-100" data-testid="today-classes">
                  {o.today_routine.periods.map((p, i) => (
                    <li key={i} className="flex items-center gap-4 px-5 py-2.5 text-sm sm:px-6">
                      <span className="w-24 shrink-0 text-slate-500 tabular-nums">{p.start_time}–{p.end_time}</span>
                      {p.entry_type === 'break' ? (
                        <span className="flex items-center gap-1.5 text-slate-500"><Coffee className="size-3.5" aria-hidden="true" />{p.label || 'Break'}</span>
                      ) : (
                        <span className="min-w-0"><span className="font-medium text-slate-900">{p.subject?.name}</span>
                          {p.teacher && <span className="block truncate text-xs text-slate-500">{p.teacher.full_name}{p.room_number ? ` · ${p.room_number}` : ''}</span>}</span>
                      )}
                    </li>
                  ))}
                </ol>
              )}
            </Card>
            <Card className="min-w-0">
              <CardHeader title="Recent attendance" action={<Link to="/guardian/attendance" className="text-sm font-medium text-brand-700 hover:underline">History</Link>} />
              {o.attendance.recent.length === 0 ? (
                <EmptyState icon={CalendarCheck2} title="Nothing recorded yet" className="py-8" />
              ) : (
                <ul className="divide-y divide-slate-100">
                  {o.attendance.recent.slice(0, 6).map((a) => (
                    <li key={a.date} className="flex items-center justify-between gap-3 px-5 py-2.5 text-sm sm:px-6">
                      <span className="text-slate-700">{formatDate(a.date)}</span>
                      <AttendanceStatusBadge status={a.status} />
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <Card className="min-w-0">
              <CardHeader title="Upcoming examinations" action={<Link to="/guardian/exams" className="text-sm font-medium text-brand-700 hover:underline">Schedule</Link>} />
              {o.upcoming_exams.length === 0 ? (
                <EmptyState icon={CalendarClock} title="No upcoming examinations" className="py-8" />
              ) : (
                <ul className="divide-y divide-slate-100">
                  {o.upcoming_exams.map((u) => (
                    <li key={u.examination.id} className="px-5 py-3 text-sm sm:px-6">
                      <Link to={`/guardian/exams?exam=${u.examination.id}`} className="font-medium text-slate-900 hover:underline">{u.examination.name}</Link>
                      <p className="text-xs text-slate-500">{formatDate(u.examination.start_date)} – {formatDate(u.examination.end_date)} · {u.papers} paper{u.papers === 1 ? '' : 's'}</p>
                      {u.next_paper && <p className="mt-1 text-xs text-sky-700">Next: {u.next_paper.subject.name}, {formatDate(u.next_paper.exam_date)} at {u.next_paper.start_time}</p>}
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <Card className="min-w-0">
              <CardHeader title="Latest result" action={<Link to="/guardian/results" className="text-sm font-medium text-brand-700 hover:underline">All results</Link>} />
              {!o.latest_result ? (
                <EmptyState icon={Award} title="No published results yet" description="Results appear here once the school publishes them." className="py-8" />
              ) : (
                <div className="space-y-2 p-5 sm:p-6">
                  <p className="font-medium text-slate-900">{o.latest_result.examination?.name}</p>
                  <div className="flex items-center gap-3">
                    <GradeText grade={o.latest_result.overall_grade} className="text-3xl" />
                    <span className="text-sm text-slate-600">GPA <span className="font-semibold tabular-nums">{formatGpa(o.latest_result.gpa)}</span></span>
                    <PassFailBadge passed={o.latest_result.passed} />
                  </div>
                  <Link to={`/guardian/results/${o.latest_result.id}`} className="inline-flex items-center gap-1 text-sm font-medium text-brand-700 hover:underline">Subject-wise marks <ArrowRight className="size-3.5" aria-hidden="true" /></Link>
                </div>
              )}
            </Card>
            <Card className="min-w-0">
              <CardHeader title="Recent payments" action={<Link to="/guardian/fees" className="text-sm font-medium text-brand-700 hover:underline">Fees</Link>} />
              {o.fees.recent_payments.length === 0 ? (
                <EmptyState icon={Wallet} title="No payments yet" className="py-8" />
              ) : (
                <ul className="divide-y divide-slate-100">
                  {o.fees.recent_payments.slice(0, 4).map((p) => (
                    <li key={p.id} className="flex items-center justify-between gap-3 px-5 py-2.5 text-sm sm:px-6">
                      <Link to={`/guardian/receipts/${p.id}`} className="min-w-0"><span className="block font-medium text-slate-900 hover:underline">{money(p.amount)}</span>
                        <span className="text-xs text-slate-500">{formatDate(p.payment_date)} · {methodLabel(p.method)}</span></Link>
                      <PaymentStatusBadge status={p.status} />
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <Card className="min-w-0">
              <CardHeader title="School notices" />
              <EmptyState icon={BellRing} title={notices?.status === 'available' ? 'No notices' : 'Notices are coming soon'}
                description="School notices will appear here once the school starts publishing them in Classora." className="py-8" />
            </Card>
          </div>
        </>
      )}
    </div>
  )
}
