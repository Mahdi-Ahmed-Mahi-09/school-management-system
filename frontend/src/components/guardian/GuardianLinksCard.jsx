import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { HeartHandshake, Pencil, Unlink, UserPlus } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianLinksApi } from '../../api/services'
import { useAuth } from '../../hooks/useAuth'
import { relationshipText } from '../../lib/guardian'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate } from '../../lib/utils'
import { ReasonDialog } from '../finance/FinanceParts'
import { Button } from '../ui/Button'
import { Badge, Card, CardHeader, EmptyState, ErrorState, Skeleton } from '../ui/Display'
import { RowActionsMenu } from '../ui/Table'
import { useToast } from '../ui/Toast'
import { EditLinkModal, LinkGuardianModal } from './GuardianLinkModals'

export function LinkStatusBadge({ link }) {
  return link.status === 'active'
    ? <Badge className="bg-emerald-50 text-emerald-700 ring-emerald-600/15" dot="bg-emerald-500">Active</Badge>
    : <Badge className="bg-slate-100 text-slate-500 ring-slate-500/15" dot="bg-slate-400">Removed</Badge>
}

/** Link actions shared by the card and the links page. */
export function useLinkActions(reload) {
  const toast = useToast()
  const [editing, setEditing] = useState(null)
  const [removing, setRemoving] = useState(null)
  const items = (l, manage) => (manage && l.status === 'active' ? [
    { label: 'Edit relationship', icon: Pencil, onSelect: () => setEditing(l) },
    { label: 'Remove access', icon: Unlink, danger: true, onSelect: () => setRemoving(l) },
  ] : [])
  const modals = (
    <>
      {editing && <EditLinkModal link={editing} onClose={() => setEditing(null)} onDone={() => { setEditing(null); reload() }} />}
      <ReasonDialog open={Boolean(removing)} onClose={() => setRemoving(null)} title="Remove this guardian's access?" confirmLabel="Remove access"
        description={removing ? `${removing.guardian.full_name} will immediately stop seeing ${removing.student.full_name}'s records. The link stays in the history; access can be granted again with a new verified link.` : ''}
        onConfirm={async (reason) => { await guardianLinksApi.deactivate(removing.id, reason); toast.success('Access removed', `${removing.guardian.full_name} · ${removing.student.full_name}`); setRemoving(null); reload() }} />
    </>
  )
  return { items, modals }
}

/** Guardians of a student, or students of a guardian account, with linking. */
export function GuardianLinksCard({ student, guardian }) {
  const { can } = useAuth()
  const manage = can(PERMISSIONS.GUARDIAN_LINKS_MANAGE)
  const [state, setState] = useState({ loading: true, error: null, links: [] })
  const [adding, setAdding] = useState(false)
  const [showHistory, setShowHistory] = useState(false)
  const load = useCallback(() => {
    guardianLinksApi.list({ student_id: student?.id, guardian_user_id: guardian?.id, page_size: 50 })
      .then(({ links }) => setState({ loading: false, error: null, links }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), links: [] }))
  }, [student?.id, guardian?.id])
  useEffect(load, [load])
  const { items, modals } = useLinkActions(load)
  const active = state.links.filter((l) => l.status === 'active')
  const history = state.links.filter((l) => l.status !== 'active')
  const shown = showHistory ? state.links : active
  const forStudent = Boolean(student)

  return (
    <Card data-testid="guardian-links-card">
      <CardHeader title={forStudent ? 'Linked portal accounts' : 'Linked students'}
        description={forStudent ? 'Guardians who can see this student in the guardian portal.' : 'Students this guardian can see in the guardian portal.'}
        action={manage && <Button size="sm" variant="secondary" icon={UserPlus} onClick={() => setAdding(true)}>{forStudent ? 'Link guardian' : 'Link student'}</Button>} />
      {state.error ? <ErrorState title="Couldn't load links" message={state.error} onRetry={load} /> : state.loading ? <div className="p-6"><Skeleton className="h-12" /></div> : shown.length === 0 ? (
        <EmptyState icon={HeartHandshake} title={forStudent ? 'No portal accounts linked yet' : 'No students linked'} className="py-8" />
      ) : (
        <ul className="divide-y divide-slate-100">
          {shown.map((l) => (
            <li key={l.id} className="flex items-center justify-between gap-3 px-5 py-3 text-sm sm:px-6" data-testid="guardian-link-row">
              <span className="min-w-0">
                {forStudent ? (
                  <Link to={`/users/${l.guardian.id}`} className="font-medium text-slate-900 hover:underline">{l.guardian.full_name}</Link>
                ) : (
                  <Link to={`/students/${l.student.id}`} className="font-medium text-slate-900 hover:underline">{l.student.full_name}</Link>
                )}
                <span className="ml-2 text-xs text-slate-500">{relationshipText(l)}{l.is_primary ? ' · Primary' : ''}</span>
                <span className="block truncate text-xs text-slate-500">
                  {forStudent ? `@${l.guardian.username}${l.guardian.phone ? ` · ${l.guardian.phone}` : ''}` : l.student.admission_number}
                  {' · '}Linked {formatDate(l.linked_at)}{l.linked_by ? ` by ${l.linked_by.name}` : ''}
                  {l.deactivated_at ? ` · Removed ${formatDate(l.deactivated_at)}: ${l.deactivation_reason}` : ''}
                </span>
              </span>
              <span className="flex shrink-0 items-center gap-2">
                <LinkStatusBadge link={l} />
                {items(l, manage).length > 0 && <RowActionsMenu label={`Actions for ${l.guardian.full_name} and ${l.student.full_name}`} items={items(l, manage)} />}
              </span>
            </li>
          ))}
        </ul>
      )}
      {history.length > 0 && (
        <button type="button" onClick={() => setShowHistory((v) => !v)} className="w-full border-t border-slate-100 px-6 py-2.5 text-left text-xs font-medium text-brand-700 hover:bg-slate-50">
          {showHistory ? 'Hide removed links' : `Show ${history.length} removed link${history.length === 1 ? '' : 's'}`}
        </button>
      )}
      <LinkGuardianModal open={adding} onClose={() => setAdding(false)} onDone={() => { setAdding(false); load() }} student={student} guardian={guardian} />
      {modals}
    </Card>
  )
}
