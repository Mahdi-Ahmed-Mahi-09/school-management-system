import { useCallback, useEffect, useState } from 'react'
import { Pencil, Plus, Power, PowerOff, Search, SearchX, Tags, Trash2, X } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { feeCategoriesApi } from '../../api/services'
import { CategoryTypeBadge } from '../../components/fees/FeeBadges'
import { FeeCategoryFormModal } from '../../components/fees/FeeCategoryFormModal'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton, StatusBadge } from '../../components/ui/Display'
import { Select } from '../../components/ui/Field'
import { Pagination } from '../../components/ui/Pagination'
import { RowActionsMenu, SearchInput } from '../../components/ui/Table'
import { useConfirmAction } from '../../components/ui/useConfirmAction'
import { useAuth } from '../../hooks/useAuth'
import { useListParams } from '../../hooks/useListParams'
import { PERMISSIONS } from '../../lib/roles'

export default function FeeCategoriesPage() {
  const { can } = useAuth()
  const { params, updateParams, searchInput, setSearchInput, clearSearch, page } = useListParams()
  const status = params.get('status') ?? ''
  const type = params.get('type') ?? ''
  const q = params.get('q') ?? ''
  const [list, setList] = useState({ loading: true, error: null, categories: [], meta: null })
  const [reloadKey, setReloadKey] = useState(0)
  const [editing, setEditing] = useState(null) // {} for new, category for edit
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])
  const { confirm, dialog } = useConfirmAction()
  const manage = can(PERMISSIONS.FEES_MANAGE)

  useEffect(() => {
    const controller = new AbortController()
    setList((s) => ({ ...s, loading: true, error: null }))
    feeCategoriesApi
      .list({ status: status || undefined, category_type: type || undefined, search: q || undefined, page, page_size: 25 }, { signal: controller.signal })
      .then(({ categories, meta }) => setList({ loading: false, error: null, categories, meta }))
      .catch((err) => !controller.signal.aborted && setList({ loading: false, error: getErrorMessage(err), categories: [], meta: null }))
    return () => controller.abort()
  }, [status, type, q, page, reloadKey])

  const hasFilters = Boolean(status || type || q)
  const items = (k) =>
    [
      manage && { label: 'Edit', icon: Pencil, onSelect: () => setEditing(k) },
      manage && k.status === 'active' && {
        label: 'Deactivate', icon: PowerOff,
        onSelect: () => confirm({
          title: `Deactivate ${k.name}?`, tone: 'danger', icon: PowerOff, confirmLabel: 'Deactivate',
          description: 'It can no longer be added to fee structures. Structures that already use it keep it.',
          run: () => feeCategoriesApi.setStatus(k.id, 'inactive'), success: ['Fee category deactivated', k.name], onDone: reload,
        }),
      },
      manage && k.status !== 'active' && {
        label: 'Activate', icon: Power,
        onSelect: () => confirm({
          title: `Activate ${k.name}?`, tone: 'brand', icon: Power, confirmLabel: 'Activate', description: 'It can be added to fee structures again.',
          run: () => feeCategoriesApi.setStatus(k.id, 'active'), success: ['Fee category activated', k.name], onDone: reload,
        }),
      },
      manage && k.structure_count === 0 && {
        label: 'Delete', icon: Trash2, danger: true,
        onSelect: () => confirm({
          title: `Delete ${k.name}?`, confirmLabel: 'Delete category', description: 'No fee structure uses it, so it can be removed for good.',
          run: () => feeCategoriesApi.remove(k.id), success: ['Fee category deleted', k.name], onDone: reload,
        }),
      },
    ].filter(Boolean)

  return (
    <div className="space-y-6 animate-fade-in">
      <div className="space-y-3">
        <Breadcrumbs items={[{ label: 'Fee structures', to: '/fees' }, { label: 'Fee categories' }]} />
        <PageHeader
          title="Fee categories"
          description="The fee heads used in fee structures — admission, tuition, examination and any custom fees."
          actions={manage && <Button icon={Plus} onClick={() => setEditing({})}>New category</Button>}
        />
      </div>
      <Card>
        <div className="flex flex-col gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-end sm:px-6">
          <SearchInput icon={Search} value={searchInput} onChange={setSearchInput} placeholder="Search by name or code" label="Search fee categories" />
          <Select label="Type" value={type} onChange={(e) => updateParams({ type: e.target.value })} className="sm:w-44">
            <option value="">Any type</option>
            <option value="recurring">Recurring</option>
            <option value="one_time">One-time</option>
          </Select>
          <Select label="Status" value={status} onChange={(e) => updateParams({ status: e.target.value })} className="sm:w-40">
            <option value="">Any status</option>
            <option value="active">Active</option>
            <option value="inactive">Inactive</option>
          </Select>
          {hasFilters && (
            <Button variant="ghost" icon={X} onClick={() => { clearSearch(); updateParams({ status: '', type: '', q: '' }) }}>
              Clear
            </Button>
          )}
        </div>
        {list.error ? (
          <ErrorState title="Couldn't load fee categories" message={list.error} onRetry={reload} />
        ) : list.loading ? (
          <div className="space-y-3 p-6">
            {[0, 1, 2].map((i) => <Skeleton key={i} className="h-10" />)}
          </div>
        ) : list.categories.length === 0 ? (
          hasFilters ? (
            <EmptyState icon={SearchX} title="No categories match" description="Try other filters." />
          ) : (
            <EmptyState icon={Tags} title="No fee categories yet" description="Create the fee heads your school charges, such as Admission Fee or Tuition Fee."
              action={manage && <Button icon={Plus} onClick={() => setEditing({})}>New category</Button>} />
          )
        ) : (
          <>
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr>
                    <th className="px-4 py-3 sm:pl-6">Category</th>
                    <th className="px-4 py-3">Code</th>
                    <th className="px-4 py-3">Type</th>
                    <th className="px-4 py-3 text-right">Used in</th>
                    <th className="px-4 py-3">Status</th>
                    <th className="px-4 py-3 sm:pr-6"><span className="sr-only">Actions</span></th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {list.categories.map((k) => (
                    <tr key={k.id} className="hover:bg-slate-50/70" data-testid="category-row">
                      <td className="px-4 py-3 sm:pl-6">
                        <span className="font-medium text-slate-900">{k.name}</span>
                        {k.description && <span className="block max-w-md truncate text-xs text-slate-500">{k.description}</span>}
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-600">{k.code}</td>
                      <td className="px-4 py-3"><CategoryTypeBadge type={k.category_type} /></td>
                      <td className="px-4 py-3 text-right text-slate-600 tabular-nums">
                        {k.structure_count} structure{k.structure_count === 1 ? '' : 's'}
                      </td>
                      <td className="px-4 py-3"><StatusBadge status={k.status} /></td>
                      <td className="px-4 py-3 text-right sm:pr-6">
                        {items(k).length > 0 && <RowActionsMenu label={`Actions for ${k.name}`} items={items(k)} />}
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
      {editing && (
        <FeeCategoryFormModal
          category={editing.id ? editing : null}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null)
            reload()
          }}
        />
      )}
      {dialog}
    </div>
  )
}
