import { CircleCheck, TriangleAlert } from 'lucide-react'
import { Alert, Skeleton } from '../ui/Display'

/** The publish check: issues block publishing, warnings don't. */
export function PublishCheckList({ check }) {
  if (!check) return <Skeleton className="mt-4 h-20" />
  return (
    <div className="mt-4 space-y-3 text-left" data-testid="publish-check">
      <p className="text-[13px] text-slate-600">
        {check.periods} class period{check.periods === 1 ? '' : 's'}, {check.breaks} break{check.breaks === 1 ? '' : 's'} over {check.working_days} working day
        {check.working_days === 1 ? '' : 's'}.
      </p>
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
        <Alert tone="warning" title="Worth a look (won't block publishing)">
          <ul className="mt-1 list-disc space-y-0.5 pl-4">
            {check.warnings.map((w, n) => (
              <li key={n}>{w.message}</li>
            ))}
          </ul>
        </Alert>
      )}
      {check.ready && check.warnings.length === 0 && (
        <Alert tone="success" icon={CircleCheck}>
          No conflicts: every period has a valid subject, an assigned teacher and a free room.
        </Alert>
      )}
    </div>
  )
}
