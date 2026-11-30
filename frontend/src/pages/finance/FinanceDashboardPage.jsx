import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Bar, BarChart, CartesianGrid, Cell, Legend, Pie, PieChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Banknote, FilePlus2, HandCoins, Landmark, ReceiptText, Wallet } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { financeApi } from '../../api/services'
import { ChartTooltip } from '../../components/dashboard/ChartParts'
import { BRAND, axisProps, gridProps } from '../../components/dashboard/chartTheme'
import { AccountTypeBadge, Amount, InvoiceStatusBadge, MoneyStat, PaymentStatusBadge } from '../../components/finance/FinanceParts'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { useAuth } from '../../hooks/useAuth'
import { methodLabel, money, paisa } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate, formatMonth } from '../../lib/utils'

const PIE = ['#4f46e5', '#10b981', '#f59e0b', '#0ea5e9', '#f43f5e', '#8b5cf6', '#14b8a6', '#64748b']
const toTaka = (v) => paisa(v) / 100
const compact = (v) => (Math.abs(v) >= 100000 ? `${+(v / 100000).toFixed(1)}L` : Math.abs(v) >= 10000 ? `${+(v / 1000).toFixed(1)}K` : v.toLocaleString('en-IN'))

export default function FinanceDashboardPage() {
  const { can } = useAuth()
  const [state, setState] = useState({ loading: true, error: null, data: null })
  const load = useCallback(() => {
    setState((s) => ({ ...s, loading: true, error: null }))
    financeApi.dashboard().then((data) => setState({ loading: false, error: null, data })).catch((err) => setState({ loading: false, error: getErrorMessage(err), data: null }))
  }, [])
  useEffect(load, [load])
  const d = state.data

  const months = d
    ? d.monthly_collection.map((m, i) => ({ month: m.month, collected: toTaka(m.amount), expenses: toTaka(d.monthly_expenses[i]?.amount) }))
    : []
  const byCategory = d ? d.collection_by_category.filter((c) => paisa(c.amount) > 0).map((c) => ({ name: c.name, value: toTaka(c.amount) })) : []
  const takaTip = (v) => money(Math.round(v * 100))

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader
        eyebrow="Finance"
        title="Finance overview"
        description="Fee collection, dues, expenses and account balances — every figure comes from recorded transactions."
        actions={
          <div className="flex flex-wrap gap-2">
            {can(PERMISSIONS.FINANCE_INVOICE) && (
              <Link to="/finance/invoices/generate" className={buttonClasses('secondary')}>
                <FilePlus2 className="size-4" aria-hidden="true" /> Generate invoices
              </Link>
            )}
            {can(PERMISSIONS.FINANCE_COLLECT) && (
              <Link to="/finance/collect" className={buttonClasses('primary')}>
                <HandCoins className="size-4" aria-hidden="true" /> Collect payment
              </Link>
            )}
          </div>
        }
      />
      {state.error ? (
        <Card><ErrorState title="Couldn't load the finance overview" message={state.error} onRetry={load} /></Card>
      ) : state.loading ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-24" />)}</div>
      ) : (
        <>
          <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4" data-testid="finance-kpis">
            <MoneyStat label="Collected today" value={d.collected_today} tone="emerald" testId="kpi-today" />
            <MoneyStat label="Collected this month" value={d.collected_this_month} tone="emerald" testId="kpi-month" />
            <MoneyStat label="Outstanding dues" value={d.outstanding} tone="amber" hint={`${money(d.overdue)} overdue`} testId="kpi-outstanding" />
            <MoneyStat label="Net cash flow this month" value={d.net_cash_flow_this_month} tone="brand"
              hint={`Expenses ${money(d.expenses_this_month)} · Refunds ${money(d.refunds_this_month)}`} testId="kpi-net" />
            <MoneyStat label="Total invoiced" value={d.total_invoiced} hint="Net of discounts, excluding cancelled" />
            <MoneyStat label="Overdue" value={d.overdue} tone="rose" />
            <MoneyStat label="Cheques awaiting clearance" value={d.pending_cheques} tone="sky" hint="Not counted as collected until cleared" />
            <MoneyStat label="Expenses this month" value={d.expenses_this_month} />
          </dl>

          <div className="grid gap-6 lg:grid-cols-3">
            <Card className="min-w-0 lg:col-span-2">
              <CardHeader title="Collection and expenses" description="The last 12 months, from the transaction ledger." />
              <div className="h-72 p-4" role="img" aria-label="Bar chart of monthly collection and expenses">
                {months.some((m) => m.collected || m.expenses) ? (
                  <ResponsiveContainer width="100%" height="100%">
                    <BarChart data={months} margin={{ top: 4, right: 8, bottom: 0, left: 0 }}>
                      <CartesianGrid {...gridProps} />
                      <XAxis dataKey="month" tickFormatter={(m) => formatMonth(m)} {...axisProps} />
                      <YAxis width={56} tickFormatter={compact} {...axisProps} />
                      <Tooltip cursor={{ fill: '#f1f5f9' }} content={<ChartTooltip labelFormatter={(m) => formatMonth(m, 'long')} valueFormatter={takaTip} />} />
                      <Legend wrapperStyle={{ fontSize: 12 }} />
                      <Bar dataKey="collected" name="Collected" fill={BRAND} radius={[4, 4, 0, 0]} maxBarSize={28} />
                      <Bar dataKey="expenses" name="Expenses" fill="#f59e0b" radius={[4, 4, 0, 0]} maxBarSize={28} />
                    </BarChart>
                  </ResponsiveContainer>
                ) : (
                  <EmptyState icon={Banknote} title="No transactions yet" description="Collections and expenses will be charted here." />
                )}
              </div>
            </Card>
            <Card className="min-w-0">
              <CardHeader title="Collected by fee category" description="This academic year." />
              <div className="h-72 p-4" role="img" aria-label="Pie chart of collection by fee category">
                {byCategory.length ? (
                  <ResponsiveContainer width="100%" height="100%">
                    <PieChart>
                      <Pie data={byCategory} dataKey="value" nameKey="name" innerRadius={50} outerRadius={85} paddingAngle={byCategory.length > 1 ? 2 : 0}>
                        {byCategory.map((c, i) => <Cell key={c.name} fill={PIE[i % PIE.length]} />)}
                      </Pie>
                      <Tooltip content={<ChartTooltip valueFormatter={takaTip} />} />
                      <Legend wrapperStyle={{ fontSize: 12 }} />
                    </PieChart>
                  </ResponsiveContainer>
                ) : (
                  <EmptyState icon={ReceiptText} title="Nothing collected yet" />
                )}
              </div>
            </Card>
          </div>

          <div className="grid gap-6 lg:grid-cols-2">
            <Card className="min-w-0">
              <CardHeader title="Accounts" description="Balances from the ledger: opening + money in − money out."
                action={<Link to="/finance/accounts" className="text-sm font-medium text-brand-700 hover:underline">Manage</Link>} />
              {d.accounts.length === 0 ? (
                <EmptyState icon={Landmark} title="No accounts" description="Add the cash box, bank and mobile accounts that receive money." />
              ) : (
                <ul className="divide-y divide-slate-100">
                  {d.accounts.map((a) => (
                    <li key={a.id} className="flex items-center justify-between gap-3 px-6 py-3 text-sm">
                      <span className="flex min-w-0 items-center gap-2"><span className="truncate font-medium text-slate-900">{a.name}</span><AccountTypeBadge type={a.account_type} /></span>
                      <Amount value={a.balance} strong />
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <Card className="min-w-0">
              <CardHeader title="Recent payments" action={<Link to="/finance/payments" className="text-sm font-medium text-brand-700 hover:underline">All payments</Link>} />
              {d.recent_payments.length === 0 ? (
                <EmptyState icon={Wallet} title="No payments yet" />
              ) : (
                <ul className="divide-y divide-slate-100">
                  {d.recent_payments.map((p) => (
                    <li key={p.id} className="flex items-center justify-between gap-3 px-6 py-3 text-sm">
                      <Link to={`/finance/payments/${p.id}`} className="min-w-0">
                        <span className="block truncate font-medium text-slate-900 hover:underline">{p.student.full_name}</span>
                        <span className="text-xs text-slate-500">{p.receipt_number} · {methodLabel(p.method)} · {formatDate(p.payment_date)}</span>
                      </Link>
                      <span className="flex shrink-0 flex-col items-end gap-1"><Amount value={p.amount} strong /><PaymentStatusBadge status={p.status} /></span>
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <Card className="min-w-0">
              <CardHeader title="Recent invoices" action={<Link to="/finance/invoices" className="text-sm font-medium text-brand-700 hover:underline">All invoices</Link>} />
              {d.recent_invoices.length === 0 ? (
                <EmptyState icon={ReceiptText} title="No invoices yet" />
              ) : (
                <ul className="divide-y divide-slate-100">
                  {d.recent_invoices.map((i) => (
                    <li key={i.id} className="flex items-center justify-between gap-3 px-6 py-3 text-sm">
                      <Link to={`/finance/invoices/${i.id}`} className="min-w-0">
                        <span className="block truncate font-medium text-slate-900 hover:underline">{i.student.full_name}</span>
                        <span className="text-xs text-slate-500">{i.invoice_number} · {i.billing_period_label}</span>
                      </Link>
                      <span className="flex shrink-0 flex-col items-end gap-1"><Amount value={i.net_payable} strong /><InvoiceStatusBadge invoice={i} /></span>
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <Card className="min-w-0">
              <CardHeader title="Recent expenses and refunds" action={<Link to="/finance/expenses" className="text-sm font-medium text-brand-700 hover:underline">Expenses</Link>} />
              {d.recent_expenses.length + d.recent_refunds.length === 0 ? (
                <EmptyState icon={Banknote} title="No expenses or refunds yet" />
              ) : (
                <ul className="divide-y divide-slate-100">
                  {d.recent_expenses.map((e) => (
                    <li key={e.id} className="flex items-center justify-between gap-3 px-6 py-3 text-sm">
                      <span className="min-w-0"><span className="block truncate font-medium text-slate-900">{e.description}</span>
                        <span className="text-xs text-slate-500">{e.expense_number} · {e.category.name} · {formatDate(e.expense_date)}</span></span>
                      <Amount value={e.amount} tone="bad" />
                    </li>
                  ))}
                  {d.recent_refunds.map((r) => (
                    <li key={r.id} className="flex items-center justify-between gap-3 px-6 py-3 text-sm">
                      <Link to={`/finance/payments/${r.payment_id}`} className="min-w-0"><span className="block truncate font-medium text-slate-900 hover:underline">{r.kind === 'reversal' ? 'Reversal' : 'Refund'} · {r.student.full_name}</span>
                        <span className="text-xs text-slate-500">{r.refund_number} · {formatDate(r.refund_date)}</span></Link>
                      <Amount value={r.amount} tone="bad" />
                    </li>
                  ))}
                </ul>
              )}
            </Card>
          </div>
        </>
      )}
    </div>
  )
}
