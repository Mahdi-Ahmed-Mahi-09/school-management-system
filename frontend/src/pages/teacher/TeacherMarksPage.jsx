import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { MessageSquareWarning, NotebookPen } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { Progress, SheetStatusBadge } from '../../components/results/ResultBadges'
import { buttonClasses } from '../../components/ui/buttonStyles'
import { Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { markSheetLink } from '../../lib/teacher'
import { formatDate, formatDateTime } from '../../lib/utils'

const STEPS = ['draft', 'submitted', 'verified', 'finalized']

/** Where a sheet is in Draft → Submitted → Verified → Finalized. */
function Steps({ sheet }) {
  const at = sheet.started ? STEPS.indexOf(sheet.status) : -1
  return (
    <ol className="flex items-center gap-1" aria-label="Submission progress">
      {STEPS.map((s, i) => <li key={s} title={s} className={`h-1.5 w-6 rounded-full ${i <= at ? (at === 3 ? 'bg-emerald-500' : 'bg-brand-500') : 'bg-slate-200'}`} />)}
    </ol>
  )
}

/**
 * The teacher's mark sheets and their submission status. Entering, saving
 * and submitting marks happens on the existing marks entry page (Feature 12),
 * which only opens the teacher's own papers and sections.
 */
export default function TeacherMarksPage() {
  const [state, setState] = useState({ loading: true, error: null, list: [] })
  useEffect(() => {
    teacherApi.marks().then((list) => setState({ loading: false, error: null, list })).catch((err) => setState({ loading: false, error: getErrorMessage(err), list: [] }))
  }, [])
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Marks submissions" description="Your papers in your sections. Save drafts, submit when complete; the school verifies and finalizes."
        actions={<Link to="/marks" className={buttonClasses('primary')}><NotebookPen className="size-4" aria-hidden="true" /> Marks entry</Link>} />
      {state.error ? <Card><ErrorState title="Couldn't load your mark sheets" message={state.error} /></Card> : state.loading ? <Skeleton className="h-64" /> : state.list.length === 0 ? (
        <Card><EmptyState icon={NotebookPen} title="No mark sheets yet" description="Sheets appear when an examination with your subjects is scheduled." /></Card>
      ) : state.list.map(({ examination, sheets }) => (
        <Card key={examination.id} data-testid="marks-exam">
          <CardHeader title={examination.name} description={`${examination.academic_year?.name ?? ''} · ${formatDate(examination.start_date)} – ${formatDate(examination.end_date)}`} />
          <ul className="divide-y divide-slate-100">
            {sheets.map((sh) => (
              <li key={`${sh.paper.schedule_id}-${sh.section.id}`} className="flex flex-col gap-2 px-5 py-3 text-sm sm:flex-row sm:items-center sm:justify-between sm:px-6" data-testid="marks-sheet">
                <span className="min-w-0">
                  <span className="block font-medium text-slate-900">{sh.paper.subject.name} · {sh.paper.class.name} – {sh.section.name}</span>
                  <span className="block text-xs text-slate-500">
                    Exam {formatDate(sh.paper.exam_date)} · {sh.marked}/{sh.students} entered{sh.absent ? ` · ${sh.absent} absent` : ''}
                    {sh.submitted_at && ` · Submitted ${formatDateTime(sh.submitted_at)}`}
                  </span>
                  {sh.status === 'draft' && sh.reopen_reason && (
                    <span className="mt-1 flex items-start gap-1.5 text-xs text-amber-800" data-testid="admin-feedback">
                      <MessageSquareWarning className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />Returned for correction: {sh.reopen_reason}
                    </span>
                  )}
                </span>
                <span className="flex shrink-0 flex-wrap items-center gap-3">
                  <Progress value={sh.marked} total={sh.students} />
                  <Steps sheet={sh} />
                  <SheetStatusBadge status={sh.status} started={sh.started} />
                  <Link to={markSheetLink(sh)} className="font-medium text-brand-700 hover:underline">{sh.status === 'draft' ? 'Enter marks' : 'View'}</Link>
                </span>
              </li>
            ))}
          </ul>
        </Card>
      ))}
    </div>
  )
}
