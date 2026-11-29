// Class routines (Feature 13). Days are numbered like Date#getDay(): 0 = Sunday.

export const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
export const DAY_SHORT = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
/** The default for new routines (a Sunday–Thursday school week); always editable. */
export const DEFAULT_WORKING_DAYS = [0, 1, 2, 3, 4]

export const ROUTINE_STATUSES = ['draft', 'published', 'archived']
export const ROUTINE_STATUS_META = {
  draft: { label: 'Draft', badge: 'bg-amber-50 text-amber-700 ring-amber-600/20', dot: 'bg-amber-500' },
  published: { label: 'Published', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15', dot: 'bg-emerald-500' },
  archived: { label: 'Archived', badge: 'bg-slate-100 text-slate-600 ring-slate-500/15', dot: 'bg-slate-400' },
}

/** What can be done with a routine in its current state. */
export function routineActions(r) {
  const yearOpen = r.academic_year?.status !== 'completed'
  return {
    edit: r.status !== 'archived' && yearOpen,
    publish: r.status === 'draft' && yearOpen,
    archive: r.status === 'published',
    remove: r.status === 'draft' && yearOpen,
  }
}

export const routineTitle = (r) => r?.name || (r ? `${r.class.name} – Section ${r.section.name}` : '')
export const sectionTitle = (cls, section) => (cls && section ? `${cls.name} – Section ${section.name}` : '—')
export const timeRange = (e) => `${e.start_time}–${e.end_time}`
export const daysLabel = (days) => (days?.length ? days.map((d) => DAY_SHORT[d]).join(', ') : '—')

export function minutes(hhmm) {
  const [h, m] = (hhmm ?? '').split(':').map(Number)
  return Number.isFinite(h) && Number.isFinite(m) ? h * 60 + m : null
}

export function clock(total) {
  const t = Math.max(0, Math.min(total, 23 * 60 + 59))
  return `${String(Math.floor(t / 60)).padStart(2, '0')}:${String(t % 60).padStart(2, '0')}`
}

export const durationLabel = (e) => {
  const d = minutes(e.end_time) - minutes(e.start_time)
  return d >= 60 ? `${Math.floor(d / 60)} h${d % 60 ? ` ${d % 60} min` : ''}` : `${d} min`
}

/** Days that appear in a schedule (the usual week when empty). */
export function scheduleDays(items) {
  const days = [...new Set(items.map((i) => i.day_of_week))].sort((a, b) => a - b)
  return days.length ? days : DEFAULT_WORKING_DAYS
}

/** Distinct time slots across the given entries, in chronological order. */
export function timeSlots(entries) {
  const seen = new Map()
  for (const e of entries) {
    const key = timeRange(e)
    if (!seen.has(key)) seen.set(key, { key, start: e.start_time, end: e.end_time })
  }
  return [...seen.values()].sort((a, b) => a.start.localeCompare(b.start) || a.end.localeCompare(b.end))
}

/**
 * Suggests the next period's times on a day: it starts when the day's last
 * period ends and lasts as long as the routine's most common class period.
 */
export function suggestTimes(entries, day) {
  const lengths = {}
  for (const e of entries) {
    if (e.entry_type === 'class') {
      const d = minutes(e.end_time) - minutes(e.start_time)
      lengths[d] = (lengths[d] ?? 0) + 1
    }
  }
  const common = Number(Object.entries(lengths).sort((a, b) => b[1] - a[1])[0]?.[0] ?? 45)
  const sameDay = entries.filter((e) => e.day_of_week === day).sort((a, b) => a.end_time.localeCompare(b.end_time))
  const start = sameDay.length ? sameDay[sameDay.length - 1].end_time : (entries.map((e) => e.start_time).sort()[0] ?? '09:00')
  return { start, end: clock(minutes(start) + common) }
}

// Subject colours: one stable, readable tint per subject (by id).
const TINTS = [
  'bg-sky-50 ring-sky-200 text-sky-950',
  'bg-violet-50 ring-violet-200 text-violet-950',
  'bg-emerald-50 ring-emerald-200 text-emerald-950',
  'bg-rose-50 ring-rose-200 text-rose-950',
  'bg-amber-50 ring-amber-200 text-amber-950',
  'bg-teal-50 ring-teal-200 text-teal-950',
  'bg-indigo-50 ring-indigo-200 text-indigo-950',
  'bg-lime-50 ring-lime-200 text-lime-950',
  'bg-fuchsia-50 ring-fuchsia-200 text-fuchsia-950',
  'bg-cyan-50 ring-cyan-200 text-cyan-950',
]

export function subjectTint(subjectId) {
  if (!subjectId) return 'bg-slate-50 ring-slate-200 text-slate-900'
  let h = 0
  for (let i = 0; i < subjectId.length; i += 1) h = (h * 31 + subjectId.charCodeAt(i)) >>> 0
  return TINTS[h % TINTS.length]
}

/** Field errors keyed "entries[i].field" → { i: { field: message } }. */
export function rowErrors(details) {
  const out = {}
  for (const [key, msg] of Object.entries(details ?? {})) {
    const m = /^entries\[(\d+)\]\.(.+)$/.exec(key)
    if (m) {
      out[m[1]] = { ...(out[m[1]] ?? {}), [m[2]]: msg }
    }
  }
  return out
}

export const COPY_STATUS_META = {
  ready: { label: 'Ready', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15' },
  excluded: { label: 'Left out', badge: 'bg-slate-100 text-slate-600 ring-slate-500/15' },
  needs_teacher: { label: 'Choose teacher', badge: 'bg-amber-50 text-amber-700 ring-amber-600/20' },
  no_teacher: { label: 'No teacher', badge: 'bg-rose-50 text-rose-700 ring-rose-600/15' },
  subject_unavailable: { label: 'Subject unavailable', badge: 'bg-rose-50 text-rose-700 ring-rose-600/15' },
  conflict: { label: 'Conflict', badge: 'bg-rose-50 text-rose-700 ring-rose-600/15' },
}
