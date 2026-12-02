import { api, unwrap } from './client'

export const authApi = {
  login: (payload) => api.post('/auth/login', payload).then(unwrap),
  logout: () => api.post('/auth/logout').then(unwrap),
  me: () => api.get('/auth/me').then(unwrap),
}

export const rolesApi = {
  /** Resolves to `[{ role, permissions }]`. */
  list: () => api.get('/roles').then(unwrap),
}

export const profileApi = {
  get: () => api.get('/profile').then(unwrap),
  update: (payload) => api.patch('/profile', payload).then(unwrap),
  changePassword: (payload) => api.put('/profile/password', payload).then(unwrap),
}

export const dashboardApi = {
  /** Resolves to the admin dashboard payload (see backend models/dashboard.go). */
  admin: () => api.get('/admin/dashboard').then(unwrap),
}

export const studentsApi = {
  /** Resolves to `{ students, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/students', { params, signal }).then((res) => ({ students: res.data.data, meta: res.data.meta })),
  stats: () => api.get('/students/stats').then(unwrap),
  get: (id) => api.get(`/students/${id}`).then(unwrap),
  create: (payload) => api.post('/students', payload).then(unwrap),
  update: (id, payload) => api.put(`/students/${id}`, payload).then(unwrap),
  remove: (id) => api.delete(`/students/${id}`).then(unwrap),
  uploadPhoto: (id, blob) => {
    const form = new FormData()
    form.append('photo', blob, 'photo.jpg')
    // Let the browser set the multipart boundary.
    return api.put(`/students/${id}/photo`, form, { headers: { 'Content-Type': undefined } }).then(unwrap)
  },
  removePhoto: (id) => api.delete(`/students/${id}/photo`).then(unwrap),
  /** The student's enrollments, newest academic year first. */
  enrollmentHistory: (id) => api.get(`/students/${id}/enrollment-history`).then(unwrap),
  /** Attendance records of the student; resolves to `{ records, meta }`. */
  attendance: (id, params, { signal } = {}) =>
    api.get(`/students/${id}/attendance`, { params, signal }).then((res) => ({ records: res.data.data, meta: res.data.meta })),
  /** Counts for one academic year (default: current or latest), per month, and recent records. */
  attendanceSummary: (id, params) => api.get(`/students/${id}/attendance/summary`, { params }).then(unwrap),
}

export const teachersApi = {
  /** Resolves to `{ teachers, meta }`. Listings never include salary. */
  list: (params, { signal } = {}) =>
    api.get('/teachers', { params, signal }).then((res) => ({ teachers: res.data.data, meta: res.data.meta })),
  stats: () => api.get('/teachers/stats').then(unwrap),
  linkableAccounts: (params) => api.get('/teachers/linkable-accounts', { params }).then(unwrap),
  get: (id) => api.get(`/teachers/${id}`).then(unwrap),
  create: (payload) => api.post('/teachers', payload).then(unwrap),
  update: (id, payload) => api.put(`/teachers/${id}`, payload).then(unwrap),
  remove: (id) => api.delete(`/teachers/${id}`).then(unwrap),
  uploadPhoto: (id, blob) => {
    const form = new FormData()
    form.append('photo', blob, 'photo.jpg')
    return api.put(`/teachers/${id}/photo`, form, { headers: { 'Content-Type': undefined } }).then(unwrap)
  },
  removePhoto: (id) => api.delete(`/teachers/${id}/photo`).then(unwrap),
  /** The teacher's subject and class-teacher assignments, newest year first. */
  assignments: (id) => api.get(`/teachers/${id}/assignments`).then(unwrap),
}

export const academicYearsApi = {
  /** Resolves to `{ years, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/academic-years', { params, signal }).then((res) => ({ years: res.data.data, meta: res.data.meta })),
  /** Resolves to `{ total, upcoming, active, completed, current }`. */
  stats: () => api.get('/academic-years/stats').then(unwrap),
  get: (id) => api.get(`/academic-years/${id}`).then(unwrap),
  create: (payload) => api.post('/academic-years', payload).then(unwrap),
  update: (id, payload) => api.put(`/academic-years/${id}`, payload).then(unwrap),
  /** Resolves to the activated year with `previous` (the demoted year, or null). */
  activate: (id) => api.patch(`/academic-years/${id}/activate`).then(unwrap),
  complete: (id) => api.patch(`/academic-years/${id}/complete`).then(unwrap),
  remove: (id) => api.delete(`/academic-years/${id}`).then(unwrap),
}

export const classesApi = {
  /** Resolves to `{ classes, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/classes', { params, signal }).then((res) => ({ classes: res.data.data, meta: res.data.meta })),
  stats: () => api.get('/classes/stats').then(unwrap),
  get: (id) => api.get(`/classes/${id}`).then(unwrap),
  /** Every section of the class, newest academic year first (optionally one year). */
  sections: (id, params) => api.get(`/classes/${id}/sections`, { params }).then(unwrap),
  /** Class teacher and subject teachers of each section of the class in a year (default: current). */
  teacherAssignments: (id, params) => api.get(`/classes/${id}/teacher-assignments`, { params }).then(unwrap),
  /** Every subject assignment of the class, newest academic year first (optionally one year). */
  subjects: (id, params) => api.get(`/classes/${id}/subjects`, { params }).then(unwrap),
  create: (payload) => api.post('/classes', payload).then(unwrap),
  update: (id, payload) => api.put(`/classes/${id}`, payload).then(unwrap),
  setStatus: (id, status) => api.patch(`/classes/${id}/status`, { status }).then(unwrap),
  /** class_ids: every class id, in the new order. */
  reorder: (classIds) => api.put('/classes/order', { class_ids: classIds }).then(unwrap),
  remove: (id) => api.delete(`/classes/${id}`).then(unwrap),
}

export const sectionsApi = {
  /** Resolves to `{ sections, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/sections', { params, signal }).then((res) => ({ sections: res.data.data, meta: res.data.meta })),
  get: (id) => api.get(`/sections/${id}`).then(unwrap),
  /** The section's class teacher and each subject's teacher ("assignment: null" = not assigned). */
  teachers: (id) => api.get(`/sections/${id}/teacher-assignments`).then(unwrap),
  create: (payload) => api.post('/sections', payload).then(unwrap),
  update: (id, payload) => api.put(`/sections/${id}`, payload).then(unwrap),
  setStatus: (id, status) => api.patch(`/sections/${id}/status`, { status }).then(unwrap),
  remove: (id) => api.delete(`/sections/${id}`).then(unwrap),
}

export const subjectsApi = {
  /** Resolves to `{ subjects, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/subjects', { params, signal }).then((res) => ({ subjects: res.data.data, meta: res.data.meta })),
  stats: () => api.get('/subjects/stats').then(unwrap),
  get: (id) => api.get(`/subjects/${id}`).then(unwrap),
  /** Every class assignment of the subject, newest academic year first. */
  classes: (id, params) => api.get(`/subjects/${id}/classes`, { params }).then(unwrap),
  create: (payload) => api.post('/subjects', payload).then(unwrap),
  update: (id, payload) => api.put(`/subjects/${id}`, payload).then(unwrap),
  setStatus: (id, status) => api.patch(`/subjects/${id}/status`, { status }).then(unwrap),
  remove: (id) => api.delete(`/subjects/${id}`).then(unwrap),
}

export const classSubjectsApi = {
  /** Resolves to `{ assignments, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/class-subjects', { params, signal }).then((res) => ({ assignments: res.data.data, meta: res.data.meta })),
  get: (id) => api.get(`/class-subjects/${id}`).then(unwrap),
  /** payload: `{ class_id, academic_year_id, subjects: [{ subject_id, is_compulsory }] }` — all or nothing. */
  assign: (payload) => api.post('/class-subjects', payload).then(unwrap),
  setCompulsory: (id, isCompulsory) => api.put(`/class-subjects/${id}`, { is_compulsory: isCompulsory }).then(unwrap),
  remove: (id) => api.delete(`/class-subjects/${id}`).then(unwrap),
}

export const enrollmentsApi = {
  /** Resolves to `{ enrollments, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/enrollments', { params, signal }).then((res) => ({ enrollments: res.data.data, meta: res.data.meta })),
  /** Counts for one academic year (default: the current year). */
  stats: (params) => api.get('/enrollments/stats', { params }).then(unwrap),
  /** Active students not enrolled in `academic_year_id`; resolves to `{ students, meta }`. */
  unenrolled: (params, { signal } = {}) =>
    api.get('/enrollments/unenrolled-students', { params, signal }).then((res) => ({ students: res.data.data, meta: res.data.meta })),
  get: (id) => api.get(`/enrollments/${id}`).then(unwrap),
  create: (payload) => api.post('/enrollments', payload).then(unwrap),
  /** Bulk enrollment report; `dry_run: true` validates and assigns rolls without saving. */
  bulk: (payload) => api.post('/enrollments/bulk', payload).then(unwrap),
  update: (id, payload) => api.put(`/enrollments/${id}`, payload).then(unwrap),
  setStatus: (id, status, reason) => api.patch(`/enrollments/${id}/status`, { status, reason }).then(unwrap),
  remove: (id) => api.delete(`/enrollments/${id}`).then(unwrap),
}

export const promotionsApi = {
  /** Resolves to `{ batches, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/promotions', { params, signal }).then((res) => ({ batches: res.data.data, meta: res.data.meta })),
  get: (id) => api.get(`/promotions/${id}`).then(unwrap),
  /** Computes the outcome without saving anything. */
  preview: (payload) => api.post('/promotions/preview', payload).then(unwrap),
  /** Resolves to `{ batch, replayed }`; `request_id` makes retries safe. */
  execute: (payload) => api.post('/promotions/execute', payload).then((res) => ({ batch: res.data.data, replayed: !!res.data.meta?.replayed })),
}

export const teacherAssignmentsApi = {
  /** Resolves to `{ assignments, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/teacher-assignments', { params, signal }).then((res) => ({ assignments: res.data.data, meta: res.data.meta })),
  stats: (params) => api.get('/teacher-assignments/stats', { params }).then(unwrap),
  /** The assignment with `history` (every assignment of the same slot). */
  get: (id) => api.get(`/teacher-assignments/${id}`).then(unwrap),
  /** `assignment_type`: subject_teacher (with subject_id) or class_teacher; `replace: true` confirms replacing the current teacher. */
  create: (payload) => api.post('/teacher-assignments', payload).then(unwrap),
  /** Bulk report; `dry_run: true` previews, `replace_section_ids` resolves conflicts. */
  bulk: (payload) => api.post('/teacher-assignments/bulk', payload).then(unwrap),
  /** A different teacher_id changes the teacher (the old assignment is kept as history). */
  update: (id, payload) => api.put(`/teacher-assignments/${id}`, payload).then(unwrap),
  setStatus: (id, status, reason) => api.patch(`/teacher-assignments/${id}/status`, { status, reason }).then(unwrap),
  remove: (id) => api.delete(`/teacher-assignments/${id}`).then(unwrap),
}

export const attendanceApi = {
  /** Years and sections the caller can take attendance for (teachers: their assigned sections). */
  options: (params) => api.get('/attendance/options', { params }).then(unwrap),
  /** Resolves to `{ records, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/attendance', { params, signal }).then((res) => ({ records: res.data.data, meta: res.data.meta })),
  /** A record with `history` (audited changes) and what the caller may do. */
  get: (id) => api.get(`/attendance/${id}`).then(unwrap),
  /** A section's roster and attendance for `{ academic_year_id, section_id, date }`. */
  session: (params) => api.get('/attendance/session', { params }).then(unwrap),
  /** A date across sections: totals, per class and per section. */
  summary: (params, { signal } = {}) => api.get('/attendance/session/summary', { params, signal }).then(unwrap),
  /** Saves a whole section for one date; resolves to `{ session, created, updated, unchanged }`. */
  saveSession: (payload) => api.post('/attendance/bulk', payload).then(unwrap),
  /** One student, one day. */
  mark: (payload) => api.post('/attendance', payload).then(unwrap),
  /** `{ status, remarks, reason, version }` — `version` guards against overwriting someone else's change. */
  update: (id, payload) => api.put(`/attendance/${id}`, payload).then(unwrap),
  setStatus: (id, payload) => api.patch(`/attendance/${id}/status`, payload).then(unwrap),
  reports: {
    daily: (params) => api.get('/attendance/reports/daily', { params }).then(unwrap),
    monthly: (params) => api.get('/attendance/reports/monthly', { params }).then(unwrap),
    classWise: (params) => api.get('/attendance/reports/class-wise', { params }).then(unwrap),
    /** Resolves to `{ summary, records, meta }`. */
    studentWise: (params) =>
      api.get('/attendance/reports/student-wise', { params }).then((res) => ({ ...res.data.data, meta: res.data.meta })),
  },
  /** Downloads a CSV export (`report`: daily, monthly, class-wise, student or records). */
  export: (params) => api.get('/attendance/export', { params, responseType: 'blob', timeout: 60000 }),
}

export const examinationsApi = {
  /** Resolves to `{ exams, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/examinations', { params, signal }).then((res) => ({ exams: res.data.data, meta: res.data.meta })),
  /** Counts for one academic year (default: current). */
  stats: (params) => api.get('/examinations/statistics', { params }).then(unwrap),
  /** The examination with `classes` (subjects the class takes, and its schedule). */
  get: (id) => api.get(`/examinations/${id}`).then(unwrap),
  create: (payload) => api.post('/examinations', payload).then(unwrap),
  /** `reason` is required once the examination is published. */
  update: (id, payload) => api.put(`/examinations/${id}`, payload).then(unwrap),
  remove: (id) => api.delete(`/examinations/${id}`).then(unwrap),
  history: (id) => api.get(`/examinations/${id}/history`).then(unwrap),
  addClasses: (id, classIds) => api.post(`/examinations/${id}/classes`, { class_ids: classIds }).then(unwrap),
  removeClass: (id, classId) => api.delete(`/examinations/${id}/classes/${classId}`).then(unwrap),
  /** Saves a class's whole schedule: `items` with `id`/`version` for existing papers. */
  saveClassSchedule: (id, classId, payload) => api.put(`/examinations/${id}/classes/${classId}/schedules`, payload).then(unwrap),
  updateSchedule: (scheduleId, payload) => api.put(`/examination-schedules/${scheduleId}`, payload).then(unwrap),
  removeSchedule: (scheduleId) => api.delete(`/examination-schedules/${scheduleId}`).then(unwrap),
  /** `{ ready, issues, warnings, classes, papers }` without changing anything. */
  publishCheck: (id) => api.get(`/examinations/${id}/publish-check`).then(unwrap),
  publish: (id) => api.patch(`/examinations/${id}/publish`).then(unwrap),
  complete: (id) => api.patch(`/examinations/${id}/complete`).then(unwrap),
  cancel: (id, reason) => api.patch(`/examinations/${id}/cancel`, { reason }).then(unwrap),
  /** Timetable for admins and (read-only, their classes) teachers. */
  timetable: (id, params) => api.get(`/examinations/${id}/timetable`, { params }).then(unwrap),
  /** Published/past examinations the caller can see; resolves to `{ exams, meta }`. */
  timetables: (params, { signal } = {}) =>
    api.get('/exam-timetables', { params, signal }).then((res) => ({ exams: res.data.data, meta: res.data.meta })),
}

export const examTypesApi = {
  list: () => api.get('/exam-types').then(unwrap),
  create: (payload) => api.post('/exam-types', payload).then(unwrap),
  update: (id, payload) => api.put(`/exam-types/${id}`, payload).then(unwrap),
  remove: (id) => api.delete(`/exam-types/${id}`).then(unwrap),
}

export const resultsApi = {
  /** Examinations with marks to enter (teachers: those with papers they teach); resolves to `{ exams, note }`. */
  markExams: (params) => api.get('/mark-entry/examinations', { params }).then((res) => ({ exams: res.data.data, note: res.data.meta?.note })),
  /** Mark sheets (paper × section) the caller can see, with progress and status. */
  sheets: (examId) => api.get(`/examinations/${examId}/mark-sheets`).then(unwrap),
  /** Every paper of an examination with its marking scheme (admin). */
  schemes: (examId) => api.get(`/examinations/${examId}/mark-configurations`).then(unwrap),
  scheme: (scheduleId) => api.get(`/examination-schedules/${scheduleId}/mark-configuration`).then(unwrap),
  saveScheme: (scheduleId, payload) => api.put(`/examination-schedules/${scheduleId}/mark-configuration`, payload).then(unwrap),
  /** A paper's marks for one section: `{ sheet, scheme, students, can_* }`. */
  sheet: (scheduleId, sectionId) => api.get(`/examination-schedules/${scheduleId}/marks`, { params: { section_id: sectionId } }).then(unwrap),
  /** Saves many students at once; all-or-nothing, with per-record errors. */
  saveMarks: (scheduleId, payload) => api.post(`/examination-schedules/${scheduleId}/marks/bulk`, payload).then(unwrap),
  markHistory: (markId) => api.get(`/examination-marks/${markId}/history`).then(unwrap),
  submit: (scheduleId, sectionId) => api.post(`/examination-schedules/${scheduleId}/marks/submit`, { section_id: sectionId }).then(unwrap),
  verify: (scheduleId, sectionId) => api.patch(`/examination-schedules/${scheduleId}/marks/verify`, { section_id: sectionId }).then(unwrap),
  finalize: (scheduleId, sectionId) => api.patch(`/examination-schedules/${scheduleId}/marks/finalize`, { section_id: sectionId }).then(unwrap),
  reopen: (scheduleId, sectionId, reason) => api.patch(`/examination-schedules/${scheduleId}/marks/reopen`, { section_id: sectionId, reason }).then(unwrap),
  /** Stage, readiness issues, statistics and publications (`class_id`, `section_id` narrow the statistics). */
  status: (examId, params) => api.get(`/examinations/${examId}/result-status`, { params }).then(unwrap),
  processSubjects: (examId) => api.post(`/examinations/${examId}/process-subject-results`).then(unwrap),
  processOverall: (examId) => api.post(`/examinations/${examId}/process-overall-results`).then(unwrap),
  verifyResults: (examId) => api.patch(`/examinations/${examId}/verify-results`).then(unwrap),
  publish: (examId) => api.post(`/examinations/${examId}/publish-results`).then(unwrap),
  correct: (examId, reason) => api.post(`/examinations/${examId}/correct-published-results`, { reason }).then(unwrap),
  /** Resolves to `{ results, meta }`. */
  results: (examId, params, { signal } = {}) =>
    api.get(`/examinations/${examId}/results`, { params, signal }).then((res) => ({ results: res.data.data, meta: res.data.meta })),
  meritList: (examId, params) => api.get(`/examinations/${examId}/merit-list`, { params }).then(unwrap),
  reportCard: (examId, studentId) => api.get(`/examinations/${examId}/students/${studentId}/report-card`).then(unwrap),
  studentResults: (studentId) => api.get(`/students/${studentId}/examination-results`).then(unwrap),
}

export const usersApi = {
  /** Resolves to `{ users, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/users', { params, signal }).then((res) => ({ users: res.data.data, meta: res.data.meta })),
  stats: () => api.get('/users/stats').then(unwrap),
  get: (id) => api.get(`/users/${id}`).then(unwrap),
  create: (payload) => api.post('/users', payload).then(unwrap),
  update: (id, payload) => api.patch(`/users/${id}`, payload).then(unwrap),
  changeRole: (id, role) => api.patch(`/users/${id}/role`, { role }).then(unwrap),
  changeStatus: (id, status) => api.patch(`/users/${id}/status`, { status }).then(unwrap),
  resetPassword: (id, payload) => api.put(`/users/${id}/password`, payload).then(unwrap),
}

export const routinesApi = {
  /** Resolves to `{ routines, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/routines', { params, signal }).then((res) => ({ routines: res.data.data, meta: res.data.meta })),
  /** Counts for one academic year (default: current). */
  stats: (params) => api.get('/routines/statistics', { params }).then(unwrap),
  /** The routine with `entries`, `subjects` (with assigned teachers) and `check`. */
  get: (id) => api.get(`/routines/${id}`).then(unwrap),
  create: (payload) => api.post('/routines', payload).then(unwrap),
  /** Name and working days; `version` is required, `reason` once published. */
  update: (id, payload) => api.put(`/routines/${id}`, payload).then(unwrap),
  remove: (id) => api.delete(`/routines/${id}`).then(unwrap),
  history: (id) => api.get(`/routines/${id}/history`).then(unwrap),
  /** `{ ready, issues, warnings, periods, breaks, working_days }` without changing anything. */
  publishCheck: (id) => api.get(`/routines/${id}/publish-check`).then(unwrap),
  publish: (id) => api.post(`/routines/${id}/publish`).then(unwrap),
  archive: (id, reason) => api.patch(`/routines/${id}/archive`, { reason }).then(unwrap),
  /** Each call resolves to the routine's new state. */
  addEntry: (id, payload) => api.post(`/routines/${id}/entries`, payload).then(unwrap),
  /** All-or-nothing; resolves to `{ created, routine }`. */
  addEntries: (id, payload) => api.post(`/routines/${id}/entries/bulk`, payload).then(unwrap),
  updateEntry: (entryId, payload) => api.put(`/routine-entries/${entryId}`, payload).then(unwrap),
  removeEntry: (entryId, reason) => api.delete(`/routine-entries/${entryId}`, { params: reason ? { reason } : undefined }).then(unwrap),
  /** With `dry_run` it only previews; resolves to `{ items, ready, issues, copied, routine }`. */
  copy: (id, payload) => api.post(`/routines/${id}/copy`, payload).then(unwrap),
  sectionRoutine: (sectionId) => api.get(`/sections/${sectionId}/routine`).then(unwrap),
  teacherRoutine: (teacherId, params) => api.get(`/teachers/${teacherId}/routine`, { params }).then(unwrap),
  daily: (params) => api.get('/routines/daily', { params }).then(unwrap),
  /** The signed-in teacher's published schedule. */
  mine: (params) => api.get('/my-routine', { params }).then(unwrap),
}

export const feeCategoriesApi = {
  /** Resolves to `{ categories, meta }`. */
  list: (params, { signal } = {}) =>
    api.get('/fee-categories', { params, signal }).then((res) => ({ categories: res.data.data, meta: res.data.meta })),
  get: (id) => api.get(`/fee-categories/${id}`).then(unwrap),
  create: (payload) => api.post('/fee-categories', payload).then(unwrap),
  update: (id, payload) => api.put(`/fee-categories/${id}`, payload).then(unwrap),
  setStatus: (id, status) => api.patch(`/fee-categories/${id}/status`, { status }).then(unwrap),
  remove: (id) => api.delete(`/fee-categories/${id}`).then(unwrap),
}

export const feeStructuresApi = {
  /** Resolves to `{ structures, meta }`; each structure carries its `summary` by billing frequency. */
  list: (params, { signal } = {}) =>
    api.get('/fee-structures', { params, signal }).then((res) => ({ structures: res.data.data, meta: res.data.meta })),
  stats: (params) => api.get('/fee-structures/statistics', { params }).then(unwrap),
  /** The structure with `items` (and installments), `check` and `related` published structures. */
  get: (id) => api.get(`/fee-structures/${id}`).then(unwrap),
  history: (id) => api.get(`/fee-structures/${id}/history`).then(unwrap),
  publishCheck: (id) => api.get(`/fee-structures/${id}/publish-check`).then(unwrap),
  /** The published structure that applies to a section or an enrollment. */
  applicable: (params) => api.get('/fee-structures/applicable', { params }).then(unwrap),
  create: (payload) => api.post('/fee-structures', payload).then(unwrap),
  update: (id, payload) => api.put(`/fee-structures/${id}`, payload).then(unwrap),
  remove: (id) => api.delete(`/fee-structures/${id}`).then(unwrap),
  addItems: (id, items) => api.post(`/fee-structures/${id}/items`, { items }).then(unwrap),
  reorder: (id, itemIds) => api.put(`/fee-structures/${id}/items/order`, { item_ids: itemIds }).then(unwrap),
  updateItem: (itemId, payload) => api.put(`/fee-structure-items/${itemId}`, payload).then(unwrap),
  removeItem: (itemId) => api.delete(`/fee-structure-items/${itemId}`).then(unwrap),
  setInstallments: (itemId, payload) => api.put(`/fee-structure-items/${itemId}/installments`, payload).then(unwrap),
  clearInstallments: (itemId) => api.delete(`/fee-structure-items/${itemId}/installments`).then(unwrap),
  publish: (id) => api.post(`/fee-structures/${id}/publish`).then(unwrap),
  archive: (id, reason) => api.post(`/fee-structures/${id}/archive`, { reason }).then(unwrap),
  revise: (id) => api.post(`/fee-structures/${id}/revisions`).then(unwrap),
}

const page = (key) => (res) => ({ [key]: res.data.data, meta: res.data.meta })

/**
 * Payments and financial management (Feature 15). Money travels as decimal
 * strings ("1500.50"); every balance, status and number is computed by the
 * server. Payments are recorded manually — no online gateway is involved.
 */
export const financeApi = {
  dashboard: () => api.get('/finance/dashboard').then(unwrap),
  transactions: (params, { signal } = {}) => api.get('/finance/transactions', { params, signal }).then(page('transactions')),
  cashbook: (params) => api.get('/finance/cashbook', { params }).then(unwrap),
  /** kind: daily-collection, monthly-collection, class-wise, student-wise, category-wise, expenses, income-expense. */
  report: (kind, params) => api.get(`/finance/reports/${kind}`, { params }).then(unwrap),
  export: (params) => api.get('/finance/reports/export', { params, responseType: 'blob', timeout: 60000 }),

  /** Resolves to `{ invoices, meta, stats }`. */
  invoices: (params, { signal } = {}) =>
    api.get('/invoices', { params, signal }).then((res) => ({ invoices: res.data.data, meta: res.data.meta, stats: res.data.stats })),
  /** The invoice with `items`, `discounts` and `payments`. */
  invoice: (id) => api.get(`/invoices/${id}`).then(unwrap),
  /** One student's invoice; `dry_run` previews. */
  generateInvoice: (payload) => api.post('/invoices', payload).then(unwrap),
  /** A class or section; `dry_run` previews without creating anything. */
  generateInvoices: (payload) => api.post('/invoices/bulk', payload).then(unwrap),
  cancelInvoice: (id, reason) => api.patch(`/invoices/${id}/cancel`, { reason }).then(unwrap),
  applyDiscount: (id, payload) => api.post(`/invoices/${id}/discounts`, payload).then(unwrap),
  reverseDiscount: (discountId, reason) => api.post(`/discounts/${discountId}/reverse`, { reason }).then(unwrap),

  /** Resolves to `{ payments, meta }`. */
  payments: (params, { signal } = {}) => api.get('/payments', { params, signal }).then(page('payments')),
  payment: (id) => api.get(`/payments/${id}`).then(unwrap),
  /** Resubmitting the same `idempotency_key` returns the first payment with `duplicate: true`. */
  recordPayment: (payload) => api.post('/payments', payload).then(unwrap),
  verifyPayment: (id) => api.post(`/payments/${id}/verify`).then(unwrap),
  clearCheque: (id) => api.post(`/payments/${id}/clear`).then(unwrap),
  bounceCheque: (id, reason) => api.post(`/payments/${id}/bounce`, { reason }).then(unwrap),
  reversePayment: (id, reason) => api.post(`/payments/${id}/reverse`, { reason }).then(unwrap),
  refundPayment: (id, payload) => api.post(`/payments/${id}/refunds`, payload).then(unwrap),
  receipt: (paymentId) => api.get(`/payments/${paymentId}/receipt`).then(unwrap),
  /** By receipt number (or payment id). */
  receiptByNumber: (number) => api.get(`/receipts/${encodeURIComponent(number)}`).then(unwrap),
  refunds: (params, { signal } = {}) => api.get('/refunds', { params, signal }).then(page('refunds')),

  studentSummary: (studentId) => api.get(`/students/${studentId}/fee-summary`).then(unwrap),
  studentLedger: (studentId, params) => api.get(`/students/${studentId}/fee-ledger`, { params }).then(unwrap),
  /** Resolves to `{ dues, meta, summary }`. */
  dues: (params, { signal } = {}) =>
    api.get('/dues', { params, signal }).then((res) => ({ dues: res.data.data, meta: res.data.meta, summary: res.data.summary })),

  accounts: () => api.get('/financial-accounts').then(unwrap),
  createAccount: (payload) => api.post('/financial-accounts', payload).then(unwrap),
  updateAccount: (id, payload) => api.put(`/financial-accounts/${id}`, payload).then(unwrap),
  setAccountStatus: (id, status) => api.patch(`/financial-accounts/${id}/status`, { status }).then(unwrap),

  expenseCategories: () => api.get('/expense-categories').then(unwrap),
  createExpenseCategory: (payload) => api.post('/expense-categories', payload).then(unwrap),
  updateExpenseCategory: (id, payload) => api.put(`/expense-categories/${id}`, payload).then(unwrap),
  /** Resolves to `{ expenses, meta, total }`. */
  expenses: (params, { signal } = {}) =>
    api.get('/expenses', { params, signal }).then((res) => ({ expenses: res.data.data, meta: res.data.meta, total: res.data.total_amount })),
  expense: (id) => api.get(`/expenses/${id}`).then(unwrap),
  createExpense: (payload) => api.post('/expenses', payload).then(unwrap),
  updateExpense: (id, payload) => api.put(`/expenses/${id}`, payload).then(unwrap),
  recordExpense: (id) => api.post(`/expenses/${id}/record`).then(unwrap),
  reverseExpense: (id, reason) => api.post(`/expenses/${id}/reverse`, { reason }).then(unwrap),
  removeExpense: (id) => api.delete(`/expenses/${id}`).then(unwrap),
}

/**
 * Guardian portal (Feature 16). Read-only; the guardian is the signed-in
 * user and every child route is checked against their active links.
 */
const child = (id, path = '') => `/guardian/children/${id}${path}`
export const guardianApi = {
  /** `{ guardian, children, today, notices }`. */
  dashboard: () => api.get('/guardian/dashboard').then(unwrap),
  children: () => api.get('/guardian/children').then(unwrap),
  overview: (id) => api.get(child(id, '/overview')).then(unwrap),
  profile: (id) => api.get(child(id, '/profile')).then(unwrap),
  attendanceSummary: (id, params) => api.get(child(id, '/attendance/summary'), { params }).then(unwrap),
  /** Resolves to `{ records, meta }`. */
  attendance: (id, params, { signal } = {}) => api.get(child(id, '/attendance'), { params, signal }).then(page('records')),
  /** Resolves to `{ exams, meta }`. */
  examinations: (id, params) => api.get(child(id, '/examinations'), { params }).then(page('exams')),
  timetable: (id, examId) => api.get(child(id, `/examinations/${examId}/timetable`)).then(unwrap),
  results: (id, params) => api.get(child(id, '/results'), { params }).then(unwrap),
  result: (id, resultId) => api.get(child(id, `/results/${resultId}`)).then(unwrap),
  reportCard: (id, examId) => api.get(child(id, '/report-card'), { params: { examination_id: examId } }).then(unwrap),
  routine: (id, params) => api.get(child(id, '/routine'), { params }).then(unwrap),
  feeSummary: (id) => api.get(child(id, '/fee-summary')).then(unwrap),
  /** Resolves to `{ invoices, meta, stats }`. */
  invoices: (id, params) =>
    api.get(child(id, '/invoices'), { params }).then((res) => ({ invoices: res.data.data, meta: res.data.meta, stats: res.data.stats })),
  invoice: (id, invoiceId) => api.get(child(id, `/invoices/${invoiceId}`)).then(unwrap),
  /** Resolves to `{ payments, meta }`. */
  payments: (id, params) => api.get(child(id, '/payments'), { params }).then(page('payments')),
  /** By payment id or receipt number. */
  receipt: (id, receipt) => api.get(child(id, `/receipts/${encodeURIComponent(receipt)}`)).then(unwrap),
  ledger: (id, params) => api.get(child(id, '/fee-ledger'), { params }).then(unwrap),
  myProfile: () => api.get('/guardian/profile').then(unwrap),
}

/**
 * Student portal (Feature 17): the signed-in student's own records. No
 * call takes a student id — the server resolves the record linked to the
 * account on every request.
 */
export const studentApi = {
  /** `{ student, today, attendance, upcoming_exams, recent_results, fees, today_routine, recent_activity, notices }`. */
  dashboard: () => api.get('/student/dashboard').then(unwrap),
  profile: () => api.get('/student/profile').then(unwrap),
  /** Only `phone`, `email`, `address`. */
  updateProfile: (payload) => api.put('/student/profile', payload).then(unwrap),
  uploadPhoto: (blob) => {
    const form = new FormData()
    form.append('photo', blob, 'photo.jpg')
    // Let the browser set the multipart boundary.
    return api.put('/student/photo', form, { headers: { 'Content-Type': undefined } }).then(unwrap)
  },
  removePhoto: () => api.delete('/student/photo').then(unwrap),
  academics: () => api.get('/student/academics').then(unwrap),
  enrollmentHistory: () => api.get('/student/enrollment-history').then(unwrap),
  attendanceSummary: (params) => api.get('/student/attendance/summary', { params }).then(unwrap),
  /** Resolves to `{ records, meta }`. */
  attendance: (params, { signal } = {}) => api.get('/student/attendance', { params, signal }).then(page('records')),
  /** Resolves to `{ exams, meta }`. */
  examinations: (params) => api.get('/student/examinations', { params }).then(page('exams')),
  upcomingExams: () => api.get('/student/examinations/upcoming').then(unwrap),
  timetable: (examId) => api.get(`/student/examinations/${examId}/timetable`).then(unwrap),
  /** `academic_year_id`, `examination_id`, `class_id`. */
  results: (params) => api.get('/student/results', { params }).then(unwrap),
  result: (resultId) => api.get(`/student/results/${resultId}`).then(unwrap),
  /** A published result with subject-wise marks and the student's details. */
  reportCard: (resultId) => api.get(`/student/report-card/${resultId}`).then(unwrap),
  routine: (params) => api.get('/student/routine', { params }).then(unwrap),
  feeSummary: () => api.get('/student/fee-summary').then(unwrap),
  /** Resolves to `{ invoices, meta, stats }`. */
  invoices: (params) => api.get('/student/invoices', { params }).then((res) => ({ invoices: res.data.data, meta: res.data.meta, stats: res.data.stats })),
  invoice: (invoiceId) => api.get(`/student/invoices/${invoiceId}`).then(unwrap),
  /** Resolves to `{ payments, meta }`. */
  payments: (params) => api.get('/student/payments', { params }).then(page('payments')),
  /** By payment id or receipt number. */
  receipt: (receipt) => api.get(`/student/receipts/${encodeURIComponent(receipt)}`).then(unwrap),
  ledger: (params) => api.get('/student/fee-ledger', { params }).then(unwrap),
  notices: () => api.get('/student/notices').then(unwrap),
  account: () => api.get('/student/account').then(unwrap),
  /** Only `phone`. Passwords change through `profileApi`. */
  updateAccount: (payload) => api.put('/student/account', payload).then(unwrap),
}

/**
 * Teacher portal (Feature 18): the signed-in teacher's own workspace. No
 * call takes a teacher id. Attendance and marks use attendanceApi and
 * resultsApi, which the server already limits to the teacher's sections.
 */
export const teacherApi = {
  dashboard: () => api.get('/teacher/dashboard').then(unwrap),
  profile: () => api.get('/teacher/profile').then(unwrap),
  /** Only `phone`, `email`, `address`. */
  updateProfile: (payload) => api.put('/teacher/profile', payload).then(unwrap),
  uploadPhoto: (blob) => {
    const form = new FormData()
    form.append('photo', blob, 'photo.jpg')
    return api.put('/teacher/photo', form, { headers: { 'Content-Type': undefined } }).then(unwrap)
  },
  removePhoto: () => api.delete('/teacher/photo').then(unwrap),
  /** `academic_year_id`, `class_id`, `section_id`, `subject_id`, `assignment_type`, `status`. */
  assignments: (params) => api.get('/teacher/my-assignments', { params }).then(unwrap),
  classes: () => api.get('/teacher/my-classes').then(unwrap),
  subjects: () => api.get('/teacher/my-subjects').then(unwrap),
  /** Resolves to `{ students, meta }` (`section_id`, `search`, `status`, paging). */
  students: (params, { signal } = {}) => api.get('/teacher/my-students', { params, signal }).then(page('students')),
  section: (classId, sectionId) => api.get(`/teacher/classes/${classId}/sections/${sectionId}`).then(unwrap),
  student: (studentId) => api.get(`/teacher/students/${studentId}`).then(unwrap),
  routine: (params) => api.get('/teacher/routine', { params }).then(unwrap),
  /** Resolves to `{ exams, meta, note }`. */
  examinations: (params) => api.get('/teacher/examinations', { params }).then((res) => ({ exams: res.data.data, meta: res.data.meta, note: res.data.note })),
  timetable: (examId) => api.get(`/teacher/examinations/${examId}/timetable`).then(unwrap),
  /** The teacher's mark sheets grouped by examination. */
  marks: (params) => api.get('/teacher/marks', { params }).then(unwrap),
  results: (params) => api.get('/teacher/results', { params }).then(unwrap),
  sectionResults: (examId, sectionId) => api.get(`/teacher/results/examinations/${examId}/sections/${sectionId}`).then(unwrap),
  result: (resultId) => api.get(`/teacher/results/${resultId}`).then(unwrap),
  notices: () => api.get('/teacher/notices').then(unwrap),
  account: () => api.get('/teacher/account').then(unwrap),
  /** Only `phone`. */
  updateAccount: (payload) => api.put('/teacher/account', payload).then(unwrap),
}

/** Administrators: notice categories (Feature 19). */
export const noticeCategoriesApi = {
  list: (params) => api.get('/notice-categories', { params }).then(unwrap),
  get: (id) => api.get(`/notice-categories/${id}`).then(unwrap),
  create: (payload) => api.post('/notice-categories', payload).then(unwrap),
  update: (id, payload) => api.put(`/notice-categories/${id}`, payload).then(unwrap),
  setStatus: (id, status) => api.patch(`/notice-categories/${id}/status`, { status }).then(unwrap),
}

/** Administrators: official notices. Saving never publishes. */
export const noticesApi = {
  /** Resolves to `{ notices, meta }`. */
  list: (params, { signal } = {}) => api.get('/notices', { params, signal }).then(page('notices')),
  stats: () => api.get('/notices/statistics').then(unwrap),
  summary: () => api.get('/admin/notices/summary').then(unwrap),
  get: (id) => api.get(`/notices/${id}`).then(unwrap),
  create: (payload) => api.post('/notices', payload).then(unwrap),
  update: (id, payload) => api.put(`/notices/${id}`, payload).then(unwrap),
  remove: (id) => api.delete(`/notices/${id}`).then(unwrap),
  previewAudience: (id) => api.post(`/notices/${id}/preview-audience`).then(unwrap),
  /** Publishes now, or schedules when `publish_at` is in the future. `confirm: true` is required. */
  publish: (id, payload) => api.post(`/notices/${id}/publish`, { confirm: true, ...payload }).then(unwrap),
  cancel: (id, reason) => api.post(`/notices/${id}/cancel`, { reason }).then(unwrap),
  archive: (id) => api.post(`/notices/${id}/archive`).then(unwrap),
  /** Resolves to `{ recipients, meta }` (`read`, `role`, `search`, paging). */
  recipients: (id, params) => api.get(`/notices/${id}/recipients`, { params }).then(page('recipients')),
  delivery: (id) => api.get(`/notices/${id}/delivery-summary`).then(unwrap),
  history: (id) => api.get(`/notices/${id}/history`).then(unwrap),
}

/** Every role: notices delivered to the signed-in account. */
export const userNoticesApi = {
  /** Resolves to `{ notices, meta }` (`history`, `category_id`, `search`, paging). */
  list: (params, { signal } = {}) => api.get('/user/notices', { params, signal }).then(page('notices')),
  get: (id) => api.get(`/user/notices/${id}`).then(unwrap),
}

/** Every role: the signed-in account's in-app notifications. */
export const notificationsApi = {
  /** Resolves to `{ notifications, meta, unread }` (`status` = all|read|unread, `type`, `from`, `to`, paging). */
  list: (params, { signal } = {}) =>
    api.get('/notifications', { params, signal }).then((res) => ({ notifications: res.data.data, meta: res.data.meta, unread: res.data.unread })),
  unreadCount: () => api.get('/notifications/unread-count').then((res) => res.data.data.unread),
  get: (id) => api.get(`/notifications/${id}`).then(unwrap),
  markRead: (id) => api.patch(`/notifications/${id}/read`).then(unwrap),
  markUnread: (id) => api.patch(`/notifications/${id}/unread`).then(unwrap),
  markAllRead: () => api.post('/notifications/mark-all-read').then(unwrap),
}

/** Administrators: a student record's login account (Feature 17). */
export const studentAccountsApi = {
  /** `{ student, account, linked_at, linked_by, verification_note }`; `account` is null when unlinked. */
  get: (studentId) => api.get(`/students/${studentId}/account`).then(unwrap),
  /** `user_id`, `verified: true`, `verification_note`. */
  link: (studentId, payload) => api.put(`/students/${studentId}/account`, payload).then(unwrap),
  unlink: (studentId, reason) => api.delete(`/students/${studentId}/account`, { data: { reason } }).then(unwrap),
  /** The student record linked to a user account, or null. */
  forUser: (userId) => api.get(`/users/${userId}/student`).then(unwrap),
}

/** Administrators: guardian–student links. */
export const guardianLinksApi = {
  /** Resolves to `{ links, meta }` (`guardian_user_id`, `student_id`, `status`, `search`). */
  list: (params, { signal } = {}) => api.get('/admin/guardian-relationships', { params, signal }).then(page('links')),
  get: (id) => api.get(`/admin/guardian-relationships/${id}`).then(unwrap),
  /** `guardian_user_id`, `student_id`, `relationship`, `relationship_note`, `is_primary`, `verified`, `verification_note`. */
  create: (payload) => api.post('/admin/guardian-relationships', payload).then(unwrap),
  update: (id, payload) => api.patch(`/admin/guardian-relationships/${id}`, payload).then(unwrap),
  deactivate: (id, reason) => api.patch(`/admin/guardian-relationships/${id}/status`, { status: 'inactive', reason }).then(unwrap),
}

// ---- Feature 20: reports, settings, system overview and audit trail ----

export const reportsApi = {
  /** The report catalogue grouped by category. */
  catalog: () => api.get('/admin/reports').then(unwrap),
  overview: (params) => api.get('/admin/reports/overview', { params }).then(unwrap),
  /** A generated report: `{ columns, rows, summary, filters, chart, total, … }`. */
  run: (key, params, { signal } = {}) => api.get(`/admin/reports/${key}`, { params, signal }).then(unwrap),
  export: (key, params) => api.get(`/admin/reports/${key}/export`, { params, responseType: 'blob', timeout: 120000 }),
}

export const settingsApi = {
  /** Display settings and school identity (every signed-in role). */
  display: () => api.get('/settings/display').then(unwrap),
  get: () => api.get('/admin/settings').then(unwrap),
  update: (values, reason) => api.put('/admin/settings', { values, reason }).then(unwrap),
  history: (params) => api.get('/admin/settings/history', { params }).then((res) => ({ changes: res.data.data, meta: res.data.meta })),
  profile: () => api.get('/admin/settings/school-profile').then(unwrap),
  saveProfile: (payload) => api.put('/admin/settings/school-profile', payload).then(unwrap),
  uploadLogo: (blob) => {
    const form = new FormData()
    form.append('photo', blob, 'logo.png')
    return api.put('/admin/settings/school-logo', form).then(unwrap)
  },
  removeLogo: () => api.delete('/admin/settings/school-logo').then(unwrap),
}

export const systemApi = {
  overview: () => api.get('/admin/system-overview').then(unwrap),
  health: () => api.get('/admin/system-overview/health').then(unwrap),
  auditLogs: (params, { signal } = {}) =>
    api.get('/admin/audit-logs', { params, signal }).then((res) => ({ entries: res.data.data, meta: res.data.meta })),
  auditLog: (id) => api.get(`/admin/audit-logs/${id}`).then(unwrap),
  auditOptions: () => api.get('/admin/audit-logs/options').then(unwrap),
}
