import { createContext, useContext } from 'react'
import { guardianApi, studentApi } from '../../api/services'

/**
 * The read-only record pages (attendance, examinations, results, routine,
 * fees) are shared by the guardian portal (Feature 16) and the student
 * portal (Feature 17). Each portal provides:
 *
 * - `base`: the portal's route prefix (`/guardian` or `/student`)
 * - `audience`: `'guardian'` or `'student'`, for wording only
 * - `api`: the portal's record calls, already bound to the student
 *
 * The server authorises every call (the guardian's active link, or the
 * student's own linked record); this context only decides where to send it.
 */
const PortalContext = createContext(null)

export const PortalProvider = PortalContext.Provider

export function usePortal() {
  const value = useContext(PortalContext)
  if (!value) throw new Error('usePortal must be used inside a portal layout')
  return value
}

/** The guardian portal's calls for one linked child. */
export function guardianPortal(childId) {
  return {
    base: '/guardian',
    audience: 'guardian',
    api: {
      attendanceSummary: (params) => guardianApi.attendanceSummary(childId, params),
      attendance: (params, opts) => guardianApi.attendance(childId, params, opts),
      examinations: (params) => guardianApi.examinations(childId, params),
      timetable: (examId) => guardianApi.timetable(childId, examId),
      results: (params) => guardianApi.results(childId, params),
      result: (resultId) => guardianApi.result(childId, resultId),
      reportCardForExam: (examId) => guardianApi.reportCard(childId, examId),
      routine: (params) => guardianApi.routine(childId, params),
      feeSummary: () => guardianApi.feeSummary(childId),
      invoices: (params) => guardianApi.invoices(childId, params),
      invoice: (invoiceId) => guardianApi.invoice(childId, invoiceId),
      payments: (params) => guardianApi.payments(childId, params),
      receipt: (receipt) => guardianApi.receipt(childId, receipt),
      ledger: (params) => guardianApi.ledger(childId, params),
    },
  }
}

/** The student portal's calls: always the signed-in student's own records. */
export const studentPortal = {
  base: '/student',
  audience: 'student',
  api: {
    attendanceSummary: studentApi.attendanceSummary,
    attendance: studentApi.attendance,
    examinations: studentApi.examinations,
    timetable: studentApi.timetable,
    results: studentApi.results,
    // The report card endpoint adds the student's details to the result.
    result: studentApi.reportCard,
    reportCardForExam: null,
    routine: studentApi.routine,
    feeSummary: studentApi.feeSummary,
    invoices: studentApi.invoices,
    invoice: studentApi.invoice,
    payments: studentApi.payments,
    receipt: studentApi.receipt,
    ledger: studentApi.ledger,
  },
}
