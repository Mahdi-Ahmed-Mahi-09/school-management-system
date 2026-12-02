import { useEffect, useState } from 'react'
import { BellRing } from 'lucide-react'
import { studentApi } from '../../api/services'
import { Card, EmptyState, PageHeader, Skeleton } from '../../components/ui/Display'

/** School notices arrive with the notice module (Feature 19); until then the page says so. */
export default function StudentNoticesPage() {
  const [state, setState] = useState({ loading: true, notices: null })
  useEffect(() => {
    studentApi.notices().then((notices) => setState({ loading: false, notices })).catch(() => setState({ loading: false, notices: null }))
  }, [])
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Notices" description="School-wide notices and notices for your class." />
      {state.loading ? <Skeleton className="h-48" /> : (
        <Card data-testid="student-notices">
          <EmptyState icon={BellRing} title="Notices aren't available yet"
            description="When the school starts publishing notices in Classora, the ones meant for students and your class will appear here." />
        </Card>
      )}
    </div>
  )
}
