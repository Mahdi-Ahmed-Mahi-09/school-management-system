import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ArrowRight, LayoutGrid, UsersRound } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { Badge, Card, EmptyState, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { sectionLink, sectionName, subjectsText } from '../../lib/teacher'

/** The sections the teacher is actively assigned to. */
export default function TeacherClassesPage() {
  const [state, setState] = useState({ loading: true, error: null, list: [] })
  useEffect(() => {
    teacherApi.classes().then((list) => setState({ loading: false, error: null, list })).catch((err) => setState({ loading: false, error: getErrorMessage(err), list: [] }))
  }, [])
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="My classes" description="Sections where you teach a subject or are the class teacher." />
      {state.error ? <Card><ErrorState title="Couldn't load your classes" message={state.error} /></Card> : state.loading ? <Skeleton className="h-48" /> : state.list.length === 0 ? (
        <Card><EmptyState icon={LayoutGrid} title="You aren't assigned to any section yet" /></Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3" data-testid="class-cards">
          {state.list.map((t) => (
            <Link key={t.section.id} to={sectionLink(t)} className="group flex flex-col rounded-xl border border-slate-200/80 bg-white p-5 shadow-card transition hover:border-slate-300 hover:shadow-md" data-testid="class-card">
              <span className="flex items-start justify-between gap-2">
                <span className="min-w-0">
                  <span className="block text-lg font-semibold text-slate-900">{sectionName(t)}</span>
                  <span className="text-xs text-slate-500">{t.academic_year.name}{t.academic_year.is_current ? ' · current year' : ''}</span>
                </span>
                {t.is_class_teacher && <Badge className="bg-violet-50 text-violet-700 ring-violet-600/15">Class teacher</Badge>}
              </span>
              <span className="mt-3 text-sm text-slate-700">{subjectsText(t)}</span>
              <span className="mt-4 flex items-center justify-between text-sm">
                <span className="flex items-center gap-1.5 text-slate-500"><UsersRound className="size-4" aria-hidden="true" />{t.enrolled} students</span>
                <ArrowRight className="size-4 text-slate-300 transition group-hover:text-slate-500" aria-hidden="true" />
              </span>
            </Link>
          ))}
        </div>
      )}
    </div>
  )
}
