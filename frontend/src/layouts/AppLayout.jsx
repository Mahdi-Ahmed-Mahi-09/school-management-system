import { Fragment, Suspense, useEffect, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { Gauge, ScrollText, SlidersHorizontal, Bell, Megaphone, BellRing, HeartHandshake, Settings, AlarmClock, BookOpenText, BookText, FileText, HandCoins, Landmark, LineChart, PieChart, Receipt, Wallet, Award, BarChart3, CalendarDays, Clock3, ReceiptText, Table2, Tags, UsersRound, NotebookPen, CalendarClock, FilePenLine, BookOpen, BookUser, CalendarCheck2, CalendarRange, ClipboardCheck, ClipboardList, History, Sparkles, ChevronsUpDown, ListChecks, GraduationCap, LayoutGrid, Rows3, KeyRound, Presentation, LayoutDashboard, LogOut, Menu as MenuIcon, UserRound, Users, X } from 'lucide-react'
import { Wordmark } from '../components/brand/Logo'
import { NotificationBell } from '../components/notices/NotificationBell'
import { Alert, Avatar } from '../components/ui/Display'
import { Menu } from '../components/ui/Menu'
import { Spinner } from '../components/ui/Spinner'
import { useToast } from '../components/ui/Toast'
import { useAuth } from '../hooks/useAuth'
import { settingsApi } from '../api/services'
import { applyDisplaySettings, onDisplayChange } from '../lib/display'
import { PERMISSIONS, ROLE_META } from '../lib/roles'
import { cn } from '../lib/utils'

const NAV_SECTIONS = [
  {
    label: 'Overview',
    items: [
      { to: '/', label: 'Dashboard', icon: LayoutDashboard, end: true, roles: ['admin'] },
      { to: '/teacher', label: 'Dashboard', icon: LayoutDashboard, end: true, roles: ['teacher'], permission: PERMISSIONS.TEACHER_PORTAL },
      { to: '/guardian', label: 'Home', icon: LayoutDashboard, end: true, roles: ['guardian'] },
      { to: '/student', label: 'Dashboard', icon: LayoutDashboard, end: true, roles: ['student'], permission: PERMISSIONS.STUDENT_PORTAL },
      { to: '/profile', label: 'My profile', icon: UserRound, permission: PERMISSIONS.PROFILE_READ, roles: ['admin', 'guardian'] },
      { to: '/teacher/profile', label: 'My profile', icon: UserRound, permission: PERMISSIONS.TEACHER_PORTAL, roles: ['teacher'] },
      { to: '/student/profile', label: 'My profile', icon: UserRound, permission: PERMISSIONS.STUDENT_PORTAL, roles: ['student'] },
      { to: '/notifications', label: 'Notifications', icon: Bell, permission: PERMISSIONS.NOTIFICATIONS_OWN },
    ],
  },
  {
    label: 'Teaching',
    items: [
      { to: '/teacher/assignments', label: 'My assignments', icon: BookUser, permission: PERMISSIONS.TEACHER_PORTAL, roles: ['teacher'] },
      { to: '/teacher/classes', label: 'My classes', icon: LayoutGrid, permission: PERMISSIONS.TEACHER_PORTAL, roles: ['teacher'] },
      { to: '/teacher/students', label: 'My students', icon: GraduationCap, permission: PERMISSIONS.TEACHER_PORTAL, roles: ['teacher'] },
      { to: '/teacher/routine', label: 'Class routine', icon: CalendarDays, permission: PERMISSIONS.TEACHER_PORTAL, roles: ['teacher'] },
    ],
  },
  {
    label: 'School',
    items: [
      { to: '/academic-years', label: 'Academic years', icon: CalendarRange, permission: PERMISSIONS.ACADEMIC_YEARS_READ },
      { to: '/classes', label: 'Classes', icon: LayoutGrid, permission: PERMISSIONS.CLASSES_READ },
      { to: '/sections', label: 'Sections', icon: Rows3, permission: PERMISSIONS.SECTIONS_READ },
      { to: '/subjects', label: 'Subjects', icon: BookOpen, permission: PERMISSIONS.SUBJECTS_READ },
      { to: '/class-subjects', label: 'Class subjects', icon: ListChecks, permission: PERMISSIONS.SUBJECTS_READ },
      { to: '/students', label: 'Students', icon: GraduationCap, permission: PERMISSIONS.STUDENTS_READ },
      { to: '/enrollments', label: 'Enrollments', icon: ClipboardList, permission: PERMISSIONS.ENROLLMENTS_READ },
      { to: '/promotions', label: 'Promotions', icon: Sparkles, permission: PERMISSIONS.PROMOTIONS_READ },
      { to: '/teachers', label: 'Teachers', icon: Presentation, permission: PERMISSIONS.TEACHERS_READ },
      { to: '/teacher-assignments', label: 'Teacher assignments', icon: BookUser, permission: PERMISSIONS.TEACHER_ASSIGNMENTS_READ },
    ],
  },
  {
    label: 'Attendance',
    items: [
      { to: '/attendance', label: 'Attendance', icon: CalendarCheck2, permission: PERMISSIONS.ATTENDANCE_READ, end: true },
      { to: '/attendance/mark', label: 'Take attendance', icon: ClipboardCheck, permission: PERMISSIONS.ATTENDANCE_MARK },
      { to: '/attendance/records', label: 'Attendance records', icon: History, permission: PERMISSIONS.ATTENDANCE_READ },
      { to: '/attendance/reports', label: 'Attendance reports', icon: BarChart3, permission: PERMISSIONS.ATTENDANCE_REPORTS },
    ],
  },
  {
    label: 'Timetables',
    items: [
      { to: '/routines', label: 'Class routines', icon: Table2, permission: PERMISSIONS.ROUTINES_READ, end: true },
      { to: '/routines/teachers', label: 'Teacher schedules', icon: UsersRound, permission: PERMISSIONS.ROUTINES_READ },
      { to: '/routines/daily', label: 'Daily routine', icon: Clock3, permission: PERMISSIONS.ROUTINES_READ },
    ],
  },
  {
    label: 'Examinations',
    items: [
      { to: '/examinations', label: 'Examinations', icon: FilePenLine, permission: PERMISSIONS.EXAMS_READ },
      { to: '/exam-timetables', label: 'Exam timetables', icon: CalendarClock, permission: PERMISSIONS.EXAM_TIMETABLES_READ },
      { to: '/marks', label: 'Marks entry', icon: NotebookPen, permission: PERMISSIONS.MARKS_ENTER },
      { to: '/results', label: 'Marks & results', icon: Award, permission: PERMISSIONS.RESULTS_READ, end: true },
      { to: '/teacher/marks', label: 'Marks submissions', icon: ListChecks, permission: PERMISSIONS.TEACHER_PORTAL, roles: ['teacher'] },
      { to: '/teacher/results', label: 'Results', icon: Award, permission: PERMISSIONS.TEACHER_PORTAL, roles: ['teacher'] },
    ],
  },
  {
    label: 'Fees',
    items: [
      { to: '/fees', label: 'Fee structures', icon: ReceiptText, permission: PERMISSIONS.FEES_READ, end: true },
      { to: '/fees/categories', label: 'Fee categories', icon: Tags, permission: PERMISSIONS.FEES_READ },
    ],
  },
  {
    label: 'Finance',
    items: [
      { to: '/finance', label: 'Finance overview', icon: PieChart, permission: PERMISSIONS.FINANCE_READ, end: true },
      { to: '/finance/collect', label: 'Collect payment', icon: HandCoins, permission: PERMISSIONS.FINANCE_COLLECT },
      { to: '/finance/invoices', label: 'Invoices', icon: FileText, permission: PERMISSIONS.FINANCE_READ },
      { to: '/finance/payments', label: 'Payments', icon: Wallet, permission: PERMISSIONS.FINANCE_READ },
      { to: '/finance/dues', label: 'Dues', icon: AlarmClock, permission: PERMISSIONS.FINANCE_READ },
      { to: '/finance/ledger', label: 'Student ledger', icon: BookText, permission: PERMISSIONS.FINANCE_READ },
      { to: '/finance/expenses', label: 'Expenses', icon: Receipt, permission: PERMISSIONS.FINANCE_READ },
      { to: '/finance/accounts', label: 'Accounts', icon: Landmark, permission: PERMISSIONS.FINANCE_READ },
      { to: '/finance/cashbook', label: 'Cashbook', icon: BookOpenText, permission: PERMISSIONS.FINANCE_READ },
      { to: '/finance/reports', label: 'Financial reports', icon: LineChart, permission: PERMISSIONS.FINANCE_READ },
    ],
  },
  {
    label: 'My children',
    items: [
      { to: '/guardian/children', label: 'My children', icon: UsersRound, permission: PERMISSIONS.GUARDIAN_PORTAL, roles: ['guardian'] },
      { to: '/guardian/attendance', label: 'Attendance', icon: CalendarCheck2, permission: PERMISSIONS.GUARDIAN_PORTAL, roles: ['guardian'] },
      { to: '/guardian/exams', label: 'Examination schedule', icon: CalendarClock, permission: PERMISSIONS.GUARDIAN_PORTAL, roles: ['guardian'] },
      { to: '/guardian/results', label: 'Results', icon: Award, permission: PERMISSIONS.GUARDIAN_PORTAL, roles: ['guardian'] },
      { to: '/guardian/routine', label: 'Class routine', icon: Table2, permission: PERMISSIONS.GUARDIAN_PORTAL, roles: ['guardian'] },
      { to: '/guardian/fees', label: 'Fees & payments', icon: Wallet, permission: PERMISSIONS.GUARDIAN_PORTAL, roles: ['guardian'] },
      { to: '/guardian/notices', label: 'Notices', icon: BellRing, permission: PERMISSIONS.GUARDIAN_PORTAL, roles: ['guardian'] },
    ],
  },
  {
    label: 'My school',
    items: [
      { to: '/student/academics', label: 'Academics', icon: GraduationCap, permission: PERMISSIONS.STUDENT_PORTAL, roles: ['student'] },
      { to: '/student/attendance', label: 'Attendance', icon: CalendarCheck2, permission: PERMISSIONS.STUDENT_PORTAL, roles: ['student'] },
      { to: '/student/exams', label: 'Examination schedule', icon: CalendarClock, permission: PERMISSIONS.STUDENT_PORTAL, roles: ['student'] },
      { to: '/student/results', label: 'Results', icon: Award, permission: PERMISSIONS.STUDENT_PORTAL, roles: ['student'] },
      { to: '/student/routine', label: 'Class routine', icon: Table2, permission: PERMISSIONS.STUDENT_PORTAL, roles: ['student'] },
      { to: '/student/fees', label: 'Fees & payments', icon: Wallet, permission: PERMISSIONS.STUDENT_PORTAL, roles: ['student'] },
      { to: '/student/notices', label: 'Notices', icon: BellRing, permission: PERMISSIONS.STUDENT_PORTAL, roles: ['student'] },
      { to: '/student/account', label: 'Account settings', icon: Settings, permission: PERMISSIONS.STUDENT_PORTAL, roles: ['student'] },
    ],
  },
  {
    label: 'Workspace',
    items: [
      { to: '/teacher/notices', label: 'Notices', icon: BellRing, permission: PERMISSIONS.TEACHER_PORTAL, roles: ['teacher'] },
      { to: '/teacher/account', label: 'Account settings', icon: Settings, permission: PERMISSIONS.TEACHER_PORTAL, roles: ['teacher'] },
    ],
  },
  {
    label: 'Communication',
    items: [
      { to: '/admin/notices', label: 'Notice management', icon: Megaphone, permission: PERMISSIONS.NOTICES_READ, roles: ['admin'] },
      { to: '/admin/notice-categories', label: 'Notice categories', icon: Tags, permission: PERMISSIONS.NOTICES_MANAGE, roles: ['admin'] },
      { to: '/notices', label: 'Notice board', icon: BellRing, permission: PERMISSIONS.NOTIFICATIONS_OWN, roles: ['admin'] },
    ],
  },
  {
    label: 'Reports & system',
    items: [
      { to: '/admin/reports', label: 'Reports', icon: BarChart3, permission: PERMISSIONS.REPORTS_READ, roles: ['admin'] },
      { to: '/admin/system', label: 'System overview', icon: Gauge, permission: PERMISSIONS.SYSTEM_READ, roles: ['admin'] },
      { to: '/admin/audit-logs', label: 'Audit log', icon: ScrollText, permission: PERMISSIONS.AUDIT_READ, roles: ['admin'] },
      { to: '/admin/settings', label: 'Settings', icon: SlidersHorizontal, permission: PERMISSIONS.SETTINGS_READ, roles: ['admin'] },
    ],
  },
  {
    label: 'Administration',
    items: [
      { to: '/users', label: 'Users', icon: Users, permission: PERMISSIONS.USERS_READ },
      { to: '/guardian-links', label: 'Guardian links', icon: HeartHandshake, permission: PERMISSIONS.GUARDIAN_LINKS_READ, roles: ['admin'] },
    ],
  },
]

function Navigation({ onNavigate }) {
  const { can, user } = useAuth()
  return (
    <nav className="flex-1 space-y-6 overflow-y-auto px-3 py-5" aria-label="Main">
      {NAV_SECTIONS.map((section) => {
        const items = section.items.filter((i) => (!i.permission || can(i.permission)) && (!i.roles || i.roles.includes(user?.role)))
        if (!items.length) return null
        return (
          <div key={section.label}>
            <p className="px-3 pb-2 text-[11px] font-semibold tracking-wider text-slate-400 uppercase">{section.label}</p>
            <ul className="space-y-0.5">
              {items.map(({ to, label, icon: Icon, end }) => (
                <li key={to}>
                  <NavLink
                    to={to}
                    end={end}
                    onClick={onNavigate}
                    className={({ isActive }) =>
                      cn(
                        'group flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors',
                        isActive ? 'bg-brand-50 text-brand-700' : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
                      )
                    }
                  >
                    {({ isActive }) => (
                      <>
                        <Icon
                          className={cn('size-[18px]', isActive ? 'text-brand-600' : 'text-slate-400 group-hover:text-slate-500')}
                          aria-hidden="true"
                        />
                        {label}
                      </>
                    )}
                  </NavLink>
                </li>
              ))}
            </ul>
          </div>
        )
      })}
    </nav>
  )
}

function UserMenu() {
  const { user, logout, can } = useAuth()
  const student = can(PERMISSIONS.STUDENT_PORTAL)
  const teacher = can(PERMISSIONS.TEACHER_PORTAL)
  const navigate = useNavigate()
  const toast = useToast()

  const signOut = async () => {
    try {
      await logout()
    } catch {
      // The session is cleared locally regardless.
    }
    toast.success('Signed out', 'See you next time.')
    navigate('/login', { replace: true })
  }

  return (
    <Menu
      align="start"
      label="Account menu"
      trigger={(props) => (
        <button
          {...props}
          type="button"
          className="flex w-full items-center gap-3 rounded-xl p-2 text-left transition-colors hover:bg-slate-100 focus-visible:ring-2 focus-visible:ring-brand-500/40"
        >
          <Avatar user={user} size="sm" />
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm font-medium text-slate-900">{user.full_name}</span>
            <span className="block truncate text-xs text-slate-500">{ROLE_META[user.role]?.label}</span>
          </span>
          <ChevronsUpDown className="size-4 text-slate-400" aria-hidden="true" />
        </button>
      )}
      items={[
        { label: 'My profile', icon: UserRound, onSelect: () => navigate(student ? '/student/profile' : teacher ? '/teacher/profile' : '/profile') },
        { label: 'Change password', icon: KeyRound, onSelect: () => navigate(student ? '/student/account' : teacher ? '/teacher/account' : '/profile?tab=security') },
        { separator: true },
        { label: 'Sign out', icon: LogOut, danger: true, onSelect: signOut },
      ]}
    />
  )
}

function SidebarContent({ onNavigate }) {
  return (
    <div className="flex h-full flex-col">
      <div className="flex h-16 items-center justify-between gap-2 px-5">
        <Link to="/" onClick={onNavigate} className="rounded-lg focus-visible:ring-2 focus-visible:ring-brand-500/40">
          <Wordmark />
        </Link>
        {!onNavigate && <NotificationBell />}
      </div>
      <Navigation onNavigate={onNavigate} />
      <div className="border-t border-slate-200/80 p-3">
        <UserMenu />
      </div>
    </div>
  )
}

export default function AppLayout() {
  const { user } = useAuth()
  const [mobileOpen, setMobileOpen] = useState(false)
  const location = useLocation()

  useEffect(() => {
    setMobileOpen(false)
    window.scrollTo(0, 0)
  }, [location.pathname])

  useEffect(() => {
    if (!mobileOpen) return
    const onKey = (e) => e.key === 'Escape' && setMobileOpen(false)
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [mobileOpen])

  const onSecurityTab = location.pathname === '/profile' && location.search.includes('tab=security')

  // Display settings (date/time/currency format, bell badge…) load once after
  // sign-in; pages render with them. A change made in Settings re-renders the page.
  const [display, setDisplay] = useState({ ready: false, version: 0 })
  useEffect(() => {
    const off = onDisplayChange(() => setDisplay((d) => ({ ready: true, version: d.version + 1 })))
    settingsApi.display().then(applyDisplaySettings).catch(() => applyDisplaySettings(null))
    return off
  }, [user.id])

  return (
    <div className="min-h-svh">
      <aside className="fixed inset-y-0 left-0 z-30 hidden w-64 border-r border-slate-200/80 bg-white lg:block print:!hidden">
        <SidebarContent />
      </aside>

      {mobileOpen && (
        <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal="true" aria-label="Navigation">
          <div className="absolute inset-0 bg-slate-900/40 animate-fade-in" onClick={() => setMobileOpen(false)} aria-hidden="true" />
          <aside className="relative h-full w-72 max-w-[85vw] bg-white shadow-overlay animate-slide-in-left">
            <button
              type="button"
              onClick={() => setMobileOpen(false)}
              className="absolute top-4 right-3 flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              aria-label="Close navigation"
            >
              <X className="size-4" />
            </button>
            <SidebarContent onNavigate={() => setMobileOpen(false)} />
          </aside>
        </div>
      )}

      <div className="lg:pl-64 print:!pl-0">
        <header className="sticky top-0 z-20 flex h-14 items-center justify-between gap-3 border-b border-slate-200/80 bg-white/85 px-4 backdrop-blur lg:hidden print:hidden">
          <button
            type="button"
            onClick={() => setMobileOpen(true)}
            className="-ml-1 flex size-9 items-center justify-center rounded-lg text-slate-600 hover:bg-slate-100"
            aria-label="Open navigation"
          >
            <MenuIcon className="size-5" />
          </button>
          <Wordmark />
          <div className="flex items-center gap-1">
          <NotificationBell align="end" />
          <Link to={user.role === 'student' ? '/student/profile' : user.role === 'teacher' ? '/teacher/profile' : '/profile'} aria-label="My profile">
            <Avatar user={user} size="sm" />
          </Link>
          </div>
        </header>

        <main className="mx-auto w-full max-w-7xl px-4 py-6 sm:px-6 sm:py-8 lg:px-10 lg:py-10 print:max-w-none print:p-0">
          {user.must_change_password && !onSecurityTab && (
            <Alert
              tone="warning"
              icon={KeyRound}
              title="Please set a new password"
              className="mb-6"
              action={
                <Link to="/profile?tab=security" className="shrink-0 text-sm font-semibold text-amber-900 underline-offset-4 hover:underline">
                  Change now
                </Link>
              }
            >
              An administrator set a temporary password for your account. Choose your own to keep your account secure.
            </Alert>
          )}
          <Suspense
            fallback={
              <div className="flex min-h-[50vh] items-center justify-center" role="status" aria-label="Loading page">
                <Spinner className="size-5 text-brand-600" />
              </div>
            }
          >
            {display.ready ? (
              <Fragment key={display.version}>
                <Outlet />
              </Fragment>
            ) : (
              <div className="flex min-h-[50vh] items-center justify-center" role="status" aria-label="Loading page">
                <Spinner className="size-5 text-brand-600" />
              </div>
            )}
          </Suspense>
        </main>
      </div>
    </div>
  )
}
