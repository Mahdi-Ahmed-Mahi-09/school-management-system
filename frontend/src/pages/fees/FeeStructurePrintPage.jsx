import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { feeStructuresApi } from '../../api/services'
import { FeeStatusBadge, FrequencySummary } from '../../components/fees/FeeBadges'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Alert, Card, ErrorState, Skeleton } from '../../components/ui/Display'
import { formatBDT, FREQUENCY_META, scopeLabel } from '../../lib/fees'
import { formatDate } from '../../lib/utils'

/** Print-friendly fee structure (A4 portrait, no navigation). */
export default function FeeStructurePrintPage() {
  const { id } = useParams()
  const [state, setState] = useState({ loading: true, error: null, s: null })
  const [printedAt] = useState(() => new Date().toISOString())
  useEffect(() => {
    feeStructuresApi
      .get(id)
      .then((s) => setState({ loading: false, error: null, s }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), s: null }))
  }, [id])
  const s = state.s
  if (state.error) {
    return (
      <Card>
        <ErrorState title="Couldn't load the fee structure" message={state.error} />
      </Card>
    )
  }
  if (state.loading) return <Skeleton className="h-96" />
  const withPlans = s.items.filter((it) => it.installments.length)
  return (
    <div className="space-y-6">
      <style>{'@page { size: A4; margin: 14mm; }'}</style>
      <div className="flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Link to={`/fees/structures/${s.id}`} className={buttonClasses('ghost')}>
          <ArrowLeft className="size-4" aria-hidden="true" />
          Back to the fee structure
        </Link>
        <Button icon={Printer} onClick={() => window.print()}>Print</Button>
      </div>
      {s.status !== 'published' && (
        <Alert tone="warning" className="print:hidden">This structure is {s.status}; the printout is marked “{s.status}”.</Alert>
      )}
      <Card className="mx-auto max-w-4xl space-y-6 p-6 sm:p-8 print:max-w-none print:border-0 print:p-0 print:shadow-none" data-testid="fee-print">
        <header className="flex items-start justify-between gap-4 border-b border-slate-200 pb-4">
          <div>
            <p className="text-xs font-semibold tracking-wider text-brand-700 uppercase">Classora · Fee structure</p>
            <h1 className="mt-1 text-xl font-semibold text-slate-900">{s.name}</h1>
            <p className="text-sm text-slate-600">
              {s.class.name} · {scopeLabel(s)} · Academic year {s.academic_year.name}
            </p>
            <p className="font-mono text-xs text-slate-500">
              {s.code}
              {s.revision > 1 && ` · revision ${s.revision}`}
            </p>
          </div>
          <FeeStatusBadge status={s.status} />
        </header>
        {s.description && <p className="text-sm text-slate-700">{s.description}</p>}
        <table className="w-full text-sm">
          <thead className="border-b border-slate-300 text-left text-xs font-semibold text-slate-600">
            <tr>
              <th className="py-2 pr-3">Fee</th>
              <th className="py-2 pr-3">Billed</th>
              <th className="py-2 pr-3">Type</th>
              <th className="py-2 text-right">Amount</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {s.items.map((it) => (
              <tr key={it.id}>
                <td className="py-2 pr-3">
                  <span className="font-medium text-slate-900">{it.category.name}</span>
                  {it.description && <span className="block text-xs text-slate-500">{it.description}</span>}
                </td>
                <td className="py-2 pr-3 text-slate-700">{FREQUENCY_META[it.billing_frequency].label}</td>
                <td className="py-2 pr-3 text-slate-700">{it.is_compulsory ? 'Compulsory' : 'Optional'}</td>
                <td className="py-2 text-right font-medium text-slate-900 tabular-nums">{formatBDT(it.amount)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {withPlans.length > 0 && (
          <section className="break-inside-avoid space-y-3">
            <h2 className="text-sm font-semibold text-slate-900">Installments</h2>
            {withPlans.map((it) => (
              <div key={it.id}>
                <p className="text-[13px] font-medium text-slate-800">
                  {it.category.name} — {formatBDT(it.amount)}
                </p>
                <table className="mt-1 w-full text-[13px]">
                  <tbody className="divide-y divide-slate-100">
                    {it.installments.map((n) => (
                      <tr key={n.id}>
                        <td className="py-1 pr-3 text-slate-700">{n.name}</td>
                        <td className="py-1 pr-3 text-slate-500">due {formatDate(n.due_date)}</td>
                        <td className="py-1 text-right tabular-nums">{formatBDT(n.amount)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ))}
          </section>
        )}
        <section className="break-inside-avoid">
          <h2 className="mb-2 text-sm font-semibold text-slate-900">Summary by billing frequency</h2>
          <FrequencySummary rows={s.summary.by_frequency} />
        </section>
        <p className="text-xs text-slate-400">
          {s.published_at ? `Published ${formatDate(s.published_at)}. ` : ''}Printed {formatDate(printedAt)}.
        </p>
      </Card>
    </div>
  )
}
