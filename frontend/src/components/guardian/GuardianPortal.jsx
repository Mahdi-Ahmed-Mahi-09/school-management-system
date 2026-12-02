import { useCallback, useEffect, useMemo, useState } from 'react'
import { Outlet, useOutletContext, useSearchParams } from 'react-router-dom'
import { HeartHandshake, UsersRound } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { guardianApi } from '../../api/services'
import { enrollmentLine, rememberChild, rememberedChild, RELATIONSHIP_LABEL } from '../../lib/guardian'
import { cn } from '../../lib/utils'
import { guardianPortal, PortalProvider } from '../portal/PortalContext'
import { Card, EmptyState, ErrorState, Skeleton } from '../ui/Display'

/** A child's photo, or initials when there is none. */
export function ChildAvatar({ child, size = 'md', className }) {
  const sizes = { sm: 'size-8 text-xs', md: 'size-11 text-sm', lg: 'size-16 text-lg' }
  const initials = child.full_name.split(' ').filter(Boolean).slice(0, 2).map((w) => w[0]).join('').toUpperCase()
  return child.photo_url ? (
    <img src={child.photo_url} alt="" className={cn('shrink-0 rounded-full object-cover ring-2 ring-white', sizes[size], className)} />
  ) : (
    <span className={cn('flex shrink-0 items-center justify-center rounded-full bg-brand-50 font-semibold text-brand-700 ring-2 ring-white', sizes[size], className)} aria-hidden="true">
      {initials}
    </span>
  )
}

/** The selected child, shown on every guardian page, with quick switching. */
function ChildSwitcher({ kids, child, onSelect }) {
  if (kids.length < 2) {
    return (
      <div className="flex items-center gap-3" data-testid="active-child">
        <ChildAvatar child={child} size="sm" />
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold text-slate-900">{child.full_name}</p>
          <p className="truncate text-xs text-slate-500">{enrollmentLine(child.enrollment)}</p>
        </div>
      </div>
    )
  }
  return (
    <div role="radiogroup" aria-label="Choose a child" className="flex gap-2 overflow-x-auto pb-1" data-testid="child-switcher">
      {kids.map((c) => {
        const active = c.id === child.id
        return (
          <button
            key={c.id}
            type="button"
            role="radio"
            aria-checked={active}
            onClick={() => onSelect(c.id)}
            className={cn(
              'flex min-w-0 shrink-0 items-center gap-2.5 rounded-xl border px-3 py-2 text-left transition',
              active ? 'border-brand-300 bg-brand-50/70 ring-2 ring-brand-500/20' : 'border-slate-200 bg-white hover:border-slate-300',
            )}
            data-testid={active ? 'active-child' : undefined}
          >
            <ChildAvatar child={c} size="sm" />
            <span className="min-w-0">
              <span className={cn('block max-w-44 truncate text-sm font-semibold', active ? 'text-brand-800' : 'text-slate-800')}>{c.full_name}</span>
              <span className="block max-w-44 truncate text-xs text-slate-500">{c.enrollment ? `${c.enrollment.class.name} · ${c.enrollment.section.name}` : c.admission_number}</span>
            </span>
          </button>
        )
      })}
    </div>
  )
}

/**
 * Layout of the guardian pages: loads the linked children once, keeps the
 * selected child (?child=, then the last choice), and gives pages
 * `{ children, child, select }` through the outlet context. The server
 * checks every request against the guardian's links; this is only UX.
 */
export default function GuardianPortal() {
  const [params, setParams] = useSearchParams()
  const [state, setState] = useState({ loading: true, error: null, children: [] })
  const [selected, setSelected] = useState(() => params.get('child') || rememberedChild())
  const load = useCallback(() => {
    setState((s) => ({ ...s, loading: true, error: null }))
    guardianApi.children().then((children) => setState({ loading: false, error: null, children })).catch((err) => setState({ loading: false, error: getErrorMessage(err), children: [] }))
  }, [])
  useEffect(load, [load])
  const fromUrl = params.get('child')
  useEffect(() => {
    if (fromUrl) setSelected(fromUrl)
  }, [fromUrl])

  const select = useCallback((id) => {
    setSelected(id)
    rememberChild(id)
    if (params.get('child')) {
      const next = new URLSearchParams(params)
      next.set('child', id)
      setParams(next, { replace: true })
    }
  }, [params, setParams])

  if (state.error) return <Card><ErrorState title="Couldn't load your children" message={state.error} onRetry={load} /></Card>
  if (state.loading) return <div className="space-y-4"><Skeleton className="h-16" /><Skeleton className="h-64" /></div>
  if (!state.children.length) {
    return (
      <Card>
        <EmptyState icon={UsersRound} title="No children linked to your account yet"
          description="The school links guardian accounts to students after checking the relationship. Please contact the school office." />
      </Card>
    )
  }
  const child = state.children.find((c) => c.id === selected) ?? state.children[0]
  return <GuardianChildView kids={state.children} child={child} select={select} />
}

/** The selected child's pages, with the shared record pages bound to that child. */
function GuardianChildView({ kids, child, select }) {
  const portal = useMemo(() => guardianPortal(child.id), [child.id])
  return (
    <div className="space-y-6">
      <Card className="px-4 py-3 sm:px-5 print:hidden">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <ChildSwitcher kids={kids} child={child} onSelect={select} />
          <p className="flex shrink-0 items-center gap-1.5 text-xs text-slate-500">
            <HeartHandshake className="size-3.5" aria-hidden="true" />
            You are {child.full_name.split(' ')[0]}'s {RELATIONSHIP_LABEL[child.relationship]?.toLowerCase() ?? 'guardian'}
          </p>
        </div>
      </Card>
      <PortalProvider value={portal}>
        <Outlet context={{ children: kids, child, select }} key={child.id} />
      </PortalProvider>
    </div>
  )
}

/** The guardian portal context: `{ children, child, select }`. */
export const useGuardian = () => useOutletContext()
