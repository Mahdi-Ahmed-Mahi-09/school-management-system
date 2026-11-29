import { CircleCheck, TriangleAlert } from 'lucide-react'
import { Alert, Skeleton } from '../ui/Display'

/** The publish check: issues block publishing, warnings don't. */
export function FeeCheckList({ check }) {
  if (!check) return <Skeleton className="mt-4 h-20" />
  return (
    <div className="mt-4 space-y-3 text-left" data-testid="fee-publish-check">
      {check.issues.length > 0 && (
        <Alert tone="danger" icon={TriangleAlert} title={`${check.issues.length} issue${check.issues.length === 1 ? '' : 's'} to fix before publishing`}>
          <ul className="mt-1 list-disc space-y-0.5 pl-4">
            {check.issues.map((i, n) => (
              <li key={n}>{i.message}</li>
            ))}
          </ul>
        </Alert>
      )}
      {check.warnings.length > 0 && (
        <Alert tone="warning" title="Good to know">
          <ul className="mt-1 list-disc space-y-0.5 pl-4">
            {check.warnings.map((w, n) => (
              <li key={n}>{w.message}</li>
            ))}
          </ul>
        </Alert>
      )}
      {check.ready && check.issues.length === 0 && (
        <Alert tone="success" icon={CircleCheck}>
          Every fee item, amount, frequency and installment plan is valid, and no other structure is published for this scope.
        </Alert>
      )}
    </div>
  )
}
