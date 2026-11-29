import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { CalendarPlus, Coffee, GraduationCap, TriangleAlert } from 'lucide-react'
import { getErrorCode, getErrorMessage, getFieldErrors } from '../../api/client'
import { routinesApi } from '../../api/services'
import { DAYS, minutes, suggestTimes, timeRange } from '../../lib/routines'
import { cn } from '../../lib/utils'
import { Button } from '../ui/Button'
import { Alert } from '../ui/Display'
import { Input, Select } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { TextArea } from '../ui/Sections'
import { useToast } from '../ui/Toast'

function initialState(routine, entry, preset) {
  if (entry) {
    return {
      type: entry.entry_type,
      day: String(entry.day_of_week),
      start: entry.start_time,
      end: entry.end_time,
      period: entry.period_number ?? '',
      label: entry.label ?? '',
      subjectId: entry.subject?.id ?? '',
      teacherId: entry.teacher?.id ?? '',
      room: entry.room_number ?? '',
    }
  }
  const day = preset?.day ?? routine.working_days[0]
  const times = preset?.slot ? { start: preset.slot.start, end: preset.slot.end } : suggestTimes(routine.entries, day)
  return { type: preset?.type ?? 'class', day: String(day), start: times.start, end: times.end, period: '', label: '', subjectId: '', teacherId: '', room: '' }
}

/** Overlaps with the section's other periods, found before saving (the server checks again). */
function localClash(routine, entry, f) {
  const s = minutes(f.start)
  const e = minutes(f.end)
  if (s == null || e == null || s >= e) return null
  return routine.entries.find(
    (x) => x.id !== entry?.id && String(x.day_of_week) === f.day && minutes(x.start_time) < e && minutes(x.end_time) > s,
  )
}

/**
 * Add or edit one period of a routine: a class (subject + its assigned
 * teacher) or a break. Shows a live summary and saves only after the server
 * has checked section, teacher and room conflicts.
 */
export function EntryFormModal({ routine, entry, preset, onClose, onSaved }) {
  const toast = useToast()
  const [f, setF] = useState(() => initialState(routine, entry, preset))
  const [reason, setReason] = useState('')
  const [errors, setErrors] = useState({})
  const [formError, setFormError] = useState(null)
  const [saving, setSaving] = useState(false)
  const published = routine.status === 'published'
  const isClass = f.type === 'class'
  const subject = routine.subjects.find((s) => s.subject.id === f.subjectId)
  const clash = useMemo(() => localClash(routine, entry, f), [routine, entry, f])

  const set = (patch) => {
    setF((cur) => ({ ...cur, ...patch }))
    setErrors((cur) => {
      const next = { ...cur }
      for (const k of Object.keys(patch)) delete next[k]
      return next
    })
    setFormError(null)
  }
  const chooseSubject = (id) => {
    const s = routine.subjects.find((x) => x.subject.id === id)
    set({ subjectId: id, teacherId: s?.teacher?.status === 'active' ? s.teacher.id : '' })
  }

  const validate = () => {
    const e = {}
    if (f.day === '') e.day = 'Choose a day.'
    if (!f.start) e.start = 'Enter the start time.'
    if (!f.end) e.end = 'Enter the end time.'
    if (f.start && f.end && f.start >= f.end) e.end = 'The end time must be after the start time.'
    if (f.period !== '' && (Number(f.period) < 1 || Number(f.period) > 30)) e.period = 'Between 1 and 30.'
    if (isClass && !f.subjectId) e.subject = 'Choose a subject.'
    if (isClass && f.subjectId && !f.teacherId) e.teacher = 'Choose a teacher.'
    if (published && !reason.trim()) e.reason = 'Give a reason; it is kept in the routine history.'
    return e
  }

  const submit = async (ev) => {
    ev.preventDefault()
    const e = validate()
    setErrors(e)
    if (Object.keys(e).length) return
    const payload = {
      day_of_week: Number(f.day),
      start_time: f.start,
      end_time: f.end,
      period_number: f.period === '' ? null : Number(f.period),
      label: f.label,
      entry_type: f.type,
      subject_id: isClass ? f.subjectId : '',
      teacher_id: isClass ? f.teacherId : '',
      room_number: isClass ? f.room : '',
      reason: published ? reason : '',
    }
    setSaving(true)
    try {
      const saved = entry
        ? await routinesApi.updateEntry(entry.id, { ...payload, version: entry.version })
        : await routinesApi.addEntry(routine.id, payload)
      toast.success(entry ? 'Period updated' : 'Period added', `${DAYS[payload.day_of_week]}, ${f.start}–${f.end}`)
      onSaved(saved)
    } catch (err) {
      const d = getFieldErrors(err)
      const map = { day_of_week: 'day', start_time: 'start', end_time: 'end', period_number: 'period', subject_id: 'subject', teacher_id: 'teacher', room_number: 'room', label: 'label', reason: 'reason' }
      const fe = {}
      for (const [k, v] of Object.entries(d)) if (map[k]) fe[map[k]] = v
      setErrors(fe)
      setFormError({ code: getErrorCode(err), message: getErrorMessage(err) })
    } finally {
      setSaving(false)
    }
  }

  const summary = [
    ['Day', DAYS[Number(f.day)] ?? '—'],
    ['Time', f.start && f.end ? `${f.start}–${f.end}` : '—'],
    isClass ? ['Subject', subject?.subject.name ?? '—'] : ['Break', f.label || 'Break'],
    isClass && ['Teacher', subject?.teacher && subject.teacher.id === f.teacherId ? subject.teacher.full_name : '—'],
    isClass && f.room && ['Room', f.room],
    f.period !== '' && ['Period', f.period],
  ].filter(Boolean)

  return (
    <Modal
      open
      onClose={saving ? undefined : onClose}
      dismissible={!saving}
      size="lg"
      icon={isClass ? CalendarPlus : Coffee}
      title={entry ? 'Edit period' : 'Add a period'}
      description={`${routine.class.name} – Section ${routine.section.name} · ${routine.academic_year.name}`}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saving}>
            Cancel
          </Button>
          <Button type="submit" form="routine-entry-form" loading={saving}>
            {entry ? 'Save changes' : 'Save period'}
          </Button>
        </>
      }
    >
      <form id="routine-entry-form" onSubmit={submit} noValidate className="space-y-4">
        {formError && (
          <Alert tone="danger" icon={TriangleAlert} title={formError.code?.endsWith('CONFLICT') ? 'Scheduling conflict' : "Couldn't save the period"}>
            {formError.message}
          </Alert>
        )}

        <div role="radiogroup" aria-label="Period type" className="inline-flex rounded-xl bg-slate-100 p-1">
          {[
            ['class', 'Class period', GraduationCap],
            ['break', 'Break', Coffee],
          ].map(([k, label, Icon]) => (
            <button
              key={k}
              type="button"
              role="radio"
              aria-checked={f.type === k}
              onClick={() => set({ type: k })}
              className={cn('inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium', f.type === k ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600')}
            >
              <Icon className="size-4" aria-hidden="true" />
              {label}
            </button>
          ))}
        </div>

        <div className="grid gap-4 sm:grid-cols-3">
          <Select label="Day" required value={f.day} error={errors.day} onChange={(e) => set({ day: e.target.value })}>
            {routine.working_days.map((d) => (
              <option key={d} value={d}>
                {DAYS[d]}
              </option>
            ))}
          </Select>
          <Input label="Start time" type="time" step={300} required value={f.start} error={errors.start} onChange={(e) => set({ start: e.target.value })} />
          <Input label="End time" type="time" step={300} required value={f.end} error={errors.end} onChange={(e) => set({ end: e.target.value })} />
        </div>
        {clash && (
          <Alert tone="warning" icon={TriangleAlert}>
            This overlaps {clash.entry_type === 'break' ? clash.label || 'a break' : clash.subject?.name} ({timeRange(clash)}) on {DAYS[clash.day_of_week]}. Periods
            of a section can't overlap; adjacent periods are fine.
          </Alert>
        )}

        {isClass && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Select label="Subject" required value={f.subjectId} error={errors.subject} onChange={(e) => chooseSubject(e.target.value)}
              hint={routine.subjects.length ? undefined : 'This class has no subjects in this academic year.'}>
              <option value="">Choose a subject</option>
              {routine.subjects.map((s) => (
                <option key={s.subject.id} value={s.subject.id} disabled={s.subject.status !== 'active'}>
                  {s.subject.name} ({s.subject.code}){s.is_compulsory ? '' : ' · optional'}
                  {s.subject.status !== 'active' ? ' · inactive' : ''}
                </option>
              ))}
            </Select>
            <div>
              <Select label="Teacher" required value={f.teacherId} error={errors.teacher} disabled={!subject?.teacher}
                onChange={(e) => set({ teacherId: e.target.value })}>
                <option value="">{!f.subjectId ? 'Choose a subject first' : subject?.teacher ? 'Choose the teacher' : 'No teacher assigned'}</option>
                {subject?.teacher && (
                  <option value={subject.teacher.id} disabled={subject.teacher.status !== 'active'}>
                    {subject.teacher.full_name} · {subject.teacher.employee_id}
                    {subject.teacher.status !== 'active' ? ' · inactive' : ''}
                  </option>
                )}
              </Select>
              {f.subjectId && !subject?.teacher && (
                <p className="mt-1.5 text-[13px] text-amber-700">
                  Nobody is assigned to teach {subject?.subject.name} in this section.{' '}
                  <Link to="/teacher-assignments" className="font-medium underline">
                    Assign a teacher
                  </Link>{' '}
                  first.
                </p>
              )}
              {subject?.teacher && !errors.teacher && (
                <p className="mt-1.5 text-[13px] text-slate-500">Only the teacher assigned to this subject in the section can take it.</p>
              )}
            </div>
          </div>
        )}

        <div className="grid gap-4 sm:grid-cols-3">
          {isClass && <Input label="Room" placeholder="e.g. Room 204" maxLength={40} value={f.room} error={errors.room} onChange={(e) => set({ room: e.target.value })} />}
          <Input label="Period number" type="number" min={1} max={30} placeholder="Optional" value={f.period} error={errors.period} onChange={(e) => set({ period: e.target.value })} />
          <Input
            label={isClass ? 'Label' : 'Break label'}
            placeholder={isClass ? 'Optional, e.g. 1st period' : 'e.g. Lunch break'}
            maxLength={60}
            value={f.label}
            error={errors.label}
            onChange={(e) => set({ label: e.target.value })}
            className={isClass ? '' : 'sm:col-span-2'}
          />
        </div>

        {published && (
          <TextArea label="Reason for the change" required rows={2} maxLength={500} value={reason} error={errors.reason}
            hint="This routine is published; the change and its reason are kept in its history."
            onChange={(e) => {
              setReason(e.target.value)
              setErrors((c) => ({ ...c, reason: undefined }))
            }} />
        )}

        <div className="rounded-xl bg-slate-50 px-4 py-3 ring-1 ring-slate-200/70" aria-label="Summary">
          <p className="mb-2 text-xs font-semibold tracking-wide text-slate-500 uppercase">Review</p>
          <dl className="grid grid-cols-2 gap-x-4 gap-y-1.5 text-sm sm:grid-cols-3">
            {summary.map(([k, v]) => (
              <div key={k}>
                <dt className="text-xs text-slate-500">{k}</dt>
                <dd className="font-medium text-slate-900">{v}</dd>
              </div>
            ))}
          </dl>
        </div>
      </form>
    </Modal>
  )
}
