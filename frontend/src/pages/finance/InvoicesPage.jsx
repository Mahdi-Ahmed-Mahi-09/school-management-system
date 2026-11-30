import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Download, FilePlus2, ReceiptText, Search, SearchX, X } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { financeApi } from '../../api/services'
import { Amount, InvoiceStatusBadge, MoneyStat, SchoolFilters, useSchoolOptions } from '../../components/finance/FinanceParts'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { Pagination } from '../../components/ui/Pagination'
import { SearchInput } from '../../components/ui/Table'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { useListParams } from '../../hooks/useListParams'
import { INVOICE_STATUSES, INVOICE_STATUS_META, downloadFinanceCsv } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate } from '../../lib/utils'

export default function InvoicesPage() {
  const { can } = useAuth()
  const toast = useToast()
  const { params, updateParams, searchInput, setSearchInput, clearSearch, page } = useListParams()
  const year = params.get('year') ?? ''
  const cls = params.get('class') ?? ''
  const section = params.get('section') ?? ''
  const status = params.get('status') ?? ''
  const dueTo = params.get('due_to') ?? ''
  const q = params.get('q') ?? ''
  const options = useSchoolOptions(year, cls)
  const [list, setList] = useState({ loading: true, error: null, invoices: [], meta: null, stats: null })
  const [reloadKey, setReloadKey] = useState(0)
  const [exporting, setExporting] = useState(false)
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])

  const query = {
    academic_year_id: year || undefined, class_id: cls || undefined, section_id: section || undefined,
    status: status || undefined, due_to: dueTo || undefined, search: q || undefined,
  }
  const key = JSON.stringify(query)
  useEffect(() => {
    const controller = new AbortController()
    setList((s) => ({ ...s, loading: true, error: null }))
    financeApi
      .invoices({ ...JSON.parse(key), page, page_size: 25 }, { signal: controller.signal })
      .then((r) => setList({ loading: false, error: null, ...r }))
      .catch((err) => !controller.signal.aborted && setList({ loading: false, error: getErrorMessage(err), invoices: [], meta: null, stats: null }))
    return () => controller.abort()
  }, [key, page, reloadKey])

  const exportCsv = async () => {
    setExporting(true)
    try {
      await downloadFinanceCsv({ report: 'invoices', ...query })
    } catch (err) {
      toast.error("Couldn't export invoices", err.message)
    } finally {
      setExporting(false)
    }
  }
  const hasFilters = Boolean(year || cls || status || dueTo || q)
  const s = list.stats

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader
        eyebrow="Finance"
        title="Invoices"
        description="Invoices are generated from published fee structures. Their items are a snapshot and never change."
        actions={
          <div className="flex flex-wrap gap-2">
            {can(PERMISSIONS.FINANCE_EXPORT) && <Button variant="secondary" icon={Download} loading={exporting} onClick={exportCsv}>Export CSV</Button>}
            {can(PERMISSIONS.FINANCE_INVOICE) && (
              <Link to="/finance/invoices/generate" className={buttonClasses('primary')}><FilePlus2 className="size-4" aria-hidden="true" /> Generate invoices</Link>
            )}
          </div>
        }
      />
      {s && (
        <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4" data-testid="invoice-stats">
          <MoneyStat label={`Net payable · ${s.total - s.cancelled} invoices`} value={s.net_payable} />
          <MoneyStat label="Collected" value={s.collected} tone="emerald" hint={`${s.paid} paid · ${s.partially_paid} partly paid`} />
          <MoneyStat label="Outstanding" value={s.outstanding} tone="amber" hint={`${s.unpaid + s.partially_paid} open invoices`} />
          <MoneyStat label="Overdue" value={s.overdue_amount} tone="rose" hint={`${s.overdue} invoices past due`} />
        </dl>
      )}
      <Card>
        <div className="flex flex-col flex-wrap gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-end sm:px-6">
          <SearchInput icon={Search} value={searchInput} onChange={setSearchInput} placeholder="Invoice no., student or admission no." label="Search invoices" />
          <SchoolFilters options={options} year={year} cls={cls} section={section} onChange={updateParams} />
          <Select label="Status" value={status} onChange={(e) => updateParams({ status: e.target.value })} className="sm:w-40">
            <option value="">Any status</option>
            {INVOICE_STATUSES.map((v) => <option key={v} value={v}>{INVOICE_STATUS_META[v].label}</option>)}
          </Select>
          <Input label="Due by" type="date" value={dueTo} onChange={(e) => updateParams({ due_to: e.target.value })} className="sm:w-40" />
          {hasFilters && (
            <Button variant="ghost" icon={X} onClick={() => { clearSearch(); updateParams({ year: '', class: '', section: '', status: '', due_to: '', q: '' }) }}>Clear</Button>
          )}
        </div>
        {list.error ? (
          <ErrorState title="Couldn't load invoices" message={list.error} onRetry={reload} />
        ) : list.loading ? (
          <div className="space-y-3 p-6">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-10" />)}</div>
        ) : list.invoices.length === 0 ? (
          hasFilters ? <EmptyState icon={SearchX} title="No invoices match" description="Try other filters." /> : (
            <EmptyState icon={ReceiptText} title="No invoices yet" description="Generate invoices for a class from its published fee structure."
              action={can(PERMISSIONS.FINANCE_INVOICE) && <Link to="/finance/invoices/generate" className={buttonClasses('primary')}>Generate invoices</Link>} />
          )
        ) : (
          <>
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr>
                    <th className="px-4 py-3 sm:pl-6">Invoice</th>
                    <th className="px-4 py-3">Student</th>
                    <th className="px-4 py-3">Class</th>
                    <th className="px-4 py-3">Due</th>
                    <th className="px-4 py-3 text-right">Payable</th>
                    <th className="px-4 py-3 text-right">Paid</th>
                    <th className="px-4 py-3 text-right">Outstanding</th>
                    <th className="px-4 py-3 sm:pr-6">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {list.invoices.map((i) => (
                    <tr key={i.id} className="hover:bg-slate-50/70" data-testid="invoice-row">
                      <td className="px-4 py-3 sm:pl-6">
                        <Link to={`/finance/invoices/${i.id}`} className="font-mono text-xs font-medium text-brand-700 hover:underline">{i.invoice_number}</Link>
                        <span className="block text-xs text-slate-500">{i.billing_period_label}</span>
                      </td>
                      <td className="px-4 py-3">
                        <span className="font-medium text-slate-900">{i.student.full_name}</span>
                        <span className="block text-xs text-slate-500">{i.student.admission_number}</span>
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap text-slate-600">{i.class.name} – {i.section.name}</td>
                      <td className="px-4 py-3 whitespace-nowrap text-slate-600">{formatDate(i.due_date)}</td>
                      <td className="px-4 py-3 text-right"><Amount value={i.net_payable} /></td>
                      <td className="px-4 py-3 text-right"><Amount value={i.paid_total} tone="good" /></td>
                      <td className="px-4 py-3 text-right"><Amount value={i.outstanding} strong /></td>
                      <td className="px-4 py-3 sm:pr-6"><InvoiceStatusBadge invoice={i} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {list.meta && (
              <Pagination page={list.meta.page} pageSize={list.meta.page_size} total={list.meta.total} totalPages={list.meta.total_pages}
                onPageChange={(p) => updateParams({ page: p }, { resetPage: false })} />
            )}
          </>
        )}
      </Card>
    </div>
  )
}
