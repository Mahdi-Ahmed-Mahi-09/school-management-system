import { useEffect, useMemo, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { ArrowLeft, Download, FileSpreadsheet, Play, Printer } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../../api/client'
import { reportsApi } from '../../../api/services'
import { ChartTooltip } from '../../../components/dashboard/ChartParts'
import { axisProps, BRAND, gridProps } from '../../../components/dashboard/chartTheme'
import { ReportFilters } from '../../../components/reports/ReportFilters'
import { Button } from '../../../components/ui/Button'
import { buttonClasses } from '../../../components/ui/buttonStyles'
import { Alert, Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../../components/ui/Display'
import { Pagination } from '../../../components/ui/Pagination'
import { useToast } from '../../../components/ui/Toast'
import { useAuth } from '../../../hooks/useAuth'
import { displaySetting, schoolIdentity } from '../../../lib/display'
import { formatCell, formatPercentValue, loadCatalog, lowAttendance, saveBlob } from '../../../lib/reports'
import { PERMISSIONS } from '../../../lib/roles'
import { cn, formatDateTime } from '../../../lib/utils'


const paramsFrom = (sp) => Object.fromEntries([...sp.entries()].filter(([k, v]) => v !== '' && !k.startsWith('__') && k !== 'page' && k !== 'page_size'))

function PrintHeader({ report }) {
  const school = schoolIdentity()
  const showSchool = displaySetting('reports.print_school_header') && school?.configured
  return (
    <div className="hidden print:block" data-testid="print-header">
      {showSchool && (
        <div className="mb-3 flex items-center gap-3 border-b border-slate-300 pb-3">
          {school.has_logo && <img src="/api/v1/settings/school-logo" alt="" className="size-12 object-contain" />}
          <div>
            <p className="text-lg font-semibold">{school.name}</p>
            <p className="text-xs text-slate-600">{[school.address, school.phone, school.email, school.website].filter(Boolean).join(' · ')}</p>
          </div>
        </div>
      )}
      <h1 className="text-xl font-semibold">{report.title}</h1>
      <p className="mt-1 text-xs text-slate-600">
        {report.filters.length ? report.filters.map((f) => `${f.label}: ${f.value}`).join(' · ') : 'No filters'} · Generated {formatDateTime(report.generated_at)}
      </p>
    </div>
  )
}

function ReportChart({ report }) {
  const { chart, rows } = report
  if (!chart || rows.length < 2 || rows.length > 40) return null
  const data = rows.map((r) => ({ x: String(r[chart.x] ?? '—'), y: r[chart.y] == null ? 0 : Number(r[chart.y]) }))
  const fmt = (v) => (chart.type === 'percent' ? formatPercentValue(v) : chart.type === 'money' ? formatCell(String(v), 'money') : formatCell(v, 'number'))
  return (
    <Card className="p-5 print:hidden" data-testid="report-chart">
      <p className="mb-3 text-sm font-medium text-slate-700">{chart.y_label}</p>
      <div className="h-64">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={data} margin={{ left: 0, right: 8, top: 4, bottom: 4 }}>
            <CartesianGrid {...gridProps} />
            <XAxis dataKey="x" {...axisProps} interval={0} angle={data.length > 8 ? -30 : 0} textAnchor={data.length > 8 ? 'end' : 'middle'} height={data.length > 8 ? 60 : 30} />
            <YAxis {...axisProps} width={56} tickFormatter={(v) => (chart.type === 'percent' ? `${v}%` : chart.type === 'money' ? Intl.NumberFormat(undefined, { notation: 'compact' }).format(v) : v)}
              domain={chart.type === 'percent' ? [0, 100] : [0, 'auto']} />
            <Tooltip content={<ChartTooltip valueFormatter={fmt} />} cursor={{ fill: '#f1f5f9' }} />
            <Bar dataKey="y" name={chart.y_label} fill={BRAND} radius={[4, 4, 0, 0]} maxBarSize={44} />
          </BarChart>
        </ResponsiveContainer>
      </div>
    </Card>
  )
}

/** One report: filters (applied on the server), summary, table, CSV export and print. */
export default function ReportViewerPage() {
  const { key } = useParams()
  const { can } = useAuth()
  const toast = useToast()
  const [sp, setSp] = useSearchParams()
  const [def, setDef] = useState(null)
  const [catalogError, setCatalogError] = useState(null)
  const [draft, setDraft] = useState(() => Object.fromEntries(sp.entries()))
  const [s, setS] = useState({ loading: false, error: null, errors: {}, report: null })
  const [exporting, setExporting] = useState(false)
  const page = Number(sp.get('page')) || 1
  const pageSize = Number(sp.get('page_size')) || Number(displaySetting('general.page_size')) || 25

  useEffect(() => {
    loadCatalog().then((cats) => {
      const found = cats.flatMap((c) => c.reports).find((r) => r.key === key)
      if (found) setDef(found)
      else setCatalogError("That report doesn't exist.")
    }).catch((err) => setCatalogError(getErrorMessage(err)))
  }, [key])

  const params = useMemo(() => paramsFrom(sp), [sp])
  const missing = def ? def.filters.filter((f) => f.required && !params[f.key] && !f.default) : []
  const ready = def && missing.length === 0

  useEffect(() => {
    if (!ready) return undefined
    const c = new AbortController()
    setS((x) => ({ ...x, loading: true, error: null, errors: {} }))
    reportsApi.run(key, { ...params, page, page_size: pageSize }, { signal: c.signal })
      .then((report) => setS({ loading: false, error: null, errors: {}, report }))
      .catch((err) => !c.signal.aborted && setS({ loading: false, error: getErrorMessage(err), errors: getFieldErrors(err), report: null }))
    return () => c.abort()
  }, [ready, key, params, page, pageSize])

  const generate = (e) => {
    e.preventDefault()
    const next = Object.fromEntries(Object.entries(draft).filter(([k, v]) => v !== '' && v != null && k !== 'page'))
    setSp(next)
  }
  const exportCsv = async () => {
    setExporting(true)
    try {
      saveBlob(await reportsApi.export(key, params), `${key}.csv`)
    } catch (err) {
      toast.error("Couldn't export the report", getErrorMessage(err))
    } finally {
      setExporting(false)
    }
  }

  if (catalogError) return <Card><ErrorState title="Report not available" message={catalogError} /></Card>
  if (!def) return <Skeleton className="h-96" />
  const report = s.report
  return (
    <div className="space-y-6 animate-fade-in">
      <Link to="/admin/reports" className={cn(buttonClasses('ghost', 'sm'), 'print:hidden')}><ArrowLeft className="size-4" aria-hidden="true" /> Reports</Link>
      <div className="print:hidden">
        <PageHeader title={def.title} description={`${def.description} Source: ${def.source}.`}
          actions={report && (
            <>
              {can(PERMISSIONS.REPORTS_EXPORT) && <Button variant="secondary" icon={Download} loading={exporting} onClick={exportCsv} data-testid="export-csv">Export CSV</Button>}
              <Button variant="secondary" icon={Printer} onClick={() => window.print()}>Print</Button>
            </>
          )} />
      </div>
      {def.filters.length > 0 && (
        <Card className="p-5 print:hidden">
          <form onSubmit={generate} className="space-y-4">
            <ReportFilters defs={def.filters} values={draft} onChange={setDraft} errors={s.errors} />
            <div className="flex justify-end"><Button type="submit" icon={Play} data-testid="generate-report">Generate report</Button></div>
          </form>
        </Card>
      )}
      {!ready ? (
        <Card><EmptyState icon={FileSpreadsheet} title="Choose the filters" description={`Select ${missing.map((f) => f.label.toLowerCase()).join(' and ')} to generate this report.`} className="py-12" /></Card>
      ) : s.error && !report ? (
        <Card><ErrorState title="Couldn't generate the report" message={s.error} /></Card>
      ) : !report ? (
        <Skeleton className="h-72" />
      ) : (
        <div className={cn('space-y-5', s.loading && 'opacity-60')} data-testid="report-result">
          <PrintHeader report={report} />
          {report.filters.length > 0 && (
            <p className="text-xs text-slate-500 print:hidden" data-testid="applied-filters">
              {report.filters.map((f) => `${f.label}: ${f.value}`).join(' · ')} · Generated {formatDateTime(report.generated_at)}
            </p>
          )}
          {report.summary.length > 0 && (
            <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5" data-testid="report-summary">
              {report.summary.map((st) => (
                <div key={st.label} className="rounded-xl border border-slate-200/80 bg-white p-4 shadow-card print:shadow-none">
                  <dt className="text-xs font-medium text-slate-500">{st.label}</dt>
                  <dd className="mt-1 text-lg font-semibold tabular-nums text-slate-900">{formatCell(st.value, st.type)}</dd>
                </div>
              ))}
            </dl>
          )}
          {report.notes.map((n) => <Alert key={n} tone="info" className="print:hidden">{n}</Alert>)}
          <ReportChart report={report} />
          <Card className="print:border-0 print:shadow-none">
            {report.rows.length === 0 ? (
              <EmptyState icon={FileSpreadsheet} title="No records match" description="Try different filters. Empty results are exported as a header row only." className="py-12" />
            ) : (
              <div className="relative overflow-x-auto print:overflow-visible">
                <table className="min-w-full text-sm print:text-[10px]" data-testid="report-table">
                  <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                    <tr>{report.columns.map((c) => <th key={c.key} className={cn('px-4 py-2.5 whitespace-nowrap first:pl-6', ['number', 'money', 'percent', 'decimal'].includes(c.type) && 'text-right')}>{c.label}</th>)}</tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {report.rows.map((row, i) => (
                      <tr key={i} className="hover:bg-slate-50" data-testid="report-row">
                        {report.columns.map((c) => (
                          <td key={c.key} className={cn('px-4 py-2.5 first:pl-6 text-slate-700', ['number', 'money', 'percent', 'decimal'].includes(c.type) && 'text-right tabular-nums whitespace-nowrap',
                            c.type === 'percent' && lowAttendance(c.key, row[c.key]) && 'font-medium text-rose-700')}>
                            {formatCell(row[c.key], c.type)}
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            {report.paged && (
              <div className="print:hidden">
                <Pagination page={report.page} pageSize={report.page_size} total={report.total} totalPages={Math.max(1, Math.ceil(report.total / report.page_size))}
                  onPageChange={(p) => setSp({ ...Object.fromEntries(sp.entries()), page: String(p) })} />
              </div>
            )}
          </Card>
          {report.paged && report.total > report.rows.length && <p className="hidden text-xs print:block">Showing {report.rows.length} of {report.total} rows. Export CSV for every row.</p>}
          {displaySetting('reports.print_footer') && <p className="hidden border-t border-slate-300 pt-2 text-xs print:block">{displaySetting('reports.print_footer')}</p>}
        </div>
      )}
    </div>
  )
}
