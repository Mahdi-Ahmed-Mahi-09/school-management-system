import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { Archive, ArrowDown, ArrowUp, CalendarClock, GitBranchPlus, History, ListPlus, MoreHorizontal, Pencil, Printer, Send, Settings2, Trash2, TriangleAlert } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { feeCategoriesApi, feeStructuresApi } from '../../api/services'
import { CompulsoryBadge, FeeStatusBadge, FrequencyBadge, FrequencySummary } from '../../components/fees/FeeBadges'
import { AddItemsModal, EditBasicsModal, EditItemModal, FeeHistoryModal } from '../../components/fees/FeeDetailModals'
import { InstallmentPlanModal } from '../../components/fees/InstallmentPlanModal'
import { useFeeActions } from '../../components/fees/useFeeActions'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Menu } from '../../components/ui/Menu'
import { RowActionsMenu } from '../../components/ui/Table'
import { useConfirmAction } from '../../components/ui/useConfirmAction'
import { useAuth } from '../../hooks/useAuth'
import { loadAllPages } from '../../lib/enrollments'
import { allowsInstallments, feeActions, formatBDT, scopeLabel } from '../../lib/fees'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate, formatDateTime } from '../../lib/utils'

export default function FeeStructureDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const { can } = useAuth()
  const [state, setState] = useState({ loading: true, error: null, s: null })
  const [categories, setCategories] = useState([])
  const [reloadKey, setReloadKey] = useState(0)
  const [modal, setModal] = useState(null)
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])
  const actions = useFeeActions({ onChanged: reload, onDeleted: () => navigate('/fees') })
  const { confirm, dialog } = useConfirmAction()

  useEffect(() => {
    let cancelled = false
    feeStructuresApi
      .get(id)
      .then((s) => !cancelled && setState({ loading: false, error: null, s }))
      .catch((err) => !cancelled && setState({ loading: false, error: getErrorMessage(err), s: null }))
    return () => {
      cancelled = true
    }
  }, [id, reloadKey])
  useEffect(() => {
    loadAllPages((p) => feeCategoriesApi.list({ page: p, page_size: 100 }), 'categories')
      .then(setCategories)
      .catch(() => setCategories([]))
  }, [])

  const s = state.s
  if (state.error) {
    return (
      <div className="space-y-6">
        <Breadcrumbs items={[{ label: 'Fee structures', to: '/fees' }, { label: 'Fee structure' }]} />
        <Card>
          <ErrorState title="Couldn't load the fee structure" message={state.error} onRetry={reload} />
        </Card>
      </div>
    )
  }
  if (state.loading || !s) return <Skeleton className="h-96" />

  const a = feeActions(s)
  const editable = can(PERMISSIONS.FEES_MANAGE) && a.edit
  const saved = (detail) => {
    setModal(null)
    setState({ loading: false, error: null, s: detail })
  }
  const move = (i, d) => {
    const ids = s.items.map((x) => x.id)
    ;[ids[i], ids[i + d]] = [ids[i + d], ids[i]]
    feeStructuresApi.reorder(s.id, ids).then(saved).catch(reload)
  }
  const removeItem = (it) =>
    confirm({
      title: `Remove ${it.category.name}?`, confirmLabel: 'Remove item',
      description: it.installments.length ? 'Its installment plan is removed with it.' : 'It is removed from this draft.',
      run: () => feeStructuresApi.removeItem(it.id), success: ['Fee item removed', it.category.name], onDone: saved,
    })

  const more = [
    { label: 'History', icon: History, onSelect: () => setModal({ kind: 'history' }) },
    can(PERMISSIONS.FEES_PUBLISH) && a.archive && { label: 'Archive', icon: Archive, onSelect: () => actions.archive(s) },
    can(PERMISSIONS.FEES_MANAGE) && a.remove && { separator: true },
    can(PERMISSIONS.FEES_MANAGE) && a.remove && { label: 'Delete draft', icon: Trash2, danger: true, onSelect: () => actions.remove(s) },
  ].filter(Boolean)

  return (
    <div className="space-y-6 animate-fade-in">
      <Breadcrumbs items={[{ label: 'Fee structures', to: `/fees?year=${s.academic_year.id}` }, { label: s.name }]} />
      <PageHeader
        eyebrow={
          <span className="flex flex-wrap items-center gap-2 text-[13px] text-slate-500">
            <FeeStatusBadge status={s.status} />
            <span className="font-mono">{s.code}</span>
            {s.revision > 1 && <span>· revision {s.revision}</span>}
          </span>
        }
        title={s.name}
        description={`${s.class.name} · ${scopeLabel(s)} · ${s.academic_year.name}`}
        actions={
          <>
            <Link to={`/fees/structures/${s.id}/print`} className={buttonClasses('secondary')}>
              <Printer className="size-4" aria-hidden="true" />
              Preview & print
            </Link>
            {editable && (
              <>
                <Button variant="secondary" icon={Settings2} onClick={() => setModal({ kind: 'basics' })}>Edit details</Button>
                <Button variant="secondary" icon={ListPlus} onClick={() => setModal({ kind: 'add' })}>Add items</Button>
              </>
            )}
            {can(PERMISSIONS.FEES_PUBLISH) && a.publish && <Button variant="success" icon={Send} onClick={() => actions.publish(s)}>Publish</Button>}
            {can(PERMISSIONS.FEES_PUBLISH) && a.revise && <Button variant="secondary" icon={GitBranchPlus} onClick={() => actions.revise(s)}>Create revision</Button>}
            <Menu label="More actions" items={more}
              trigger={(props) => (
                <button {...props} type="button" className={buttonClasses('secondary', 'icon')} aria-label="More actions">
                  <MoreHorizontal className="size-4" />
                </button>
              )} />
          </>
        }
      />

      {s.status === 'published' && (
        <Alert tone="success" icon={Send} title={`Official fee policy since ${formatDate(s.published_at)}${s.published_by ? ` (published by ${s.published_by.name})` : ''}`}>
          Published fees can't be edited, so what applied at any time stays on record.{' '}
          {s.revised_by_structure_id ? (
            <Link to={`/fees/structures/${s.revised_by_structure_id}`} className="font-medium underline">A draft revision is in progress.</Link>
          ) : (
            'Create a revision to change them.'
          )}
        </Alert>
      )}
      {s.status === 'archived' && (
        <Alert tone="info" icon={Archive} title={`Archived ${formatDate(s.archived_at)}${s.archived_by ? ` by ${s.archived_by.name}` : ''}`}>
          {s.archive_reason ? `${s.archive_reason}. ` : ''}Kept as history: it no longer applies to new billing.
          {s.revised_by_structure_id && (
            <> <Link to={`/fees/structures/${s.revised_by_structure_id}`} className="font-medium underline">Open the newer revision</Link>.</>
          )}
        </Alert>
      )}
      {s.status === 'draft' && s.previous_structure_id && (
        <Alert tone="info" icon={GitBranchPlus}>
          Revision {s.revision} of <Link to={`/fees/structures/${s.previous_structure_id}`} className="font-medium underline">the published structure</Link>. Publishing it archives that one.
        </Alert>
      )}
      {s.status === 'draft' && s.check.issues.length > 0 && (
        <Alert tone="warning" icon={TriangleAlert} title="Before publishing">
          <ul className="mt-1 list-disc space-y-0.5 pl-4" data-testid="fee-issues">
            {s.check.issues.map((i, n) => <li key={n}>{i.message}</li>)}
          </ul>
        </Alert>
      )}

      <div className="grid gap-6 xl:grid-cols-3">
        <Card className="min-w-0 xl:col-span-2">
          <CardHeader title="Fee items" description={`${s.summary.items} item${s.summary.items === 1 ? '' : 's'} · ${s.summary.compulsory_items} compulsory, ${s.summary.optional_items} optional`}
            action={editable && <Button size="sm" variant="secondary" icon={ListPlus} onClick={() => setModal({ kind: 'add' })}>Add</Button>} />
          {s.items.length === 0 ? (
            <EmptyState icon={ListPlus} title="No fee items" description="Add the fees of this structure." />
          ) : (
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm" data-testid="fee-items">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr>
                    <th className="px-4 py-2.5 sm:pl-6">Fee category</th>
                    <th className="px-4 py-2.5 text-right">Amount</th>
                    <th className="px-4 py-2.5">Billed</th>
                    <th className="px-4 py-2.5">Type</th>
                    <th className="px-4 py-2.5">Installments</th>
                    {editable && <th className="px-4 py-2.5 sm:pr-6"><span className="sr-only">Actions</span></th>}
                  </tr>
                </thead>
                {s.items.map((it, i) => (
                  <tbody key={it.id} className="border-t border-slate-100" data-testid="fee-item">
                    <tr className="align-top">
                      <td className="px-4 py-3 sm:pl-6">
                        <span className="font-medium text-slate-900">{it.category.name}</span>
                        <span className="block font-mono text-xs text-slate-500">{it.category.code}</span>
                        {it.description && <span className="block text-xs text-slate-500">{it.description}</span>}
                      </td>
                      <td className="px-4 py-3 text-right font-semibold whitespace-nowrap text-slate-900 tabular-nums">{formatBDT(it.amount)}</td>
                      <td className="px-4 py-3"><FrequencyBadge frequency={it.billing_frequency} /></td>
                      <td className="px-4 py-3"><CompulsoryBadge compulsory={it.is_compulsory} /></td>
                      <td className="px-4 py-3 text-slate-600">
                        {it.installments.length ? `${it.installments.length} (${it.installment_mode === 'percent' ? 'by percentage' : 'fixed amounts'})` : allowsInstallments(it.billing_frequency) ? 'Paid in full' : '—'}
                      </td>
                      {editable && (
                        <td className="px-4 py-3 text-right whitespace-nowrap sm:pr-6">
                          <button type="button" aria-label={`Move ${it.category.name} up`} disabled={i === 0} onClick={() => move(i, -1)}
                            className="inline-flex size-8 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30">
                            <ArrowUp className="size-4" aria-hidden="true" />
                          </button>
                          <button type="button" aria-label={`Move ${it.category.name} down`} disabled={i === s.items.length - 1} onClick={() => move(i, 1)}
                            className="inline-flex size-8 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30">
                            <ArrowDown className="size-4" aria-hidden="true" />
                          </button>
                          <RowActionsMenu label={`Actions for ${it.category.name}`} items={[
                            { label: 'Edit item', icon: Pencil, onSelect: () => setModal({ kind: 'item', item: it }) },
                            allowsInstallments(it.billing_frequency) && { label: it.installments.length ? 'Edit installments' : 'Set up installments', icon: CalendarClock, onSelect: () => setModal({ kind: 'plan', item: it }) },
                            { label: 'Remove item', icon: Trash2, danger: true, onSelect: () => removeItem(it) },
                          ].filter(Boolean)} />
                        </td>
                      )}
                    </tr>
                    {it.installments.length > 0 && (
                      <tr>
                        <td colSpan={editable ? 6 : 5} className="px-4 pb-3 sm:px-6">
                          <table className="w-full rounded-lg bg-slate-50 text-[13px] ring-1 ring-slate-200/70" data-testid="installments">
                            <thead className="text-left text-xs text-slate-500">
                              <tr>
                                <th className="px-3 py-1.5">#</th>
                                <th className="px-3 py-1.5">Installment</th>
                                {it.installment_mode === 'percent' && <th className="px-3 py-1.5 text-right">Share</th>}
                                <th className="px-3 py-1.5 text-right">Amount</th>
                                <th className="px-3 py-1.5">Due</th>
                              </tr>
                            </thead>
                            <tbody>
                              {it.installments.map((n) => (
                                <tr key={n.id}>
                                  <td className="px-3 py-1 text-slate-400 tabular-nums">{n.installment_number}</td>
                                  <td className="px-3 py-1 text-slate-800">{n.name}</td>
                                  {it.installment_mode === 'percent' && <td className="px-3 py-1 text-right tabular-nums">{n.percentage}%</td>}
                                  <td className="px-3 py-1 text-right font-medium tabular-nums">{formatBDT(n.amount)}</td>
                                  <td className="px-3 py-1 text-slate-600">{formatDate(n.due_date)}</td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </td>
                      </tr>
                    )}
                  </tbody>
                ))}
              </table>
            </div>
          )}
        </Card>

        <div className="min-w-0 space-y-6">
          <Card>
            <CardHeader title="Summary" description="Totals per billing period" />
            <div className="p-5 sm:p-6">
              <FrequencySummary rows={s.summary.by_frequency} compact />
            </div>
          </Card>
          <Card>
            <CardHeader title="Details" />
            <dl className="space-y-3 px-5 pb-5 text-sm sm:px-6">
              {[
                ['Academic year', s.academic_year.name],
                ['Class', s.class.name],
                ['Applies to', scopeLabel(s)],
                ['Currency', s.currency],
                ['Created', `${formatDateTime(s.created_at)}${s.created_by ? ` by ${s.created_by.name}` : ''}`],
                ['Published', s.published_at ? `${formatDateTime(s.published_at)}${s.published_by ? ` by ${s.published_by.name}` : ''}` : 'Not yet'],
                ['Description', s.description || '—'],
              ].map(([k, v]) => (
                <div key={k}>
                  <dt className="text-xs text-slate-500">{k}</dt>
                  <dd className="text-slate-900">{v}</dd>
                </div>
              ))}
            </dl>
          </Card>
          {s.related.length > 0 && (
            <Card>
              <CardHeader title="Other published structures" description={`${s.class.name}, ${s.academic_year.name}. A section's own structure takes precedence over the class's.`} />
              <ul className="space-y-2 px-5 pb-5 text-sm sm:px-6">
                {s.related.map((r) => (
                  <li key={r.id}>
                    <Link to={`/fees/structures/${r.id}`} className="font-medium text-brand-700 hover:underline">{r.name}</Link>
                    <span className="block text-xs text-slate-500">{scopeLabel(r)}</span>
                  </li>
                ))}
              </ul>
            </Card>
          )}
        </div>
      </div>

      {modal?.kind === 'basics' && <EditBasicsModal structure={s} onClose={() => setModal(null)} onSaved={saved} />}
      {modal?.kind === 'add' && <AddItemsModal structure={s} categories={categories} onClose={() => setModal(null)} onSaved={saved} />}
      {modal?.kind === 'item' && <EditItemModal item={modal.item} categories={categories} onClose={() => setModal(null)} onSaved={saved} />}
      {modal?.kind === 'plan' && <InstallmentPlanModal item={modal.item} year={s.academic_year} onClose={() => setModal(null)} onSaved={saved} />}
      {modal?.kind === 'history' && <FeeHistoryModal structureId={s.id} onClose={() => setModal(null)} />}
      {actions.dialogs}
      {dialog}
    </div>
  )
}
