import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { HeartHandshake, Search, SearchX, UserPlus, X } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianLinksApi } from '../../api/services'
import { LinkStatusBadge, useLinkActions } from '../../components/guardian/GuardianLinksCard'
import { LinkGuardianModal } from '../../components/guardian/GuardianLinkModals'
import { Button } from '../../components/ui/Button'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Select } from '../../components/ui/Field'
import { Pagination } from '../../components/ui/Pagination'
import { RowActionsMenu, SearchInput } from '../../components/ui/Table'
import { useAuth } from '../../hooks/useAuth'
import { useListParams } from '../../hooks/useListParams'
import { relationshipText } from '../../lib/guardian'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate } from '../../lib/utils'

/** Administrators: which guardian accounts can see which students. */
export default function GuardianLinksPage() {
  const { can } = useAuth()
  const manage = can(PERMISSIONS.GUARDIAN_LINKS_MANAGE)
  const { params, updateParams, searchInput, setSearchInput, clearSearch, page } = useListParams()
  const status = params.get('status') ?? 'active'
  const q = params.get('q') ?? ''
  const [list, setList] = useState({ loading: true, error: null, links: [], meta: null })
  const [reloadKey, setReloadKey] = useState(0)
  const [adding, setAdding] = useState(false)
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])
  const { items, modals } = useLinkActions(reload)
  useEffect(() => {
    const c = new AbortController()
    setList((s) => ({ ...s, loading: true, error: null }))
    guardianLinksApi.list({ status: status === 'all' ? undefined : status, search: q || undefined, page, page_size: 25 }, { signal: c.signal })
      .then(({ links, meta }) => setList({ loading: false, error: null, links, meta }))
      .catch((err) => !c.signal.aborted && setList({ loading: false, error: getErrorMessage(err), links: [], meta: null }))
    return () => c.abort()
  }, [status, q, page, reloadKey])

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Guardian links" description="Guardian accounts see only the students linked here, after you verify the relationship. Removing a link ends access immediately."
        actions={manage && <Button icon={UserPlus} onClick={() => setAdding(true)}>Link guardian</Button>} />
      <Card>
        <div className="flex flex-col gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-end sm:px-6">
          <SearchInput icon={Search} value={searchInput} onChange={setSearchInput} placeholder="Guardian, username, email, student or admission no." label="Search links" />
          <Select label="Status" value={status} onChange={(e) => updateParams({ status: e.target.value })} className="sm:w-40">
            <option value="active">Active</option>
            <option value="inactive">Removed</option>
            <option value="all">All</option>
          </Select>
          {(q || status !== 'active') && <Button variant="ghost" icon={X} onClick={() => { clearSearch(); updateParams({ status: '', q: '' }) }}>Clear</Button>}
        </div>
        {list.error ? <ErrorState title="Couldn't load links" message={list.error} onRetry={reload} /> : list.loading ? (
          <div className="space-y-3 p-6">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-10" />)}</div>
        ) : list.links.length === 0 ? (
          q ? <EmptyState icon={SearchX} title="No links match" /> : <EmptyState icon={HeartHandshake} title="No guardian links yet" description="Link guardian accounts to their children so they can use the guardian portal."
            action={manage && <Button icon={UserPlus} onClick={() => setAdding(true)}>Link guardian</Button>} />
        ) : (
          <>
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr><th className="px-4 py-3 sm:pl-6">Guardian</th><th className="px-4 py-3">Student</th><th className="px-4 py-3">Relationship</th><th className="px-4 py-3">Linked</th><th className="px-4 py-3">Status</th><th className="px-4 py-3 sm:pr-6"><span className="sr-only">Actions</span></th></tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {list.links.map((l) => (
                    <tr key={l.id} className="hover:bg-slate-50/70" data-testid="link-row">
                      <td className="px-4 py-3 sm:pl-6"><Link to={`/users/${l.guardian.id}`} className="font-medium text-slate-900 hover:underline">{l.guardian.full_name}</Link>
                        <span className="block text-xs text-slate-500">@{l.guardian.username}</span></td>
                      <td className="px-4 py-3"><Link to={`/students/${l.student.id}`} className="font-medium text-slate-900 hover:underline">{l.student.full_name}</Link>
                        <span className="block text-xs text-slate-500">{l.student.admission_number}</span></td>
                      <td className="px-4 py-3 text-slate-700">{relationshipText(l)}{l.is_primary && <span className="block text-xs text-brand-700">Primary guardian</span>}</td>
                      <td className="px-4 py-3 text-slate-600"><span className="whitespace-nowrap">{formatDate(l.linked_at)}</span><span className="block max-w-52 truncate text-xs text-slate-400" title={l.verification_note}>{l.verification_note}</span></td>
                      <td className="px-4 py-3"><LinkStatusBadge link={l} />{l.deactivation_reason && <span className="block max-w-48 truncate text-xs text-slate-500" title={l.deactivation_reason}>{l.deactivation_reason}</span>}</td>
                      <td className="px-4 py-3 text-right sm:pr-6">{items(l, manage).length > 0 && <RowActionsMenu label={`Actions for ${l.guardian.full_name} and ${l.student.full_name}`} items={items(l, manage)} />}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {list.meta && <Pagination page={list.meta.page} pageSize={list.meta.page_size} total={list.meta.total} totalPages={list.meta.total_pages} onPageChange={(p) => updateParams({ page: p }, { resetPage: false })} />}
          </>
        )}
      </Card>
      <LinkGuardianModal open={adding} onClose={() => setAdding(false)} onDone={() => { setAdding(false); reload() }} />
      {modals}
    </div>
  )
}
