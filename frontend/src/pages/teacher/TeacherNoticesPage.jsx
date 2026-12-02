import { useEffect, useState } from 'react'
import { BellRing } from 'lucide-react'
import { teacherApi } from '../../api/services'
import { Card, EmptyState, PageHeader, Skeleton } from '../../components/ui/Display'

/** School notices arrive with the notice module (Feature 19); until then the page says so. */
export default function TeacherNoticesPage() {
  const [loading, setLoading] = useState(true)
  useEffect(() => {
    teacherApi.notices().catch(() => {}).finally(() => setLoading(false))
  }, [])
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Notices" description="School-wide notices, notices for teachers and for your classes." />
      {loading ? <Skeleton className="h-48" /> : (
        <Card data-testid="teacher-notices">
          <EmptyState icon={BellRing} title="Notices aren't available yet"
            description="When the school starts publishing notices in Classora, the ones meant for teachers and your classes will appear here." />
        </Card>
      )}
    </div>
  )
}
