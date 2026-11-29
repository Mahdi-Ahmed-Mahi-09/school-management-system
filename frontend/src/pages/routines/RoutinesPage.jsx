import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Archive, CalendarDays, CalendarRange, CopyPlus, Eye, FileClock, ListChecks, Pencil, Plus, Printer, Search, SearchX, Send, Trash2, UsersRound, X } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { routinesApi } from '../../api/services'
import { CopyRoutineModal } from '../../components/routines/CopyRoutineModal'
import { RoutineFormModal } from '../../components/routines/RoutineFormModal'
import { RoutineStatusBadge } from '../../components/routines/RoutineStatusBadge'
import { useRoutineActions } from '../../components/routines/useRoutineActions'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, EmptyState, ErrorState, PageHeader, Skeleton, StatCard } from '../../components/ui/Display'
import { Select } from '../../components/ui/Field'
import { Pagination } from '../../components/ui/Pagination'
import { RowActionsMenu, SearchInput } from '../../components/ui/Table'
import { useAuth } from '../../hooks/useAuth'
import { useListParams } from '../../hooks/useListParams'
import { loadYearOptions, yearOptionLabel } from '../../lib/classes'
import { loadClasses, loadSections } from '../../lib/enrollments'
import { daysLabel, ROUTINE_STATUS_META, ROUTINE_STATUSES, routineActions } from '../../lib/routines'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate, formatNumber } from '../../lib/utils'

const PAGE_SIZE = 20

export default function RoutinesPage() {
  const { can } = useAuth()
  const navigate = useNavigate()
  const { params, updateParams, searchInput, setSearchInput, clearSearch, page } = useListParams()
  const yearParam = params.get('year') ?? ''
  const classId = params.get('class') ?? ''
  const sectionId = params.get('section') ?? ''
  const status = params.get('status') ?? ''
  const q = params.get('q') ?? ''

  const [options, setOptions] = useState({ loading: true, error: null, years: [], defaultYear: null, classes: [] })
  const [sections, setSections] = useState([])
  const [list, setList] = useState({ loading: true, error: null, routines: [], meta: null })
  const [stats, setStats] = useState(null)
  const [reloadKey, setReloadKey] = useState(0)
  const [creating, setCreating] = useState(false)
  const [copying, setCopying] = useState(null)
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])
  const actions = useRoutineActions({ onChanged: reload })

  const loadOptions = useCallback(() => {
    setOptions((o) => ({ ...o, loading: true, error: null }))
    Promise.all([loadYearOptions(), loadClasses()])
      .then(([y, classes]) => setOptions({ loading: false, error: null, ...y, classes }))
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
    routinesApi
      .list(
        { academic_year_id: yearId || undefined, class_id: classId || undefined, section_id: sectionId || undefined, status: status || undefined, search: q || undefined, page, page_size: PAGE_SIZE },
        { signal: controller.signal },
      )
      .then(({ routines, meta }) => setList({ loading: false, error: null, routines, meta }))
      .catch((err) => !controller.signal.aborted && setList({ loading: false, error: getErrorMessage(err), routines: [], meta: null }))
    return () => controller.abort()
  }, [options.loading, yearId, classId, sectionId, status, q, page, reloadKey])

  useEffect(() => {
    if (!yearId) {
      setStats(null)
      return
    }
    routinesApi
      .stats({ academic_year_id: yearId })
      .then(setStats)
      .catch(() => setStats(null))
  }, [yearId, reloadKey])

  const hasFilters = Boolean(classId || sectionId || status || q)
  const clearFilters = () => {
    clearSearch()
    updateParams({ class: '', section: '', status: '', q: '' })
  }

  const menuItems = (r) => {
    const a = routineActions(r)
    return [
      { label: 'View timetable', icon: Eye, onSelect: () => navigate(`/routines/${r.id}`) },
      can(PERMISSIONS.ROUTINES_MANAGE) && a.edit && { label: 'Edit periods', icon: Pencil, onSelect: () => navigate(`/routines/${r.id}`) },
      { label: 'Print', icon: Printer, onSelect: () => navigate(`/routines/${r.id}/print`) },
      can(PERMISSIONS.ROUTINES_MANAGE) && { label: 'Copy to another section', icon: CopyPlus, onSelect: () => setCopying(r) },
      can(PERMISSIONS.ROUTINES_PUBLISH) && (a.publish || a.archive) && { separator: true },
      can(PERMISSIONS.ROUTINES_PUBLISH) && a.publish && { label: 'Publish', icon: Send, onSelect: () => actions.publish(r) },
      can(PERMISSIONS.ROUTINES_PUBLISH) && a.archive && { label: 'Archive', icon: Archive, onSelect: () => actions.archive(r) },
      can(PERMISSIONS.ROUTINES_MANAGE) && a.remove && { label: 'Delete draft', icon: Trash2, danger: true, onSelect: () => actions.remove(r) },
    ].filter(Boolean)
  }

  const headerActions = (
    <>
      <Link to="/routines/teachers" className={buttonClasses('secondary')}>
        <UsersRound className="size-4" aria-hidden="true" />
        Teacher schedules
      </Link>
      <Link to="/routines/daily" className={buttonClasses('secondary')}>
        <CalendarRange className="size-4" aria-hidden="true" />
        Daily routine
      </Link>
      {can(PERMISSIONS.ROUTINES_MANAGE) && (
        <Button icon={Plus} onClick={() => setCreating(true)}>
          New routine
        </Button>
      )}
    </>
  )

  if (options.error) {
    return (
      <div className="space-y-6">
        <PageHeader title="Class routines" actions={headerActions} />
        <Card>
          <ErrorState title="Couldn't load the filters" message={options.error} onRetry={loadOptions} />
        </Card>
      </div>
    )
  }

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader
        title="Class routines"
        description="Weekly timetables for each section: periods, teachers and rooms, checked for clashes before they are published."
        actions={headerActions}
      />

      {!options.loading && options.years.length === 0 ? (
        <Card>
          <EmptyState icon={CalendarDays} title="No academic years yet" description="Create an academic year, its classes and sections before planning routines." />
        </Card>
      ) : (
        <>
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-5" aria-label="Routine statistics">
            <StatCard label="Active routines" value={formatNumber(stats?.active ?? 0)} icon={CalendarDays} tone="brand" loading={!stats} hint={stats && `${stats.archived} archived`} />
            <StatCard label="Published" value={formatNumber(stats?.published ?? 0)} icon={Send} tone="emerald" loading={!stats} />
            <StatCard label="Drafts" value={formatNumber(stats?.draft ?? 0)} icon={FileClock} tone="amber" loading={!stats} />
            <StatCard label="Scheduled periods" value={formatNumber(stats?.periods ?? 0)} icon={ListChecks} loading={!stats} hint={stats && `${stats.periods_today} today (published)`} />
            <StatCard label="Assigned teachers" value={formatNumber(stats?.teachers ?? 0)} icon={UsersRound} loading={!stats} />
          </div>
          {stats?.sections_without_routine > 0 && (
            <Alert tone="info" icon={CalendarDays}>
              {stats.sections_without_routine} of {stats.sections} active section{stats.sections === 1 ? '' : 's'} in {stats.academic_year?.name} {stats.sections_without_routine === 1 ? 'has' : 'have'} no routine yet.
            </Alert>
          )}

          <Card>
            <div className="grid gap-3 border-b border-slate-100 p-4 sm:grid-cols-2 sm:px-6 lg:grid-cols-4">
              <Select label="Academic year" value={yearId} disabled={options.loading} onChange={(e) => updateParams({ year: e.target.value, section: '' })}>
                {options.years.map((y) => (
                  <option key={y.id} value={y.id}>
                    {yearOptionLabel(y)}
                  </option>
                ))}
              </Select>
              <Select label="Class" value={classId} disabled={options.loading} onChange={(e) => updateParams({ class: e.target.value, section: '' })}>
                <option value="">All classes</option>
                {options.classes.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </Select>
              <Select label="Section" value={sectionId} disabled={!classId} onChange={(e) => updateParams({ section: e.target.value })}>
                <option value="">{classId ? 'All sections' : 'Choose a class first'}</option>
                {sections.map((s) => (
                  <option key={s.id} value={s.id}>
                    Section {s.name}
                  </option>
                ))}
              </Select>
              <Select label="Status" value={status} onChange={(e) => updateParams({ status: e.target.value })}>
                <option value="">Any status</option>
                {ROUTINE_STATUSES.map((s) => (
                  <option key={s} value={s}>
                    {ROUTINE_STATUS_META[s].label}
                  </option>
                ))}
              </Select>
            </div>
            <div className="flex flex-col gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-center sm:px-6">
              <SearchInput icon={Search} value={searchInput} onChange={setSearchInput} placeholder="Search by routine name, class or section" label="Search routines" />
              {hasFilters && (
                <Button variant="ghost" icon={X} onClick={clearFilters}>
                  Clear filters
                </Button>
              )}
            </div>

            {list.error ? (
              <ErrorState title="Couldn't load the routines" message={list.error} onRetry={reload} />
            ) : list.loading ? (
              <div className="space-y-3 p-6">
                {[0, 1, 2].map((i) => (
                  <Skeleton key={i} className="h-12" />
                ))}
              </div>
            ) : list.routines.length === 0 ? (
              hasFilters ? (
                <EmptyState icon={SearchX} title="No routines match" description="Try other filters." action={<Button variant="secondary" onClick={clearFilters}>Clear filters</Button>} />
              ) : (
                <EmptyState
                  icon={CalendarDays}
                  title="No routines in this academic year"
                  description="Create a weekly routine for a section, or copy one from another section."
                  action={can(PERMISSIONS.ROUTINES_MANAGE) && <Button icon={Plus} onClick={() => setCreating(true)}>New routine</Button>}
                />
              )
            ) : (
              <>
                <div className="overflow-x-auto">
                  <table className="min-w-full text-sm">
                    <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                      <tr>
                        <th className="px-4 py-3 sm:pl-6">Routine</th>
                        <th className="px-4 py-3">Class & section</th>
                        <th className="px-4 py-3">Working days</th>
                        <th className="px-4 py-3 text-right">Periods</th>
                        <th className="px-4 py-3">Status</th>
                        <th className="px-4 py-3">Last updated</th>
                        <th className="px-4 py-3 sm:pr-6">
                          <span className="sr-only">Actions</span>
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {list.routines.map((r) => (
                        <tr key={r.id} className="hover:bg-slate-50/70" data-testid="routine-row">
                          <td className="px-4 py-3 sm:pl-6">
                            <Link to={`/routines/${r.id}`} className="font-medium text-slate-900 hover:text-brand-700 hover:underline">
                              {r.name || `${r.class.name} – ${r.section.name}`}
                            </Link>
                            <span className="block text-xs text-slate-500">{r.academic_year.name}</span>
                          </td>
                          <td className="px-4 py-3 text-slate-700">
                            {r.class.name} – Section {r.section.name}
                          </td>
                          <td className="px-4 py-3 text-slate-600">{daysLabel(r.working_days)}</td>
                          <td className="px-4 py-3 text-right tabular-nums">
                            {r.period_count}
                            <span className="block text-xs text-slate-400">
                              {r.teacher_count} teacher{r.teacher_count === 1 ? '' : 's'}
                            </span>
                          </td>
                          <td className="px-4 py-3">
                            <RoutineStatusBadge status={r.status} />
                          </td>
                          <td className="px-4 py-3 text-slate-500">{formatDate(r.updated_at)}</td>
                          <td className="px-4 py-3 text-right sm:pr-6">
                            <RowActionsMenu label={`Actions for ${r.class.name} – ${r.section.name}`} items={menuItems(r)} />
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
        </>
      )}

      {creating && (
        <RoutineFormModal
          preset={{ yearId, classId, sectionId }}
          onClose={() => setCreating(false)}
          onSaved={(r) => {
            setCreating(false)
            navigate(`/routines/${r.id}`)
          }}
        />
      )}
      {copying && <CopyRoutineModal routine={copying} onClose={() => setCopying(null)} />}
      {actions.dialogs}
    </div>
  )
}
