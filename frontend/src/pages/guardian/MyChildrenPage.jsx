import { Link } from 'react-router-dom'
import { ArrowRight } from 'lucide-react'
import { EnrollmentStatusBadge } from '../../components/enrollments/EnrollmentBadges'
import { ChildAvatar, useGuardian } from '../../components/guardian/GuardianPortal'
import { Card, PageHeader } from '../../components/ui/Display'
import { RELATIONSHIP_LABEL } from '../../lib/guardian'

/** Every child linked to the guardian's account. */
export default function MyChildrenPage() {
  const { children, child, select } = useGuardian()
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="My children" description="Students the school has linked to your account. Choose a child to see their records." />
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {children.map((c) => (
          <Card key={c.id} className="flex flex-col p-5" data-testid="child-card">
            <div className="flex items-center gap-3">
              <ChildAvatar child={c} size="lg" />
              <div className="min-w-0">
                <p className="truncate text-base font-semibold text-slate-900">{c.full_name}</p>
                <p className="text-xs text-slate-500">Student ID {c.admission_number}</p>
                <p className="text-xs text-slate-500">{RELATIONSHIP_LABEL[c.relationship]}{c.is_primary ? ' · Primary guardian' : ''}</p>
              </div>
            </div>
            <dl className="mt-4 grid grid-cols-2 gap-x-4 gap-y-2 text-sm">
              <div><dt className="text-xs text-slate-500">Academic year</dt><dd className="font-medium text-slate-800">{c.enrollment?.academic_year.name ?? '—'}</dd></div>
              <div><dt className="text-xs text-slate-500">Class</dt><dd className="font-medium text-slate-800">{c.enrollment?.class.name ?? '—'}</dd></div>
              <div><dt className="text-xs text-slate-500">Section</dt><dd className="font-medium text-slate-800">{c.enrollment?.section.name ?? '—'}</dd></div>
              <div><dt className="text-xs text-slate-500">Roll</dt><dd className="font-medium text-slate-800">{c.enrollment?.roll_number ?? '—'}</dd></div>
            </dl>
            <div className="mt-4 flex items-center justify-between gap-2 border-t border-slate-100 pt-3">
              {c.enrollment ? <EnrollmentStatusBadge status={c.enrollment.status} /> : <span className="text-xs text-slate-500">Not enrolled this year</span>}
              <Link to="/guardian/child" onClick={() => c.id !== child.id && select(c.id)} className="inline-flex items-center gap-1 text-sm font-medium text-brand-700 hover:underline">
                Profile <ArrowRight className="size-3.5" aria-hidden="true" />
              </Link>
            </div>
          </Card>
        ))}
      </div>
    </div>
  )
}
