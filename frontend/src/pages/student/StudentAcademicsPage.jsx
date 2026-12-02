import { useEffect, useState } from 'react'
import { GraduationCap, History } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { studentApi } from '../../api/services'
import { EnrollmentStatusBadge } from '../../components/enrollments/EnrollmentBadges'
import { Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { formatDate } from '../../lib/utils'

/** Current enrollment and every past year, as recorded by Feature 08 (read-only). */
export default function StudentAcademicsPage() {
  const [state, setState] = useState({ loading: true, error: null, a: null })
  useEffect(() => {
    studentApi.academics().then((a) => setState({ loading: false, error: null, a })).catch((err) => setState({ loading: false, error: getErrorMessage(err), a: null }))
  }, [])
  if (state.error) return <Card><ErrorState title="Couldn't load your academic record" message={state.error} /></Card>
  if (state.loading) return <Skeleton className="h-80" />
  const a = state.a
  const c = a.current
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Academics" description="Your enrollment this year and in past years. Contact the school office if anything is incorrect." />
      <Card data-testid="current-enrollment">
        <CardHeader title="Current enrollment" description={c ? `${c.academic_year.name}${c.is_current_year ? ' · current academic year' : ' · latest enrollment'}` : undefined} />
        {!c ? <EmptyState icon={GraduationCap} title="You aren't enrolled in a class yet" className="py-8" /> : (
          <dl className="grid grid-cols-2 gap-px bg-slate-100 sm:grid-cols-3 lg:grid-cols-6">
            {[['Academic year', c.academic_year.name], ['Class', c.class.name], ['Section', c.section.name], ['Roll number', c.roll_number],
              ['Enrolled on', formatDate(c.enrollment_date)], ['Status', <EnrollmentStatusBadge key="s" status={c.status} />]].map(([k, v]) => (
              <div key={k} className="bg-white px-5 py-3"><dt className="text-xs text-slate-500">{k}</dt><dd className="mt-0.5 text-sm font-semibold text-slate-900">{v}</dd></div>
            ))}
          </dl>
        )}
        <p className="border-t border-slate-100 px-5 py-3 text-xs text-slate-500 sm:px-6">Admitted to the school on {formatDate(a.admission_date)} · Student ID {a.student.admission_number}</p>
      </Card>
      <Card>
        <CardHeader title="Academic history" description="Every academic year you were enrolled in, newest first." />
        {a.history.length === 0 ? <EmptyState icon={History} title="No enrollment history yet" className="py-8" /> : (
          <div className="relative overflow-x-auto">
            <table className="min-w-full text-sm" data-testid="enrollment-history">
              <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
                <tr><th className="px-4 py-2.5 sm:pl-6">Academic year</th><th className="px-4 py-2.5">Class</th><th className="px-4 py-2.5">Section</th><th className="px-4 py-2.5 text-right">Roll</th><th className="px-4 py-2.5">Enrolled on</th><th className="px-4 py-2.5 sm:pr-6">Status</th></tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {a.history.map((e) => (
                  <tr key={e.id} data-testid="history-row">
                    <td className="px-4 py-2.5 font-medium whitespace-nowrap text-slate-900 sm:pl-6">{e.academic_year.name}{e.is_current_year && <span className="ml-2 text-xs font-normal text-brand-700">Current</span>}</td>
                    <td className="px-4 py-2.5 whitespace-nowrap">{e.class.name}</td>
                    <td className="px-4 py-2.5 whitespace-nowrap">{e.section.name}</td>
                    <td className="px-4 py-2.5 text-right tabular-nums">{e.roll_number}</td>
                    <td className="px-4 py-2.5 whitespace-nowrap text-slate-600">{formatDate(e.enrollment_date)}</td>
                    <td className="px-4 py-2.5 sm:pr-6"><EnrollmentStatusBadge status={e.status} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  )
}
