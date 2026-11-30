import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { BookOpenText, Landmark, Pencil, Plus, Power, PowerOff } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { financeApi } from '../../api/services'
import { AccountTypeBadge, Amount, MoneyStat } from '../../components/finance/FinanceParts'
import { Button } from '../../components/ui/Button'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton, StatusBadge } from '../../components/ui/Display'
import { Input, Select } from '../../components/ui/Field'
import { Modal } from '../../components/ui/Modal'
import { RowActionsMenu } from '../../components/ui/Table'
import { useConfirmAction } from '../../components/ui/useConfirmAction'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { ACCOUNT_TYPES, ACCOUNT_TYPE_META, sumMoney } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'

function AccountModal({ account, onClose, onDone }) {
  const toast = useToast()
  const isNew = !account.id
  const [f, setF] = useState({ name: account.name ?? '', account_type: account.account_type ?? 'cash', reference: account.reference ?? '', opening_balance: '' })
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  const submit = async (e) => {
    e.preventDefault()
    setBusy(true)
    setErrors({})
    try {
      const body = { name: f.name, account_type: f.account_type, reference: f.reference.trim() || undefined }
      if (isNew) await financeApi.createAccount({ ...body, opening_balance: f.opening_balance.trim() || '0' })
      else await financeApi.updateAccount(account.id, body)
      toast.success(isNew ? 'Account added' : 'Account updated', f.name)
      onDone()
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error("Couldn't save the account", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal open onClose={() => !busy && onClose()} title={isNew ? 'New financial account' : `Edit ${account.name}`} icon={Landmark}
      description="A cash box, bank account or mobile wallet that receives and pays money. Its balance is always calculated from the ledger."
      footer={<><Button variant="secondary" onClick={onClose} disabled={busy}>Cancel</Button><Button type="submit" form="account-form" loading={busy}>Save</Button></>}>
      <form id="account-form" onSubmit={submit} className="space-y-4">
        <Input label="Name" required value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} error={errors.name} maxLength={100} data-autofocus />
        <Select label="Type" value={f.account_type} onChange={(e) => setF({ ...f, account_type: e.target.value })} error={errors.account_type}>
          {ACCOUNT_TYPES.map((t) => <option key={t} value={t}>{ACCOUNT_TYPE_META[t].label}</option>)}
        </Select>
        <Input label="Reference" value={f.reference} onChange={(e) => setF({ ...f, reference: e.target.value })} error={errors.reference} maxLength={100}
          hint="For example the bank account number or the wallet's phone number. Never enter a PIN or password." />
        {isNew ? (
          <Input label="Opening balance (BDT)" inputMode="decimal" value={f.opening_balance} onChange={(e) => setF({ ...f, opening_balance: e.target.value })} error={errors.opening_balance}
            hint="Money already in the account. It can't be changed later." placeholder="0.00" />
        ) : (
          <p className="text-xs text-slate-500">The opening balance can't be changed — record an expense or a payment instead.</p>
        )}
      </form>
    </Modal>
  )
}

export default function AccountsPage() {
  const { can } = useAuth()
  const navigate = useNavigate()
  const manage = can(PERMISSIONS.FINANCE_ACCOUNTS)
  const { confirm, dialog } = useConfirmAction()
  const [state, setState] = useState({ loading: true, error: null, accounts: [] })
  const [editing, setEditing] = useState(null)
  const load = useCallback(() => {
    financeApi.accounts().then((accounts) => setState({ loading: false, error: null, accounts })).catch((err) => setState({ loading: false, error: getErrorMessage(err), accounts: [] }))
  }, [])
  useEffect(load, [load])
  const items = (a) => [
    manage && { label: 'Edit', icon: Pencil, onSelect: () => setEditing(a) },
    { label: 'Cashbook', icon: BookOpenText, onSelect: () => navigate(`/finance/cashbook?account=${a.id}`) },
    manage && a.status === 'active' && {
      label: 'Deactivate', icon: PowerOff, onSelect: () => confirm({ title: `Deactivate ${a.name}?`, icon: PowerOff, confirmLabel: 'Deactivate',
        description: 'It can no longer receive or pay money. Its history and balance stay.', run: () => financeApi.setAccountStatus(a.id, 'inactive'), success: ['Account deactivated', a.name], onDone: load }),
    },
    manage && a.status !== 'active' && {
      label: 'Activate', icon: Power, onSelect: () => confirm({ title: `Activate ${a.name}?`, tone: 'brand', icon: Power, confirmLabel: 'Activate',
        description: 'It can receive and pay money again.', run: () => financeApi.setAccountStatus(a.id, 'active'), success: ['Account activated', a.name], onDone: load }),
    },
  ].filter(Boolean)

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader eyebrow="Finance" title="Financial accounts" description="Where money is held. Balance = opening balance + money in − money out, from the immutable transaction ledger."
        actions={manage && <Button icon={Plus} onClick={() => setEditing({})}>New account</Button>} />
      {state.error ? (
        <Card><ErrorState title="Couldn't load accounts" message={state.error} onRetry={load} /></Card>
      ) : state.loading ? (
        <Skeleton className="h-64" />
      ) : state.accounts.length === 0 ? (
        <Card><EmptyState icon={Landmark} title="No accounts yet" description="Add the school's cash box, bank account and mobile wallets before collecting payments."
          action={manage && <Button icon={Plus} onClick={() => setEditing({})}>New account</Button>} /></Card>
      ) : (
        <>
          <dl className="grid gap-3 sm:grid-cols-3">
            <MoneyStat label="Total held (active accounts)" value={sumMoney(state.accounts.filter((a) => a.status === 'active'), (a) => a.balance)} tone="brand" />
            <MoneyStat label="Money in (all time)" value={sumMoney(state.accounts, (a) => a.total_in)} tone="emerald" />
            <MoneyStat label="Money out (all time)" value={sumMoney(state.accounts, (a) => a.total_out)} tone="rose" />
          </dl>
          <Card>
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr><th className="px-4 py-3 sm:pl-6">Account</th><th className="px-4 py-3">Type</th><th className="px-4 py-3 text-right">Opening</th><th className="px-4 py-3 text-right">In</th><th className="px-4 py-3 text-right">Out</th><th className="px-4 py-3 text-right">Balance</th><th className="px-4 py-3">Status</th><th className="px-4 py-3 sm:pr-6"><span className="sr-only">Actions</span></th></tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {state.accounts.map((a) => (
                    <tr key={a.id} className="hover:bg-slate-50/70" data-testid="account-row">
                      <td className="px-4 py-3 sm:pl-6"><Link to={`/finance/cashbook?account=${a.id}`} className="font-medium text-slate-900 hover:underline">{a.name}</Link>
                        {a.reference && <span className="block text-xs text-slate-500">{a.reference}</span>}<span className="block text-xs text-slate-400">{a.transaction_count} transactions</span></td>
                      <td className="px-4 py-3"><AccountTypeBadge type={a.account_type} /></td>
                      <td className="px-4 py-3 text-right"><Amount value={a.opening_balance} /></td>
                      <td className="px-4 py-3 text-right"><Amount value={a.total_in} tone="good" /></td>
                      <td className="px-4 py-3 text-right"><Amount value={a.total_out} tone="bad" /></td>
                      <td className="px-4 py-3 text-right"><Amount value={a.balance} strong /></td>
                      <td className="px-4 py-3"><StatusBadge status={a.status} /></td>
                      <td className="px-4 py-3 text-right sm:pr-6"><RowActionsMenu label={`Actions for ${a.name}`} items={items(a)} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>
        </>
      )}
      {editing && <AccountModal account={editing} onClose={() => setEditing(null)} onDone={() => { setEditing(null); load() }} />}
      {dialog}
    </div>
  )
}
