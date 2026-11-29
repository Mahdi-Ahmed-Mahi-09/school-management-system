import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { Archive, CalendarDays, CalendarPlus, CopyPlus, History, LayoutGrid, List, MoreHorizontal, Printer, Rows3, Send, Settings2, Trash2, TriangleAlert } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { routinesApi } from '../../api/services'
import { BulkEntryModal } from '../../components/routines/BulkEntryModal'
import { CopyRoutineModal } from '../../components/routines/CopyRoutineModal'
import { EntryFormModal } from '../../components/routines/EntryFormModal'
import { RoutineFormModal } from '../../components/routines/RoutineFormModal'
import { RoutineStatusBadge } from '../../components/routines/RoutineStatusBadge'
import { useRoutineActions } from '../../components/routines/useRoutineActions'
import { DayAgenda, WeeklyTimetable } from '../../components/routines/WeeklyTimetable'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Menu } from '../../components/ui/Menu'
import { ConfirmDialog, Modal } from '../../components/ui/Modal'
import { TextArea } from '../../components/ui/Sections'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { DAYS, DAY_SHORT, daysLabel, routineActions, routineTitle, timeRange } from '../../lib/routines'
import { PERMISSIONS } from '../../lib/roles'
import { cn, formatDate, formatRelative } from '../../lib/utils'

function readView() {
  try {
    return localStorage.getItem('classora:routine-view') === 'agenda' ? 'agenda' : 'grid'
  } catch {
    return 'grid'
  }
}

function HistoryModal({ routineId, onClose }) {
  const [state, setState] = useState({ loading: true, error: null, items: [] })
  useEffect(() => {
    routinesApi
      .history(routineId)
      .then((items) => setState({ loading: false, error: null, items }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), items: [] }))
  }, [routineId])
  return (
    <Modal open onClose={onClose} size="lg" icon={History} title="Routine history" description="Every change to this routine and its periods, newest first.">
      {state.loading ? (
        <Skeleton className="h-32" />
      ) : state.error ? (
        <Alert tone="danger">{state.error}</Alert>
      ) : state.items.length === 0 ? (
        <p className="text-sm text-slate-500">No changes recorded yet.</p>
      ) : (
        <ol className="space-y-3" data-testid="routine-history">
          {state.items.map((h) => (
            <li key={h.id} className="rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200/70">
              <p className="text-sm text-slate-900">{h.summary}</p>
              {h.metadata?.reason && <p className="mt-0.5 text-[13px] text-slate-600">Reason: {h.metadata.reason}</p>}
              <p className="mt-0.5 text-xs text-slate-500">
                {h.actor?.name ?? 'System'} · {formatRelative(h.created_at)}
              </p>
            </li>
          ))}
        </ol>
      )}
    </Modal>
  )
}

export default function RoutineDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const toast = useToast()
  const { can } = useAuth()
  const [state, setState] = useState({ loading: true, error: null, routine: null })
  const [reloadKey, setReloadKey] = useState(0)
  const [today] = useState(() => new Date().getDay())
  const [dayFilter, setDayFilter] = useState(null)
  const [view, setViewState] = useState(readView)
  const [modal, setModal] = useState(null) // { kind: 'entry'|'bulk'|'copy'|'settings'|'history'|'delete', ... }
  const [deleting, setDeleting] = useState({ busy: false, reason: '' })
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])
  const actions = useRoutineActions({ onChanged: reload, onDeleted: () => navigate('/routines') })

  useEffect(() => {
    let cancelled = false
    setState((s) => ({ ...s, loading: !s.routine, error: null }))
    routinesApi
      .get(id)
      .then((routine) => !cancelled && setState({ loading: false, error: null, routine }))
      .catch((err) => !cancelled && setState({ loading: false, error: getErrorMessage(err), routine: null }))
    return () => {
      cancelled = true
    }
  }, [id, reloadKey])

  const setView = (v) => {
    setViewState(v)
    try {
      localStorage.setItem('classora:routine-view', v)
    } catch {
      /* per-viewer preference only */
    }
  }

  const r = state.routine
  const flagged = useMemo(() => new Set((r?.check?.issues ?? []).map((i) => i.entry_id).filter(Boolean)), [r])
  const perSubject = useMemo(() => {
    const m = {}
    for (const e of r?.entries ?? []) if (e.subject) m[e.subject.id] = (m[e.subject.id] ?? 0) + 1
    return m
  }, [r])

  if (state.error) {
    return (
      <div className="space-y-6">
        <Breadcrumbs items={[{ label: 'Class routines', to: '/routines' }, { label: 'Routine' }]} />
        <Card>
          <ErrorState title="Couldn't load the routine" message={state.error} onRetry={reload} />
        </Card>
      </div>
    )
  }
  if (state.loading || !r) {
    return (
      <div className="space-y-6">
        <Skeleton className="h-10 w-72" />
        <Skeleton className="h-96" />
      </div>
    )
  }

  const a = routineActions(r)
  const editable = can(PERMISSIONS.ROUTINES_MANAGE) && a.edit
  const published = r.status === 'published'
  const days = dayFilter == null ? r.working_days : [dayFilter]
  const saved = (detail) => {
    setModal(null)
    setState({ loading: false, error: null, routine: detail })
  }
  const onAdd = (day, slot) => setModal({ kind: 'entry', preset: { day, slot } })
  const onEdit = (entry) => setModal({ kind: 'entry', entry })
  const onDelete = (entry) => {
    setDeleting({ busy: false, reason: '' })
    setModal({ kind: 'delete', entry })
  }
  const confirmDelete = async () => {
    const entry = modal.entry
    setDeleting((d) => ({ ...d, busy: true }))
    try {
      const detail = await routinesApi.removeEntry(entry.id, published ? deleting.reason : '')
      toast.success('Period deleted', `${DAYS[entry.day_of_week]}, ${timeRange(entry)}`)
      saved(detail)
    } catch (err) {
      toast.error("Couldn't delete the period", getErrorMessage(err))
      setDeleting((d) => ({ ...d, busy: false }))
    }
  }

  const more = [
    { label: 'History', icon: History, onSelect: () => setModal({ kind: 'history' }) },
    can(PERMISSIONS.ROUTINES_MANAGE) && { label: 'Copy to another section', icon: CopyPlus, onSelect: () => setModal({ kind: 'copy' }) },
    can(PERMISSIONS.ROUTINES_PUBLISH) && a.archive && { separator: true },
    can(PERMISSIONS.ROUTINES_PUBLISH) && a.archive && { label: 'Archive routine', icon: Archive, onSelect: () => actions.archive(r) },
    can(PERMISSIONS.ROUTINES_MANAGE) && a.remove && { separator: true },
    can(PERMISSIONS.ROUTINES_MANAGE) && a.remove && { label: 'Delete draft', icon: Trash2, danger: true, onSelect: () => actions.remove(r) },
  ].filter(Boolean)

  return (
    <div className="space-y-6 animate-fade-in">
      <Breadcrumbs items={[{ label: 'Class routines', to: `/routines?year=${r.academic_year.id}` }, { label: `${r.class.name} – ${r.section.name}` }]} />
      <PageHeader
        eyebrow={
          <span className="flex flex-wrap items-center gap-2 text-[13px] text-slate-500">
            <RoutineStatusBadge status={r.status} />
            <span>{r.academic_year.name}</span>
            <span aria-hidden="true">·</span>
            <span>{daysLabel(r.working_days)}</span>
          </span>
        }
        title={routineTitle(r)}
        description={`${r.class.name} – Section ${r.section.name}${r.section.room_number ? ` · Room ${r.section.room_number}` : ''} · ${r.period_count} class periods, ${r.break_count} breaks, ${r.teacher_count} teachers`}
        actions={
          <>
            <Link to={`/routines/${r.id}/print`} className={buttonClasses('secondary')}>
              <Printer className="size-4" aria-hidden="true" />
              Print
            </Link>
            {editable && (
              <>
                <Button variant="secondary" icon={Settings2} onClick={() => setModal({ kind: 'settings' })}>
                  Settings
                </Button>
                <Button variant="secondary" icon={Rows3} onClick={() => setModal({ kind: 'bulk' })}>
                  Add several
                </Button>
                <Button icon={CalendarPlus} onClick={() => onAdd(dayFilter ?? r.working_days[0], null)}>
                  Add period
                </Button>
              </>
            )}
            {can(PERMISSIONS.ROUTINES_PUBLISH) && a.publish && (
              <Button variant="success" icon={Send} onClick={() => actions.publish(r)}>
                Publish
              </Button>
            )}
            <Menu
              label="More routine actions"
              items={more}
              trigger={(props) => (
                <button {...props} type="button" className={buttonClasses('secondary', 'icon')} aria-label="More routine actions">
                  <MoreHorizontal className="size-4" />
                </button>
              )}
            />
          </>
        }
      />

      {r.status === 'archived' && (
        <Alert tone="info" icon={Archive} title={`Archived ${formatDate(r.archived_at)}${r.archived_by ? ` by ${r.archived_by.name}` : ''}`}>
          {r.archive_reason ? `Reason: ${r.archive_reason}. ` : ''}Archived routines are kept as history and can't be edited. Copy it into a new routine to reuse it.
        </Alert>
      )}
      {published && (
        <Alert tone="success" icon={Send} title={`Published ${formatDate(r.published_at)}${r.published_by ? ` by ${r.published_by.name}` : ''}`}>
          Teachers see their periods. Changes still go through the same conflict checks, need a reason, and are kept in the history.
        </Alert>
      )}
      {r.academic_year.status === 'completed' && r.status !== 'archived' && (
        <Alert tone="warning" icon={TriangleAlert}>The {r.academic_year.name} academic year is completed, so this routine can't be changed.</Alert>
      )}
      {r.check.issues.length > 0 && r.status !== 'archived' && (
        <Alert tone="danger" icon={TriangleAlert} title={`${r.check.issues.length} issue${r.check.issues.length === 1 ? '' : 's'} ${r.status === 'draft' ? 'to fix before publishing' : 'need attention'}`}>
          <ul className="mt-1 list-disc space-y-0.5 pl-4" data-testid="routine-issues">
            {r.check.issues.map((i, n) => (
              <li key={n}>{i.message}</li>
            ))}
          </ul>
        </Alert>
      )}

      <Card className="p-4 sm:p-5">
        <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="Filter by day">
            {[null, ...r.working_days].map((d) => (
              <button
                key={d ?? 'all'}
                type="button"
                aria-pressed={dayFilter === d}
                onClick={() => setDayFilter(d)}
                className={cn(
                  'h-8 rounded-lg px-3 text-[13px] font-medium ring-1 ring-inset',
                  dayFilter === d ? 'bg-slate-900 text-white ring-slate-900' : 'bg-white text-slate-600 ring-slate-200 hover:bg-slate-50',
                )}
              >
                {d == null ? 'Whole week' : DAY_SHORT[d]}
              </button>
            ))}
          </div>
          <div role="radiogroup" aria-label="Layout" className="inline-flex self-start rounded-lg bg-slate-100 p-0.5">
            {[
              ['grid', 'Week grid', LayoutGrid],
              ['agenda', 'By day', List],
            ].map(([k, label, Icon]) => (
              <button key={k} type="button" role="radio" aria-checked={view === k} onClick={() => setView(k)}
                className={cn('inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-[13px] font-medium', view === k ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600')}>
                <Icon className="size-3.5" aria-hidden="true" />
                {label}
              </button>
            ))}
          </div>
        </div>
        {view === 'grid' ? (
          <WeeklyTimetable days={days} entries={r.entries} editable={editable} flagged={flagged} today={today} onAdd={onAdd} onEdit={onEdit} onDelete={onDelete}
            emptyText={dayFilter == null ? 'This routine has no periods yet' : `No periods on ${DAYS[dayFilter]}`} />
        ) : (
          <DayAgenda days={days} entries={r.entries} editable={editable} flagged={flagged} today={today} onAdd={onAdd} onEdit={onEdit} onDelete={onDelete} />
        )}
      </Card>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader title="Subjects and teachers" description="Subjects this class takes in the academic year, with the teacher assigned in this section." />
          {r.subjects.length === 0 ? (
            <EmptyState icon={CalendarDays} title="No subjects" description="Assign subjects to this class for the academic year first." />
          ) : (
            <ul className="divide-y divide-slate-100">
              {r.subjects.map((s) => (
                <li key={s.subject.id} className="flex items-center gap-3 px-5 py-3 sm:px-6">
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm font-medium text-slate-900">
                      {s.subject.name} <span className="text-xs font-normal text-slate-400">{s.subject.code}</span>
                    </span>
                    <span className={cn('block text-[13px]', s.teacher ? 'text-slate-500' : 'text-amber-700')}>
                      {s.teacher ? s.teacher.full_name : 'No teacher assigned in this section'}
                    </span>
                  </span>
                  <span className="text-right text-sm text-slate-700 tabular-nums">
                    {perSubject[s.subject.id] ?? 0}
                    <span className="block text-xs text-slate-400">per week</span>
                  </span>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card>
          <CardHeader title="Check" description={r.check.ready ? 'Ready to publish.' : 'Resolve the issues to publish.'} />
          <div className="space-y-2 px-5 pb-5 text-sm sm:px-6">
            {r.check.warnings.length === 0 && r.check.issues.length === 0 && <p className="text-emerald-700">No conflicts or gaps found.</p>}
            {r.check.warnings.map((w, n) => (
              <p key={n} className="flex gap-2 text-amber-800">
                <TriangleAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
                {w.message}
              </p>
            ))}
            <p className="pt-2 text-xs text-slate-500">Updated {formatRelative(r.updated_at)}{r.updated_by ? ` by ${r.updated_by.name}` : ''}.</p>
          </div>
        </Card>
      </div>

      {modal?.kind === 'entry' && <EntryFormModal routine={r} entry={modal.entry} preset={modal.preset} onClose={() => setModal(null)} onSaved={saved} />}
      {modal?.kind === 'bulk' && <BulkEntryModal routine={r} onClose={() => setModal(null)} onSaved={saved} />}
      {modal?.kind === 'copy' && <CopyRoutineModal routine={r} onClose={() => setModal(null)} />}
      {modal?.kind === 'history' && <HistoryModal routineId={r.id} onClose={() => setModal(null)} />}
      {modal?.kind === 'settings' && (
        <RoutineFormModal routine={r} onClose={() => setModal(null)} onSaved={saved} />
      )}
      {modal?.kind === 'delete' && (
        <ConfirmDialog
          open
          icon={Trash2}
          title="Delete this period?"
          description={`${modal.entry.entry_type === 'break' ? modal.entry.label || 'Break' : modal.entry.subject?.name} on ${DAYS[modal.entry.day_of_week]}, ${timeRange(modal.entry)}.`}
          confirmLabel="Delete period"
          loading={deleting.busy}
          confirmDisabled={published && !deleting.reason.trim()}
          onClose={() => !deleting.busy && setModal(null)}
          onConfirm={confirmDelete}
        >
          {published && (
            <TextArea className="mt-4 text-left" label="Reason for the change" required rows={2} maxLength={500} value={deleting.reason}
              onChange={(e) => setDeleting((d) => ({ ...d, reason: e.target.value }))} />
          )}
        </ConfirmDialog>
      )}
      {actions.dialogs}
    </div>
  )
}
