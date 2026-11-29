import { Coffee, DoorOpen, MoreHorizontal, Pencil, Plus, Trash2, TriangleAlert } from 'lucide-react'
import { Menu } from '../ui/Menu'
import { DAYS, DAY_SHORT, durationLabel, subjectTint, timeRange, timeSlots } from '../../lib/routines'
import { cn } from '../../lib/utils'
import { Badge } from '../ui/Display'
import { RoutineStatusBadge } from './RoutineStatusBadge'

const BREAK_BG =
  'bg-[repeating-linear-gradient(135deg,#f8fafc_0,#f8fafc_6px,#f1f5f9_6px,#f1f5f9_12px)] ring-slate-200 text-slate-600'

/** Who or where: the teacher on section routines, the class on teacher schedules. */
function subline(e, mode) {
  if (mode === 'teacher' || mode === 'daily') return e.class ? `${e.class.name} – ${e.section.name}` : ''
  return e.teacher?.full_name ?? ''
}

/** One period of the timetable: a subject card or a break. */
export function EntryCard({ e, mode = 'section', flagged, editable, onEdit, onDelete, compact }) {
  const isBreak = e.entry_type === 'break'
  const items = [
    { label: 'Edit period', icon: Pencil, onSelect: () => onEdit?.(e) },
    { label: 'Delete period', icon: Trash2, danger: true, onSelect: () => onDelete?.(e) },
  ]
  const title = isBreak ? e.label || 'Break' : e.subject?.name
  const who = isBreak ? null : subline(e, mode)
  return (
    <div
      data-testid="routine-entry"
      data-day={e.day_of_week}
      className={cn(
        'group relative h-full rounded-lg px-2.5 py-2 text-left ring-1 ring-inset',
        isBreak ? BREAK_BG : subjectTint(e.subject?.id),
        flagged && 'ring-2 ring-rose-400',
      )}
    >
      <div className="flex items-start justify-between gap-1">
        <p className={cn('min-w-0 text-[13px] leading-5 font-semibold', isBreak && 'flex items-center gap-1 font-medium')}>
          {isBreak && <Coffee className="size-3.5 shrink-0" aria-hidden="true" />}
          <span className="break-words">{title}</span>
        </p>
        <span className="flex shrink-0 items-center gap-1">
          {flagged && <TriangleAlert className="size-3.5 text-rose-600" aria-label="Needs attention" />}
          {e.period_number != null && (
            <span className="rounded bg-white/70 px-1 text-[11px] font-semibold text-slate-600 tabular-nums ring-1 ring-black/5" title={`Period ${e.period_number}`}>
              P{e.period_number}
            </span>
          )}
          {editable && (
            <span className="print:hidden">
              <Menu
                label={`Actions for ${title} on ${DAYS[e.day_of_week]} ${timeRange(e)}`}
                items={items}
                trigger={(props) => (
                  <button
                    {...props}
                    type="button"
                    className="flex size-6 items-center justify-center rounded-md text-current opacity-60 hover:bg-white/70 hover:opacity-100 focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-brand-500/40"
                  >
                    <MoreHorizontal className="size-3.5" />
                  </button>
                )}
              />
            </span>
          )}
        </span>
      </div>
      {who && <p className="truncate text-xs opacity-80">{who}</p>}
      {!compact && (
        <p className="mt-0.5 flex flex-wrap items-center gap-x-2 text-[11px] opacity-70 tabular-nums">
          <span>{timeRange(e)}</span>
          {e.room_number && (
            <span className="inline-flex items-center gap-0.5">
              <DoorOpen className="size-3" aria-hidden="true" />
              {e.room_number}
            </span>
          )}
        </p>
      )}
      {mode !== 'section' && e.routine && e.routine.status !== 'published' && (
        <div className="mt-1">
          <RoutineStatusBadge status={e.routine.status} />
        </div>
      )}
    </div>
  )
}

/**
 * Weekly timetable: chronological time slots down the side, working days
 * across. Days may have different numbers of periods; a slot only shows the
 * periods that start and end at exactly those times.
 */
export function WeeklyTimetable({ days, entries, mode = 'section', editable = false, flagged, today, onAdd, onEdit, onDelete, emptyText }) {
  const shown = [...days].sort((a, b) => a - b)
  const visible = entries.filter((e) => shown.includes(e.day_of_week))
  const slots = timeSlots(visible)
  const cell = new Map()
  for (const e of visible) {
    const key = `${e.day_of_week}|${timeRange(e)}`
    cell.set(key, [...(cell.get(key) ?? []), e])
  }
  if (!slots.length) {
    return (
      <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-slate-200 bg-slate-50/50 px-6 py-12 text-center">
        <p className="text-sm font-medium text-slate-700">{emptyText ?? 'No periods yet'}</p>
        {editable && onAdd && (
          <button
            type="button"
            onClick={() => onAdd(shown[0], null)}
            className="mt-3 inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium text-brand-700 hover:bg-brand-50 print:hidden"
          >
            <Plus className="size-4" aria-hidden="true" />
            Add the first period
          </button>
        )}
      </div>
    )
  }
  const allBreak = (slot) => shown.every((d) => (cell.get(`${d}|${slot.key}`) ?? []).every((e) => e.entry_type === 'break')) &&
    shown.some((d) => cell.get(`${d}|${slot.key}`))
  return (
    <div className="overflow-x-auto rounded-xl ring-1 ring-slate-200 print:overflow-visible print:ring-slate-300" data-testid="weekly-timetable">
      <table className="w-full min-w-[640px] border-collapse text-sm print:min-w-0">
        <caption className="sr-only">Weekly timetable</caption>
        <thead>
          <tr className="bg-slate-50 text-xs font-semibold text-slate-600 print:bg-slate-100">
            <th scope="col" className="sticky left-0 z-10 w-28 border-b border-slate-200 bg-slate-50 px-3 py-2.5 text-left print:static print:bg-slate-100">
              Time
            </th>
            {shown.map((d) => (
              <th
                key={d}
                scope="col"
                className={cn('min-w-36 border-b border-l border-slate-200 px-3 py-2.5 text-left', today === d && 'bg-brand-50 text-brand-800')}
              >
                <span className="hidden sm:inline print:inline">{DAYS[d]}</span>
                <span className="sm:hidden print:hidden">{DAY_SHORT[d]}</span>
                {today === d && <span className="ml-1.5 rounded bg-brand-600 px-1.5 py-0.5 text-[10px] font-semibold text-white uppercase print:hidden">Today</span>}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {slots.map((slot) => (
            <tr key={slot.key} className={cn('align-top', allBreak(slot) && 'bg-slate-50/60')}>
              <th scope="row" className="sticky left-0 z-10 border-b border-slate-100 bg-white px-3 py-2 text-left align-top print:static">
                <span className="block text-[13px] font-semibold text-slate-900 tabular-nums">{slot.start}</span>
                <span className="block text-xs text-slate-500 tabular-nums">to {slot.end}</span>
                <span className="block text-[11px] text-slate-400">{durationLabel({ start_time: slot.start, end_time: slot.end })}</span>
              </th>
              {shown.map((d) => {
                const here = cell.get(`${d}|${slot.key}`) ?? []
                return (
                  <td key={d} className={cn('border-b border-l border-slate-100 p-1.5', today === d && 'bg-brand-50/30')}>
                    {here.length ? (
                      <div className="space-y-1.5">
                        {here.map((e) => (
                          <EntryCard key={e.id} e={e} mode={mode} flagged={flagged?.has(e.id)} editable={editable} onEdit={onEdit} onDelete={onDelete} />
                        ))}
                      </div>
                    ) : editable && onAdd ? (
                      <button
                        type="button"
                        onClick={() => onAdd(d, slot)}
                        aria-label={`Add a period on ${DAYS[d]} ${slot.key}`}
                        className="flex h-full min-h-14 w-full items-center justify-center rounded-lg border border-dashed border-transparent text-slate-300 transition hover:border-slate-300 hover:bg-slate-50 hover:text-slate-500 focus-visible:border-brand-400 focus-visible:text-brand-600 focus-visible:outline-none print:hidden"
                      >
                        <Plus className="size-4" aria-hidden="true" />
                      </button>
                    ) : (
                      <span className="block min-h-10" aria-hidden="true" />
                    )}
                  </td>
                )
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/** The same periods as a list per day: easier to read on phones. */
export function DayAgenda({ days, entries, mode = 'section', editable, flagged, today, onAdd, onEdit, onDelete }) {
  const shown = [...days].sort((a, b) => a - b)
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3" data-testid="day-agenda">
      {shown.map((d) => {
        const list = entries.filter((e) => e.day_of_week === d).sort((a, b) => a.start_time.localeCompare(b.start_time))
        const periods = list.filter((e) => e.entry_type === 'class').length
        return (
          <section key={d} className={cn('rounded-xl ring-1 ring-slate-200', today === d && 'ring-brand-300')} aria-label={DAYS[d]}>
            <header className={cn('flex items-center justify-between rounded-t-xl border-b border-slate-100 px-4 py-2.5', today === d ? 'bg-brand-50' : 'bg-slate-50')}>
              <h3 className="text-sm font-semibold text-slate-900">
                {DAYS[d]}
                {today === d && <span className="ml-2 text-xs font-medium text-brand-700">Today</span>}
              </h3>
              <Badge className="bg-white text-slate-600 ring-slate-200">
                {periods} period{periods === 1 ? '' : 's'}
              </Badge>
            </header>
            <div className="space-y-2 p-3">
              {list.length === 0 && <p className="px-1 py-2 text-[13px] text-slate-400">No periods.</p>}
              {list.map((e) => (
                <EntryCard key={e.id} e={e} mode={mode} flagged={flagged?.has(e.id)} editable={editable} onEdit={onEdit} onDelete={onDelete} />
              ))}
              {editable && onAdd && (
                <button
                  type="button"
                  onClick={() => onAdd(d, null)}
                  className="flex w-full items-center justify-center gap-1.5 rounded-lg border border-dashed border-slate-200 py-2 text-[13px] font-medium text-slate-500 hover:border-slate-300 hover:bg-slate-50 hover:text-slate-700 print:hidden"
                >
                  <Plus className="size-3.5" aria-hidden="true" />
                  Add to {DAY_SHORT[d]}
                </button>
              )}
            </div>
          </section>
        )
      })}
    </div>
  )
}
