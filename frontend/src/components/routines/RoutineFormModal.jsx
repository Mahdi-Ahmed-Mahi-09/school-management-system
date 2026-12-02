import { useEffect, useState } from 'react'
import { displaySetting } from '../../lib/display'
import { Link } from 'react-router-dom'
import { CalendarDays, TriangleAlert } from 'lucide-react'
import { getErrorCode, getErrorMessage, getFieldErrors } from '../../api/client'
import { routinesApi } from '../../api/services'
import { loadYearOptions, yearOptionLabel } from '../../lib/classes'
import { loadClasses, loadSections } from '../../lib/enrollments'
import { DAYS, DAY_SHORT, DEFAULT_WORKING_DAYS } from '../../lib/routines'
import { cn } from '../../lib/utils'
import { Button } from '../ui/Button'
import { Alert } from '../ui/Display'
import { Field, Input, Select } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { TextArea } from '../ui/Sections'
import { useToast } from '../ui/Toast'

/** Seven toggles, Sunday to Saturday. */
export function WorkingDaysPicker({ value, onChange, error, lockedDays }) {
  const toggle = (d) => onChange(value.includes(d) ? value.filter((x) => x !== d) : [...value, d].sort((a, b) => a - b))
  return (
    <Field label="Working days" required error={error} hint="Choose the days this section has classes. Days can have different numbers of periods.">
      <div className="flex flex-wrap gap-1.5" role="group" aria-label="Working days">
        {DAYS.map((name, d) => {
          const on = value.includes(d)
          return (
            <button
              key={d}
              type="button"
              aria-pressed={on}
              aria-label={name}
              title={lockedDays?.has(d) && on ? `${name} has periods; remove them before removing the day` : name}
              onClick={() => toggle(d)}
              className={cn(
                'h-9 min-w-12 rounded-lg px-3 text-sm font-medium ring-1 ring-inset transition-colors',
                on ? 'bg-brand-600 text-white ring-brand-600 hover:bg-brand-700' : 'bg-white text-slate-600 ring-slate-200 hover:bg-slate-50',
              )}
            >
              {DAY_SHORT[d]}
            </button>
          )
        })}
      </div>
    </Field>
  )
}

/**
 * Creates a routine (academic year → class → section, then working days) or
 * edits an existing routine's name and working days.
 */
export function RoutineFormModal({ routine, preset, onClose, onSaved }) {
  const toast = useToast()
  const editing = Boolean(routine)
  const [opts, setOpts] = useState({ loading: !editing, error: null, years: [], classes: [] })
  const [yearId, setYearId] = useState(preset?.yearId ?? '')
  const [classId, setClassId] = useState(preset?.classId ?? '')
  const [sectionId, setSectionId] = useState(preset?.sectionId ?? '')
  const [sections, setSections] = useState([])
  const [name, setName] = useState(routine?.name ?? '')
  const [days, setDays] = useState(routine?.working_days ?? displaySetting('routine.default_working_days') ?? DEFAULT_WORKING_DAYS)
  const [reason, setReason] = useState('')
  const [errors, setErrors] = useState({})
  const [formError, setFormError] = useState(null)
  const [saving, setSaving] = useState(false)
  const published = routine?.status === 'published'
  const lockedDays = new Set((routine?.entries ?? []).map((e) => e.day_of_week))

  useEffect(() => {
    if (editing) return
    let cancelled = false
    Promise.all([loadYearOptions(), loadClasses()])
      .then(([y, classes]) => {
        if (cancelled) return
        // Routines are planned for active or upcoming years only.
        const years = y.years.filter((x) => x.status !== 'completed')
        setOpts({ loading: false, error: null, years, classes: classes.filter((c) => c.status === 'active') })
        const fallback = (y.defaultYear?.status !== 'completed' ? y.defaultYear?.id : years[0]?.id) || ''
        setYearId((cur) => (years.some((x) => x.id === cur) ? cur : fallback))
      })
      .catch((err) => !cancelled && setOpts((o) => ({ ...o, loading: false, error: getErrorMessage(err) })))
    return () => {
      cancelled = true
    }
  }, [editing])

  useEffect(() => {
    if (editing) return
    let cancelled = false
    loadSections(yearId, classId)
      .then((s) => !cancelled && setSections(s.filter((x) => x.status === 'active')))
      .catch(() => !cancelled && setSections([]))
    return () => {
      cancelled = true
    }
  }, [editing, yearId, classId])

  const submit = async (ev) => {
    ev.preventDefault()
    const e = {}
    if (!editing && !yearId) e.academic_year_id = 'Choose an academic year.'
    if (!editing && !classId) e.class_id = 'Choose a class.'
    if (!editing && !sectionId) e.section_id = 'Choose a section.'
    if (!days.length) e.working_days = 'Choose at least one working day.'
    if (editing) {
      const dropped = [...lockedDays].filter((d) => !days.includes(d))
      if (dropped.length) e.working_days = `${dropped.map((d) => DAYS[d]).join(', ')} still has periods. Move or remove them first.`
    }
    if (published && !reason.trim()) e.reason = 'Give a reason; it is kept in the routine history.'
    setErrors(e)
    setFormError(null)
    if (Object.keys(e).length) return
    setSaving(true)
    try {
      const saved = editing
        ? await routinesApi.update(routine.id, { name, working_days: days, version: routine.version, reason: published ? reason : '' })
        : await routinesApi.create({ academic_year_id: yearId, class_id: classId, section_id: sectionId, name, working_days: days })
      toast.success(editing ? 'Routine updated' : 'Routine created', editing ? undefined : 'Add its periods next.')
      onSaved(saved)
    } catch (err) {
      setErrors(getFieldErrors(err))
      setFormError({ code: getErrorCode(err), message: getErrorMessage(err), routineId: getFieldErrors(err).routine_id })
    } finally {
      setSaving(false)
    }
  }

  return (
    <Modal
      open
      size="lg"
      onClose={saving ? undefined : onClose}
      dismissible={!saving}
      icon={CalendarDays}
      title={editing ? 'Routine settings' : 'New class routine'}
      description={editing ? `${routine.class.name} – Section ${routine.section.name} · ${routine.academic_year.name}` : 'A weekly timetable for one section in one academic year. It starts as a draft.'}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saving}>
            Cancel
          </Button>
          <Button type="submit" form="routine-form" loading={saving} disabled={opts.loading}>
            {editing ? 'Save settings' : 'Create routine'}
          </Button>
        </>
      }
    >
      <form id="routine-form" onSubmit={submit} noValidate className="space-y-4">
        {opts.error && <Alert tone="danger" title="Couldn't load the options">{opts.error}</Alert>}
        {formError && (
          <Alert
            tone={formError.code === 'ROUTINE_EXISTS' ? 'warning' : 'danger'}
            icon={TriangleAlert}
            title={formError.code === 'ROUTINE_EXISTS' ? 'This section already has a routine' : "Couldn't save the routine"}
            action={
              formError.routineId && (
                <Link to={`/routines/${formError.routineId}`} className="text-sm font-medium whitespace-nowrap underline" onClick={onClose}>
                  Open it
                </Link>
              )
            }
          >
            {formError.message}
          </Alert>
        )}
        {!editing && (
          <div className="grid gap-4 sm:grid-cols-3">
            <Select label="Academic year" required value={yearId} error={errors.academic_year_id} disabled={opts.loading}
              onChange={(e) => {
                setYearId(e.target.value)
                setSectionId('')
              }}>
              <option value="">{opts.loading ? 'Loading…' : 'Choose a year'}</option>
              {opts.years.map((y) => (
                <option key={y.id} value={y.id}>
                  {yearOptionLabel(y)}
                </option>
              ))}
            </Select>
            <Select label="Class" required value={classId} error={errors.class_id} disabled={opts.loading}
              onChange={(e) => {
                setClassId(e.target.value)
                setSectionId('')
              }}>
              <option value="">Choose a class</option>
              {opts.classes.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
            <Select label="Section" required value={sectionId} error={errors.section_id} disabled={!yearId || !classId}
              hint={yearId && classId && sections.length === 0 ? 'This class has no active sections in that year.' : undefined}
              onChange={(e) => setSectionId(e.target.value)}>
              <option value="">{yearId && classId ? 'Choose a section' : 'Year and class first'}</option>
              {sections.map((s) => (
                <option key={s.id} value={s.id}>
                  Section {s.name}
                </option>
              ))}
            </Select>
          </div>
        )}
        <Input label="Routine name" placeholder="Optional, e.g. First term routine" maxLength={120} value={name} error={errors.name} onChange={(e) => setName(e.target.value)} />
        <WorkingDaysPicker value={days} onChange={setDays} error={errors.working_days} lockedDays={lockedDays} />
        {published && (
          <TextArea label="Reason for the change" required rows={2} maxLength={500} value={reason} error={errors.reason}
            hint="This routine is published; the change and its reason are kept in its history." onChange={(e) => setReason(e.target.value)} />
        )}
      </form>
    </Modal>
  )
}
