import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ReceiptText } from 'lucide-react'
import { feeStructuresApi } from '../../api/services'
import { formatBDT, FREQUENCY_META } from '../../lib/fees'
import { Card, Skeleton } from '../ui/Display'

/**
 * The published fee structure that applies to an enrollment: the section's
 * own structure if it has one, otherwise the class's. No charges are shown —
 * billing is not part of fee structures.
 */
export function EnrollmentFeeCard({ enrollmentId }) {
  const [state, setState] = useState({ loading: true, error: null, data: null })
  useEffect(() => {
    let cancelled = false
    feeStructuresApi
      .applicable({ enrollment_id: enrollmentId })
      .then((data) => !cancelled && setState({ loading: false, error: null, data }))
      .catch(() => !cancelled && setState({ loading: false, error: 'Couldn’t load the fee structure.', data: null }))
    return () => {
      cancelled = true
    }
  }, [enrollmentId])
  const s = state.data?.structure
  return (
    <Card>
      <div className="flex items-center gap-2.5 border-b border-slate-100 px-5 py-3.5 sm:px-6">
        <ReceiptText className="size-4 text-slate-400" aria-hidden="true" />
        <h2 className="text-sm font-semibold text-slate-900">Fee structure</h2>
      </div>
      <div className="p-5 text-sm sm:p-6" data-testid="enrollment-fee">
        {state.loading ? (
          <Skeleton className="h-10" />
        ) : state.error ? (
          <p className="text-rose-600">{state.error}</p>
        ) : !s ? (
          <p className="text-slate-500">{state.data.note}</p>
        ) : (
          <>
            <Link to={`/fees/structures/${s.id}`} className="font-medium text-brand-700 hover:underline">{s.name}</Link>
            <p className="text-xs text-slate-500">{state.data.scope === 'section' ? `Section ${s.section.name} has its own fees.` : 'Class fees (all sections).'}</p>
            <ul className="mt-2 space-y-0.5">
              {s.summary.by_frequency.filter((r) => r.compulsory !== '0.00').map((r) => (
                <li key={r.billing_frequency} className="tabular-nums">
                  {formatBDT(r.compulsory)} <span className="text-xs text-slate-500">{FREQUENCY_META[r.billing_frequency].label.toLowerCase()}, compulsory</span>
                </li>
              ))}
            </ul>
          </>
        )}
      </div>
    </Card>
  )
}
