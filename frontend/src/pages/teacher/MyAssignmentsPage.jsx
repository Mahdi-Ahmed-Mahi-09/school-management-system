import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { BookUser } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { Badge, Card, CardHeader, EmptyState, ErrorState, PageHeader, Skeleton, StatusBadge } from '../../components/ui/Display'
import { Select } from '../../components/ui/Field'
import { ASSIGNMENT_TYPE_META } from '../../lib/teacherAssignments'
import { formatDate } from '../../lib/utils'

const distinct = (list, pick) => [...new Map(list.map(pick).filter(Boolean).map((x) => [x.id, x])).values()]

function Rows({ list, testId }) {
  return (
    <div className="relative overflow-x-auto">
      <table className="min-w-full text-sm" data-testid={testId}>
        <thead className="bg-slate-50/70 text-left text-xs font-medium text-slate-500">
          <tr><th className="px-4 py-2.5 sm:pl-6">Academic year</th><th className="px-4 py-2.5">Type</th><th className="px-4 py-2.5">Class</th><th className="px-4 py-2.5">Section</th><th className="px-4 py-2.5">Subject</th><th className="px-4 py-2.5">Since</th><th className="px-4 py-2.5 sm:pr-6">Status</th></tr>
        </thead>
        <tbody className="divide-y divide-slate-100">
          {list.map((a) => (
            <tr key={a.id} data-testid="assignment-row">
              <td className="px-4 py-2.5 whitespace-nowrap sm:pl-6">{a.academic_year.name}</td>
              <td className="px-4 py-2.5"><Badge className={ASSIGNMENT_TYPE_META[a.assignment_type]?.badge}>{ASSIGNMENT_TYPE_META[a.assignment_type]?.label}</Badge></td>
              <td className="px-4 py-2.5 whitespace-nowrap">{a.class.name}</td>
              <td className="px-4 py-2.5 whitespace-nowrap">
                {a.status === 'active' ? <Link to={`/teacher/classes/${a.class.id}/sections/${a.section.id}`} className="font-medium text-brand-700 hover:underline">{a.section.name}</Link> : a.section.name}
              </td>
              <td className="px-4 py-2.5 whitespace-nowrap">{a.subject ? a.subject.name : <span className="text-slate-400">Whole section</span>}</td>
              <td className="px-4 py-2.5 whitespace-nowrap text-slate-600">{formatDate(a.assigned_at)}{a.ended_at ? ` – ${formatDate(a.ended_at)}` : ''}</td>
              <td className="px-4 py-2.5 sm:pr-6"><StatusBadge status={a.status} /></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/** The teacher's own Feature 09 assignments (read-only), current and past. */
export default function MyAssignmentsPage() {
  const [state, setState] = useState({ loading: true, error: null, list: [] })
  const [f, setF] = useState({ year: '', type: '', subject: '' })
  useEffect(() => {
    teacherApi.assignments().then((list) => setState({ loading: false, error: null, list })).catch((err) => setState({ loading: false, error: getErrorMessage(err), list: [] }))
  }, [])
  const years = useMemo(() => distinct(state.list, (a) => a.academic_year), [state.list])
  const subjects = useMemo(() => distinct(state.list, (a) => a.subject), [state.list])
  const shown = state.list.filter((a) => (!f.year || a.academic_year.id === f.year) && (!f.type || a.assignment_type === f.type) && (!f.subject || a.subject?.id === f.subject))
  const active = shown.filter((a) => a.status === 'active')
  const past = shown.filter((a) => a.status !== 'active')
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value })
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="My assignments" description="The classes, sections and subjects the school has assigned to you. Changes are made by the administration." />
      {state.error ? <Card><ErrorState title="Couldn't load your assignments" message={state.error} /></Card> : state.loading ? <Skeleton className="h-64" /> : state.list.length === 0 ? (
        <Card><EmptyState icon={BookUser} title="You don't have any assignments yet" description="The administration assigns subjects and class-teacher duties." /></Card>
      ) : (
        <>
          <div className="flex flex-col gap-3 sm:flex-row" data-testid="assignment-filters">
            <Select label="Academic year" value={f.year} onChange={set('year')} className="sm:w-44"><option value="">All years</option>{years.map((y) => <option key={y.id} value={y.id}>{y.name}</option>)}</Select>
            <Select label="Type" value={f.type} onChange={set('type')} className="sm:w-44"><option value="">All types</option><option value="subject_teacher">Subject teacher</option><option value="class_teacher">Class teacher</option></Select>
            <Select label="Subject" value={f.subject} onChange={set('subject')} className="sm:w-48"><option value="">All subjects</option>{subjects.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}</Select>
          </div>
          <Card>
            <CardHeader title="Active" description={`${active.length} assignment${active.length === 1 ? '' : 's'}`} />
            {active.length ? <Rows list={active} testId="active-assignments" /> : <EmptyState title="No active assignments match" className="py-8" />}
          </Card>
          {past.length > 0 && (
            <Card>
              <CardHeader title="History" description="Ended or replaced assignments. They give no access, but your past records stay as they were." />
              <Rows list={past} testId="past-assignments" />
            </Card>
          )}
        </>
      )}
    </div>
  )
}
