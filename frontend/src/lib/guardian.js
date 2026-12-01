// Guardian portal (Feature 16) helpers.

export const RELATIONSHIPS = ['father', 'mother', 'legal_guardian', 'other']
export const RELATIONSHIP_LABEL = { father: 'Father', mother: 'Mother', legal_guardian: 'Legal guardian', other: 'Other' }
export const relationshipText = (l) =>
  l.relationship === 'other' && l.relationship_note ? l.relationship_note : RELATIONSHIP_LABEL[l.relationship] ?? l.relationship

const KEY = 'classora.guardian.child'
export function rememberedChild() {
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null
  }
}
export function rememberChild(id) {
  try {
    localStorage.setItem(KEY, id)
  } catch {
    // Private mode: the choice simply isn't remembered.
  }
}

export const enrollmentLine = (e) =>
  e ? `${e.class.name} · Section ${e.section.name}${e.roll_number ? ` · Roll ${e.roll_number}` : ''}` : 'Not enrolled this year'

export const firstName = (name = '') => name.split(' ')[0]

/** Days until a YYYY-MM-DD date from today's YYYY-MM-DD (school day). */
export function daysUntil(date, today) {
  const a = Date.UTC(...today.split('-').map((n, i) => (i === 1 ? Number(n) - 1 : Number(n))))
  const b = Date.UTC(...date.split('-').map((n, i) => (i === 1 ? Number(n) - 1 : Number(n))))
  return Math.round((b - a) / 86400000)
}
export function inDays(n) {
  if (n === 0) return 'Today'
  if (n === 1) return 'Tomorrow'
  if (n < 0) return `${-n} days ago`
  return `In ${n} days`
}
