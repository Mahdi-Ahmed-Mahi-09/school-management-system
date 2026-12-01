import { useEffect, useMemo, useState } from 'react'
import { CalendarCheck2, ChevronLeft, ChevronRight } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { AttendanceStatusBadge } from '../../components/attendance/AttendanceBadges'
import { useGuardian } from '../../components/guardian/GuardianPortal'
import { Button } from '../../components/ui/Button'
import { Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { Pagination } from '../../components/ui/Pagination'
import { ATTENDANCE_STATUSES, ATTENDANCE_STATUS_META, UNMARKED_META, formatPercent, monthLabel } from '../../lib/attendance'
import { DAY_SHORT, DAYS } from '../../lib/routines'
import { cn, formatDate } from '../../lib/utils'

const lastDay = (key) => {
  const [y, m] = key.split('-').map(Number)
  return `${key}-${String(new Date(Date.UTC(y, m, 0)).getUTCDate()).padStart(2, '0')}`
}
const shiftMonth = (key, by) => {
  const [y, m] = key.split('-').map(Number)
  const d = new Date(Date.UTC(y, m - 1 + by, 1))
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`
}

function Stat({ label, value, tone }) {
  return (
    <div className="rounded-lg bg-slate-50 px-3 py-2.5 ring-1 ring-slate-200/70">
      <dt className="text-xs text-slate-500">{label}</dt>
      <dd className={cn('mt-0.5 text-xl font-semibold tabular-nums', tone)}>{value}</dd>
    </div>
  )
}

/** A month calendar; days without a record are "unmarked", never absent. */
function MonthCalendar({ month, records }) {
  const byDate = new Map(records.map((r) => [r.date, r]))
  const [y, m] = month.split('-').map(Number)
  const first = new Date(Date.UTC(y, m - 1, 1)).getUTCDay()
  const days = new Date(Date.UTC(y, m, 0)).getUTCDate()
  const cells = [...Array(first).fill(null), ...Array.from({ length: days }, (_, i) => i + 1)]
  return (
    <div data-testid="attendance-calendar">
      <div className="grid grid-cols-7 gap-1 text-center text-[11px] font-medium text-slate-500">
        {DAY_SHORT.map((d) => <div key={d}>{d}</div>)}
      </div>
      <div className="mt-1 grid grid-cols-7 gap-1">
        {cells.map((d, i) => {
          if (!d) return <div key={`b${i}`} />
          const date = `${month}-${String(d).padStart(2, '0')}`
          const r = byDate.get(date)
          const meta = r ? ATTENDANCE_STATUS_META[r.status] : null
          return (
            <div key={date} title={`${formatDate(date)}: ${meta?.label ?? UNMARKED_META.label}`} data-status={r?.status ?? 'unmarked'}
              className={cn('flex aspect-square min-h-9 flex-col items-center justify-center rounded-lg text-xs ring-1 ring-inset', meta ? meta.badge : 'bg-white text-slate-400 ring-slate-100')}>
              <span className="font-medium tabular-nums">{d}</span>
              {meta && <span className="text-[10px] font-semibold">{meta.short}</span>}
            </div>
          )
        })}
      </div>
      <ul className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-slate-600">
        {[...ATTENDANCE_STATUSES.map((s) => ATTENDANCE_STATUS_META[s]), UNMARKED_META].map((m) => (
          <li key={m.label} className="flex items-center gap-1.5"><span className={cn('size-2 rounded-full', m.dot)} aria-hidden="true" />{m.label}</li>
        ))}
      </ul>
    </div>
  )
}

export default function ChildAttendancePage() {
  const { child } = useGuardian()
  const [year, setYear] = useState('')
  const [sum, setSum] = useState({ loading: true, error: null, s: null })
  const [month, setMonth] = useState(null)
  const [monthRecs, setMonthRecs] = useState({ loading: true, records: [] })
  const [filters, setFilters] = useState({ status: '', from: '', to: '', page: 1 })
  const [list, setList] = useState({ loading: true, error: null, records: [], meta: null })

  useEffect(() => {
    setSum((x) => ({ ...x, loading: true, error: null }))
    guardianApi.attendanceSummary(child.id, { academic_year_id: year || undefined })
      .then((s) => {
        setSum({ loading: false, error: null, s })
        setMonth(s.months.length ? s.months[s.months.length - 1].month : null)
      })
      .catch((err) => setSum({ loading: false, error: getErrorMessage(err), s: null }))
  }, [child.id, year])
  const yearId = sum.s?.academic_year?.id
  useEffect(() => {
    if (!month) return
    setMonthRecs({ loading: true, records: [] })
    guardianApi.attendance(child.id, { from: `${month}-01`, to: lastDay(month), page_size: 31 })
      .then(({ records }) => setMonthRecs({ loading: false, records }))
      .catch(() => setMonthRecs({ loading: false, records: [] }))
  }, [child.id, month])
  const query = useMemo(() => ({ academic_year_id: yearId, status: filters.status || undefined, from: filters.from || undefined, to: filters.to || undefined, page: filters.page, page_size: 15 }), [yearId, filters])
  useEffect(() => {
    if (!yearId) {
      setList({ loading: false, error: null, records: [], meta: null })
      return
    }
    const c = new AbortController()
    setList((x) => ({ ...x, loading: true, error: null }))
    guardianApi.attendance(child.id, query, { signal: c.signal })
      .then(({ records, meta }) => setList({ loading: false, error: null, records, meta }))
      .catch((err) => !c.signal.aborted && setList({ loading: false, error: getErrorMessage(err), records: [], meta: null }))
    return () => c.abort()
  }, [child.id, query, yearId])

  const s = sum.s
  const months = s?.months.map((x) => x.month) ?? []
  const monthStats = s?.months.find((x) => x.month === month)
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Attendance" description="Attendance is (present + late) ÷ (present + absent + late). Leave and days without a record don't count."
        actions={s?.academic_years?.length > 1 && (
          <Select label="Academic year" value={year || yearId || ''} onChange={(e) => setYear(e.target.value)} className="sm:w-48">
            {s.academic_years.map((y) => <option key={y.id} value={y.id}>{y.name}</option>)}
          </Select>
        )} />
      {sum.error ? <Card><ErrorState title="Couldn't load attendance" message={sum.error} /></Card> : sum.loading ? <Skeleton className="h-48" /> : !s.academic_year ? (
        <Card><EmptyState icon={CalendarCheck2} title="No attendance recorded yet" description="Records appear once teachers take attendance." /></Card>
      ) : (
        <>
          <Card className="p-5 sm:p-6">
            <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
              <div className="sm:w-48">
                <p className="text-sm text-slate-500">{s.academic_year.name}</p>
                <p className="text-4xl font-semibold tracking-tight text-slate-900 tabular-nums" data-testid="attendance-percentage">{formatPercent(s.stats.percentage)}</p>
                <p className="text-xs text-slate-500">{s.stats.marked} days recorded</p>
              </div>
              <dl className="grid flex-1 grid-cols-2 gap-3 sm:grid-cols-4">
                <Stat label="Present" value={s.stats.present} tone="text-emerald-700" />
                <Stat label="Absent" value={s.stats.absent} tone="text-rose-700" />
                <Stat label="Late" value={s.stats.late} tone="text-amber-700" />
                <Stat label="Leave" value={s.stats.leave} tone="text-sky-700" />
              </dl>
            </div>
          </Card>
          <div className="grid gap-6 lg:grid-cols-5">
            <Card className="min-w-0 lg:col-span-2">
              <CardHeader title={month ? monthLabel(month) : 'Month'} description={monthStats ? `${formatPercent(monthStats.percentage)} · ${monthStats.present} present, ${monthStats.absent} absent` : undefined}
                action={month && (
                  <div className="flex gap-1">
                    <Button size="icon" variant="ghost" aria-label="Previous month" onClick={() => setMonth(shiftMonth(month, -1))} disabled={!months.length || month <= months[0]}><ChevronLeft className="size-4" /></Button>
                    <Button size="icon" variant="ghost" aria-label="Next month" onClick={() => setMonth(shiftMonth(month, 1))} disabled={!months.length || month >= months[months.length - 1]}><ChevronRight className="size-4" /></Button>
                  </div>
                )} />
              <div className="p-4 sm:p-5">{monthRecs.loading ? <Skeleton className="h-64" /> : month ? <MonthCalendar month={month} records={monthRecs.records} /> : null}</div>
            </Card>
            <Card className="min-w-0 lg:col-span-3">
              <CardHeader title="History" />
              <div className="flex flex-col flex-wrap gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-end sm:px-6">
                <Select label="Status" value={filters.status} onChange={(e) => setFilters({ ...filters, status: e.target.value, page: 1 })} className="sm:w-36">
                  <option value="">All</option>
                  {ATTENDANCE_STATUSES.map((x) => <option key={x} value={x}>{ATTENDANCE_STATUS_META[x].label}</option>)}
                </Select>
                <Input label="From" type="date" value={filters.from} onChange={(e) => setFilters({ ...filters, from: e.target.value, page: 1 })} className="sm:w-40" />
                <Input label="To" type="date" value={filters.to} onChange={(e) => setFilters({ ...filters, to: e.target.value, page: 1 })} className="sm:w-40" />
              </div>
              {list.error ? <ErrorState title="Couldn't load records" message={list.error} /> : list.loading ? <div className="p-6"><Skeleton className="h-32" /></div> : list.records.length === 0 ? (
                <EmptyState icon={CalendarCheck2} title="No records match" className="py-8" />
              ) : (
                <>
                  <ul className="divide-y divide-slate-100" data-testid="attendance-history">
                    {list.records.map((r) => (
                      <li key={r.date} className="flex items-center justify-between gap-3 px-5 py-2.5 text-sm sm:px-6" data-testid="attendance-row">
                        <span className="min-w-0"><span className="font-medium text-slate-800">{formatDate(r.date)}</span>
                          <span className="ml-2 text-xs text-slate-500">{DAYS[new Date(`${r.date}T00:00:00`).getDay()]}</span>
                          {r.remarks && <span className="block truncate text-xs text-slate-500">{r.remarks}</span>}</span>
                        <AttendanceStatusBadge status={r.status} />
                      </li>
                    ))}
                  </ul>
                  {list.meta && <Pagination page={list.meta.page} pageSize={list.meta.page_size} total={list.meta.total} totalPages={list.meta.total_pages} onPageChange={(p) => setFilters({ ...filters, page: p })} />}
                </>
              )}
            </Card>
          </div>
        </>
      )}
    </div>
  )
}
