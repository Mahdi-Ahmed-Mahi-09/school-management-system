import { RoutineStatusBadge } from './RoutineStatusBadge'

/** Landscape A4 with readable margins; the app chrome is already hidden in print. */
export function PrintPageStyle() {
  return <style>{'@page { size: A4 landscape; margin: 12mm; }'}</style>
}

/** Shared heading of printed timetables. */
export function PrintHeading({ title, lines, status }) {
  return (
    <header className="flex items-start justify-between gap-4 border-b border-slate-200 pb-4">
      <div>
        <p className="text-xs font-semibold tracking-wider text-brand-700 uppercase">Classora</p>
        <h1 className="mt-1 text-xl font-semibold text-slate-900">{title}</h1>
        {lines.filter(Boolean).map((l) => (
          <p key={l} className="text-sm text-slate-600">
            {l}
          </p>
        ))}
      </div>
      {status && <RoutineStatusBadge status={status} />}
    </header>
  )
}
