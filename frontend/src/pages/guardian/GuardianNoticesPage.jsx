import { BellRing } from 'lucide-react'
import { Card, EmptyState, PageHeader } from '../../components/ui/Display'

/** School notices arrive with the notice module (Feature 19); until then the page says so. */
export default function GuardianNoticesPage() {
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Notices" description="School-wide and class notices for guardians." />
      <Card>
        <EmptyState icon={BellRing} title="Notices aren't available yet"
          description="When the school starts publishing notices in Classora, the ones meant for guardians and your children's classes will appear here." />
      </Card>
    </div>
  )
}
