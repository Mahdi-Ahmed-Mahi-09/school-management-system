import { useState } from 'react'
import { CalendarRange, Copy, Plus, Rows3, Trash2, TriangleAlert } from 'lucide-react'
import { getErrorMessage, getFieldErrors } from '../../api/client'
import { routinesApi } from '../../api/services'
import { clock, DAY_SHORT, DAYS, minutes, rowErrors, suggestTimes } from '../../lib/routines'
import { cn } from '../../lib/utils'
import { Button } from '../ui/Button'
import { Alert } from '../ui/Display'
import { Modal } from '../ui/Modal'
import { TextArea } from '../ui/Sections'
import { useToast } from '../ui/Toast'

let nextKey = 1
const newRow = (patch) => ({ key: nextKey++, type: 'class', subjectId: '', teacherId: '', room: '', label: '', period: '', ...patch })

const cellInput =
  'h-9 w-full rounded-md bg-white px-2 text-sm text-slate-900 ring-1 ring-inset ring-slate-200 focus:ring-2 focus:ring-brand-500 focus:outline-none disabled:bg-slate-50 disabled:text-slate-400'

function Cell({ error, children, className }) {
  return (
    <td className={cn('px-1.5 py-1.5 align-top', className)}>
      {children}
      {error && (
        <p className="mt-1 max-w-56 text-xs leading-4 text-rose-600" role="alert">
          {error}
        </p>
      )}
    </td>
  )
}

/**
 * Several periods at once. Nothing is saved unless every row is valid and
 * free of conflicts; problems are shown on their rows.
 */
export function BulkEntryModal({ routine, onClose, onSaved }) {
  const toast = useToast()
  const [rows, setRows] = useState(() => {
    const day = routine.working_days[0]
    const t = suggestTimes(routine.entries, day)
    return [newRow({ day: String(day), start: t.start, end: t.end })]
  })
  const [reason, setReason] = useState('')
  const [errors, setErrors] = useState({})
  const [formError, setFormError] = useState(null)
  const [saving, setSaving] = useState(false)
  const published = routine.status === 'published'
  const subjectById = Object.fromEntries(routine.subjects.map((s) => [s.subject.id, s]))

  const update = (key, patch) => {
    setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...patch } : r)))
    setErrors({})
    setFormError(null)
  }
  const addRow = () => {
    setRows((rs) => {
      const last = rs[rs.length - 1]
      if (!last) return [newRow({ day: String(routine.working_days[0]), start: '09:00', end: '09:45' })]
      const len = Math.max(5, (minutes(last.end) ?? 0) - (minutes(last.start) ?? 0)) || 45
      return [...rs, newRow({ day: last.day, start: last.end, end: clock((minutes(last.end) ?? 540) + len), type: 'class' })]
    })
  }
  const repeatOnAllDays = (row) => {
    setRows((rs) => {
      const i = rs.findIndex((r) => r.key === row.key)
      const copies = routine.working_days
        .filter((d) => String(d) !== row.day && !rs.some((r) => r.day === String(d) && r.start === row.start && r.end === row.end))
        .map((d) => newRow({ ...row, key: undefined, day: String(d) }))
      for (const c of copies) c.key = nextKey++
      return [...rs.slice(0, i + 1), ...copies, ...rs.slice(i + 1)]
    })
  }
  const removeRow = (key) => setRows((rs) => rs.filter((r) => r.key !== key))

  const submit = async () => {
    const local = {}
    rows.forEach((r, i) => {
      const e = {}
      if (!r.start || !r.end) e.start_time = 'Enter both times.'
      else if (r.start >= r.end) e.end_time = 'The end time must be after the start time.'
      if (r.type === 'class' && !r.subjectId) e.subject_id = 'Choose a subject.'
      if (r.type === 'class' && r.subjectId && !r.teacherId) e.teacher_id = 'No teacher is assigned to this subject here.'
      if (Object.keys(e).length) local[i] = e
    })
    if (published && !reason.trim()) {
      setFormError('Give a reason for changing a published routine.')
      setErrors(local)
      return
    }
    if (Object.keys(local).length) {
      setErrors(local)
      setFormError('Some rows need your attention.')
      return
    }
    setSaving(true)
    try {
      const res = await routinesApi.addEntries(routine.id, {
        reason: published ? reason : '',
        entries: rows.map((r) => ({
          day_of_week: Number(r.day),
          start_time: r.start,
          end_time: r.end,
          entry_type: r.type,
          subject_id: r.type === 'class' ? r.subjectId : '',
          teacher_id: r.type === 'class' ? r.teacherId : '',
          room_number: r.type === 'class' ? r.room : '',
          label: r.label,
          period_number: r.period === '' ? null : Number(r.period),
        })),
      })
      const classes = rows.filter((r) => r.type === 'class').length
      toast.success(`Added ${res.created} period${res.created === 1 ? '' : 's'}`, `${classes} class period${classes === 1 ? '' : 's'} and ${res.created - classes} break${res.created - classes === 1 ? '' : 's'}.`)
      onSaved(res.routine)
    } catch (err) {
      setErrors(rowErrors(getFieldErrors(err)))
      setFormError(`${getErrorMessage(err)}`)
    } finally {
      setSaving(false)
    }
  }

  const invalidRows = Object.keys(errors).length
  return (
    <Modal
      open
      size="xl"
      onClose={saving ? undefined : onClose}
      dismissible={!saving}
      icon={Rows3}
      title="Add several periods"
      description={`${routine.class.name} – Section ${routine.section.name}. All rows are saved together, or none are.`}
      footer={
        <>
          <span className="mr-auto self-center text-[13px] text-slate-500">
            {rows.length} row{rows.length === 1 ? '' : 's'}
          </span>
          <Button variant="secondary" onClick={onClose} disabled={saving}>
            Cancel
          </Button>
          <Button onClick={submit} loading={saving} disabled={!rows.length}>
            Save {rows.length} period{rows.length === 1 ? '' : 's'}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {formError && (
          <Alert tone="danger" icon={TriangleAlert} title={invalidRows ? `${invalidRows} row${invalidRows === 1 ? '' : 's'} need attention — nothing was saved` : "Couldn't save the periods"}>
            {formError}
          </Alert>
        )}
        <div className="overflow-x-auto rounded-xl ring-1 ring-slate-200">
          <table className="w-full min-w-[920px] text-sm">
            <thead className="bg-slate-50 text-left text-xs font-medium text-slate-500">
              <tr>
                <th className="px-2 py-2">#</th>
                <th className="px-1.5 py-2">Day</th>
                <th className="px-1.5 py-2">Start</th>
                <th className="px-1.5 py-2">End</th>
                <th className="px-1.5 py-2">Type</th>
                <th className="px-1.5 py-2">Subject</th>
                <th className="px-1.5 py-2">Teacher</th>
                <th className="px-1.5 py-2">Room / label</th>
                <th className="px-1.5 py-2">
                  <span className="sr-only">Row actions</span>
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {rows.map((r, i) => {
                const e = errors[i] ?? {}
                const sub = subjectById[r.subjectId]
                return (
                  <tr key={r.key} className={cn(Object.keys(e).length && 'bg-rose-50/40')} data-testid="bulk-row">
                    <td className="px-2 py-1.5 align-top text-xs text-slate-400 tabular-nums">{i + 1}</td>
                    <Cell error={e.day_of_week}>
                      <select aria-label={`Row ${i + 1} day`} className={cellInput} value={r.day} onChange={(ev) => update(r.key, { day: ev.target.value })}>
                        {routine.working_days.map((d) => (
                          <option key={d} value={d}>
                            {DAYS[d]}
                          </option>
                        ))}
                      </select>
                    </Cell>
                    <Cell error={e.start_time}>
                      <input aria-label={`Row ${i + 1} start time`} type="time" step={300} className={cellInput} value={r.start} onChange={(ev) => update(r.key, { start: ev.target.value })} />
                    </Cell>
                    <Cell error={e.end_time}>
                      <input aria-label={`Row ${i + 1} end time`} type="time" step={300} className={cellInput} value={r.end} onChange={(ev) => update(r.key, { end: ev.target.value })} />
                    </Cell>
                    <Cell error={e.entry_type}>
                      <select aria-label={`Row ${i + 1} type`} className={cellInput} value={r.type}
                        onChange={(ev) => update(r.key, { type: ev.target.value, subjectId: '', teacherId: '', room: '' })}>
                        <option value="class">Class</option>
                        <option value="break">Break</option>
                      </select>
                    </Cell>
                    <Cell error={e.subject_id}>
                      <select aria-label={`Row ${i + 1} subject`} className={cellInput} value={r.subjectId} disabled={r.type !== 'class'}
                        onChange={(ev) => {
                          const s = subjectById[ev.target.value]
                          update(r.key, { subjectId: ev.target.value, teacherId: s?.teacher?.status === 'active' ? s.teacher.id : '' })
                        }}>
                        <option value="">{r.type === 'class' ? 'Choose' : '—'}</option>
                        {routine.subjects.map((s) => (
                          <option key={s.subject.id} value={s.subject.id} disabled={s.subject.status !== 'active'}>
                            {s.subject.name}
                          </option>
                        ))}
                      </select>
                    </Cell>
                    <Cell error={e.teacher_id}>
                      <select aria-label={`Row ${i + 1} teacher`} className={cellInput} value={r.teacherId} disabled={r.type !== 'class' || !sub?.teacher}
                        onChange={(ev) => update(r.key, { teacherId: ev.target.value })}>
                        <option value="">{r.type !== 'class' ? '—' : !r.subjectId ? 'Subject first' : sub?.teacher ? 'Choose' : 'Not assigned'}</option>
                        {sub?.teacher && <option value={sub.teacher.id}>{sub.teacher.full_name}</option>}
                      </select>
                    </Cell>
                    <Cell error={e.room_number || e.label || e.period_number}>
                      {r.type === 'class' ? (
                        <input aria-label={`Row ${i + 1} room`} className={cellInput} placeholder="Room (optional)" maxLength={40} value={r.room} onChange={(ev) => update(r.key, { room: ev.target.value })} />
                      ) : (
                        <input aria-label={`Row ${i + 1} break label`} className={cellInput} placeholder="e.g. Lunch break" maxLength={60} value={r.label} onChange={(ev) => update(r.key, { label: ev.target.value })} />
                      )}
                    </Cell>
                    <td className="px-1.5 py-1.5 align-top whitespace-nowrap">
                      <button type="button" onClick={() => repeatOnAllDays(r)} title="Repeat on every working day" aria-label={`Repeat row ${i + 1} on every working day`}
                        className="inline-flex size-8 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-100 hover:text-slate-700">
                        <Copy className="size-4" aria-hidden="true" />
                      </button>
                      <button type="button" onClick={() => removeRow(r.key)} aria-label={`Remove row ${i + 1}`}
                        className="inline-flex size-8 items-center justify-center rounded-lg text-slate-400 hover:bg-rose-50 hover:text-rose-600">
                        <Trash2 className="size-4" aria-hidden="true" />
                      </button>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="secondary" size="sm" icon={Plus} onClick={addRow}>
            Add row
          </Button>
          <span className="inline-flex items-center gap-1.5 text-[13px] text-slate-500">
            <CalendarRange className="size-4" aria-hidden="true" />
            Working days: {routine.working_days.map((d) => DAY_SHORT[d]).join(', ')}. Use <Copy className="inline size-3.5" aria-label="repeat" /> to repeat a row on every working day.
          </span>
        </div>
        {published && (
          <TextArea label="Reason for the change" required rows={2} maxLength={500} value={reason} onChange={(ev) => setReason(ev.target.value)}
            hint="This routine is published; the change and its reason are kept in its history." />
        )}
      </div>
    </Modal>
  )
}
