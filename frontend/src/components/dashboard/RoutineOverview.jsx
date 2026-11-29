import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Table2 } from 'lucide-react'
import { routinesApi } from '../../api/services'
import { DAYS } from '../../lib/routines'
import { formatNumber } from '../../lib/utils'
import { Skeleton } from '../ui/Display'
import { NoData, Panel } from './Panel'

/** Class routines of the current academic year (Feature 13), from GET /routines/statistics. */
export function RoutineOverview({ refreshKey, className }) {
  const [state, setState] = useState({ loading: true, error: false, data: null })
  useEffect(() => {
    let cancelled = false
    routinesApi
      .stats()
      .then((data) => !cancelled && setState({ loading: false, error: false, data }))
      .catch(() => !cancelled && setState({ loading: false, error: true, data: null }))
    return () => {
      cancelled = true
    }
  }, [refreshKey])
  const d = state.data
  const tiles = d && [
    ['Active routines', d.active],
    ['Published', d.published],
    ['Drafts', d.draft],
    ['Scheduled periods', d.periods],
    ['Assigned teachers', d.teachers],
    [`Periods on ${DAYS[d.today]}`, d.periods_today],
  ]
  return (
    <Panel
      icon={Table2}
      title="Class routines"
      description={d?.academic_year ? `Weekly timetables of ${d.academic_year.name}.` : 'Weekly timetables of the current academic year.'}
      className={className}
      action={
        <Link to="/routines" className="text-[13px] font-medium text-brand-700 hover:underline">
          View all
        </Link>
      }
    >
      {state.loading ? (
        <Skeleton className="h-20" />
      ) : state.error ? (
        <NoData icon={Table2} title="Couldn't load routine statistics" description="Refresh the dashboard to try again." />
      ) : !d.academic_year ? (
        <NoData icon={Table2} title="No current academic year" description="Routine statistics appear once an academic year is active." />
      ) : (
        <div className="space-y-3" data-testid="routine-overview">
          <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            {tiles.map(([label, value]) => (
              <div key={label} className="rounded-lg bg-slate-50 px-3 py-2.5 ring-1 ring-slate-200/70">
                <dt className="text-xs text-slate-500">{label}</dt>
                <dd className="mt-0.5 text-lg font-semibold text-slate-900 tabular-nums">{formatNumber(value)}</dd>
              </div>
            ))}
          </dl>
          {d.sections_without_routine > 0 && (
            <p className="text-[13px] text-amber-700">
              {d.sections_without_routine} of {d.sections} active sections have no routine yet.
            </p>
          )}
        </div>
      )}
    </Panel>
  )
}
