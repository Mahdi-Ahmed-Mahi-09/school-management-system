import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { HandCoins, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { financeApi } from '../../api/services'
import { FinancePrintHeading, FinancePrintStyle, MoneyStat, StudentSearch, useSchoolOptions } from '../../components/finance/FinanceParts'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { useAuth } from '../../hooks/useAuth'
import { LEDGER_META, money, paisa } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate, formatDateTime } from '../../lib/utils'

export default function StudentLedgerPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const { can } = useAuth()
  const [params, setParams] = useSearchParams()
  const year = params.get('year') ?? ''
  const from = params.get('from') ?? ''
  const to = params.get('to') ?? ''
  const options = useSchoolOptions('', '')
  const [state, setState] = useState({ loading: Boolean(id), error: null, l: null })
  const [printedAt] = useState(() => new Date().toISOString())
  const set = (k, v) => {
    const next = new URLSearchParams(params)
    if (v) next.set(k, v)
    else next.delete(k)
    setParams(next, { replace: true })
  }
  useEffect(() => {
    if (!id) return
    setState((s) => ({ ...s, loading: true, error: null }))
    financeApi.studentLedger(id, { academic_year_id: year || undefined, from: from || undefined, to: to || undefined })
      .then((l) => setState({ loading: false, error: null, l }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), l: null }))
  }, [id, year, from, to])
  const l = state.l

  return (
    <div className="space-y-6 animate-fade-in">
      <FinancePrintStyle />
      <div className="space-y-3 print:hidden">
        <Breadcrumbs items={[{ label: 'Dues', to: '/finance/dues' }, { label: 'Student ledger' }]} />
        <PageHeader title="Student ledger" description="Every charge, discount, payment and refund of a student, with the running balance."
          actions={l && (
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" icon={Printer} onClick={() => window.print()}>Print</Button>
              {can(PERMISSIONS.FINANCE_COLLECT) && paisa(l.outstanding) > 0 && (
                <Link to={`/finance/collect?student=${l.student.id}`} className={buttonClasses('primary')}><HandCoins className="size-4" aria-hidden="true" /> Collect payment</Link>
              )}
            </div>
          )} />
      </div>
      <Card className="flex flex-col flex-wrap gap-3 p-4 sm:flex-row sm:items-end sm:px-6 print:hidden">
        <div className="min-w-64 flex-1">
          <StudentSearch value={l?.student ?? null} onChange={(s) => navigate(s ? `/finance/ledger/${s.id}` : '/finance/ledger')} />
        </div>
        <Select label="Academic year" value={year} onChange={(e) => set('year', e.target.value)} className="sm:w-44">
          <option value="">All years</option>
          {options.years.map((y) => <option key={y.id} value={y.id}>{y.name}</option>)}
        </Select>
        <Input label="From" type="date" value={from} onChange={(e) => set('from', e.target.value)} className="sm:w-40" />
        <Input label="To" type="date" value={to} onChange={(e) => set('to', e.target.value)} className="sm:w-40" />
      </Card>
      {!id ? (
        <Card><EmptyState icon={HandCoins} title="Choose a student" description="Search by name or admission number to see their ledger." /></Card>
      ) : state.error ? (
        <Card><ErrorState title="Couldn't load the ledger" message={state.error} /></Card>
      ) : state.loading ? (
        <Skeleton className="h-96" />
      ) : (
        <Card className="space-y-6 p-6 print:border-0 print:p-0 print:shadow-none" data-testid="student-ledger">
          <FinancePrintHeading title="Student fee ledger" lines={[
            `${l.student.full_name} · ${l.student.admission_number}`,
            l.class ? `${l.class.name}${l.section ? ` – Section ${l.section.name}` : ''}${l.roll_number ? `, roll ${l.roll_number}` : ''} · ${l.academic_year?.name ?? ''}` : null,
            from || to ? `Period ${from ? formatDate(from) : 'start'} – ${to ? formatDate(to) : 'today'}` : null,
          ]} />
          <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4 print:grid-cols-4">
            <MoneyStat label="Charges" value={l.total_charges} />
            <MoneyStat label="Discounts" value={l.total_discounts} tone="sky" />
            <MoneyStat label="Payments (net of refunds)" value={l.total_payments} tone="emerald" />
            <MoneyStat label="Outstanding" value={l.outstanding} tone="amber" hint={paisa(l.overdue) ? `${money(l.overdue)} overdue` : undefined} testId="ledger-outstanding" />
          </dl>
          {l.entries.length === 0 ? (
            <EmptyState icon={HandCoins} title="No entries" description="No invoices or payments in this period." />
          ) : (
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="border-y border-slate-200 text-left text-xs font-medium text-slate-500">
                  <tr><th className="py-2 pr-4">Date</th><th className="py-2 pr-4">Entry</th><th className="py-2 pr-4">Reference</th><th className="py-2 pr-4 text-right">Charge</th><th className="py-2 pr-4 text-right">Discount</th><th className="py-2 pr-4 text-right">Payment</th><th className="py-2 text-right">Balance</th></tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {l.entries.map((e, i) => (
                    <tr key={i} data-testid="ledger-entry">
                      <td className="py-2 pr-4 whitespace-nowrap text-slate-600">{e.date ? formatDate(e.date) : ''}</td>
                      <td className="py-2 pr-4"><span className="font-medium text-slate-900">{LEDGER_META[e.type] ?? e.type}</span><span className="block text-xs text-slate-500">{e.description}</span></td>
                      <td className="py-2 pr-4 font-mono text-xs text-slate-600">{[e.invoice_number, e.receipt_number, e.reference].filter(Boolean).join(' · ')}</td>
                      <td className="py-2 pr-4 text-right tabular-nums">{paisa(e.charge) ? money(e.charge) : ''}</td>
                      <td className="py-2 pr-4 text-right tabular-nums">{paisa(e.discount) ? money(e.discount) : ''}</td>
                      <td className="py-2 pr-4 text-right tabular-nums">{paisa(e.payment) ? money(e.payment) : ''}</td>
                      <td className="py-2 text-right font-medium tabular-nums">{money(e.balance)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <p className="text-xs text-slate-400">Negative amounts reverse earlier entries. Pending cheques and bounced cheques are shown but never change the balance. Printed {formatDateTime(printedAt)}.</p>
        </Card>
      )}
    </div>
  )
}
