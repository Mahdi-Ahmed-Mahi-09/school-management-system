import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { BarChart3, Download, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { financeApi } from '../../api/services'
import { Amount, FinancePrintHeading, FinancePrintStyle, MoneyStat, SchoolFilters, useSchoolOptions } from '../../components/finance/FinanceParts'
import { Button } from '../../components/ui/Button'
import { Alert, Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { downloadFinanceCsv, formatBDT, monthStartISO, todayISO } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'
import { cn, formatDate, formatMonth } from '../../lib/utils'

const mcol = (k, label, tone) => ({ key: k, label, money: true, tone })
const named = (list) => (list ?? []).map((x) => `${x.name}: ${formatBDT(x.amount)}`).join(' · ')

/** Each report: its filters, its columns and whether it exports to CSV. */
const REPORTS = {
  'daily-collection': {
    label: 'Daily collection', range: true, account: true, csv: true,
    columns: [{ key: 'date', label: 'Date', fmt: formatDate }, { key: 'payments', label: 'Payments' }, mcol('collected', 'Collected', 'good'), mcol('refunded', 'Refunded', 'bad'),
      { key: 'by_method', label: 'By method', fmt: named }, { key: 'by_account', label: 'By account', fmt: named }],
  },
  'monthly-collection': {
    label: 'Monthly collection', range: true, csv: true, defaultFrom: () => `${Number(todayISO().slice(0, 4)) - 1}${todayISO().slice(4, 8)}01`,
    columns: [{ key: 'month', label: 'Month', fmt: (m) => formatMonth(m, 'long') }, mcol('invoiced', 'Invoiced'), mcol('collected', 'Collected', 'good'), mcol('refunded', 'Refunded', 'bad'),
      mcol('outstanding', 'Still outstanding', 'warn'), { key: 'transactions', label: 'Payments' }],
  },
  'class-wise': {
    label: 'Class-wise', year: true, yearRequired: true, school: true, csv: true,
    columns: [{ key: 'class', label: 'Class', fmt: (c, r) => `${c.name} – ${r.section.name}` }, { key: 'students', label: 'Students' }, mcol('invoiced', 'Invoiced'),
      mcol('collected', 'Collected', 'good'), mcol('outstanding', 'Outstanding', 'warn'), mcol('overdue', 'Overdue', 'bad')],
  },
  'student-wise': {
    label: 'Student-wise', year: true, yearRequired: true, school: true, csv: true,
    columns: [{ key: 'student', label: 'Student', fmt: (s) => `${s.full_name} (${s.admission_number})`, link: (r) => `/finance/ledger/${r.student.id}` },
      { key: 'class', label: 'Class', fmt: (c, r) => `${c.name} – ${r.section.name}` }, { key: 'invoices', label: 'Invoices' }, mcol('charged', 'Charged'), mcol('discounts', 'Discounts'),
      mcol('paid', 'Paid', 'good'), mcol('refunded', 'Refunded', 'bad'), mcol('outstanding', 'Outstanding', 'warn')],
  },
  'category-wise': {
    label: 'Fee category-wise', year: true, school: true, csv: true,
    columns: [{ key: 'category', label: 'Category', fmt: (c, r) => `${c} (${r.code})` }, mcol('invoiced', 'Invoiced'), mcol('discounts', 'Discounts'),
      mcol('collected', 'Collected', 'good'), mcol('outstanding', 'Outstanding', 'warn')],
  },
  expenses: {
    label: 'Expenses', range: true, account: true, csv: true,
    columns: [{ key: 'category', label: 'Category' }, { key: 'account', label: 'Account' }, { key: 'count', label: 'Expenses' }, mcol('amount', 'Amount', 'bad'),
      { key: 'first_date', label: 'First', fmt: formatDate }, { key: 'last_date', label: 'Last', fmt: formatDate }],
  },
  'income-expense': { label: 'Income vs expense', range: true, summary: true },
}

export default function FinanceReportsPage() {
  const { can } = useAuth()
  const toast = useToast()
  const [params, setParams] = useSearchParams()
  const kind = REPORTS[params.get('report')] ? params.get('report') : 'daily-collection'
  const r = REPORTS[kind]
  const from = params.get('from') ?? (r.defaultFrom ? r.defaultFrom() : monthStartISO())
  const to = params.get('to') ?? todayISO()
  const year = params.get('year') ?? ''
  const cls = params.get('class') ?? ''
  const section = params.get('section') ?? ''
  const account = params.get('account') ?? ''
  const options = useSchoolOptions(year, cls)
  const [accounts, setAccounts] = useState([])
  const [state, setState] = useState({ loading: true, error: null, data: null, kind: null })
  const [exporting, setExporting] = useState(false)
  const update = (changes) => {
    const next = new URLSearchParams(params)
    for (const [k, v] of Object.entries(changes)) {
      if (v) next.set(k, v)
      else next.delete(k)
    }
    setParams(next, { replace: true })
  }
  useEffect(() => { financeApi.accounts().then(setAccounts).catch(() => setAccounts([])) }, [])
  // Year-based reports default to the current academic year.
  useEffect(() => {
    if (r.year && !year && options.current) update({ year: options.current.id })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [kind, options.current])
  const query = {
    from: r.range ? from : undefined, to: r.range ? to : undefined, account_id: r.account ? account || undefined : undefined,
    academic_year_id: r.year ? year || undefined : undefined, class_id: r.school ? cls || undefined : undefined, section_id: r.school ? section || undefined : undefined,
  }
  const key = JSON.stringify(query)
  useEffect(() => {
    if (r.yearRequired && !JSON.parse(key).academic_year_id) {
      setState({ loading: false, error: null, data: null, kind })
      return
    }
    let live = true
    setState((s) => ({ ...s, loading: true, error: null }))
    financeApi.report(kind, JSON.parse(key))
      .then((data) => live && setState({ loading: false, error: null, data, kind }))
      .catch((err) => live && setState({ loading: false, error: getErrorMessage(err), data: null, kind }))
    return () => { live = false }
  }, [kind, key, r.yearRequired])
  const exportCsv = async () => {
    setExporting(true)
    try {
      await downloadFinanceCsv({ report: kind, ...query })
    } catch (err) {
      toast.error("Couldn't export the report", err.message)
    } finally {
      setExporting(false)
    }
  }
  // Data of another report (while the new one loads) is never rendered with this report's columns.
  const current = state.kind === kind
  const rows = current && Array.isArray(state.data) ? state.data : []

  return (
    <div className="space-y-6 animate-fade-in">
      <FinancePrintStyle landscape />
      <div className="print:hidden">
        <PageHeader eyebrow="Finance" title="Financial reports" description="Every report is calculated from invoices, payments and the transaction ledger in the database."
          actions={
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" icon={Printer} onClick={() => window.print()} disabled={!state.data}>Print</Button>
              {r.csv && can(PERMISSIONS.FINANCE_EXPORT) && <Button variant="secondary" icon={Download} loading={exporting} onClick={exportCsv} disabled={!state.data}>Export CSV</Button>}
            </div>
          } />
      </div>
      <div className="flex flex-wrap gap-1 border-b border-slate-200 print:hidden" role="tablist">
        {Object.entries(REPORTS).map(([k, v]) => (
          <button key={k} type="button" role="tab" aria-selected={kind === k} onClick={() => setParams(new URLSearchParams({ report: k }), { replace: true })}
            className={cn('-mb-px border-b-2 px-3 py-2 text-sm font-medium whitespace-nowrap', kind === k ? 'border-brand-600 text-brand-700' : 'border-transparent text-slate-500 hover:text-slate-800')}>
            {v.label}
          </button>
        ))}
      </div>
      <Card className="flex flex-col flex-wrap gap-3 p-4 sm:flex-row sm:items-end sm:px-6 print:hidden">
        {r.range && (
          <>
            <Input label="From" type="date" value={from} onChange={(e) => update({ from: e.target.value })} className="sm:w-40" />
            <Input label="To" type="date" value={to} onChange={(e) => update({ to: e.target.value })} className="sm:w-40" />
          </>
        )}
        {r.account && (
          <Select label="Account" value={account} onChange={(e) => update({ account: e.target.value })} className="sm:w-48">
            <option value="">All accounts</option>
            {accounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
          </Select>
        )}
        {r.year && (r.school ? (
          <SchoolFilters options={options} year={year} cls={cls} section={section} onChange={update} anyYear={!r.yearRequired} />
        ) : null)}
      </Card>
      {state.error ? (
        <Card><ErrorState title="Couldn't run the report" message={state.error} /></Card>
      ) : state.loading || !current ? (
        <Skeleton className="h-72" />
      ) : !state.data ? (
        <Card><EmptyState icon={BarChart3} title="Choose an academic year" /></Card>
      ) : r.summary ? (
        <div className="space-y-4" data-testid="report-summary">
          <div className="hidden print:block"><FinancePrintHeading title={r.label} lines={[`${formatDate(from)} – ${formatDate(to)}`]} /></div>
          <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            <MoneyStat label="Student fee collections" value={state.data.student_collections} tone="emerald" />
            <MoneyStat label="Expense reversals (money back in)" value={state.data.expense_reversals} tone="emerald" />
            <MoneyStat label="Refunds" value={state.data.refunds} tone="rose" />
            <MoneyStat label="Payment reversals" value={state.data.reversals} tone="rose" />
            <MoneyStat label="Expenses" value={state.data.expenses} tone="rose" />
            <MoneyStat label="Net cash flow" value={state.data.net_cash_flow} tone="brand" testId="net-cash-flow" />
          </dl>
          <Alert tone="info">Invoices issued in the period: <Amount value={state.data.invoiced} strong /> — charges, not cash received.</Alert>
        </div>
      ) : rows.length === 0 ? (
        <Card><EmptyState icon={BarChart3} title="Nothing to report" description="No records match these filters." /></Card>
      ) : (
        <Card className="print:border-0 print:shadow-none" data-testid="report-table">
          <div className="hidden p-4 print:block"><FinancePrintHeading title={r.label} lines={[r.range ? `${formatDate(from)} – ${formatDate(to)}` : options.years.find((y) => y.id === year)?.name]} /></div>
          <div className="relative overflow-x-auto">
            <table className="min-w-full text-sm">
              <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                <tr>{r.columns.map((c, i) => <th key={c.key} className={cn('px-4 py-3', c.money && 'text-right', i === 0 && 'sm:pl-6')}>{c.label}</th>)}</tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {rows.map((row, ri) => (
                  <tr key={ri} data-testid="report-row">
                    {r.columns.map((c, i) => (
                      <td key={c.key} className={cn('px-4 py-2.5', c.money ? 'text-right' : 'text-slate-700', i === 0 && 'font-medium text-slate-900 sm:pl-6')}>
                        {c.money ? <Amount value={row[c.key]} tone={c.tone} /> : c.link ? <Link to={c.link(row)} className="hover:underline">{c.fmt ? c.fmt(row[c.key], row) : row[c.key]}</Link>
                          : c.fmt ? c.fmt(row[c.key], row) : row[c.key]}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      )}
    </div>
  )
}
