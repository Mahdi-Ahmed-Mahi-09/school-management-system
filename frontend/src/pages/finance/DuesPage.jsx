import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { CircleCheck, Download, HandCoins, Search, SearchX, X } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { financeApi } from '../../api/services'
import { Amount, MoneyStat, SchoolFilters, useSchoolOptions } from '../../components/finance/FinanceParts'
import { Button } from '../../components/ui/Button'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Checkbox, Input } from '../../components/ui/Field'
import { Pagination } from '../../components/ui/Pagination'
import { SearchInput } from '../../components/ui/Table'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { useListParams } from '../../hooks/useListParams'
import { downloadFinanceCsv, paisa } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate } from '../../lib/utils'

export default function DuesPage() {
  const { can } = useAuth()
  const toast = useToast()
  const { params, updateParams, searchInput, setSearchInput, clearSearch, page } = useListParams()
  const year = params.get('year') ?? ''
  const cls = params.get('class') ?? ''
  const section = params.get('section') ?? ''
  const overdue = params.get('overdue') === 'true'
  const dueBefore = params.get('due_before') ?? ''
  const q = params.get('q') ?? ''
  const options = useSchoolOptions(year, cls)
  const [list, setList] = useState({ loading: true, error: null, dues: [], meta: null, summary: null })
  const [reloadKey, setReloadKey] = useState(0)
  const [exporting, setExporting] = useState(false)
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])
  const query = {
    academic_year_id: year || undefined, class_id: cls || undefined, section_id: section || undefined,
    overdue: overdue ? 'true' : undefined, due_before: dueBefore || undefined, search: q || undefined,
  }
  const key = JSON.stringify(query)
  useEffect(() => {
    const controller = new AbortController()
    setList((s) => ({ ...s, loading: true, error: null }))
    financeApi.dues({ ...JSON.parse(key), page, page_size: 25 }, { signal: controller.signal })
      .then((r) => setList({ loading: false, error: null, ...r }))
      .catch((err) => !controller.signal.aborted && setList({ loading: false, error: getErrorMessage(err), dues: [], meta: null, summary: null }))
    return () => controller.abort()
  }, [key, page, reloadKey])
  const exportCsv = async () => {
    setExporting(true)
    try {
      await downloadFinanceCsv({ report: 'dues', ...query })
    } catch (err) {
      toast.error("Couldn't export dues", err.message)
    } finally {
      setExporting(false)
    }
  }
  const hasFilters = Boolean(year || cls || overdue || dueBefore || q)
  const s = list.summary

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader eyebrow="Finance" title="Dues" description="Students with unpaid balances. Overdue means past the invoice's due date and not fully paid."
        actions={can(PERMISSIONS.FINANCE_EXPORT) && <Button variant="secondary" icon={Download} loading={exporting} onClick={exportCsv}>Export CSV</Button>} />
      {s && (
        <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4" data-testid="due-summary">
          <MoneyStat label="Outstanding" value={s.outstanding} tone="amber" hint={`${s.students_with_dues} students`} />
          <MoneyStat label="Overdue" value={s.overdue_amount} tone="rose" hint={`${s.overdue_invoices} invoices`} />
          <div className="rounded-lg bg-slate-50 px-4 py-3 ring-1 ring-slate-200/70"><dt className="text-xs font-medium text-slate-600">Unpaid invoices</dt><dd className="mt-1 text-lg font-semibold tabular-nums">{s.unpaid_invoices}</dd></div>
          <div className="rounded-lg bg-slate-50 px-4 py-3 ring-1 ring-slate-200/70"><dt className="text-xs font-medium text-slate-600">Partly paid invoices</dt><dd className="mt-1 text-lg font-semibold tabular-nums">{s.partially_paid_invoices}</dd></div>
        </dl>
      )}
      <Card>
        <div className="flex flex-col flex-wrap gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-end sm:px-6">
          <SearchInput icon={Search} value={searchInput} onChange={setSearchInput} placeholder="Student or admission no." label="Search dues" />
          <SchoolFilters options={options} year={year} cls={cls} section={section} onChange={updateParams} />
          <Input label="Due before" type="date" value={dueBefore} onChange={(e) => updateParams({ due_before: e.target.value })} className="sm:w-40" />
          <Checkbox label="Overdue only" checked={overdue} onChange={(e) => updateParams({ overdue: e.target.checked ? 'true' : '' })} className="sm:pb-2" />
          {hasFilters && <Button variant="ghost" icon={X} onClick={() => { clearSearch(); updateParams({ year: '', class: '', section: '', overdue: '', due_before: '', q: '' }) }}>Clear</Button>}
        </div>
        {list.error ? (
          <ErrorState title="Couldn't load dues" message={list.error} onRetry={reload} />
        ) : list.loading ? (
          <div className="space-y-3 p-6">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-10" />)}</div>
        ) : list.dues.length === 0 ? (
          hasFilters ? <EmptyState icon={SearchX} title="No dues match" /> : <EmptyState icon={CircleCheck} title="No dues" description="Every invoice is paid." />
        ) : (
          <>
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr><th className="px-4 py-3 sm:pl-6">Student</th><th className="px-4 py-3">Class</th><th className="px-4 py-3 text-right">Open invoices</th><th className="px-4 py-3">Oldest due</th><th className="px-4 py-3 text-right">Overdue</th><th className="px-4 py-3 text-right">Outstanding</th><th className="px-4 py-3 sm:pr-6"><span className="sr-only">Actions</span></th></tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {list.dues.map((d) => (
                    <tr key={`${d.student.id}-${d.academic_year.id}`} className="hover:bg-slate-50/70" data-testid="due-row">
                      <td className="px-4 py-3 sm:pl-6"><Link to={`/finance/ledger/${d.student.id}?year=${d.academic_year.id}`} className="font-medium text-slate-900 hover:underline">{d.student.full_name}</Link>
                        <span className="block text-xs text-slate-500">{d.student.admission_number}</span></td>
                      <td className="px-4 py-3 whitespace-nowrap text-slate-600">{d.class.name} – {d.section.name}<span className="block text-xs text-slate-400">{d.academic_year.name}{d.roll_number ? ` · roll ${d.roll_number}` : ''}</span></td>
                      <td className="px-4 py-3 text-right tabular-nums">{d.open_invoices}</td>
                      <td className="px-4 py-3 whitespace-nowrap text-slate-600">{formatDate(d.oldest_due_date)}</td>
                      <td className="px-4 py-3 text-right"><Amount value={d.overdue_amount} tone={paisa(d.overdue_amount) ? 'bad' : 'muted'} /></td>
                      <td className="px-4 py-3 text-right"><Amount value={d.outstanding} strong /></td>
                      <td className="px-4 py-3 text-right sm:pr-6">
                        {can(PERMISSIONS.FINANCE_COLLECT) && <Link to={`/finance/collect?student=${d.student.id}`} className="inline-flex items-center gap-1 text-sm font-medium text-brand-700 hover:underline"><HandCoins className="size-4" aria-hidden="true" />Collect</Link>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {list.meta && <Pagination page={list.meta.page} pageSize={list.meta.page_size} total={list.meta.total} totalPages={list.meta.total_pages} onPageChange={(p) => updateParams({ page: p }, { resetPage: false })} />}
          </>
        )}
      </Card>
    </div>
  )
}
