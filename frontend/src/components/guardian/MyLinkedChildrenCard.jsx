import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { HeartHandshake } from 'lucide-react'
import { guardianApi } from '../../api/services'
import { RELATIONSHIP_LABEL } from '../../lib/guardian'
import { formatDate } from '../../lib/utils'
import { Card, CardHeader, Skeleton } from '../ui/Display'

/** On a guardian's own profile: the children the school linked to the account. */
export function MyLinkedChildrenCard() {
  const [p, setP] = useState(null)
  useEffect(() => {
    guardianApi.myProfile().then(setP).catch(() => setP({ children: [] }))
  }, [])
  return (
    <Card data-testid="my-linked-children">
      <CardHeader title="Linked children" description="Only the school can link or remove children." />
      {!p ? <div className="p-5"><Skeleton className="h-10" /></div> : p.children.length === 0 ? (
        <p className="px-5 py-4 text-sm text-slate-500">No children are linked to your account yet.</p>
      ) : (
        <ul className="divide-y divide-slate-100">
          {p.children.map((c) => (
            <li key={c.student_id} className="flex items-center gap-3 px-5 py-3 text-sm">
              <HeartHandshake className="size-4 shrink-0 text-brand-500" aria-hidden="true" />
              <span className="min-w-0">
                <Link to={`/guardian/child?child=${c.student_id}`} className="font-medium text-slate-900 hover:underline">{c.full_name}</Link>
                <span className="block text-xs text-slate-500">{RELATIONSHIP_LABEL[c.relationship]}{c.is_primary ? ' · Primary' : ''} · since {formatDate(c.linked_at)}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}
