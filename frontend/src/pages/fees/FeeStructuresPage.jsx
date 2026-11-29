import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Archive, Eye, FileClock, GitBranchPlus, Layers, Pencil, Plus, Printer, ReceiptText, Search, SearchX, Send, Tags, Trash2, X } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { feeCategoriesApi, feeStructuresApi } from '../../api/services'
import { FeeStatusBadge } from '../../components/fees/FeeBadges'
import { useFeeActions } from '../../components/fees/useFeeActions'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Button } from '../../components/ui/Button'
import { Alert, Card, EmptyState, ErrorState, PageHeader, Skeleton, StatCard } from '../../components/ui/Display'
import { Select } from '../../components/ui/Field'
import { Pagination } from '../../components/ui/Pagination'
import { RowActionsMenu, SearchInput } from '../../components/ui/Table'
import { useAuth } from '../../hooks/useAuth'
import { useListParams } from '../../hooks/useListParams'
import { loadYearOptions, yearOptionLabel } from '../../lib/classes'
import { loadAllPages, loadClasses, loadSections } from '../../lib/enrollments'
import { FEE_STATUS_META, FEE_STATUSES, feeActions, formatBDT, FREQUENCIES, FREQUENCY_META, scopeLabel } from '../../lib/fees'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate, formatNumber } from '../../lib/utils'

/** Compulsory amounts per frequency, e.g. "BDT 1,000.00 monthly". */
function CompulsoryTotals({ summary }) {
  const rows = summary.by_frequency.filter((r) => r.compulsory !== '0.00')
  if (!rows.length) return <span className="text-slate-400">—</span>
  return (
    <ul className="space-y-0.5">
      {rows.map((r) => (
        <li key={r.billing_frequency} className="whitespace-nowrap tabular-nums">
          <span className="font-medium text-slate-900">{formatBDT(r.compulsory)}</span>{' '}
          <span className="text-xs text-slate-500">{FREQUENCY_META[r.billing_frequency].label.toLowerCase()}</span>
        </li>
      ))}
    </ul>
  )
}

export default function FeeStructuresPage() {
  const { can } = useAuth()
  const navigate = useNavigate()
  const { params, updateParams, searchInput, setSearchInput, clearSearch, page } = useListParams()
  const yearParam = params.get('year') ?? ''
  const classId = params.get('class') ?? ''
  const sectionId = params.get('section') ?? ''
  const status = params.get('status') ?? ''
  const categoryId = params.get('category') ?? ''
  const frequency = params.get('frequency') ?? ''
  const q = params.get('q') ?? ''
  const [options, setOptions] = useState({ loading: true, error: null, years: [], defaultYear: null, classes: [], categories: [] })
  const [sections, setSections] = useState([])
  const [list, setList] = useState({ loading: true, error: null, structures: [], meta: null })
  const [stats, setStats] = useState(null)
  const [reloadKey, setReloadKey] = useState(0)
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])
  const actions = useFeeActions({ onChanged: reload })

  const loadOptions = useCallback(() => {
    setOptions((o) => ({ ...o, loading: true, error: null }))
    Promise.all([loadYearOptions(), loadClasses(), loadAllPages((p) => feeCategoriesApi.list({ page: p, page_size: 100 }), 'categories')])
      .then(([y, classes, categories]) => setOptions({ loading: false, error: null, ...y, classes, categories }))
      .catch((err) => setOptions((o) => ({ ...o, loading: false, error: getErrorMessage(err) })))
  }, [])
  useEffect(() => {
    loadOptions()
  }, [loadOptions])
  const year = options.years.find((y) => y.id === yearParam) ?? options.defaultYear
  const yearId = year?.id ?? ''

  useEffect(() => {
    let cancelled = false
    loadSections(yearId, classId)
      .then((s) => !cancelled && setSections(s))
      .catch(() => !cancelled && setSections([]))
    return () => {
      cancelled = true
    }
  }, [yearId, classId])

  useEffect(() => {
    if (options.loading) return
    const controller = new AbortController()
    setList((s) => ({ ...s, loading: true, error: null }))
    feeStructuresApi
      .list(
        {
          academic_year_id: yearId || undefined, class_id: classId || undefined,
          section_id: sectionId && sectionId !== 'class' ? sectionId : undefined, scope: sectionId === 'class' ? 'class' : undefined,
          status: status || undefined, category_id: categoryId || undefined, billing_frequency: frequency || undefined, search: q || undefined, page, page_size: 20,
        },
        { signal: controller.signal },
      )
      .then(({ structures, meta }) => setList({ loading: false, error: null, structures, meta }))
      .catch((err) => !controller.signal.aborted && setList({ loading: false, error: getErrorMessage(err), structures: [], meta: null }))
    return () => controller.abort()
  }, [options.loading, yearId, classId, sectionId, status, categoryId, frequency, q, page, reloadKey])

  useEffect(() => {
    if (!yearId) return
    feeStructuresApi
      .stats({ academic_year_id: yearId })
      .then(setStats)
      .catch(() => setStats(null))
  }, [yearId, reloadKey])

  const hasFilters = Boolean(classId || sectionId || status || categoryId || frequency || q)
  const clearFilters = () => {
    clearSearch()
    updateParams({ class: '', section: '', status: '', category: '', frequency: '', q: '' })
  }
  const menu = (s) => {
    const a = feeActions(s)
    return [
      { label: 'View details', icon: Eye, onSelect: () => navigate(`/fees/structures/${s.id}`) },
      can(PERMISSIONS.FEES_MANAGE) && a.edit && { label: 'Edit', icon: Pencil, onSelect: () => navigate(`/fees/structures/${s.id}`) },
      { label: 'Preview & print', icon: Printer, onSelect: () => navigate(`/fees/structures/${s.id}/print`) },
      can(PERMISSIONS.FEES_PUBLISH) && (a.publish || a.archive || a.revise) && { separator: true },
      can(PERMISSIONS.FEES_PUBLISH) && a.publish && { label: 'Publish', icon: Send, onSelect: () => actions.publish(s) },
      can(PERMISSIONS.FEES_PUBLISH) && a.revise && { label: 'Create revision', icon: GitBranchPlus, onSelect: () => actions.revise(s) },
      can(PERMISSIONS.FEES_PUBLISH) && a.archive && { label: 'Archive', icon: Archive, onSelect: () => actions.archive(s) },
      can(PERMISSIONS.FEES_MANAGE) && a.remove && { label: 'Delete draft', icon: Trash2, danger: true, onSelect: () => actions.remove(s) },
    ].filter(Boolean)
  }

  const headerActions = (
    <>
      <Link to="/fees/categories" className={buttonClasses('secondary')}>
        <Tags className="size-4" aria-hidden="true" />
        Fee categories
      </Link>
      {can(PERMISSIONS.FEES_MANAGE) && (
        <Link to={`/fees/structures/new${yearId ? `?year=${yearId}` : ''}`} className={buttonClasses('primary')}>
          <Plus className="size-4" aria-hidden="true" />
          New fee structure
        </Link>
      )}
    </>
  )

  if (options.error) {
    return (
      <div className="space-y-6">
        <PageHeader title="Fee structures" actions={headerActions} />
        <Card>
          <ErrorState title="Couldn't load the filters" message={options.error} onRetry={loadOptions} />
        </Card>
      </div>
    )
  }

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader
        title="Fee structures"
        description="The official fees of each class per academic year — what is charged, how often and in which installments. Billing and payments are not part of this module."
        actions={headerActions}
      />

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-5" aria-label="Fee statistics">
        <StatCard label="Fee structures" value={formatNumber(stats?.structures ?? 0)} icon={Layers} tone="brand" loading={!stats} hint={year && `in ${year.name}`} />
        <StatCard label="Published" value={formatNumber(stats?.published ?? 0)} icon={Send} tone="emerald" loading={!stats} />
        <StatCard label="Drafts" value={formatNumber(stats?.draft ?? 0)} icon={FileClock} tone="amber" loading={!stats} />
        <StatCard label="Archived" value={formatNumber(stats?.archived ?? 0)} icon={Archive} loading={!stats} />
        <StatCard label="Fee categories" value={formatNumber(stats?.categories ?? 0)} icon={Tags} loading={!stats} hint={stats && `${stats.active_categories} active`} />
      </div>
      {stats?.classes_without_published_structure > 0 && (
        <Alert tone="info" icon={ReceiptText}>
          {stats.classes_without_published_structure} of {stats.classes} class{stats.classes === 1 ? '' : 'es'} with sections in {year?.name} {stats.classes_without_published_structure === 1 ? 'has' : 'have'} no published fee structure yet.
        </Alert>
      )}

      <Card>
        <div className="grid gap-3 border-b border-slate-100 p-4 sm:grid-cols-3 sm:px-6 lg:grid-cols-6">
          <Select label="Academic year" value={yearId} disabled={options.loading} onChange={(e) => updateParams({ year: e.target.value, section: '' })}>
            {options.years.map((y) => (
              <option key={y.id} value={y.id}>{yearOptionLabel(y)}</option>
            ))}
          </Select>
          <Select label="Class" value={classId} disabled={options.loading} onChange={(e) => updateParams({ class: e.target.value, section: '' })}>
            <option value="">All classes</option>
            {options.classes.map((c) => (
              <option key={c.id} value={c.id}>{c.name}</option>
            ))}
          </Select>
          <Select label="Section scope" value={sectionId} disabled={!classId} onChange={(e) => updateParams({ section: e.target.value })}>
            <option value="">{classId ? 'Any scope' : 'Choose a class first'}</option>
            <option value="class">All sections (class-wide)</option>
            {sections.map((s) => (
              <option key={s.id} value={s.id}>Section {s.name} only</option>
            ))}
          </Select>
          <Select label="Status" value={status} onChange={(e) => updateParams({ status: e.target.value })}>
            <option value="">Any status</option>
            {FEE_STATUSES.map((s) => (
              <option key={s} value={s}>{FEE_STATUS_META[s].label}</option>
            ))}
          </Select>
          <Select label="Fee category" value={categoryId} onChange={(e) => updateParams({ category: e.target.value })}>
            <option value="">Any category</option>
            {options.categories.map((k) => (
              <option key={k.id} value={k.id}>{k.name}</option>
            ))}
          </Select>
          <Select label="Billing frequency" value={frequency} onChange={(e) => updateParams({ frequency: e.target.value })}>
            <option value="">Any frequency</option>
            {FREQUENCIES.map((f) => (
              <option key={f} value={f}>{FREQUENCY_META[f].label}</option>
            ))}
          </Select>
        </div>
        <div className="flex flex-col gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-center sm:px-6">
          <SearchInput icon={Search} value={searchInput} onChange={setSearchInput} placeholder="Search by name, code or class" label="Search fee structures" />
          {hasFilters && <Button variant="ghost" icon={X} onClick={clearFilters}>Clear filters</Button>}
        </div>
        {list.error ? (
          <ErrorState title="Couldn't load fee structures" message={list.error} onRetry={reload} />
        ) : list.loading ? (
          <div className="space-y-3 p-6">
            {[0, 1, 2].map((i) => <Skeleton key={i} className="h-12" />)}
          </div>
        ) : list.structures.length === 0 ? (
          hasFilters ? (
            <EmptyState icon={SearchX} title="No fee structures match" description="Try other filters." action={<Button variant="secondary" onClick={clearFilters}>Clear filters</Button>} />
          ) : (
            <EmptyState icon={ReceiptText} title="No fee structures in this academic year" description="Create a fee structure for a class: its fees, how often they're billed and any installment plans."
              action={can(PERMISSIONS.FEES_MANAGE) && <Link to={`/fees/structures/new?year=${yearId}`} className={buttonClasses('primary')}><Plus className="size-4" aria-hidden="true" />New fee structure</Link>} />
          )
        ) : (
          <>
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr>
                    <th className="px-4 py-3 sm:pl-6">Fee structure</th>
                    <th className="px-4 py-3">Class & scope</th>
                    <th className="px-4 py-3 text-right">Items</th>
                    <th className="px-4 py-3">Compulsory fees</th>
                    <th className="px-4 py-3">Status</th>
                    <th className="px-4 py-3">Created</th>
                    <th className="px-4 py-3 sm:pr-6"><span className="sr-only">Actions</span></th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {list.structures.map((s) => (
                    <tr key={s.id} className="align-top hover:bg-slate-50/70" data-testid="structure-row">
                      <td className="px-4 py-3 sm:pl-6">
                        <Link to={`/fees/structures/${s.id}`} className="font-medium text-slate-900 hover:text-brand-700 hover:underline">{s.name}</Link>
                        <span className="block font-mono text-xs text-slate-500">
                          {s.code}
                          {s.revision > 1 && ` · revision ${s.revision}`}
                        </span>
                      </td>
                      <td className="px-4 py-3 text-slate-700">
                        {s.class.name}
                        <span className="block text-xs text-slate-500">{scopeLabel(s)} · {s.academic_year.name}</span>
                      </td>
                      <td className="px-4 py-3 text-right tabular-nums">{s.summary.items}</td>
                      <td className="px-4 py-3"><CompulsoryTotals summary={s.summary} /></td>
                      <td className="px-4 py-3"><FeeStatusBadge status={s.status} /></td>
                      <td className="px-4 py-3 text-slate-500">{formatDate(s.created_at)}</td>
                      <td className="px-4 py-3 text-right sm:pr-6">
                        <RowActionsMenu label={`Actions for ${s.name}`} items={menu(s)} />
                      </td>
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
      {actions.dialogs}
    </div>
  )
}
