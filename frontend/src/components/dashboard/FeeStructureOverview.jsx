import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ReceiptText } from 'lucide-react'
import { feeStructuresApi } from '../../api/services'
import { formatNumber } from '../../lib/utils'
import { Skeleton } from '../ui/Display'
import { NoData, Panel } from './Panel'

/**
 * Fee structures of the current academic year (Feature 14). These are fee
 * policies only; fee collection stays "not available" until payments exist.
 */
export function FeeStructureOverview({ refreshKey, className }) {
  const [state, setState] = useState({ loading: true, error: false, data: null })
  useEffect(() => {
    let cancelled = false
    feeStructuresApi
      .stats()
      .then((data) => !cancelled && setState({ loading: false, error: false, data }))
      .catch(() => !cancelled && setState({ loading: false, error: true, data: null }))
    return () => {
      cancelled = true
    }
  }, [refreshKey])
  const d = state.data
  return (
    <Panel
      icon={ReceiptText}
      title="Fee structures"
      description={d?.academic_year ? `Fee policies of ${d.academic_year.name}.` : 'Fee policies by class and academic year.'}
      className={className}
      action={<Link to="/fees" className="text-[13px] font-medium text-brand-700 hover:underline">View all</Link>}
    >
      {state.loading ? (
        <Skeleton className="h-20" />
      ) : state.error ? (
        <NoData icon={ReceiptText} title="Couldn't load fee statistics" description="Refresh the dashboard to try again." />
      ) : (
        <div className="space-y-3" data-testid="fee-overview">
          <dl className="grid grid-cols-2 gap-3 sm:grid-cols-5">
            {[
              ['Structures', d.structures],
              ['Published', d.published],
              ['Drafts', d.draft],
              ['Archived', d.archived],
              ['Fee categories', d.categories],
            ].map(([label, value]) => (
              <div key={label} className="rounded-lg bg-slate-50 px-3 py-2.5 ring-1 ring-slate-200/70">
                <dt className="text-xs text-slate-500">{label}</dt>
                <dd className="mt-0.5 text-lg font-semibold text-slate-900 tabular-nums">{formatNumber(value)}</dd>
              </div>
            ))}
          </dl>
          {d.classes_without_published_structure > 0 && (
            <p className="text-[13px] text-amber-700">
              {d.classes_without_published_structure} of {d.classes} classes have no published fee structure.
            </p>
          )}
        </div>
      )}
    </Panel>
  )
}
