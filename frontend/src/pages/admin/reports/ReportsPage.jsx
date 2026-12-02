import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import {
  BookOpenCheck, CalendarCheck2, ChevronRight, ClipboardList, Clock3, GraduationCap, HandCoins, Megaphone, Presentation, UsersRound, Wallet,
} from 'lucide-react'
import { academicYearsApi, reportsApi } from '../../../api/services'
import { getErrorMessage } from '../../../api/client'
import { Card, ErrorState, PageHeader, Skeleton, StatCard } from '../../../components/ui/Display'
import { Select } from '../../../components/ui/Field'
import { CATEGORY_DESCRIPTIONS, formatCell, formatPercentValue, loadCatalog } from '../../../lib/reports'
import { formatNumber } from '../../../lib/utils'

const CATEGORY_ICONS = {
  students: GraduationCap, teachers: Presentation, attendance: CalendarCheck2, examinations: BookOpenCheck, routines: Clock3,
  finance: Wallet, accounts: UsersRound, notices: Megaphone,
}

/** Reports & analytics: headline figures and the report catalogue. */
export default function ReportsPage() {
  const [years, setYears] = useState([])
  const [year, setYear] = useState('')
  const [overview, setOverview] = useState({ loading: true, error: null, data: null })
  const [catalog, setCatalog] = useState({ error: null, list: null })

  useEffect(() => {
    academicYearsApi.list({ page_size: 100 }).then((r) => setYears(r.years)).catch(() => {})
    loadCatalog().then((list) => setCatalog({ error: null, list })).catch((err) => setCatalog({ error: getErrorMessage(err), list: null }))
  }, [])
  useEffect(() => {
    let live = true
    Promise.resolve().then(() => live && setOverview((o) => ({ ...o, loading: true })))
    reportsApi.overview(year ? { academic_year_id: year } : {})
      .then((data) => live && setOverview({ loading: false, error: null, data }))
      .catch((err) => live && setOverview({ loading: false, error: getErrorMessage(err), data: null }))
    return () => { live = false }
  }, [year])

  const o = overview.data
  const n = (v) => (v == null ? '—' : formatNumber(v))
  return (
    <div className="space-y-8 animate-fade-in">
      <PageHeader title="Reports & analytics" description="School-wide reports built from each module's own records. Every report can be filtered, exported to CSV and printed."
        actions={
          <Select aria-label="Academic year" value={year} onChange={(e) => setYear(e.target.value)} className="w-56" data-testid="overview-year">
            <option value="">Current academic year</option>
            {years.map((y) => <option key={y.id} value={y.id}>{y.name}</option>)}
          </Select>
        } />
      {overview.error ? <Card><ErrorState title="Couldn't load the overview" message={overview.error} /></Card> : (
        <section aria-label="Overview" className="space-y-3">
          <p className="text-sm text-slate-500" data-testid="overview-year-label">
            {o?.academic_year ? `Academic year ${o.academic_year.name}` : overview.loading ? ' ' : 'No current academic year — year-based figures are empty.'}
          </p>
          <div className="grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-6" data-testid="report-overview">
            <StatCard label="Students" value={n(o?.total_students)} hint={o ? `${formatNumber(o.active_students)} active` : null} icon={GraduationCap} tone="brand" loading={overview.loading} />
            <StatCard label="Teachers" value={n(o?.total_teachers)} icon={Presentation} loading={overview.loading} />
            <StatCard label="Guardians" value={n(o?.total_guardians)} icon={UsersRound} loading={overview.loading} />
            <StatCard label="Classes / sections" value={o ? `${formatNumber(o.total_classes)} / ${formatNumber(o.total_sections)}` : '—'} hint={o ? `${formatNumber(o.enrolled_students)} enrolled` : null} icon={ClipboardList} loading={overview.loading} />
            <StatCard label="Published exams" value={n(o?.published_examinations)} hint={o ? `${formatNumber(o.published_results)} published results` : null} icon={BookOpenCheck} loading={overview.loading} />
            <StatCard label="Average attendance" value={o ? formatPercentValue(o.average_attendance) : '—'} hint={o?.attendance_days ? `${o.attendance_days} days recorded` : 'No attendance recorded'} icon={CalendarCheck2} tone="emerald" loading={overview.loading} />
            <StatCard label="Outstanding fees" value={o?.outstanding_fees != null ? formatCell(o.outstanding_fees, 'money') : '—'} hint="Unpaid invoice balances" icon={HandCoins} tone="amber" loading={overview.loading} />
            <StatCard label="Collected payments" value={o?.collected_payments != null ? formatCell(o.collected_payments, 'money') : '—'}
              hint={o?.collected_from ? `${o.collected_from} to ${o.collected_to}` : 'No academic year selected'} icon={Wallet} tone="emerald" loading={overview.loading} />
            <StatCard label="Published notices" value={n(o?.published_notices)} icon={Megaphone} loading={overview.loading} />
          </div>
        </section>
      )}
      {catalog.error ? <Card><ErrorState title="Couldn't load the reports" message={catalog.error} /></Card> : !catalog.list ? <Skeleton className="h-96" /> : (
        <div className="grid gap-5 lg:grid-cols-2" data-testid="report-catalog">
          {catalog.list.map((cat) => {
            const Icon = CATEGORY_ICONS[cat.key] ?? ClipboardList
            return (
              <Card key={cat.key} className="overflow-hidden">
                <div className="flex items-start gap-3 border-b border-slate-100 px-5 py-4">
                  <span className="flex size-9 items-center justify-center rounded-lg bg-brand-50 text-brand-600"><Icon className="size-4" aria-hidden="true" /></span>
                  <div>
                    <h2 className="font-semibold text-slate-900">{cat.title}</h2>
                    <p className="text-xs text-slate-500">{CATEGORY_DESCRIPTIONS[cat.key]}</p>
                  </div>
                </div>
                <ul className="divide-y divide-slate-100">
                  {cat.reports.map((r) => (
                    <li key={r.key}>
                      <Link to={`/admin/reports/${r.key}`} className="flex items-center justify-between gap-3 px-5 py-3 hover:bg-slate-50" data-testid="report-link">
                        <span className="min-w-0">
                          <span className="block text-sm font-medium text-slate-900">{r.title}</span>
                          <span className="block truncate text-xs text-slate-500">{r.description}</span>
                        </span>
                        <ChevronRight className="size-4 shrink-0 text-slate-400" aria-hidden="true" />
                      </Link>
                    </li>
                  ))}
                </ul>
              </Card>
            )
          })}
        </div>
      )}
    </div>
  )
}
