import { useEffect, useState } from 'react'
import { CalendarDays, GraduationCap, HeartHandshake, Home, UserRound } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { EnrollmentStatusBadge } from '../../components/enrollments/EnrollmentBadges'
import { ChildAvatar, useGuardian } from '../../components/guardian/GuardianPortal'
import { Card, ErrorState, StatusBadge } from '../../components/ui/Display'
import { DetailItem, DetailSection, ProfileSkeleton } from '../../components/ui/Sections'
import { RELATIONSHIP_LABEL, enrollmentLine } from '../../lib/guardian'
import { formatDate } from '../../lib/utils'

const GENDER = { male: 'Male', female: 'Female', other: 'Other' }

/** A linked child's read-only profile (the school keeps official records). */
export default function ChildProfilePage() {
  const { child } = useGuardian()
  const [state, setState] = useState({ loading: true, error: null, p: null })
  useEffect(() => {
    guardianApi.profile(child.id).then((p) => setState({ loading: false, error: null, p })).catch((err) => setState({ loading: false, error: getErrorMessage(err), p: null }))
  }, [child.id])
  if (state.error) return <Card><ErrorState title="Couldn't load the profile" message={state.error} /></Card>
  if (state.loading) return <ProfileSkeleton />
  const p = state.p
  const e = p.enrollment
  return (
    <div className="space-y-6 animate-fade-in" data-testid="child-profile">
      <Card className="flex flex-col gap-4 p-5 sm:flex-row sm:items-center sm:p-6">
        <ChildAvatar child={p} size="lg" />
        <div className="min-w-0 flex-1">
          <h1 className="text-xl font-semibold text-slate-900">{p.full_name}</h1>
          <p className="text-sm text-slate-500">Student ID {p.admission_number} · {enrollmentLine(e)}</p>
          <div className="mt-2 flex flex-wrap gap-2"><StatusBadge status={p.status} />{e && <EnrollmentStatusBadge status={e.status} />}</div>
        </div>
      </Card>
      <p className="text-sm text-slate-500">These are the school's official records. To correct anything, please contact the school office.</p>
      <div className="grid gap-6 lg:grid-cols-2">
        <DetailSection title="Personal information" icon={UserRound}>
          <DetailItem label="Full name" value={p.full_name} />
          <DetailItem label="Student ID" value={p.admission_number} mono />
          <DetailItem label="Date of birth" value={formatDate(p.date_of_birth)} />
          <DetailItem label="Gender" value={GENDER[p.gender]} />
          <DetailItem label="Blood group" value={p.blood_group} />
        </DetailSection>
        <DetailSection title="Current enrollment" icon={GraduationCap}>
          <DetailItem label="Academic year" value={e?.academic_year.name} />
          <DetailItem label="Class" value={e?.class.name} />
          <DetailItem label="Section" value={e?.section.name} />
          <DetailItem label="Roll number" value={e?.roll_number} />
          <DetailItem label="Admission date" value={formatDate(p.admission_date)} />
          <DetailItem label="Enrollment status" value={e && <EnrollmentStatusBadge status={e.status} />} />
        </DetailSection>
        <DetailSection title="Contact" icon={Home}>
          <DetailItem label="Address" value={p.address} wide />
          <DetailItem label="Student phone" value={p.phone} />
          <DetailItem label="Student email" value={p.email} />
        </DetailSection>
        <DetailSection title="Your link to this student" icon={HeartHandshake}>
          <DetailItem label="Relationship" value={RELATIONSHIP_LABEL[p.relationship]} />
          <DetailItem label="Primary guardian" value={p.is_primary ? 'Yes' : 'No'} />
          <DetailItem label="Linked since" value={formatDate(p.linked_at)} />
        </DetailSection>
      </div>
      {p.enrollments.length > 1 && (
        <DetailSection title="Enrollment history" icon={CalendarDays}>
          {p.enrollments.map((x) => <DetailItem key={x.id} label={x.academic_year.name} value={`${x.class.name} · Section ${x.section.name} · Roll ${x.roll_number}`} />)}
        </DetailSection>
      )}
    </div>
  )
}
