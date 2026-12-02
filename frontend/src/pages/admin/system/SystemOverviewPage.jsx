import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Activity, CalendarCheck2, Database, GraduationCap, HeartPulse, RefreshCw, ScrollText, ServerCog, Wallet } from 'lucide-react'
import { getErrorMessage } from '../../../api/client'
import { systemApi } from '../../../api/services'
import { Button } from '../../../components/ui/Button'
import { Badge, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../../components/ui/Display'
import { formatCell, formatPercentValue, humanize } from '../../../lib/reports'
import { cn, formatDateTime, formatNumber, formatRelative } from '../../../lib/utils'

const HEALTH_META = {
  HEALTHY: { label: 'Healthy', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15', dot: 'bg-emerald-500' },
  DEGRADED: { label: 'Degraded', badge: 'bg-amber-50 text-amber-800 ring-amber-600/20', dot: 'bg-amber-500' },
  UNAVAILABLE: { label: 'Unavailable', badge: 'bg-rose-50 text-rose-700 ring-rose-600/15', dot: 'bg-rose-500' },
}

function HealthBadge({ status }) {
  const m = HEALTH_META[status]
  return m ? <Badge className={m.badge} dot={m.dot}>{m.label}</Badge> : null
}

function Figures({ title, icon: Icon, items, testId, children }) {
  return (
    <Card data-testid={testId}>
      <CardHeader title={<span className="flex items-center gap-2"><Icon className="size-4 text-brand-600" aria-hidden="true" />{title}</span>} />
      <dl className="grid grid-cols-2 gap-x-4 gap-y-4 px-5 pb-5 sm:grid-cols-3 sm:px-6">
        {items.map(([label, value]) => (
          <div key={label} className="min-w-0">
            <dt className="text-xs text-slate-500">{label}</dt>
            <dd className="mt-0.5 text-lg font-semibold tabular-nums text-slate-900">{value}</dd>
          </div>
        ))}
      </dl>
      {children}
    </Card>
  )
}

/** The administrative system overview: school figures, health and recent activity. */
export default function SystemOverviewPage() {
  const [s, setS] = useState({ loading: true, error: null, data: null })
  const [checking, setChecking] = useState(false)
  const load = useCallback(() => {
    systemApi.overview().then((data) => setS({ loading: false, error: null, data })).catch((err) => setS({ loading: false, error: getErrorMessage(err), data: null }))
  }, [])
  useEffect(load, [load])
  const recheck = async () => {
    setChecking(true)
    try {
      const health = await systemApi.health()
      setS((x) => ({ ...x, data: { ...x.data, health } }))
    } catch (err) {
      setS((x) => ({ ...x, data: { ...x.data, health: { status: 'UNAVAILABLE', checks: [{ key: 'api', label: 'Backend API', status: 'UNAVAILABLE', detail: getErrorMessage(err) }] } } }))
    } finally {
      setChecking(false)
    }
  }
  if (s.error) return <Card><ErrorState title="Couldn't load the system overview" message={s.error} onRetry={load} /></Card>
  if (s.loading) return <Skeleton className="h-[32rem]" />
  const d = s.data
  const st = d.statistics
  const ac = d.academic
  const at = d.attendance
  const fi = d.finance
  const op = d.operations
  const n = formatNumber
  const money = (v) => formatCell(v, 'money')
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="System overview" description={d.academic_year ? `School-wide figures for ${d.academic_year.name}, taken from each module's records.` : 'No current academic year — year-based figures are empty.'}
        actions={<Link to="/admin/reports" className="text-sm font-medium text-brand-700 hover:underline">Open reports</Link>} />

      <Card data-testid="system-health">
        <CardHeader title={<span className="flex items-center gap-2"><HeartPulse className="size-4 text-brand-600" aria-hidden="true" />System health <HealthBadge status={d.health.status} /></span>}
          description={`Checked ${formatDateTime(d.health.checked_at)}. Only components that were actually checked are listed.`}
          action={<Button size="sm" variant="secondary" icon={RefreshCw} loading={checking} onClick={recheck}>Check again</Button>} />
        <ul className="grid gap-3 px-5 pb-5 sm:grid-cols-3 sm:px-6">
          {d.health.checks.map((c) => (
            <li key={c.key} className="rounded-lg border border-slate-200 p-3" data-testid={`health-${c.key}`}>
              <p className="flex items-center justify-between gap-2 text-sm font-medium text-slate-900">{c.key === 'database' ? <Database className="size-4 text-slate-400" /> : <ServerCog className="size-4 text-slate-400" />}<span className="flex-1">{c.label}</span><HealthBadge status={c.status} /></p>
              <p className="mt-1 text-xs text-slate-500">{c.detail}</p>
            </li>
          ))}
        </ul>
        <p className="px-5 pb-5 text-xs text-slate-500 sm:px-6">
          {d.health.migration_version && <>Schema version {d.health.migration_version}. </>}
          {d.health.database_latency_ms != null && <>Database answered in {d.health.database_latency_ms} ms. </>}
          {d.health.last_successful_database_check && <>Last successful database check {formatDateTime(d.health.last_successful_database_check)}. </>}
          {d.health.app_version && <>Build {d.health.app_version}.</>}
        </p>
      </Card>

      <div className="grid gap-6 xl:grid-cols-2">
        <Figures title="School" icon={GraduationCap} testId="overview-school" items={[
          ['Students', `${n(st.total_students)} (${n(st.active_students)} active)`], ['Teachers', `${n(st.total_teachers)} (${n(st.active_teachers)} active)`],
          ['Guardians', n(st.total_guardians)], ['Classes', n(st.total_classes)], ['Sections', n(st.total_sections)], ['Subjects', n(st.total_subjects)],
          ['User accounts', `${n(st.total_users)} (${n(st.active_users)} active)`], ['Student accounts linked', n(st.linked_student_accounts)], ['Guardians with children', n(st.guardians_with_children)],
        ]} />
        <Figures title="Academic" icon={ScrollText} testId="overview-academic" items={[
          ['Enrolled students', n(ac.enrolled_students)], ['Examinations', n(ac.examinations)], ['Published', n(ac.published_examinations)],
          ['Upcoming', n(ac.upcoming_examinations)], ['Published results', n(ac.published_results)],
          ['Average GPA', ac.average_gpa != null ? Number(ac.average_gpa).toFixed(2) : '—'], ['Pass rate', ac.pass_percentage != null ? formatPercentValue(ac.pass_percentage) : '—'],
        ]} />
        {at.status === 'available' ? (
          <Figures title={`Attendance today (${at.date})`} icon={CalendarCheck2} testId="overview-attendance" items={[
            ['Present', n(at.present)], ['Absent', n(at.absent)], ['Late', n(at.late)], ['Leave', n(at.leave)], ['Unmarked', n(at.unmarked)],
            ['Attendance', formatPercentValue(at.percentage)], ['Sections complete', `${n(at.sections_completed)} of ${n(at.sections)}`],
          ]} />
        ) : <Card data-testid="overview-attendance"><EmptyState icon={CalendarCheck2} title="Attendance isn't available" description="Set a current academic year to see today's attendance." className="py-10" /></Card>}
        {fi.status === 'available' ? (
          <Figures title="Finance" icon={Wallet} testId="overview-finance" items={[
            ['Total invoiced (charges)', money(fi.total_invoiced)], ['Collected this month', money(fi.collected_this_month)], ['Outstanding dues', money(fi.outstanding)],
            ['Overdue', money(fi.overdue)], ['Expenses this month', money(fi.expenses_this_month)], ['Net cash flow this month', money(fi.net_cash_flow_this_month)],
          ]}>
            <p className="px-5 pb-5 text-xs text-slate-500 sm:px-6">Invoiced amounts are charges, not cash; collections count cleared payments only.</p>
          </Figures>
        ) : <Card><EmptyState icon={Wallet} title="Finance isn't available" className="py-10" /></Card>}
        <Figures title="Operations" icon={Activity} testId="overview-operations" items={[
          ['Active teacher assignments', n(op.active_teacher_assignments)], ['Published routines', n(op.published_routines)], ['Active fee structures', n(op.active_fee_structures)],
          ['Published notices', n(op.published_notices)], ['Scheduled notices', n(op.scheduled_notices)], ['Unread notifications', n(op.unread_notifications)],
        ]} />
        <Card data-testid="recent-activity">
          <CardHeader title="Recent activity" action={<Link to="/admin/audit-logs" className="text-sm font-medium text-brand-700 hover:underline">Audit log</Link>} />
          {d.recent_activity.length === 0 ? <EmptyState icon={ScrollText} title="No activity recorded yet" className="py-8" /> : (
            <ul className="divide-y divide-slate-100">
              {d.recent_activity.map((e) => (
                <li key={e.id} className="px-5 py-2.5 text-sm sm:px-6">
                  <p className="text-slate-900">{e.summary}</p>
                  <p className={cn('text-xs text-slate-500')}>{humanize(e.module)} · {e.actor?.name ?? 'System'} · {formatRelative(e.created_at)}</p>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </div>
  )
}
