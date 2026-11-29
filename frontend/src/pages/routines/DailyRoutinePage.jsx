import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { CalendarRange, Coffee, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { routinesApi } from '../../api/services'
import { PrintHeading, PrintPageStyle } from '../../components/routines/PrintParts'
import { RoutineStatusBadge } from '../../components/routines/RoutineStatusBadge'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Select } from '../../components/ui/Field'
import { useListParams } from '../../hooks/useListParams'
import { loadYearOptions, yearOptionLabel } from '../../lib/classes'
import { loadClasses, loadSections } from '../../lib/enrollments'
import { DAYS, subjectTint, timeRange, timeSlots } from '../../lib/routines'
import { cn } from '../../lib/utils'

/** Every period of one weekday across sections (admin). */
export default function DailyRoutinePage() {
  const { params, updateParams } = useListParams()
  const [today] = useState(() => new Date().getDay())
  const yearParam = params.get('year') ?? ''
  const day = params.get('day') ?? String(today)
  const classId = params.get('class') ?? ''
  const sectionId = params.get('section') ?? ''
  const status = params.get('status') ?? ''
  const [options, setOptions] = useState({ loading: true, error: null, years: [], defaultYear: null, classes: [] })
  const [sections, setSections] = useState([])
  const [state, setState] = useState({ loading: true, error: null, data: null })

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
    if (options.loading || !yearId) return
    let cancelled = false
    setState((s) => ({ ...s, loading: true, error: null }))
    routinesApi
      .daily({ academic_year_id: yearId, day, class_id: classId || undefined, section_id: sectionId || undefined, status: status || undefined })
      .then((data) => !cancelled && setState({ loading: false, error: null, data }))
      .catch((err) => !cancelled && setState({ loading: false, error: getErrorMessage(err), data: null }))
    return () => {
      cancelled = true
    }
  }, [options.loading, yearId, day, classId, sectionId, status])

  const items = state.data?.items ?? []
  const slots = timeSlots(items)
  return (
    <div className="space-y-6 animate-fade-in">
      <PrintPageStyle />
      <div className="space-y-3 print:hidden">
        <Breadcrumbs items={[{ label: 'Class routines', to: '/routines' }, { label: 'Daily routine' }]} />
        <PageHeader
          title="Daily routine"
          description="All periods scheduled on one day of the week, in time order."
          actions={items.length > 0 && <Button variant="secondary" icon={Printer} onClick={() => window.print()}>Print</Button>}
        />
      </div>
      {options.error ? (
        <Card>
          <ErrorState title="Couldn't load the filters" message={options.error} onRetry={loadOptions} />
        </Card>
      ) : (
        <Card className="grid gap-3 p-4 sm:grid-cols-2 sm:p-5 lg:grid-cols-5 print:hidden">
          <Select label="Academic year" value={yearId} disabled={options.loading} onChange={(e) => updateParams({ year: e.target.value, section: '' })}>
            {options.years.map((y) => (
              <option key={y.id} value={y.id}>
                {yearOptionLabel(y)}
              </option>
            ))}
          </Select>
          <Select label="Day" value={day} onChange={(e) => updateParams({ day: e.target.value })}>
            {DAYS.map((d, i) => (
              <option key={d} value={i}>
                {d}
                {i === today ? ' (today)' : ''}
              </option>
            ))}
          </Select>
          <Select label="Class" value={classId} onChange={(e) => updateParams({ class: e.target.value, section: '' })}>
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
          <Select label="Routines" value={status} onChange={(e) => updateParams({ status: e.target.value })}>
            <option value="">Drafts and published</option>
            <option value="published">Published only</option>
            <option value="draft">Drafts only</option>
          </Select>
        </Card>
      )}
      <div className="hidden print:block">
        <PrintHeading title={`Daily routine — ${DAYS[Number(day)]}`} lines={[`Academic year ${year?.name ?? ''}`]} />
      </div>
      {state.error ? (
        <Card>
          <ErrorState title="Couldn't load the day" message={state.error} />
        </Card>
      ) : state.loading ? (
        <Skeleton className="h-72" />
      ) : items.length === 0 ? (
        <Card>
          <EmptyState icon={CalendarRange} title={`Nothing scheduled on ${DAYS[Number(day)]}`} description="No routine in these filters has periods on this day." />
        </Card>
      ) : (
        <Card className="overflow-hidden print:border-0 print:shadow-none">
          <div className="overflow-x-auto">
            <table className="min-w-full text-sm" data-testid="daily-table">
              <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                <tr>
                  <th className="px-4 py-2.5 sm:pl-6">Time</th>
                  <th className="px-4 py-2.5">Class & section</th>
                  <th className="px-4 py-2.5">Subject</th>
                  <th className="px-4 py-2.5">Teacher</th>
                  <th className="px-4 py-2.5">Room</th>
                  <th className="px-4 py-2.5 sm:pr-6">Routine</th>
                </tr>
              </thead>
              {slots.map((slot) => {
                const rows = items.filter((i) => timeRange(i) === slot.key)
                return (
                  <tbody key={slot.key} className="border-t border-slate-200">
                    {rows.map((i, n) => (
                      <tr key={i.id} className={cn(i.entry_type === 'break' && 'bg-slate-50/70 text-slate-500')}>
                        {n === 0 && (
                          <th scope="rowgroup" rowSpan={rows.length} className="px-4 py-2.5 text-left align-top font-semibold whitespace-nowrap text-slate-900 tabular-nums sm:pl-6">
                            {slot.key}
                          </th>
                        )}
                        <td className="px-4 py-2.5">
                          <Link to={`/routines/${i.routine.id}`} className="hover:text-brand-700 hover:underline print:no-underline">
                            {i.class.name} – {i.section.name}
                          </Link>
                        </td>
                        <td className="px-4 py-2.5">
                          {i.entry_type === 'break' ? (
                            <span className="inline-flex items-center gap-1">
                              <Coffee className="size-3.5" aria-hidden="true" />
                              {i.label || 'Break'}
                            </span>
                          ) : (
                            <span className={cn('rounded px-1.5 py-0.5 text-[13px] font-medium ring-1 ring-inset', subjectTint(i.subject?.id))}>{i.subject?.name}</span>
                          )}
                        </td>
                        <td className="px-4 py-2.5">{i.teacher?.full_name ?? '—'}</td>
                        <td className="px-4 py-2.5">{i.room_number ?? '—'}</td>
                        <td className="px-4 py-2.5 sm:pr-6">
                          <RoutineStatusBadge status={i.routine.status} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                )
              })}
            </table>
          </div>
        </Card>
      )}
    </div>
  )
}
