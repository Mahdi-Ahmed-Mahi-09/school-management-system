import { lazy } from 'react'
import { BrowserRouter, Route, Routes } from 'react-router-dom'
import { ToastProvider } from './components/ui/Toast'
import { AuthProvider } from './context/AuthContext'
import AppLayout from './layouts/AppLayout'
import { PERMISSIONS } from './lib/roles'
import DashboardPage from './pages/DashboardPage'
import LoginPage from './pages/LoginPage'
import ProfilePage from './pages/ProfilePage'
import { ForbiddenPage, NotFoundPage } from './pages/StatusPages'

// Admin modules are loaded on demand so other roles never download them.
const AcademicYearDetailPage = lazy(() => import('./pages/academic-years/AcademicYearDetailPage'))
const AcademicYearsPage = lazy(() => import('./pages/academic-years/AcademicYearsPage'))
const ClassDetailPage = lazy(() => import('./pages/classes/ClassDetailPage'))
const ClassesPage = lazy(() => import('./pages/classes/ClassesPage'))
const SectionDetailPage = lazy(() => import('./pages/classes/SectionDetailPage'))
const SectionsPage = lazy(() => import('./pages/classes/SectionsPage'))
const BulkEnrollPage = lazy(() => import('./pages/enrollments/BulkEnrollPage'))
const EnrollmentDetailPage = lazy(() => import('./pages/enrollments/EnrollmentDetailPage'))
const EnrollmentsPage = lazy(() => import('./pages/enrollments/EnrollmentsPage'))
const PromotionDetailPage = lazy(() => import('./pages/promotions/PromotionDetailPage'))
const PromotionsPage = lazy(() => import('./pages/promotions/PromotionsPage'))
const PromotionWizardPage = lazy(() => import('./pages/promotions/PromotionWizardPage'))
const BulkAssignPage = lazy(() => import('./pages/teacher-assignments/BulkAssignPage'))
const TeacherAssignmentDetailPage = lazy(() => import('./pages/teacher-assignments/TeacherAssignmentDetailPage'))
const TeacherAssignmentsPage = lazy(() => import('./pages/teacher-assignments/TeacherAssignmentsPage'))
const AttendanceDashboardPage = lazy(() => import('./pages/attendance/AttendanceDashboardPage'))
const AttendanceRecordPage = lazy(() => import('./pages/attendance/AttendanceRecordPage'))
const AttendanceRecordsPage = lazy(() => import('./pages/attendance/AttendanceRecordsPage'))
const AttendanceReportsPage = lazy(() => import('./pages/attendance/AttendanceReportsPage'))
const AttendanceSessionPage = lazy(() => import('./pages/attendance/AttendanceSessionPage'))
const MarkAttendancePage = lazy(() => import('./pages/attendance/MarkAttendancePage'))
const ExamFormPage = lazy(() => import('./pages/examinations/ExamFormPage'))
const ExaminationDetailPage = lazy(() => import('./pages/examinations/ExaminationDetailPage'))
const ExaminationsPage = lazy(() => import('./pages/examinations/ExaminationsPage'))
const ExamTimetablePage = lazy(() => import('./pages/examinations/ExamTimetablePage'))
const ExamTimetablesPage = lazy(() => import('./pages/examinations/ExamTimetablesPage'))
const ScheduleBuilderPage = lazy(() => import('./pages/examinations/ScheduleBuilderPage'))
const ExamResultsPage = lazy(() => import('./pages/results/ExamResultsPage'))
const MarkEntryPage = lazy(() => import('./pages/results/MarkEntryPage'))
const MarkSchemesPage = lazy(() => import('./pages/results/MarkSchemesPage'))
const MarksHomePage = lazy(() => import('./pages/results/MarksHomePage'))
const MarksReviewPage = lazy(() => import('./pages/results/MarksReviewPage'))
const ReportCardPage = lazy(() => import('./pages/results/ReportCardPage'))
const ResultsDashboardPage = lazy(() => import('./pages/results/ResultsDashboardPage'))
const DailyRoutinePage = lazy(() => import('./pages/routines/DailyRoutinePage'))
const FeeCategoriesPage = lazy(() => import('./pages/fees/FeeCategoriesPage'))
const FinanceDashboardPage = lazy(() => import('./pages/finance/FinanceDashboardPage'))
const InvoicesPage = lazy(() => import('./pages/finance/InvoicesPage'))
const GenerateInvoicesPage = lazy(() => import('./pages/finance/GenerateInvoicesPage'))
const InvoiceDetailPage = lazy(() => import('./pages/finance/InvoiceDetailPage'))
const InvoicePrintPage = lazy(() => import('./pages/finance/InvoicePrintPage'))
const CollectPaymentPage = lazy(() => import('./pages/finance/CollectPaymentPage'))
const PaymentsPage = lazy(() => import('./pages/finance/PaymentsPage'))
const PaymentDetailPage = lazy(() => import('./pages/finance/PaymentDetailPage'))
const ReceiptPrintPage = lazy(() => import('./pages/finance/ReceiptPrintPage'))
const StudentLedgerPage = lazy(() => import('./pages/finance/StudentLedgerPage'))
const DuesPage = lazy(() => import('./pages/finance/DuesPage'))
const AccountsPage = lazy(() => import('./pages/finance/AccountsPage'))
const ExpensesPage = lazy(() => import('./pages/finance/ExpensesPage'))
const CashbookPage = lazy(() => import('./pages/finance/CashbookPage'))
const FinanceReportsPage = lazy(() => import('./pages/finance/FinanceReportsPage'))
const FeeStructureDetailPage = lazy(() => import('./pages/fees/FeeStructureDetailPage'))
const FeeStructureFormPage = lazy(() => import('./pages/fees/FeeStructureFormPage'))
const FeeStructurePrintPage = lazy(() => import('./pages/fees/FeeStructurePrintPage'))
const FeeStructuresPage = lazy(() => import('./pages/fees/FeeStructuresPage'))
const MyRoutinePage = lazy(() => import('./pages/routines/MyRoutinePage'))
const RoutineDetailPage = lazy(() => import('./pages/routines/RoutineDetailPage'))
const RoutinePrintPage = lazy(() => import('./pages/routines/RoutinePrintPage'))
const RoutinesPage = lazy(() => import('./pages/routines/RoutinesPage'))
const TeacherSchedulesPage = lazy(() => import('./pages/routines/TeacherSchedulesPage'))
const ClassSubjectsPage = lazy(() => import('./pages/subjects/ClassSubjectsPage'))
const SubjectDetailPage = lazy(() => import('./pages/subjects/SubjectDetailPage'))
const SubjectsPage = lazy(() => import('./pages/subjects/SubjectsPage'))
const UserDetailPage = lazy(() => import('./pages/admin/UserDetailPage'))
const GuardianDashboardPage = lazy(() => import('./pages/guardian/GuardianDashboardPage'))
const MyChildrenPage = lazy(() => import('./pages/guardian/MyChildrenPage'))
const ChildProfilePage = lazy(() => import('./pages/guardian/ChildProfilePage'))
const PortalAttendancePage = lazy(() => import('./pages/portal/PortalAttendancePage'))
const PortalExamsPage = lazy(() => import('./pages/portal/PortalExamsPage'))
const PortalResultsPage = lazy(() => import('./pages/portal/PortalResultsPage'))
const PortalReportCardPage = lazy(() => import('./pages/portal/PortalReportCardPage'))
const PortalRoutinePage = lazy(() => import('./pages/portal/PortalRoutinePage'))
const PortalFeesPage = lazy(() => import('./pages/portal/PortalFeesPage'))
const PortalInvoicePage = lazy(() => import('./pages/portal/PortalInvoicePage'))
const PortalReceiptPage = lazy(() => import('./pages/portal/PortalReceiptPage'))
const GuardianNoticesPage = lazy(() => import('./pages/guardian/GuardianNoticesPage'))
const GuardianPortal = lazy(() => import('./components/guardian/GuardianPortal'))
const GuardianLinksPage = lazy(() => import('./pages/admin/GuardianLinksPage'))
const StudentPortal = lazy(() => import('./components/student/StudentPortal'))
const StudentDashboardPage = lazy(() => import('./pages/student/StudentDashboardPage'))
const StudentMyProfilePage = lazy(() => import('./pages/student/StudentMyProfilePage'))
const StudentAcademicsPage = lazy(() => import('./pages/student/StudentAcademicsPage'))
const StudentNoticesPage = lazy(() => import('./pages/student/StudentNoticesPage'))
const StudentAccountPage = lazy(() => import('./pages/student/StudentAccountPage'))
const TeacherPortal = lazy(() => import('./components/teacher/TeacherPortal'))
const TeacherDashboardPage = lazy(() => import('./pages/teacher/TeacherDashboardPage'))
const TeacherMyProfilePage = lazy(() => import('./pages/teacher/TeacherMyProfilePage'))
const MyAssignmentsPage = lazy(() => import('./pages/teacher/MyAssignmentsPage'))
const TeacherClassesPage = lazy(() => import('./pages/teacher/TeacherClassesPage'))
const TeacherSectionPage = lazy(() => import('./pages/teacher/TeacherSectionPage'))
const TeacherStudentsPage = lazy(() => import('./pages/teacher/TeacherStudentsPage'))
const TeacherStudentPage = lazy(() => import('./pages/teacher/TeacherStudentPage'))
const TeacherMarksPage = lazy(() => import('./pages/teacher/TeacherMarksPage'))
const TeacherResultsPage = lazy(() => import('./pages/teacher/TeacherResultsPage'))
const TeacherSectionResultsPage = lazy(() => import('./pages/teacher/TeacherSectionResultsPage'))
const TeacherNoticesPage = lazy(() => import('./pages/teacher/TeacherNoticesPage'))
const TeacherAccountPage = lazy(() => import('./pages/teacher/TeacherAccountPage'))
const TeacherRoutinePage = lazy(() => import('./pages/teacher/TeacherRoutinePage'))
const NotificationsPage = lazy(() => import('./pages/notifications/NotificationsPage'))
const NotificationDetailPage = lazy(() => import('./pages/notifications/NotificationDetailPage'))
const NoticesPage = lazy(() => import('./pages/notices/NoticesPage'))
const NoticeViewPage = lazy(() => import('./pages/notices/NoticeViewPage'))
const NoticeManagementPage = lazy(() => import('./pages/admin/notices/NoticeManagementPage'))
const NoticeFormPage = lazy(() => import('./pages/admin/notices/NoticeFormPage'))
const NoticeDetailPage = lazy(() => import('./pages/admin/notices/NoticeDetailPage'))
const NoticeCategoriesPage = lazy(() => import('./pages/admin/notices/NoticeCategoriesPage'))
const ReportsPage = lazy(() => import('./pages/admin/reports/ReportsPage'))
const ReportViewerPage = lazy(() => import('./pages/admin/reports/ReportViewerPage'))
const SettingsPage = lazy(() => import('./pages/admin/settings/SettingsPage'))
const SystemOverviewPage = lazy(() => import('./pages/admin/system/SystemOverviewPage'))
const AuditLogsPage = lazy(() => import('./pages/admin/system/AuditLogsPage'))
const UsersPage = lazy(() => import('./pages/admin/UsersPage'))
const StudentFormPage = lazy(() => import('./pages/students/StudentFormPage'))
const StudentProfilePage = lazy(() => import('./pages/students/StudentProfilePage'))
const StudentsPage = lazy(() => import('./pages/students/StudentsPage'))
const TeacherFormPage = lazy(() => import('./pages/teachers/TeacherFormPage'))
const TeacherProfilePage = lazy(() => import('./pages/teachers/TeacherProfilePage'))
const TeachersPage = lazy(() => import('./pages/teachers/TeachersPage'))
import { GuestOnly, RequireAccess, RequireAuth } from './routes/guards'

export default function App() {
  return (
    <BrowserRouter>
      <ToastProvider>
        <AuthProvider>
          <Routes>
            <Route element={<GuestOnly />}>
              <Route path="/login" element={<LoginPage />} />
            </Route>

            <Route element={<RequireAuth />}>
              <Route element={<AppLayout />}>
                <Route index element={<DashboardPage />} />
                <Route element={<RequireAccess permission={PERMISSIONS.PROFILE_READ} />}>
                  <Route path="profile" element={<ProfilePage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.USERS_READ} roles={['admin']} />}>
                  <Route path="users" element={<UsersPage />} />
                  <Route path="users/:id" element={<UserDetailPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.ACADEMIC_YEARS_READ} roles={['admin']} />}>
                  <Route path="academic-years" element={<AcademicYearsPage />} />
                  <Route path="academic-years/:id" element={<AcademicYearDetailPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.CLASSES_READ} roles={['admin']} />}>
                  <Route path="classes" element={<ClassesPage />} />
                  <Route path="classes/:id" element={<ClassDetailPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.SECTIONS_READ} roles={['admin']} />}>
                  <Route path="sections" element={<SectionsPage />} />
                  <Route path="sections/:id" element={<SectionDetailPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.SUBJECTS_READ} roles={['admin']} />}>
                  <Route path="subjects" element={<SubjectsPage />} />
                  <Route path="subjects/:id" element={<SubjectDetailPage />} />
                  <Route path="class-subjects" element={<ClassSubjectsPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.TEACHER_ASSIGNMENTS_READ} roles={['admin']} />}>
                  <Route path="teacher-assignments" element={<TeacherAssignmentsPage />} />
                  <Route path="teacher-assignments/:id" element={<TeacherAssignmentDetailPage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.TEACHER_ASSIGNMENTS_CREATE} />}>
                    <Route path="teacher-assignments/bulk" element={<BulkAssignPage />} />
                  </Route>
                </Route>
                {/* Marks: admins and the teachers of each subject and section (the API enforces it). */}
                <Route element={<RequireAccess permission={PERMISSIONS.MARKS_ENTER} roles={['admin', 'teacher']} />}>
                  <Route path="marks" element={<MarksHomePage />} />
                  <Route path="marks/:scheduleId" element={<MarkEntryPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.RESULTS_READ} roles={['admin']} />}>
                  <Route path="results" element={<ResultsDashboardPage />} />
                  <Route path="results/:examId/results" element={<ExamResultsPage />} />
                  <Route path="results/:examId/students/:studentId" element={<ReportCardPage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.MARKS_CONFIGURE} />}>
                    <Route path="results/:examId/configuration" element={<MarkSchemesPage />} />
                  </Route>
                  <Route element={<RequireAccess permission={PERMISSIONS.MARKS_VERIFY} />}>
                    <Route path="results/:examId/review" element={<MarksReviewPage />} />
                  </Route>
                </Route>
                {/* Examinations: managed by admins; timetables are read-only for teachers of the classes. */}
                <Route element={<RequireAccess permission={PERMISSIONS.EXAMS_READ} roles={['admin']} />}>
                  <Route path="examinations" element={<ExaminationsPage />} />
                  <Route path="examinations/:id" element={<ExaminationDetailPage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.EXAMS_CREATE} />}>
                    <Route path="examinations/new" element={<ExamFormPage />} />
                  </Route>
                  <Route element={<RequireAccess permission={PERMISSIONS.EXAMS_UPDATE} />}>
                    <Route path="examinations/:id/edit" element={<ExamFormPage />} />
                    <Route path="examinations/:id/schedule" element={<ScheduleBuilderPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.EXAM_TIMETABLES_READ} roles={['admin', 'teacher']} />}>
                  <Route path="exam-timetables" element={<ExamTimetablesPage />} />
                  <Route path="examinations/:id/timetable" element={<ExamTimetablePage />} />
                </Route>
                {/* Attendance: admins and teachers (the API limits teachers to their sections). */}
                <Route element={<RequireAccess permission={PERMISSIONS.ATTENDANCE_READ} roles={['admin', 'teacher']} />}>
                  <Route path="attendance" element={<AttendanceDashboardPage />} />
                  <Route path="attendance/session" element={<AttendanceSessionPage />} />
                  <Route path="attendance/records" element={<AttendanceRecordsPage />} />
                  <Route path="attendance/records/:id" element={<AttendanceRecordPage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.ATTENDANCE_MARK} />}>
                    <Route path="attendance/mark" element={<MarkAttendancePage />} />
                  </Route>
                  <Route element={<RequireAccess permission={PERMISSIONS.ATTENDANCE_REPORTS} roles={['admin']} />}>
                    <Route path="attendance/reports" element={<AttendanceReportsPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.ENROLLMENTS_READ} roles={['admin']} />}>
                  <Route path="enrollments" element={<EnrollmentsPage />} />
                  <Route path="enrollments/:id" element={<EnrollmentDetailPage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.ENROLLMENTS_CREATE} />}>
                    <Route path="enrollments/bulk" element={<BulkEnrollPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.PROMOTIONS_READ} roles={['admin']} />}>
                  <Route path="promotions" element={<PromotionsPage />} />
                  <Route path="promotions/:id" element={<PromotionDetailPage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.PROMOTIONS_EXECUTE} />}>
                    <Route path="promotions/new" element={<PromotionWizardPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.STUDENTS_READ} roles={['admin']} />}>
                  <Route path="students" element={<StudentsPage />} />
                  <Route path="students/:id" element={<StudentProfilePage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.STUDENTS_CREATE} />}>
                    <Route path="students/new" element={<StudentFormPage />} />
                  </Route>
                  <Route element={<RequireAccess permission={PERMISSIONS.STUDENTS_UPDATE} />}>
                    <Route path="students/:id/edit" element={<StudentFormPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.TEACHERS_READ} roles={['admin']} />}>
                  <Route path="teachers" element={<TeachersPage />} />
                  <Route path="teachers/:id" element={<TeacherProfilePage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.TEACHERS_CREATE} />}>
                    <Route path="teachers/new" element={<TeacherFormPage />} />
                  </Route>
                  <Route element={<RequireAccess permission={PERMISSIONS.TEACHERS_UPDATE} />}>
                    <Route path="teachers/:id/edit" element={<TeacherFormPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.FEES_READ} roles={['admin']} />}>
                  <Route path="fees" element={<FeeStructuresPage />} />
                  <Route path="fees/categories" element={<FeeCategoriesPage />} />
                  <Route path="fees/structures/:id" element={<FeeStructureDetailPage />} />
                  <Route path="fees/structures/:id/print" element={<FeeStructurePrintPage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.FEES_MANAGE} />}>
                    <Route path="fees/structures/new" element={<FeeStructureFormPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.FINANCE_READ} roles={['admin']} />}>
                  <Route path="finance" element={<FinanceDashboardPage />} />
                  <Route path="finance/invoices" element={<InvoicesPage />} />
                  <Route path="finance/invoices/:id" element={<InvoiceDetailPage />} />
                  <Route path="finance/invoices/:id/print" element={<InvoicePrintPage />} />
                  <Route path="finance/payments" element={<PaymentsPage />} />
                  <Route path="finance/payments/:id" element={<PaymentDetailPage />} />
                  <Route path="finance/payments/:id/receipt" element={<ReceiptPrintPage />} />
                  <Route path="finance/ledger" element={<StudentLedgerPage />} />
                  <Route path="finance/ledger/:id" element={<StudentLedgerPage />} />
                  <Route path="finance/dues" element={<DuesPage />} />
                  <Route path="finance/accounts" element={<AccountsPage />} />
                  <Route path="finance/expenses" element={<ExpensesPage />} />
                  <Route path="finance/cashbook" element={<CashbookPage />} />
                  <Route path="finance/reports" element={<FinanceReportsPage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.FINANCE_INVOICE} />}>
                    <Route path="finance/invoices/generate" element={<GenerateInvoicesPage />} />
                  </Route>
                  <Route element={<RequireAccess permission={PERMISSIONS.FINANCE_COLLECT} />}>
                    <Route path="finance/collect" element={<CollectPaymentPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.ROUTINES_READ} roles={['admin']} />}>
                  <Route path="routines" element={<RoutinesPage />} />
                  <Route path="routines/teachers" element={<TeacherSchedulesPage />} />
                  <Route path="routines/daily" element={<DailyRoutinePage />} />
                  <Route path="routines/:id" element={<RoutineDetailPage />} />
                  <Route path="routines/:id/print" element={<RoutinePrintPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.ROUTINES_VIEW_OWN} roles={['teacher']} />}>
                  <Route path="my-routine" element={<MyRoutinePage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.GUARDIAN_PORTAL} roles={['guardian']} />}>
                  <Route path="guardian" element={<GuardianPortal />}>
                    <Route index element={<GuardianDashboardPage />} />
                    <Route path="children" element={<MyChildrenPage />} />
                    <Route path="child" element={<ChildProfilePage />} />
                    <Route path="attendance" element={<PortalAttendancePage />} />
                    <Route path="exams" element={<PortalExamsPage />} />
                    <Route path="results" element={<PortalResultsPage />} />
                    <Route path="results/:resultId" element={<PortalReportCardPage />} />
                    <Route path="report-card/:examId" element={<PortalReportCardPage />} />
                    <Route path="routine" element={<PortalRoutinePage />} />
                    <Route path="fees" element={<PortalFeesPage />} />
                    <Route path="invoices/:invoiceId" element={<PortalInvoicePage />} />
                    <Route path="receipts/:receiptId" element={<PortalReceiptPage />} />
                    <Route path="notices" element={<GuardianNoticesPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.STUDENT_PORTAL} roles={['student']} />}>
                  <Route path="student" element={<StudentPortal />}>
                    <Route index element={<StudentDashboardPage />} />
                    <Route path="profile" element={<StudentMyProfilePage />} />
                    <Route path="academics" element={<StudentAcademicsPage />} />
                    <Route path="attendance" element={<PortalAttendancePage />} />
                    <Route path="exams" element={<PortalExamsPage />} />
                    <Route path="results" element={<PortalResultsPage />} />
                    <Route path="results/:resultId" element={<PortalReportCardPage />} />
                    <Route path="routine" element={<PortalRoutinePage />} />
                    <Route path="fees" element={<PortalFeesPage />} />
                    <Route path="invoices/:invoiceId" element={<PortalInvoicePage />} />
                    <Route path="receipts/:receiptId" element={<PortalReceiptPage />} />
                    <Route path="notices" element={<StudentNoticesPage />} />
                    <Route path="account" element={<StudentAccountPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.TEACHER_PORTAL} roles={['teacher']} />}>
                  <Route path="teacher" element={<TeacherPortal />}>
                    <Route index element={<TeacherDashboardPage />} />
                    <Route path="profile" element={<TeacherMyProfilePage />} />
                    <Route path="assignments" element={<MyAssignmentsPage />} />
                    <Route path="classes" element={<TeacherClassesPage />} />
                    <Route path="classes/:classId/sections/:sectionId" element={<TeacherSectionPage />} />
                    <Route path="students" element={<TeacherStudentsPage />} />
                    <Route path="students/:studentId" element={<TeacherStudentPage />} />
                    <Route path="routine" element={<TeacherRoutinePage />} />
                    <Route path="marks" element={<TeacherMarksPage />} />
                    <Route path="results" element={<TeacherResultsPage />} />
                    <Route path="results/:examId/:sectionId" element={<TeacherSectionResultsPage />} />
                    <Route path="notices" element={<TeacherNoticesPage />} />
                    <Route path="account" element={<TeacherAccountPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.NOTIFICATIONS_OWN} />}>
                  <Route path="notifications" element={<NotificationsPage />} />
                  <Route path="notifications/:id" element={<NotificationDetailPage />} />
                  <Route path="notices" element={<NoticesPage />} />
                  <Route path="notices/:id" element={<NoticeViewPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.NOTICES_READ} roles={['admin']} />}>
                  <Route path="admin/notices" element={<NoticeManagementPage />} />
                  <Route path="admin/notices/:id" element={<NoticeDetailPage />} />
                  <Route path="admin/notice-categories" element={<NoticeCategoriesPage />} />
                  <Route element={<RequireAccess permission={PERMISSIONS.NOTICES_MANAGE} />}>
                    <Route path="admin/notices/new" element={<NoticeFormPage />} />
                    <Route path="admin/notices/:id/edit" element={<NoticeFormPage />} />
                  </Route>
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.REPORTS_READ} roles={['admin']} />}>
                  <Route path="admin/reports" element={<ReportsPage />} />
                  <Route path="admin/reports/:key" element={<ReportViewerPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.SETTINGS_READ} roles={['admin']} />}>
                  <Route path="admin/settings" element={<SettingsPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.SYSTEM_READ} roles={['admin']} />}>
                  <Route path="admin/system" element={<SystemOverviewPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.AUDIT_READ} roles={['admin']} />}>
                  <Route path="admin/audit-logs" element={<AuditLogsPage />} />
                </Route>
                <Route element={<RequireAccess permission={PERMISSIONS.GUARDIAN_LINKS_READ} roles={['admin']} />}>
                  <Route path="guardian-links" element={<GuardianLinksPage />} />
                </Route>
                <Route path="forbidden" element={<ForbiddenPage />} />
                <Route path="*" element={<NotFoundPage />} />
              </Route>
            </Route>
          </Routes>
        </AuthProvider>
      </ToastProvider>
    </BrowserRouter>
  )
}
