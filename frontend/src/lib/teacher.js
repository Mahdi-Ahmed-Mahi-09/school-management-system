// Teacher portal (Feature 18) helpers. The server decides everything a
// teacher may see; these only format what it returns.

/** "Class 9 – A" */
export const sectionName = (t) => `${t.class.name} – ${t.section.name}`

/** Link to a section's page in the teacher portal. */
export const sectionLink = (t) => `/teacher/classes/${t.class.id}/sections/${t.section.id}`

/** "Mathematics, Physics" or "Class teacher" when no subject is taught there. */
export function subjectsText(t) {
  const names = (t.subjects ?? []).map((s) => s.name)
  return names.length ? names.join(', ') : t.is_class_teacher ? 'Class teacher' : '—'
}

/** Link to take attendance for a section today (Feature 10 page). */
export const attendanceLink = (t, date) =>
  `/attendance/mark?year=${t.academic_year.id}&class=${t.class.id}&section=${t.section.id}${date ? `&date=${date}` : ''}`

/** Link to a mark sheet (Feature 12 page). */
export const markSheetLink = (sheet) => `/marks/${sheet.paper.schedule_id}?section=${sheet.section.id}`

/** "101" → "Room 101"; named rooms stay as they are. */
export const roomText = (r) => (r ? (/^\d/.test(r) ? `Room ${r}` : r) : '')
