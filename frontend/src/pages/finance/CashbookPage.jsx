import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { BookOpenText, Download, Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { financeApi } from '../../api/services'
import { Amount, FinancePrintHeading, FinancePrintStyle, MoneyStat } from '../../components/finance/FinanceParts'
import { Button } from '../../components/ui/Button'
import { Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { TXN_META, downloadFinanceCsv, monthStartISO, todayISO } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate } from '../../lib/utils'

export default function CashbookPage() {
  const { can } = useAuth()
  const toast = useToast()
  const [params, setParams] = useSearchParams()
  const account = params.get('account') ?? ''
  const from = params.get('from') ?? monthStartISO()
  const to = params.get('to') ?? todayISO()
  const [accounts, setAccounts] = useState([])
  const [state, setState] = useState({ loading: true, error: null, cb: null })
  const [exporting, setExporting] = useState(false)
  const set = (k, v) => {
    const next = new URLSearchParams(params)
    if (v) next.set(k, v)
    else next.delete(k)
    setParams(next, { replace: true })
  }
  useEffect(() => { financeApi.accounts().then(setAccounts).catch(() => setAccounts([])) }, [])
  useEffect(() => {
    setState((s) => ({ ...s, loading: true, error: null }))
    financeApi.cashbook({ account_id: account || undefined, from, to })
      .then((cb) => setState({ loading: false, error: null, cb }))
      .catch((err) => setState({ loading: false, error: getErrorMessage(err), cb: null }))
  }, [account, from, to])
  const exportCsv = async () => {
    setExporting(true)
    try {
      await downloadFinanceCsv({ report: 'cashbook', account_id: account || undefined, from, to })
    } catch (err) {
      toast.error("Couldn't export the cashbook", err.message)
    } finally {
      setExporting(false)
    }
  }
  const cb = state.cb
  const accountName = accounts.find((a) => a.id === account)?.name ?? 'All accounts'

  return (
    <div className="space-y-6 animate-fade-in">
      <FinancePrintStyle />
      <div className="print:hidden">
        <PageHeader eyebrow="Finance" title="Cashbook" description="Opening balance, money received, refunds, expenses and closing balance per day, straight from the transaction ledger."
          actions={
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" icon={Printer} onClick={() => window.print()} disabled={!cb}>Print</Button>
              {can(PERMISSIONS.FINANCE_EXPORT) && <Button variant="secondary" icon={Download} loading={exporting} onClick={exportCsv}>Export CSV</Button>}
            </div>
          } />
      </div>
      <Card className="flex flex-col flex-wrap gap-3 p-4 sm:flex-row sm:items-end sm:px-6 print:hidden">
        <Select label="Account" value={account} onChange={(e) => set('account', e.target.value)} className="sm:w-56">
          <option value="">All accounts</option>
          {accounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
        </Select>
        <Input label="From" type="date" value={from} onChange={(e) => set('from', e.target.value)} className="sm:w-40" />
        <Input label="To" type="date" value={to} onChange={(e) => set('to', e.target.value)} className="sm:w-40" />
      </Card>
      {state.error ? (
        <Card><ErrorState title="Couldn't load the cashbook" message={state.error} /></Card>
      ) : state.loading ? (
        <Skeleton className="h-96" />
      ) : (
        <div className="space-y-6" data-testid="cashbook">
          <div className="hidden print:block"><FinancePrintHeading title="Cashbook" lines={[accountName, `${formatDate(from)} – ${formatDate(to)}`]} /></div>
          <dl className="grid gap-3 sm:grid-cols-3 lg:grid-cols-6 print:grid-cols-6">
            <MoneyStat label="Opening" value={cb.opening} testId="cb-opening" />
            <MoneyStat label="Fee receipts" value={cb.receipts} tone="emerald" testId="cb-receipts" />
            <MoneyStat label="Other money in" value={cb.other_in} tone="emerald" hint="Expense reversals" />
            <MoneyStat label="Refunds and reversals" value={cb.refunds} tone="rose" />
            <MoneyStat label="Expenses" value={cb.expenses} tone="rose" />
            <MoneyStat label="Closing" value={cb.closing} tone="brand" testId="cb-closing" />
          </dl>
          <Card className="print:border-0 print:shadow-none">
            <CardHeader title="Daily summary" />
            {cb.days.length === 0 ? <EmptyState icon={BookOpenText} title="No movement in this period" /> : (
              <div className="relative overflow-x-auto">
                <table className="min-w-full text-sm">
                  <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                    <tr><th className="px-4 py-3 sm:pl-6">Date</th><th className="px-4 py-3 text-right">Opening</th><th className="px-4 py-3 text-right">Receipts</th><th className="px-4 py-3 text-right">Other in</th><th className="px-4 py-3 text-right">Refunds</th><th className="px-4 py-3 text-right">Expenses</th><th className="px-4 py-3 text-right sm:pr-6">Closing</th></tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {cb.days.map((d) => (
                      <tr key={d.date} data-testid="cashbook-day">
                        <td className="px-4 py-2.5 whitespace-nowrap sm:pl-6">{formatDate(d.date)}</td>
                        <td className="px-4 py-2.5 text-right"><Amount value={d.opening} /></td>
                        <td className="px-4 py-2.5 text-right"><Amount value={d.receipts} tone="good" /></td>
                        <td className="px-4 py-2.5 text-right"><Amount value={d.other_in} tone="good" /></td>
                        <td className="px-4 py-2.5 text-right"><Amount value={d.refunds} tone="bad" /></td>
                        <td className="px-4 py-2.5 text-right"><Amount value={d.expenses} tone="bad" /></td>
                        <td className="px-4 py-2.5 text-right sm:pr-6"><Amount value={d.closing} strong /></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
          <Card className="print:border-0 print:shadow-none">
            <CardHeader title="Transactions" description="The immutable ledger. Corrections appear as new reversing entries." />
            {cb.transactions.length === 0 ? <EmptyState icon={BookOpenText} title="No transactions" /> : (
              <div className="relative overflow-x-auto">
                <table className="min-w-full text-sm">
                  <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                    <tr><th className="px-4 py-3 sm:pl-6">Date</th><th className="px-4 py-3">Number</th><th className="px-4 py-3">Type</th><th className="px-4 py-3">Description</th><th className="px-4 py-3">Account</th><th className="px-4 py-3 text-right">In</th><th className="px-4 py-3 text-right sm:pr-6">Out</th></tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {cb.transactions.map((t) => (
                      <tr key={t.id} data-testid="cashbook-txn">
                        <td className="px-4 py-2.5 whitespace-nowrap sm:pl-6">{formatDate(t.transaction_date)}</td>
                        <td className="px-4 py-2.5 font-mono text-xs">{t.transaction_number}</td>
                        <td className="px-4 py-2.5 text-slate-600">{TXN_META[t.transaction_type]?.label ?? t.transaction_type}</td>
                        <td className="max-w-sm px-4 py-2.5 text-slate-600">{t.description}</td>
                        <td className="px-4 py-2.5 text-slate-600">{t.account.name}</td>
                        <td className="px-4 py-2.5 text-right">{t.direction === 'in' && <Amount value={t.amount} tone="good" />}</td>
                        <td className="px-4 py-2.5 text-right sm:pr-6">{t.direction === 'out' && <Amount value={t.amount} tone="bad" />}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </div>
      )}
    </div>
  )
}
