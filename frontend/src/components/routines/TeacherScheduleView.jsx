import { CalendarClock } from 'lucide-react'
import { DAYS, scheduleDays, timeRange } from '../../lib/routines'
import { Card, CardHeader, EmptyState } from '../ui/Display'
import { RoutineStatusBadge } from './RoutineStatusBadge'
import { WeeklyTimetable } from './WeeklyTimetable'

/** A teacher's periods as a weekly grid and as a list. */
export function TeacherScheduleView({ items, today, showStatus = true, emptyTitle = 'No periods', emptyDescription }) {
  const periods = items.filter((i) => i.entry_type === 'class')
  if (periods.length === 0) {
    return (
      <Card>
        <EmptyState icon={CalendarClock} title={emptyTitle} description={emptyDescription} />
      </Card>
    )
  }
  return (
    <div className="space-y-6">
      <Card className="p-4 sm:p-5 print:p-0 print:shadow-none print:border-0">
        <WeeklyTimetable days={scheduleDays(periods)} entries={periods} mode="teacher" today={today} />
      </Card>
      <Card className="print:hidden">
        <CardHeader title="All periods" description={`${periods.length} class period${periods.length === 1 ? '' : 's'} a week.`} />
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm" data-testid="schedule-table">
            <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-2.5 sm:pl-6">Day</th>
                <th className="px-4 py-2.5">Time</th>
                <th className="px-4 py-2.5">Class</th>
                <th className="px-4 py-2.5">Section</th>
                <th className="px-4 py-2.5">Subject</th>
                <th className="px-4 py-2.5">Room</th>
                {showStatus && <th className="px-4 py-2.5 sm:pr-6">Routine</th>}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {periods.map((i) => (
                <tr key={i.id} className={today === i.day_of_week ? 'bg-brand-50/40' : undefined}>
                  <td className="px-4 py-2.5 font-medium text-slate-900 sm:pl-6">{DAYS[i.day_of_week]}</td>
                  <td className="px-4 py-2.5 tabular-nums">{timeRange(i)}</td>
                  <td className="px-4 py-2.5">{i.class.name}</td>
                  <td className="px-4 py-2.5">{i.section.name}</td>
                  <td className="px-4 py-2.5">{i.subject?.name}</td>
                  <td className="px-4 py-2.5 text-slate-600">{i.room_number ?? '—'}</td>
                  {showStatus && (
                    <td className="px-4 py-2.5 sm:pr-6">
                      <RoutineStatusBadge status={i.routine.status} />
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  )
}
