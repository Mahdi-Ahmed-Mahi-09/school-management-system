import { useCallback, useEffect, useState } from 'react'
import { CheckCircle2, Download, Pencil, Plus, Receipt, Search, SearchX, Tags, Trash2, Undo2, X } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { financeApi } from '../../api/services'
import { Amount, ExpenseStatusBadge, MoneyStat, ReasonDialog } from '../../components/finance/FinanceParts'
import { Button } from '../../components/ui/Button'
import { Card, EmptyState, ErrorState, PageHeader, Skeleton, StatusBadge } from '../../components/ui/Display'
import { Checkbox, Input, Select } from '../../components/ui/Field'
import { Modal } from '../../components/ui/Modal'
import { Pagination } from '../../components/ui/Pagination'
import { TextArea } from '../../components/ui/Sections'
import { RowActionsMenu, SearchInput } from '../../components/ui/Table'
import { useConfirmAction } from '../../components/ui/useConfirmAction'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { useListParams } from '../../hooks/useListParams'
import { EXPENSE_STATUS_META, METHOD_META, PAYMENT_METHODS, downloadFinanceCsv, methodLabel, newIdempotencyKey, todayISO } from '../../lib/finance'
import { PERMISSIONS } from '../../lib/roles'
import { formatDate } from '../../lib/utils'

function ExpenseModal({ expense, categories, accounts, onClose, onDone }) {
  const toast = useToast()
  const isNew = !expense.id
  const [f, setF] = useState({
    category_id: expense.category?.id ?? '', description: expense.description ?? '', amount: expense.amount ?? '', expense_date: expense.expense_date ?? todayISO(),
    account_id: expense.account?.id ?? '', paid_to: expense.paid_to ?? '', method: expense.method ?? 'cash', reference: expense.reference ?? '', remarks: expense.remarks ?? '', record: true,
  })
  const [key] = useState(newIdempotencyKey)
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  const submit = async (e) => {
    e.preventDefault()
    setBusy(true)
    setErrors({})
    const body = { ...f, amount: String(f.amount).trim(), paid_to: f.paid_to.trim() || undefined, reference: f.reference.trim() || undefined, remarks: f.remarks.trim() || undefined }
    try {
      if (isNew) await financeApi.createExpense({ ...body, idempotency_key: key })
      else {
        delete body.record
        await financeApi.updateExpense(expense.id, { ...body, version: expense.version })
      }
      toast.success(isNew ? (f.record ? 'Expense recorded' : 'Draft saved') : 'Draft updated', f.description)
      onDone()
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error("Couldn't save the expense", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal open onClose={() => !busy && onClose()} title={isNew ? 'New expense' : 'Edit draft expense'} icon={Receipt} size="lg"
      description="A recorded expense takes money out of the chosen account. It can't be edited afterwards — only reversed with a reason."
      footer={<><Button variant="secondary" onClick={onClose} disabled={busy}>Cancel</Button><Button type="submit" form="expense-form" loading={busy}>{isNew && f.record ? 'Record expense' : 'Save draft'}</Button></>}>
      <form id="expense-form" onSubmit={submit} className="grid gap-4 sm:grid-cols-2">
        <Select label="Category" required value={f.category_id} onChange={(e) => setF({ ...f, category_id: e.target.value })} error={errors.category_id}>
          <option value="">Choose…</option>
          {categories.filter((c) => c.status === 'active' || c.id === f.category_id).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </Select>
        <Input label="Amount (BDT)" required inputMode="decimal" value={f.amount} onChange={(e) => setF({ ...f, amount: e.target.value })} error={errors.amount} />
        <Input label="Description" required className="sm:col-span-2" value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} error={errors.description} maxLength={300} />
        <Input label="Date" type="date" required max={todayISO()} value={f.expense_date} onChange={(e) => setF({ ...f, expense_date: e.target.value })} error={errors.expense_date} />
        <Select label="Paid from" required value={f.account_id} onChange={(e) => setF({ ...f, account_id: e.target.value })} error={errors.account_id}>
          <option value="">Choose…</option>
          {accounts.filter((a) => a.status === 'active').map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
        </Select>
        <Select label="Method" value={f.method} onChange={(e) => setF({ ...f, method: e.target.value })} error={errors.method}>
          {PAYMENT_METHODS.map((m) => <option key={m} value={m}>{METHOD_META[m].label}</option>)}
        </Select>
        <Input label="Paid to" value={f.paid_to} onChange={(e) => setF({ ...f, paid_to: e.target.value })} error={errors.paid_to} maxLength={150} />
        <Input label="Reference" value={f.reference} onChange={(e) => setF({ ...f, reference: e.target.value })} error={errors.reference} maxLength={100} hint="Bill, voucher or transaction number." />
        <TextArea label="Remarks" className="sm:col-span-2" rows={2} value={f.remarks} onChange={(e) => setF({ ...f, remarks: e.target.value })} error={errors.remarks} maxLength={500} />
        {isNew && <Checkbox className="sm:col-span-2" label="Record now" description="Untick to save a draft that can still be edited." checked={f.record} onChange={(e) => setF({ ...f, record: e.target.checked })} />}
      </form>
    </Modal>
  )
}

function CategoriesModal({ categories, onClose, onChange, manage }) {
  const toast = useToast()
  const [name, setName] = useState('')
  const [error, setError] = useState(null)
  const [busy, setBusy] = useState(false)
  const add = async (e) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      onChange(await financeApi.createExpenseCategory({ name }))
      setName('')
      toast.success('Category added', name)
    } catch (err) {
      setError(getFieldErrors(err).name ?? getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  const toggle = async (c) => {
    try {
      onChange(await financeApi.updateExpenseCategory(c.id, { name: c.name, description: c.description ?? undefined, status: c.status === 'active' ? 'inactive' : 'active' }))
    } catch (err) {
      toast.error("Couldn't update the category", getErrorMessage(err))
    }
  }
  return (
    <Modal open onClose={onClose} title="Expense categories" icon={Tags} footer={<Button variant="secondary" onClick={onClose}>Done</Button>}>
      <div className="space-y-4">
        {manage && (
          <form onSubmit={add} className="flex items-end gap-2">
            <Input label="New category" value={name} onChange={(e) => setName(e.target.value)} error={error} className="flex-1" maxLength={100} placeholder="e.g. Electricity" />
            <Button type="submit" icon={Plus} loading={busy} disabled={!name.trim()}>Add</Button>
          </form>
        )}
        <ul className="divide-y divide-slate-100 rounded-lg border border-slate-200">
          {categories.map((c) => (
            <li key={c.id} className="flex items-center justify-between gap-3 px-3 py-2 text-sm">
              <span className="min-w-0"><span className="font-medium text-slate-900">{c.name}</span><span className="block text-xs text-slate-500">{c.expense_count} expenses</span></span>
              <span className="flex items-center gap-2"><StatusBadge status={c.status} />
                {manage && <Button size="sm" variant="ghost" onClick={() => toggle(c)}>{c.status === 'active' ? 'Deactivate' : 'Activate'}</Button>}</span>
            </li>
          ))}
          {categories.length === 0 && <li className="px-3 py-4 text-center text-sm text-slate-500">No categories yet.</li>}
        </ul>
      </div>
    </Modal>
  )
}

export default function ExpensesPage() {
  const { can } = useAuth()
  const toast = useToast()
  const write = can(PERMISSIONS.FINANCE_EXPENSE)
  const { confirm, dialog } = useConfirmAction()
  const { params, updateParams, searchInput, setSearchInput, clearSearch, page } = useListParams()
  const category = params.get('category') ?? ''
  const account = params.get('account') ?? ''
  const status = params.get('status') ?? ''
  const from = params.get('from') ?? ''
  const to = params.get('to') ?? ''
  const q = params.get('q') ?? ''
  const [list, setList] = useState({ loading: true, error: null, expenses: [], meta: null, total: '0.00' })
  const [categories, setCategories] = useState([])
  const [accounts, setAccounts] = useState([])
  const [reloadKey, setReloadKey] = useState(0)
  const [editing, setEditing] = useState(null)
  const [reversing, setReversing] = useState(null)
  const [showCategories, setShowCategories] = useState(false)
  const [exporting, setExporting] = useState(false)
  const reload = useCallback(() => setReloadKey((k) => k + 1), [])
  useEffect(() => {
    financeApi.expenseCategories().then(setCategories).catch(() => setCategories([]))
    financeApi.accounts().then(setAccounts).catch(() => setAccounts([]))
  }, [reloadKey])
  const query = { category_id: category || undefined, account_id: account || undefined, status: status || undefined, from: from || undefined, to: to || undefined, search: q || undefined }
  const key = JSON.stringify(query)
  useEffect(() => {
    const controller = new AbortController()
    setList((s) => ({ ...s, loading: true, error: null }))
    financeApi.expenses({ ...JSON.parse(key), page, page_size: 25 }, { signal: controller.signal })
      .then((r) => setList({ loading: false, error: null, ...r }))
      .catch((err) => !controller.signal.aborted && setList({ loading: false, error: getErrorMessage(err), expenses: [], meta: null, total: '0.00' }))
    return () => controller.abort()
  }, [key, page, reloadKey])
  const exportCsv = async () => {
    setExporting(true)
    try {
      await downloadFinanceCsv({ report: 'expenses', from: from || undefined, to: to || undefined, account_id: account || undefined })
    } catch (err) {
      toast.error("Couldn't export expenses", err.message)
    } finally {
      setExporting(false)
    }
  }
  const items = (e) => [
    write && e.status === 'draft' && { label: 'Edit', icon: Pencil, onSelect: () => setEditing(e) },
    write && e.status === 'draft' && {
      label: 'Record', icon: CheckCircle2, onSelect: () => confirm({ title: `Record ${e.expense_number}?`, tone: 'brand', icon: CheckCircle2, confirmLabel: 'Record',
        description: `The amount is taken out of ${e.account.name}. Recorded expenses can't be edited.`, run: () => financeApi.recordExpense(e.id), success: ['Expense recorded', e.description], onDone: reload }),
    },
    write && e.status === 'draft' && {
      label: 'Delete draft', icon: Trash2, danger: true, onSelect: () => confirm({ title: 'Delete this draft?', confirmLabel: 'Delete', description: 'Drafts never touched an account, so they can be removed.',
        run: () => financeApi.removeExpense(e.id), success: ['Draft deleted', e.description], onDone: reload }),
    },
    write && e.status === 'recorded' && { label: 'Reverse', icon: Undo2, danger: true, onSelect: () => setReversing(e) },
  ].filter(Boolean)
  const hasFilters = Boolean(category || account || status || from || to || q)

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader eyebrow="Finance" title="Expenses" description="Money paid out by the school. Recorded expenses enter the ledger; mistakes are reversed, never deleted."
        actions={
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" icon={Tags} onClick={() => setShowCategories(true)}>Categories</Button>
            {can(PERMISSIONS.FINANCE_EXPORT) && <Button variant="secondary" icon={Download} loading={exporting} onClick={exportCsv}>Export CSV</Button>}
            {write && <Button icon={Plus} onClick={() => setEditing({})} disabled={!categories.length || !accounts.length}>New expense</Button>}
          </div>
        } />
      {write && (!categories.length || !accounts.length) && !list.loading && (
        <p className="text-sm text-slate-500">Add {!categories.length ? 'an expense category' : ''}{!categories.length && !accounts.length ? ' and ' : ''}{!accounts.length ? 'a financial account' : ''} before recording expenses.</p>
      )}
      <dl className="grid gap-3 sm:grid-cols-3"><MoneyStat label="Recorded expenses matching the filters" value={list.total} tone="rose" testId="expense-total" /></dl>
      <Card>
        <div className="flex flex-col flex-wrap gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-end sm:px-6">
          <SearchInput icon={Search} value={searchInput} onChange={setSearchInput} placeholder="Number, description, payee or reference" label="Search expenses" />
          <Select label="Category" value={category} onChange={(e) => updateParams({ category: e.target.value })} className="sm:w-44">
            <option value="">Any category</option>{categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </Select>
          <Select label="Account" value={account} onChange={(e) => updateParams({ account: e.target.value })} className="sm:w-44">
            <option value="">Any account</option>{accounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
          </Select>
          <Select label="Status" value={status} onChange={(e) => updateParams({ status: e.target.value })} className="sm:w-36">
            <option value="">Any</option>{Object.entries(EXPENSE_STATUS_META).map(([v, m]) => <option key={v} value={v}>{m.label}</option>)}
          </Select>
          <Input label="From" type="date" value={from} onChange={(e) => updateParams({ from: e.target.value })} className="sm:w-40" />
          <Input label="To" type="date" value={to} onChange={(e) => updateParams({ to: e.target.value })} className="sm:w-40" />
          {hasFilters && <Button variant="ghost" icon={X} onClick={() => { clearSearch(); updateParams({ category: '', account: '', status: '', from: '', to: '', q: '' }) }}>Clear</Button>}
        </div>
        {list.error ? (
          <ErrorState title="Couldn't load expenses" message={list.error} onRetry={reload} />
        ) : list.loading ? (
          <div className="space-y-3 p-6">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-10" />)}</div>
        ) : list.expenses.length === 0 ? (
          hasFilters ? <EmptyState icon={SearchX} title="No expenses match" /> : <EmptyState icon={Receipt} title="No expenses yet" />
        ) : (
          <>
            <div className="relative overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                  <tr><th className="px-4 py-3 sm:pl-6">Expense</th><th className="px-4 py-3">Category</th><th className="px-4 py-3">Date</th><th className="px-4 py-3">Paid from</th><th className="px-4 py-3 text-right">Amount</th><th className="px-4 py-3">Status</th><th className="px-4 py-3 sm:pr-6"><span className="sr-only">Actions</span></th></tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {list.expenses.map((e) => (
                    <tr key={e.id} className="hover:bg-slate-50/70" data-testid="expense-row">
                      <td className="px-4 py-3 sm:pl-6"><span className="font-medium text-slate-900">{e.description}</span>
                        <span className="block font-mono text-xs text-slate-500">{e.expense_number}{e.paid_to ? ` · ${e.paid_to}` : ''}</span>
                        {e.reversal_reason && <span className="block text-xs text-rose-600">Reversed: {e.reversal_reason}</span>}</td>
                      <td className="px-4 py-3 text-slate-600">{e.category.name}</td>
                      <td className="px-4 py-3 whitespace-nowrap text-slate-600">{formatDate(e.expense_date)}</td>
                      <td className="px-4 py-3 text-slate-600">{e.account.name}<span className="block text-xs text-slate-400">{methodLabel(e.method)}{e.reference ? ` · ${e.reference}` : ''}</span></td>
                      <td className="px-4 py-3 text-right"><Amount value={e.amount} strong className={e.status === 'reversed' ? 'line-through' : undefined} /></td>
                      <td className="px-4 py-3"><ExpenseStatusBadge status={e.status} /></td>
                      <td className="px-4 py-3 text-right sm:pr-6">{items(e).length > 0 && <RowActionsMenu label={`Actions for ${e.expense_number}`} items={items(e)} />}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {list.meta && <Pagination page={list.meta.page} pageSize={list.meta.page_size} total={list.meta.total} totalPages={list.meta.total_pages} onPageChange={(p) => updateParams({ page: p }, { resetPage: false })} />}
          </>
        )}
      </Card>
      {editing && <ExpenseModal expense={editing} categories={categories} accounts={accounts} onClose={() => setEditing(null)} onDone={() => { setEditing(null); reload() }} />}
      {showCategories && <CategoriesModal categories={categories} manage={write} onClose={() => setShowCategories(false)} onChange={setCategories} />}
      <ReasonDialog open={Boolean(reversing)} onClose={() => setReversing(null)} title={`Reverse ${reversing?.expense_number ?? ''}?`} confirmLabel="Reverse expense"
        description={reversing ? `The money goes back into ${reversing.account.name}. The expense stays on record as reversed.` : ''}
        onConfirm={async (reason) => { await financeApi.reverseExpense(reversing.id, reason); toast.success('Expense reversed', reversing.description); setReversing(null); reload() }} />
      {dialog}
    </div>
  )
}
