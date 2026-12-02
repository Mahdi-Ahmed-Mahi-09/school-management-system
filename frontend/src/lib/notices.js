// Notices and in-app notifications (Feature 19). The server decides who
// receives what; these helpers only label and link what it returns.

export const PRIORITIES = ['low', 'normal', 'high', 'urgent']
export const PRIORITY_META = {
  low: { label: 'Low', badge: 'bg-slate-50 text-slate-500 ring-slate-400/15', dot: 'bg-slate-300' },
  normal: { label: 'Normal', badge: 'bg-sky-50 text-sky-700 ring-sky-600/15', dot: 'bg-sky-500' },
  high: { label: 'High', badge: 'bg-amber-50 text-amber-800 ring-amber-600/20', dot: 'bg-amber-500' },
  urgent: { label: 'Urgent', badge: 'bg-rose-50 text-rose-700 ring-rose-600/20', dot: 'bg-rose-500' },
}

export const NOTICE_STATUSES = ['draft', 'scheduled', 'published', 'archived', 'cancelled']
export const NOTICE_STATUS_META = {
  draft: { label: 'Draft', badge: 'bg-slate-100 text-slate-700 ring-slate-500/15', dot: 'bg-slate-400' },
  scheduled: { label: 'Scheduled', badge: 'bg-violet-50 text-violet-700 ring-violet-600/15', dot: 'bg-violet-500' },
  published: { label: 'Published', badge: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15', dot: 'bg-emerald-500' },
  archived: { label: 'Archived', badge: 'bg-slate-50 text-slate-500 ring-slate-400/15', dot: 'bg-slate-300' },
  cancelled: { label: 'Cancelled', badge: 'bg-rose-50 text-rose-700 ring-rose-600/15', dot: 'bg-rose-400' },
}

export const NOTIFICATION_TYPES = ['notice', 'examination', 'examination_result', 'class_routine', 'fee_invoice', 'payment', 'attendance', 'general']
export const NOTIFICATION_TYPE_LABEL = {
  notice: 'Notice',
  examination: 'Examination',
  examination_result: 'Result',
  class_routine: 'Class routine',
  attendance: 'Attendance',
  fee_invoice: 'Fee invoice',
  payment: 'Payment',
  general: 'General',
}

export const ROLE_PLURAL = { admin: 'administrators', teacher: 'teachers', student: 'students', guardian: 'guardians' }

const members = (t) => [t.include_students && 'students', t.include_guardians && 'guardians', t.include_teachers && 'teachers'].filter(Boolean).join(', ')

/** "Students, guardians of Class 9 – A" and the like. */
export function targetLabel(t) {
  switch (t.target_type) {
    case 'all_users':
      return 'Everyone'
    case 'role':
      return `All ${ROLE_PLURAL[t.role] ?? t.role}`
    case 'user':
      return t.user ? `${t.user.full_name} (@${t.user.username})` : 'A user'
    case 'academic_year':
      return `${cap(members(t))} · ${t.academic_year?.name}`
    case 'class':
      return `${cap(members(t))} · ${t.class?.name} (${t.academic_year?.name})`
    case 'section':
      return `${cap(members(t))} · ${t.class?.name} – ${t.section?.name}`
    default:
      return t.target_type
  }
}

const cap = (s) => (s ? s[0].toUpperCase() + s.slice(1) : s)

/** Where a notification leads, for the signed-in role. Only links to pages that exist. */
export function notificationLink(n, role) {
  if (n.type === 'notice' && n.notice_id) return `/notices/${n.notice_id}`
  const byRole = {
    examination: { student: '/student/exams', guardian: '/guardian/exams', teacher: '/exam-timetables', admin: n.entity_id && `/examinations/${n.entity_id}` },
    examination_result: { student: '/student/results', guardian: '/guardian/results', teacher: '/teacher/results', admin: n.entity_id && `/results/${n.entity_id}/results` },
    class_routine: { student: '/student/routine', guardian: '/guardian/routine', teacher: '/teacher/routine', admin: n.entity_id && `/routines/${n.entity_id}` },
    fee_invoice: { student: n.entity_id && `/student/invoices/${n.entity_id}`, guardian: '/guardian/fees', admin: n.entity_id && `/finance/invoices/${n.entity_id}` },
    payment: { student: n.entity_id && `/student/receipts/${n.entity_id}`, guardian: '/guardian/fees?tab=payments', admin: n.entity_id && `/finance/payments/${n.entity_id}` },
  }
  return byRole[n.type]?.[role] || `/notifications/${n.id}`
}

/** Tell the bell and other listeners that the inbox changed. */
export const NOTIFICATIONS_CHANGED = 'classora:notifications-changed'
export const inboxChanged = () => window.dispatchEvent(new Event(NOTIFICATIONS_CHANGED))

/** A local date-time value (YYYY-MM-DDTHH:MM) for <input type="datetime-local">. */
export function toLocalInput(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** A datetime-local value as RFC 3339 with the browser's offset (or ''). */
export function fromLocalInput(v) {
  return v ? new Date(v).toISOString() : ''
}
