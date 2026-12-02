// Reports (Feature 20). The server builds every report from the modules'
// own services and records; these helpers only format what it returns.
import { reportsApi } from '../api/services'
import { formatBDT } from './fees'
import { displaySetting } from './display'
import { formatDate, formatDateTime, formatNumber } from './utils'

const LABEL_OVERRIDES = {
  partially_paid: 'Partially paid', pending_clearance: 'Pending clearance', bkash_manual: 'bKash (manual)', nagad_manual: 'Nagad (manual)',
  rocket_manual: 'Rocket (manual)', bank_transfer: 'Bank transfer', full_time: 'Full time', part_time: 'Part time', subject_teacher: 'Subject teacher',
  class_teacher: 'Class teacher', not_started: 'Not started', no_students: 'No students', partially_refunded: 'Partially refunded',
}

/** "partially_paid" → "Partially paid". */
export function humanize(value) {
  if (value == null || value === '') return '—'
  const s = String(value)
  if (LABEL_OVERRIDES[s]) return LABEL_OVERRIDES[s]
  return s.charAt(0).toUpperCase() + s.slice(1).replace(/_/g, ' ')
}

export function formatPercentValue(v) {
  if (v == null || v === '') return 'N/A'
  const n = Number(v)
  return Number.isFinite(n) ? `${Number.isInteger(n) ? n : n.toFixed(2).replace(/\.?0+$/, '')}%` : 'N/A'
}

/** Formats one report value by its column type. */
export function formatCell(value, type) {
  if (type === 'percent') return formatPercentValue(value)
  if (value == null || value === '') return '—'
  switch (type) {
    case 'money':
      return formatBDT(String(value))
    case 'number':
      return formatNumber(Number(value))
    case 'decimal': {
      const n = Number(value)
      return Number.isFinite(n) ? n.toFixed(2) : String(value)
    }
    case 'date':
      return formatDate(value)
    case 'datetime':
      return formatDateTime(value)
    case 'bool':
      return value ? 'Yes' : 'No'
    case 'status':
      return humanize(value)
    default:
      return String(value)
  }
}

/** True when an attendance percentage is below the configured highlight threshold. */
export const lowAttendance = (key, value) =>
  value != null && /attendance|percentage/.test(key) && !/pass|read|share/.test(key) && Number(value) < Number(displaySetting('attendance.low_threshold'))

export const CATEGORY_DESCRIPTIONS = {
  students: 'Directory, class strength, admissions, enrollments and promotions.',
  teachers: 'Directory, assignments, class teachers and workload.',
  attendance: 'Daily, monthly, student, class-wise and date range attendance.',
  examinations: 'Examinations, marks entry, results, subject performance and merit lists.',
  routines: 'Weekly routines and routine summaries.',
  finance: 'Fee structures, invoices, collections, dues, expenses, cashbook and cash flow.',
  accounts: 'Guardian and student portal accounts and their links.',
  notices: 'Notice performance, read rates by role and categories.',
}

/** Saves a blob response (CSV export) under the server's file name. */
export function saveBlob(res, fallback) {
  const cd = res.headers?.['content-disposition'] ?? ''
  const name = /filename="?([^";]+)"?/.exec(cd)?.[1] ?? fallback
  const url = URL.createObjectURL(res.data)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

let catalogPromise = null
/** The report catalogue (loaded once). */
export function loadCatalog() {
  if (!catalogPromise) catalogPromise = reportsApi.catalog().catch((e) => { catalogPromise = null; throw e })
  return catalogPromise
}
