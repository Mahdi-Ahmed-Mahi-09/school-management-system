import { ROUTINE_STATUS_META } from '../../lib/routines'
import { Badge } from '../ui/Display'

/** Draft / Published / Archived. */
export function RoutineStatusBadge({ status }) {
  const meta = ROUTINE_STATUS_META[status]
  if (!meta) return null
  return (
    <Badge className={meta.badge} dot={meta.dot}>
      {meta.label}
    </Badge>
  )
}
