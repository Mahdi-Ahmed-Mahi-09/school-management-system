import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { CopyPlus, TriangleAlert } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { routinesApi } from '../../api/services'
import { loadYearOptions, yearOptionLabel } from '../../lib/classes'
import { loadClasses, loadSections } from '../../lib/enrollments'
import { COPY_STATUS_META, DAY_SHORT, timeRange } from '../../lib/routines'
import { Button } from '../ui/Button'
import { Alert, Badge, Skeleton } from '../ui/Display'
import { Input, Select } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { useToast } from '../ui/Toast'

const BLOCKING = ['no_teacher', 'subject_unavailable', 'conflict']

/**
 * Copies a routine to another section (of this or another academic year) as
 * a new draft. The server previews every period first: subjects the target
 * class doesn't take, teachers who aren't assigned there, and teacher or room
 * clashes are shown and must be resolved or left out — nothing is overwritten.
 */
export function CopyRoutineModal({ routine, onClose }) {
  const toast = useToast()
  const navigate = useNavigate()
  const [opts, setOpts] = useState({ loading: true, years: [], classes: [] })
  const [yearId, setYearId] = useState(routine.academic_year.id)
  const [classId, setClassId] = useState(routine.class.id)
  const [sectionId, setSectionId] = useState('')
  const [sections, setSections] = useState([])
  const [name, setName] = useState('')
  const [rooms, setRooms] = useState('clear')
  const [teachers, setTeachers] = useState({})
  const [exclude, setExclude] = useState([])
  const [preview, setPreview] = useState({ loading: false, error: null, data: null })
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    let cancelled = false
    Promise.all([loadYearOptions(), loadClasses()])
      .then(([y, classes]) => {
        if (cancelled) return
        const years = y.years.filter((x) => x.status !== 'completed')
        setOpts({ loading: false, years, classes: classes.filter((c) => c.status === 'active') })
        // A routine of a completed year can only be copied into an open year.
        setYearId((cur) => (years.some((x) => x.id === cur) ? cur : (y.defaultYear?.status !== 'completed' ? y.defaultYear?.id : years[0]?.id) || ''))
      })
      .catch(() => !cancelled && setOpts({ loading: false, years: [], classes: [] }))
    return () => {
      cancelled = true
    }
  }, [])
  useEffect(() => {
    let cancelled = false
    loadSections(yearId, classId)
      .then((s) => !cancelled && setSections(s.filter((x) => x.status === 'active' && !(x.id === routine.section.id && routine.status !== 'archived'))))
      .catch(() => !cancelled && setSections([]))
    return () => {
      cancelled = true
    }
  }, [yearId, classId, routine])

  const request = useMemo(
    () => ({ target_section_id: sectionId, name, rooms, teachers, exclude_entry_ids: exclude }),
    [sectionId, name, rooms, teachers, exclude],
  )
  useEffect(() => {
    if (!sectionId) return
    let cancelled = false
    setPreview((p) => ({ ...p, loading: true, error: null }))
    const t = setTimeout(() => {
      routinesApi
        .copy(routine.id, { ...request, name: '', dry_run: true })
        .then((data) => !cancelled && setPreview({ loading: false, error: null, data }))
        .catch((err) => !cancelled && setPreview({ loading: false, error: getErrorMessage(err), data: null }))
    }, 150)
    return () => {
      cancelled = true
      clearTimeout(t)
    }
  }, [routine.id, request, sectionId])

  const changeTarget = (patch) => {
    if ('yearId' in patch) setYearId(patch.yearId)
    if ('classId' in patch) setClassId(patch.classId)
    setSectionId(patch.sectionId ?? '')
    setTeachers({})
    setExclude([])
    setPreview({ loading: false, error: null, data: null })
  }
  const toggleExclude = (id) => setExclude((xs) => (xs.includes(id) ? xs.filter((x) => x !== id) : [...xs, id]))
  const leaveOutBlocked = () =>
    setExclude((xs) => [...new Set([...xs, ...(preview.data?.items ?? []).filter((it) => BLOCKING.includes(it.status)).map((it) => it.entry.id)])])

  const create = async () => {
    setSaving(true)
    try {
      const res = await routinesApi.copy(routine.id, request)
      toast.success('Routine copied', `${res.copied} period${res.copied === 1 ? '' : 's'} copied into a new draft.`)
      onClose()
      navigate(`/routines/${res.routine.id}`)
    } catch (err) {
      toast.error("Couldn't copy the routine", getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  const data = sectionId ? preview.data : null
  const counts = {}
  for (const it of data?.items ?? []) counts[it.status] = (counts[it.status] ?? 0) + 1
  const blocked = (data?.items ?? []).filter((it) => BLOCKING.includes(it.status)).length

  return (
    <Modal
      open
      size="xl"
      onClose={saving ? undefined : onClose}
      dismissible={!saving}
      icon={CopyPlus}
      title="Copy routine"
      description={`From ${routine.class.name} – Section ${routine.section.name} (${routine.academic_year.name}). The copy is a new draft; existing routines are never overwritten.`}
      footer={
        <>
          {data && (
            <span className="mr-auto self-center text-[13px] text-slate-500">
              {data.copied} of {data.items.length} periods will be copied
            </span>
          )}
          <Button variant="secondary" onClick={onClose} disabled={saving}>
            Cancel
          </Button>
          <Button icon={CopyPlus} onClick={create} loading={saving} disabled={!data?.ready || preview.loading}>
            Create copy
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-3">
          <Select label="Academic year" value={yearId} disabled={opts.loading} onChange={(e) => changeTarget({ yearId: e.target.value })}>
            {opts.years.map((y) => (
              <option key={y.id} value={y.id}>
                {yearOptionLabel(y)}
              </option>
            ))}
          </Select>
          <Select label="Class" value={classId} disabled={opts.loading} onChange={(e) => changeTarget({ classId: e.target.value })}>
            {opts.classes.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
          <Select label="Copy to section" required value={sectionId} onChange={(e) => changeTarget({ sectionId: e.target.value })}
            hint={sections.length === 0 ? 'No other active section in that class and year.' : undefined}>
            <option value="">Choose a section</option>
            {sections.map((s) => (
              <option key={s.id} value={s.id}>
                Section {s.name}
              </option>
            ))}
          </Select>
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="Name of the copy" placeholder="Optional" maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
          <Select label="Rooms" value={rooms} onChange={(e) => setRooms(e.target.value)}
            hint={rooms === 'keep' ? 'Kept rooms clash if the source section uses them at the same time.' : undefined}>
            <option value="clear">Leave rooms empty</option>
            <option value="section">Use the target section's room</option>
            <option value="keep">Keep the source rooms</option>
          </Select>
        </div>

        {!sectionId ? (
          <p className="rounded-xl border border-dashed border-slate-200 px-4 py-6 text-center text-sm text-slate-500">Choose a section to preview the copy.</p>
        ) : preview.error ? (
          <Alert tone="danger" title="Couldn't preview the copy">
            {preview.error}
          </Alert>
        ) : !data ? (
          <Skeleton className="h-40" />
        ) : (
          <>
            {data.issues.map((i) => (
              <Alert key={i.code} tone="danger" icon={TriangleAlert}>
                {i.message}
              </Alert>
            ))}
            <div className="flex flex-wrap items-center gap-2 text-[13px]">
              {Object.entries(counts).map(([k, n]) => (
                <Badge key={k} className={COPY_STATUS_META[k]?.badge}>
                  {COPY_STATUS_META[k]?.label ?? k}: {n}
                </Badge>
              ))}
              {blocked > 0 && (
                <Button variant="ghost" size="sm" onClick={leaveOutBlocked}>
                  Leave out the {blocked} blocked period{blocked === 1 ? '' : 's'}
                </Button>
              )}
              {preview.loading && <span className="text-slate-400">Checking…</span>}
            </div>
            <div className="max-h-[45svh] overflow-auto rounded-xl ring-1 ring-slate-200">
              <table className="w-full min-w-[760px] text-sm">
                <thead className="sticky top-0 bg-slate-50 text-left text-xs font-medium text-slate-500">
                  <tr>
                    <th className="px-3 py-2">Day & time</th>
                    <th className="px-3 py-2">Period</th>
                    <th className="px-3 py-2">Teacher in the copy</th>
                    <th className="px-3 py-2">Status</th>
                    <th className="px-3 py-2">
                      <span className="sr-only">Include</span>
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {data.items.map((it) => {
                    const e = it.entry
                    const meta = COPY_STATUS_META[it.status]
                    return (
                      <tr key={e.id} className="align-top" data-testid="copy-item" data-status={it.status}>
                        <td className="px-3 py-2 whitespace-nowrap tabular-nums">
                          <span className="font-medium text-slate-900">{DAY_SHORT[e.day_of_week]}</span> {timeRange(e)}
                        </td>
                        <td className="px-3 py-2">{e.entry_type === 'break' ? <span className="text-slate-500">{e.label || 'Break'}</span> : e.subject?.name}</td>
                        <td className="px-3 py-2">
                          {it.status === 'needs_teacher' || (teachers[e.id] && it.status === 'ready' && it.teacher) ? (
                            <select
                              aria-label={`Teacher for ${e.subject?.name} on ${DAY_SHORT[e.day_of_week]} ${timeRange(e)}`}
                              className="h-8 rounded-md bg-white px-2 text-sm ring-1 ring-slate-200 ring-inset focus:ring-2 focus:ring-brand-500 focus:outline-none"
                              value={teachers[e.id] ?? ''}
                              onChange={(ev) => setTeachers((t) => ({ ...t, [e.id]: ev.target.value || undefined }))}
                            >
                              <option value="">Choose a teacher</option>
                              {(it.suggested_teacher ?? it.teacher) && (
                                <option value={(it.suggested_teacher ?? it.teacher).id}>{(it.suggested_teacher ?? it.teacher).full_name}</option>
                              )}
                            </select>
                          ) : (
                            (it.teacher?.full_name ?? (e.entry_type === 'break' ? '—' : <span className="text-slate-400">{e.teacher?.full_name}</span>))
                          )}
                        </td>
                        <td className="px-3 py-2">
                          <Badge className={meta?.badge}>{meta?.label ?? it.status}</Badge>
                          {it.message && it.status !== 'ready' && <p className="mt-1 max-w-sm text-xs text-slate-500">{it.message}</p>}
                        </td>
                        <td className="px-3 py-2 text-right whitespace-nowrap">
                          <button type="button" onClick={() => toggleExclude(e.id)} className="text-[13px] font-medium text-brand-700 hover:underline">
                            {it.status === 'excluded' ? 'Include' : 'Leave out'}
                          </button>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          </>
        )}
      </div>
    </Modal>
  )
}
