import { useEffect, useMemo, useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { academicYearsApi, sectionsApi, usersApi } from '../../api/services'
import { ROLE_PLURAL } from '../../lib/notices'
import { Picker } from '../guardian/GuardianLinkModals'
import { Button } from '../ui/Button'
import { Select } from '../ui/Field'

const TYPES = [
  ['all_users', 'Everyone (all active accounts)'],
  ['role', 'Everyone with a role'],
  ['academic_year', 'An academic year'],
  ['class', 'A class'],
  ['section', 'A section'],
  ['user', 'One person'],
]
const GROUP = ['academic_year', 'class', 'section']
const searchUsers = (q, signal) => usersApi.list({ status: 'active', search: q, page_size: 8 }, { signal }).then((r) => r.users)
const userLine = (u) => <><span className="font-medium text-slate-900">{u.full_name ?? `${u.first_name} ${u.last_name}`}</span> <span className="text-xs text-slate-500">@{u.username} · {u.role}</span></>

/** A blank rule of a type. */
export const newRule = (type = 'role') => ({ key: crypto.randomUUID(), target_type: type, role: 'student', academic_year_id: '', class_id: '', section_id: '', user: null,
  include_students: true, include_guardians: false, include_teachers: false })

/** Rules from a saved notice's targets. */
export function rulesFromTargets(targets = []) {
  return targets.map((t) => ({ key: t.id, target_type: t.target_type, role: t.role ?? 'student', academic_year_id: t.academic_year?.id ?? '', class_id: t.class?.id ?? '',
    section_id: t.section?.id ?? '', user: t.user ?? null, include_students: t.include_students, include_guardians: t.include_guardians, include_teachers: t.include_teachers }))
}

/** The request body's targets (only the fields each rule type uses). */
export function targetsPayload(rules) {
  return rules.map((r) => {
    const t = { target_type: r.target_type }
    if (r.target_type === 'role') t.role = r.role
    if (r.target_type === 'user') t.user_id = r.user?.id ?? ''
    if (r.target_type === 'academic_year' || r.target_type === 'class') t.academic_year_id = r.academic_year_id
    if (r.target_type === 'class') t.class_id = r.class_id
    if (r.target_type === 'section') {
      t.academic_year_id = r.academic_year_id
      t.section_id = r.section_id
    }
    if (GROUP.includes(r.target_type)) Object.assign(t, { include_students: r.include_students, include_guardians: r.include_guardians, include_teachers: r.include_teachers })
    return t
  })
}

function Members({ rule, onChange }) {
  return (
    <fieldset className="flex flex-wrap gap-x-5 gap-y-2 text-sm">
      <legend className="mb-1 text-xs font-medium text-slate-500">Who in this group</legend>
      {[['include_students', 'Students'], ['include_guardians', 'Their guardians'], ['include_teachers', 'Their teachers']].map(([k, label]) => (
        <label key={k} className="flex items-center gap-2 text-slate-700">
          <input type="checkbox" checked={rule[k]} onChange={(e) => onChange({ ...rule, [k]: e.target.checked })} className="size-4 rounded border-slate-300 text-brand-600" />
          {label}
        </label>
      ))}
    </fieldset>
  )
}

/**
 * The audience rules of a notice. Rules combine (an account matched by
 * several rules gets the notice once); the server resolves and counts the
 * actual recipients — this only builds the rules.
 */
export function AudienceBuilder({ rules, onChange, errors = {} }) {
  const [years, setYears] = useState([])
  const [sectionsByYear, setSectionsByYear] = useState({})
  useEffect(() => {
    academicYearsApi.list({ page_size: 50 }).then(({ years }) => setYears(years)).catch(() => {})
  }, [])
  const neededYears = useMemo(() => [...new Set(rules.map((r) => r.academic_year_id).filter(Boolean))], [rules])
  useEffect(() => {
    for (const y of neededYears) {
      if (sectionsByYear[y]) continue
      sectionsApi.list({ academic_year_id: y, page_size: 100 }).then(({ sections }) => setSectionsByYear((m) => ({ ...m, [y]: sections }))).catch(() => {})
    }
  }, [neededYears, sectionsByYear])
  const update = (i, r) => onChange(rules.map((x, j) => (j === i ? r : x)))
  const remove = (i) => onChange(rules.filter((_, j) => j !== i))

  return (
    <div className="space-y-3" data-testid="audience-builder">
      {rules.length === 0 && <p className="rounded-lg border border-dashed border-slate-300 px-4 py-5 text-center text-sm text-slate-500">No audience yet. Add who should receive this notice.</p>}
      {rules.map((r, i) => {
        const sections = sectionsByYear[r.academic_year_id] ?? []
        const classes = [...new Map(sections.map((s) => [s.class.id, s.class])).values()]
        const err = Object.entries(errors).filter(([k]) => k.startsWith(`targets[${i}]`)).map(([, v]) => v)[0]
        return (
          <div key={r.key} className="space-y-3 rounded-xl border border-slate-200 bg-slate-50/50 p-4" data-testid="audience-rule">
            <div className="flex items-end gap-2">
              <Select label={`Rule ${i + 1}`} value={r.target_type} onChange={(e) => update(i, { ...newRule(e.target.value), key: r.key })} className="flex-1" data-testid="rule-type">
                {TYPES.map(([k, label]) => <option key={k} value={k}>{label}</option>)}
              </Select>
              <Button size="icon" variant="ghost" onClick={() => remove(i)} aria-label={`Remove rule ${i + 1}`}><Trash2 className="size-4" /></Button>
            </div>
            {r.target_type === 'role' && (
              <Select label="Role" value={r.role} onChange={(e) => update(i, { ...r, role: e.target.value })} data-testid="rule-role">
                {Object.entries(ROLE_PLURAL).map(([k, v]) => <option key={k} value={k}>All {v}</option>)}
              </Select>
            )}
            {GROUP.includes(r.target_type) && (
              <div className="grid gap-3 sm:grid-cols-3">
                <Select label="Academic year" value={r.academic_year_id} onChange={(e) => update(i, { ...r, academic_year_id: e.target.value, class_id: '', section_id: '' })} data-testid="rule-year">
                  <option value="">Choose…</option>
                  {years.map((y) => <option key={y.id} value={y.id}>{y.name}{y.is_current ? ' (current)' : ''}</option>)}
                </Select>
                {r.target_type !== 'academic_year' && (
                  <Select label="Class" value={r.class_id} onChange={(e) => update(i, { ...r, class_id: e.target.value, section_id: '' })} disabled={!r.academic_year_id} data-testid="rule-class">
                    <option value="">Choose…</option>
                    {classes.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
                  </Select>
                )}
                {r.target_type === 'section' && (
                  <Select label="Section" value={r.section_id} onChange={(e) => update(i, { ...r, section_id: e.target.value })} disabled={!r.class_id} data-testid="rule-section">
                    <option value="">Choose…</option>
                    {sections.filter((s) => s.class.id === r.class_id).map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
                  </Select>
                )}
              </div>
            )}
            {GROUP.includes(r.target_type) && <Members rule={r} onChange={(x) => update(i, x)} />}
            {r.target_type === 'user' && (
              <Picker label="Account" value={r.user} onChange={(u) => update(i, { ...r, user: u })} search={searchUsers} render={userLine} placeholder="Search active accounts by name, username or email" testId={`rule-user-${i}`} />
            )}
            {err && <p className="text-sm text-rose-600" role="alert">{err}</p>}
          </div>
        )
      })}
      <Button variant="secondary" size="sm" icon={Plus} onClick={() => onChange([...rules, newRule()])}>Add audience rule</Button>
      {errors.targets && <p className="text-sm text-rose-600" role="alert">{errors.targets}</p>}
    </div>
  )
}
