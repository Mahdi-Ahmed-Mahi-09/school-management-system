/**
 * Display preferences from the school's settings (Feature 20). The defaults
 * reproduce Classora's original formatting, so nothing changes until an
 * administrator changes a setting. Stored values are never altered; these
 * only affect how dates, times and amounts are shown.
 */
export const DISPLAY_DEFAULTS = {
  'general.date_format': 'medium',
  'general.time_format': '12h',
  'general.timezone': 'Asia/Dhaka',
  'general.page_size': 25,
  'finance.currency_display': 'code',
  'notifications.show_badge': true,
  'notifications.refresh_seconds': 60,
  'reports.print_school_header': true,
  'reports.print_footer': '',
  'attendance.low_threshold': 75,
  'routine.default_working_days': [0, 1, 2, 3, 4],
}

const state = { values: { ...DISPLAY_DEFAULTS }, school: null, version: 0 }
const listeners = new Set()

/** Applies display settings from GET /settings/display. */
export function applyDisplaySettings(payload) {
  state.values = { ...DISPLAY_DEFAULTS, ...(payload?.values ?? {}) }
  state.school = payload?.school ?? null
  state.version += 1
  listeners.forEach((fn) => fn())
}

/** The effective value of a display setting. */
export const displaySetting = (key) => state.values[key] ?? DISPLAY_DEFAULTS[key]

/** The school's public identity (name, contacts, logo flag), or null. */
export const schoolIdentity = () => state.school

export const displayVersion = () => state.version

export function onDisplayChange(fn) {
  listeners.add(fn)
  return () => listeners.delete(fn)
}
