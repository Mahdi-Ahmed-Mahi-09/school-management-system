import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { Building2, History, ImageUp, Lock, Save, SlidersHorizontal, Trash2 } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../../api/client'
import { academicYearsApi, settingsApi } from '../../../api/services'
import { Button } from '../../../components/ui/Button'
import { Alert, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../../components/ui/Display'
import { Checkbox, Input, Select } from '../../../components/ui/Field'
import { ConfirmDialog } from '../../../components/ui/Modal'
import { Pagination } from '../../../components/ui/Pagination'
import { TextArea } from '../../../components/ui/Sections'
import { useToast } from '../../../components/ui/Toast'
import { useAuth } from '../../../hooks/useAuth'
import { applyDisplaySettings } from '../../../lib/display'
import { PERMISSIONS } from '../../../lib/roles'
import { cn, formatDateTime } from '../../../lib/utils'

const DAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const TABS = [
  { key: 'school', label: 'School information' }, { key: 'general', label: 'General' }, { key: 'academic', label: 'Academic' },
  { key: 'attendance', label: 'Attendance' }, { key: 'routine', label: 'Routine' }, { key: 'finance', label: 'Financial display' },
  { key: 'notifications', label: 'Notifications' }, { key: 'reports', label: 'Reports' }, { key: 'history', label: 'History' },
]

const reloadDisplay = () => settingsApi.display().then(applyDisplaySettings).catch(() => {})

/** Human label for a setting value. */
function valueLabel(def, v) {
  if (v == null) return 'Default'
  if (def.type === 'enum') return def.options.find((o) => String(o.value) === String(v))?.label ?? String(v)
  if (def.type === 'bool') return v ? 'On' : 'Off'
  if (def.type === 'days') return v.map((d) => DAY_NAMES[d].slice(0, 3)).join(', ')
  if (def.type === 'text') return v === '' ? '(empty)' : v
  return String(v)
}

function SettingField({ def, value, onChange, disabled, error }) {
  const common = { label: def.label, hint: def.description, error, disabled: disabled || def.locked }
  if (def.locked) {
    return (
      <div>
        <p className="text-sm font-medium text-slate-700">{def.label}</p>
        <p className="mt-1 flex items-center gap-1.5 text-sm text-slate-900"><Lock className="size-3.5 text-slate-400" aria-hidden="true" />{valueLabel(def, value)}</p>
        <p className="mt-1 text-xs text-slate-500">{def.description}</p>
      </div>
    )
  }
  switch (def.type) {
    case 'enum':
      return (
        <Select {...common} value={String(value)} onChange={(e) => onChange(def.options.find((o) => String(o.value) === e.target.value)?.value)} data-testid={`setting-${def.key}`}>
          {def.options.map((o) => <option key={String(o.value)} value={String(o.value)}>{o.label}</option>)}
        </Select>
      )
    case 'bool':
      return <Checkbox label={def.label} description={def.description} checked={Boolean(value)} onChange={(e) => onChange(e.target.checked)} disabled={disabled} data-testid={`setting-${def.key}`} />
    case 'int':
      return <Input {...common} type="number" min={def.min} max={def.max} step={1} value={value ?? ''} onChange={(e) => onChange(e.target.value === '' ? '' : Number(e.target.value))} data-testid={`setting-${def.key}`} />
    case 'text':
      return <Input {...common} value={value ?? ''} maxLength={def.max_length} onChange={(e) => onChange(e.target.value)} data-testid={`setting-${def.key}`} />
    case 'days':
      return (
        <fieldset disabled={disabled} data-testid={`setting-${def.key}`}>
          <legend className="text-sm font-medium text-slate-700">{def.label}</legend>
          <p className="mt-0.5 text-xs text-slate-500">{def.description}</p>
          <div className="mt-2 flex flex-wrap gap-x-4 gap-y-2">
            {DAY_NAMES.map((d, i) => (
              <Checkbox key={d} label={d} checked={value.includes(i)} onChange={(e) => onChange(e.target.checked ? [...value, i].sort() : value.filter((x) => x !== i))} />
            ))}
          </div>
          {error && <p className="mt-1 text-xs text-rose-600">{error}</p>}
        </fieldset>
      )
    default:
      return null
  }
}

function GroupForm({ group, canManage, onSaved, extra }) {
  const toast = useToast()
  const initial = Object.fromEntries(group.settings.map((s) => [s.key, s.value]))
  const [values, setValues] = useState(initial)
  const [confirm, setConfirm] = useState(false)
  const [reason, setReason] = useState('')
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  const changed = group.settings.filter((s) => !s.locked && JSON.stringify(values[s.key]) !== JSON.stringify(s.value))
  const save = async () => {
    setBusy(true)
    try {
      const res = await settingsApi.update(Object.fromEntries(changed.map((s) => [s.key, values[s.key]])), reason)
      toast.success('Settings saved', `${res.changed.length} setting${res.changed.length === 1 ? '' : 's'} updated.`)
      setConfirm(false)
      setReason('')
      await reloadDisplay()
      onSaved(res.settings)
    } catch (err) {
      const fe = getFieldErrors(err)
      setErrors(Object.fromEntries(Object.entries(fe).map(([k, v]) => [k.replace(/^values\./, ''), v])))
      setConfirm(false)
      toast.error("Couldn't save the settings", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Card data-testid={`settings-group-${group.key}`}>
      <CardHeader title={group.title} description={group.description} />
      <div className="space-y-5 px-5 pb-5 sm:px-6">
        {extra}
        {group.settings.map((s) => (
          <div key={s.key}>
            <SettingField def={s} value={values[s.key]} onChange={(v) => setValues({ ...values, [s.key]: v })} disabled={!canManage} error={errors[s.key]} />
            {s.updated_at && <p className="mt-1 text-[11px] text-slate-400">Last changed {formatDateTime(s.updated_at)}{s.updated_by ? ` by ${s.updated_by.name}` : ''}</p>}
          </div>
        ))}
        {canManage && group.settings.some((s) => !s.locked) && (
          <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
            <Button variant="secondary" disabled={!changed.length || busy} onClick={() => { setValues(initial); setErrors({}) }}>Reset</Button>
            <Button icon={Save} disabled={!changed.length} onClick={() => setConfirm(true)} data-testid="save-settings">Save changes</Button>
          </div>
        )}
      </div>
      <ConfirmDialog open={confirm} onClose={() => !busy && setConfirm(false)} onConfirm={save} loading={busy} tone="brand" icon={SlidersHorizontal}
        title="Save these settings?" confirmLabel="Save settings"
        description="The change applies to every user straight away and is recorded in the settings history.">
        <ul className="mb-3 space-y-1 text-sm" data-testid="settings-changes">
          {changed.map((s) => <li key={s.key}><span className="font-medium">{s.label}:</span> {valueLabel(s, s.value)} → {valueLabel(s, values[s.key])}</li>)}
        </ul>
        <TextArea label="Reason (optional)" rows={2} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={300} />
      </ConfirmDialog>
    </Card>
  )
}

function SchoolForm({ profile, canManage, onSaved }) {
  const toast = useToast()
  const fileRef = useRef(null)
  const blank = { school_name: '', school_code: '', address: '', phone: '', email: '', website: '', established_year: '', principal_name: '' }
  const [f, setF] = useState(() => Object.fromEntries(Object.entries(blank).map(([k, v]) => [k, profile[k] ?? v])))
  const [errors, setErrors] = useState({})
  const [busy, setBusy] = useState(false)
  const [removing, setRemoving] = useState(false)
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value })
  const save = async (e) => {
    e.preventDefault()
    setBusy(true)
    setErrors({})
    try {
      const p = await settingsApi.saveProfile({ ...f, established_year: f.established_year === '' ? null : Number(f.established_year), version: profile.version ?? 0 })
      toast.success('School information saved')
      await reloadDisplay()
      onSaved(p)
    } catch (err) {
      setErrors(getFieldErrors(err))
      toast.error("Couldn't save the school information", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  const upload = async (e) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type) || file.size > 1024 * 1024) {
      toast.error("Couldn't use that file", 'Use a PNG, JPEG or WebP image of 1 MB or less.')
      return
    }
    try {
      const p = await settingsApi.uploadLogo(file)
      toast.success('Logo updated')
      await reloadDisplay()
      onSaved(p)
    } catch (err) {
      toast.error("Couldn't upload the logo", getErrorMessage(err))
    }
  }
  const removeLogo = async () => {
    try {
      const p = await settingsApi.removeLogo()
      setRemoving(false)
      await reloadDisplay()
      onSaved(p)
    } catch (err) {
      toast.error("Couldn't remove the logo", getErrorMessage(err))
    }
  }
  return (
    <Card data-testid="school-profile">
      <CardHeader title="School information" description="Shown on printed reports. Nothing is filled in until you save it." />
      <form onSubmit={save} noValidate className="space-y-5 px-5 pb-5 sm:px-6">
        {!profile.configured && <Alert tone="info">The school information hasn't been saved yet.</Alert>}
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="School name" required value={f.school_name} onChange={set('school_name')} error={errors.school_name} maxLength={150} disabled={!canManage} />
          <Input label="School code / EIIN" value={f.school_code} onChange={set('school_code')} error={errors.school_code} maxLength={30} disabled={!canManage} />
          <Input label="Phone" type="tel" value={f.phone} onChange={set('phone')} error={errors.phone} disabled={!canManage} />
          <Input label="Email" type="email" value={f.email} onChange={set('email')} error={errors.email} disabled={!canManage} />
          <Input label="Website (optional)" value={f.website} onChange={set('website')} error={errors.website} placeholder="https://" disabled={!canManage} />
          <Input label="Established (optional)" type="number" value={f.established_year} onChange={set('established_year')} error={errors.established_year} disabled={!canManage} />
          <Input label="Principal / head (optional)" value={f.principal_name} onChange={set('principal_name')} error={errors.principal_name} maxLength={120} disabled={!canManage} />
        </div>
        <TextArea label="Address" rows={2} value={f.address} onChange={set('address')} error={errors.address} maxLength={300} disabled={!canManage} />
        <div className="flex flex-wrap items-center gap-4 rounded-lg border border-slate-200 p-4">
          {profile.has_logo ? (
            <img src={`/api/v1/settings/school-logo?v=${encodeURIComponent(profile.logo_updated_at ?? '')}`} alt="School logo" className="size-16 rounded-lg object-contain ring-1 ring-slate-200" data-testid="school-logo" />
          ) : <span className="flex size-16 items-center justify-center rounded-lg bg-slate-100 text-slate-400"><Building2 className="size-6" aria-hidden="true" /></span>}
          <div className="flex-1 text-sm text-slate-600">Logo: PNG, JPEG or WebP, up to 1 MB.{!profile.configured && ' Save the school information first.'}</div>
          {canManage && profile.configured && (
            <div className="flex gap-2">
              <input ref={fileRef} type="file" accept="image/png,image/jpeg,image/webp" className="hidden" onChange={upload} data-testid="logo-input" />
              <Button type="button" variant="secondary" icon={ImageUp} onClick={() => fileRef.current?.click()}>{profile.has_logo ? 'Replace logo' : 'Upload logo'}</Button>
              {profile.has_logo && <Button type="button" variant="ghost" icon={Trash2} onClick={() => setRemoving(true)}>Remove</Button>}
            </div>
          )}
        </div>
        {profile.updated_at && <p className="text-xs text-slate-400">Last saved {formatDateTime(profile.updated_at)}{profile.updated_by ? ` by ${profile.updated_by.name}` : ''}</p>}
        {canManage && <div className="flex justify-end"><Button type="submit" icon={Save} loading={busy} data-testid="save-school">Save school information</Button></div>}
      </form>
      <ConfirmDialog open={removing} onClose={() => setRemoving(false)} onConfirm={removeLogo} title="Remove the school logo?" confirmLabel="Remove" />
    </Card>
  )
}

function AcademicTab({ fixed }) {
  const [year, setYear] = useState(undefined)
  useEffect(() => {
    academicYearsApi.list({ page_size: 100 }).then((r) => setYear(r.years.find((y) => y.is_current) ?? null)).catch(() => setYear(null))
  }, [])
  return (
    <div className="space-y-5">
      <Card>
        <CardHeader title="Academic year" description="Managed in Academic years; Classora uses one current year at a time." />
        <div className="px-5 pb-5 text-sm sm:px-6">
          {year === undefined ? <Skeleton className="h-6 w-48" /> : year ? <p>Current academic year: <span className="font-medium">{year.name}</span></p> : <p>No academic year is set as current.</p>}
          <Link to="/academic-years" className="mt-2 inline-block font-medium text-brand-700 hover:underline">Manage academic years</Link>
        </div>
      </Card>
      <Card data-testid="grading-policy">
        <CardHeader title="Grading policy (read-only)" description="The Bangladesh grading scale used by result processing. It can't be edited here, so published results never change silently." />
        <div className="overflow-x-auto px-5 pb-5 sm:px-6">
          <table className="min-w-full text-sm">
            <thead className="text-left text-xs text-slate-500"><tr><th className="py-2 pr-4">Marks (%)</th><th className="py-2 pr-4">Grade</th><th className="py-2">Grade point</th></tr></thead>
            <tbody className="divide-y divide-slate-100">
              {fixed.grade_scale.map((b) => (
                <tr key={b.grade}><td className="py-2 pr-4 tabular-nums">{b.min_percent}–{b.max_percent}</td><td className="py-2 pr-4 font-medium">{b.grade}</td><td className="py-2 tabular-nums">{Number(b.grade_point).toFixed(2)}</td></tr>
              ))}
            </tbody>
          </table>
          <Alert tone="warning" className="mt-4">{fixed.gpa_rule}</Alert>
        </div>
      </Card>
    </div>
  )
}

function HistoryTab() {
  const [page, setPage] = useState(1)
  const [s, setS] = useState({ loading: true, error: null, list: [], meta: null })
  useEffect(() => {
    settingsApi.history({ page, page_size: 20 }).then((r) => setS({ loading: false, error: null, list: r.changes, meta: r.meta }))
      .catch((err) => setS({ loading: false, error: getErrorMessage(err), list: [], meta: null }))
  }, [page])
  return (
    <Card data-testid="settings-history">
      <CardHeader title="Settings history" description="Every settings change with its previous value. History can't be edited or deleted." />
      {s.error ? <ErrorState title="Couldn't load the history" message={s.error} /> : s.loading ? <div className="p-6"><Skeleton className="h-32" /></div> : s.list.length === 0 ? (
        <EmptyState icon={History} title="No changes yet" description="All settings still have their default values." className="py-10" />
      ) : (
        <>
          <ul className="divide-y divide-slate-100">
            {s.list.map((c) => (
              <li key={c.id} className="px-5 py-3 text-sm sm:px-6" data-testid="history-row">
                <p><span className="font-medium text-slate-900">{c.label || c.key}</span>: <span className="text-slate-500">{JSON.stringify(c.previous_value) ?? 'default'}</span> → <span className="text-slate-900">{JSON.stringify(c.new_value)}</span></p>
                <p className="text-xs text-slate-500">{formatDateTime(c.changed_at)}{c.changed_by ? ` · ${c.changed_by.name}` : ''}{c.reason ? ` · ${c.reason}` : ''}</p>
              </li>
            ))}
          </ul>
          {s.meta && <Pagination page={s.meta.page} pageSize={s.meta.page_size} total={s.meta.total} totalPages={s.meta.total_pages} onPageChange={setPage} />}
        </>
      )}
    </Card>
  )
}

/** School information and system settings (administrators). */
export default function SettingsPage() {
  const { can } = useAuth()
  const canManage = can(PERMISSIONS.SETTINGS_MANAGE)
  const [sp, setSp] = useSearchParams()
  const tab = TABS.some((t) => t.key === sp.get('tab')) ? sp.get('tab') : 'school'
  const [s, setS] = useState({ loading: true, error: null, data: null })
  const load = useCallback(() => {
    settingsApi.get().then((data) => setS({ loading: false, error: null, data })).catch((err) => setS({ loading: false, error: getErrorMessage(err), data: null }))
  }, [])
  useEffect(load, [load])
  const data = s.data
  const group = (key) => data?.groups.find((g) => g.key === key)
  const savedGroups = (settings) => setS({ loading: false, error: null, data: settings })
  const fixedNote = {
    attendance: data && <Alert tone="info">Attendance formula: {data.fixed.attendance_formula}</Alert>,
    finance: data && <Alert tone="info">Currency: Bangladeshi Taka ({data.fixed.currency}, {data.fixed.currency_symbol}), {data.fixed.decimal_places} decimal places. Amounts are never converted, and historical invoices keep their values.</Alert>,
    notifications: data && <Alert tone="info">{data.fixed.notification_channels}</Alert>,
  }
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Settings" description="School information and the system-wide preferences Classora supports. Changes are recorded in the settings history and the audit log." />
      <div className="flex gap-1 overflow-x-auto border-b border-slate-200" role="tablist">
        {TABS.map((t) => (
          <button key={t.key} type="button" role="tab" aria-selected={tab === t.key} onClick={() => setSp({ tab: t.key })}
            className={cn('shrink-0 border-b-2 px-3 py-2 text-sm font-medium', tab === t.key ? 'border-brand-600 text-brand-700' : 'border-transparent text-slate-500 hover:text-slate-700')}>
            {t.label}
          </button>
        ))}
      </div>
      {s.error ? <Card><ErrorState title="Couldn't load the settings" message={s.error} onRetry={load} /></Card> : s.loading ? <Skeleton className="h-96" /> : (
        <>
          {tab === 'school' && <SchoolForm key={data.school_profile.version ?? 0} profile={data.school_profile} canManage={canManage} onSaved={() => load()} />}
          {tab === 'academic' && <AcademicTab fixed={data.fixed} />}
          {tab === 'history' && <HistoryTab />}
          {['general', 'attendance', 'routine', 'finance', 'notifications', 'reports'].includes(tab) && group(tab) && (
            <GroupForm key={JSON.stringify(group(tab).settings.map((x) => [x.value, x.version]))} group={group(tab)} canManage={canManage} onSaved={savedGroups} extra={fixedNote[tab]} />
          )}
        </>
      )}
    </div>
  )
}
