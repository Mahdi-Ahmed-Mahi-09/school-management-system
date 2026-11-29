import { useCallback, useEffect, useState } from 'react'
import { Printer } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { routinesApi, teachersApi } from '../../api/services'
import { PrintHeading, PrintPageStyle } from '../../components/routines/PrintParts'
import { TeacherScheduleView } from '../../components/routines/TeacherScheduleView'
import { Breadcrumbs } from '../../components/ui/Breadcrumbs'
import { Button } from '../../components/ui/Button'
import { Card, ErrorState, PageHeader, Skeleton } from '../../components/ui/Display'
import { Select } from '../../components/ui/Field'
import { useListParams } from '../../hooks/useListParams'
import { loadYearOptions, yearOptionLabel } from '../../lib/classes'
import { loadAllPages } from '../../lib/enrollments'

/** Teacher-wise routine: one teacher's periods across every section (admin). */
export default function TeacherSchedulesPage() {
  const { params, updateParams } = useListParams()
  const teacherId = params.get('teacher') ?? ''
  const yearParam = params.get('year') ?? ''
  const status = params.get('status') ?? ''
  const [options, setOptions] = useState({ loading: true, error: null, years: [], defaultYear: null, teachers: [] })
  const [state, setState] = useState({ loading: false, error: null, data: null })
  const [today] = useState(() => new Date().getDay())

  const loadOptions = useCallback(() => {
    setOptions((o) => ({ ...o, loading: true, error: null }))
    Promise.all([loadYearOptions(), loadAllPages((page) => teachersApi.list({ page, page_size: 100, sort: 'name', order: 'asc' }), 'teachers')])
      .then(([y, teachers]) => setOptions({ loading: false, error: null, ...y, teachers }))
      .catch((err) => setOptions((o) => ({ ...o, loading: false, error: getErrorMessage(err) })))
  }, [])
  useEffect(() => {
    loadOptions()
  }, [loadOptions])

  const year = options.years.find((y) => y.id === yearParam) ?? options.defaultYear
  const yearId = year?.id ?? ''

  useEffect(() => {
    if (!teacherId || !yearId) {
      setState({ loading: false, error: null, data: null })
      return
    }
    let cancelled = false
    setState((s) => ({ ...s, loading: true, error: null }))
    routinesApi
      .teacherRoutine(teacherId, { academic_year_id: yearId, status: status || undefined })
      .then((data) => !cancelled && setState({ loading: false, error: null, data }))
      .catch((err) => !cancelled && setState({ loading: false, error: getErrorMessage(err), data: null }))
    return () => {
      cancelled = true
    }
  }, [teacherId, yearId, status])

  const data = state.data
  const teacher = options.teachers.find((t) => t.id === teacherId)
  return (
    <div className="space-y-6 animate-fade-in">
      <PrintPageStyle />
      <div className="space-y-3 print:hidden">
        <Breadcrumbs items={[{ label: 'Class routines', to: '/routines' }, { label: 'Teacher schedules' }]} />
        <PageHeader
          title="Teacher schedules"
          description="Everything a teacher teaches in the week, across classes and sections, from the current routines."
          actions={data?.items.length > 0 && <Button variant="secondary" icon={Printer} onClick={() => window.print()}>Print</Button>}
        />
      </div>
      {options.error ? (
        <Card>
          <ErrorState title="Couldn't load teachers" message={options.error} onRetry={loadOptions} />
        </Card>
      ) : (
        <Card className="grid gap-3 p-4 sm:grid-cols-3 sm:p-5 print:hidden">
          <Select label="Teacher" value={teacherId} disabled={options.loading} onChange={(e) => updateParams({ teacher: e.target.value })}>
            <option value="">{options.loading ? 'Loading…' : 'Choose a teacher'}</option>
            {options.teachers.map((t) => (
              <option key={t.id} value={t.id}>
                {t.full_name} · {t.employee_id}
                {t.status !== 'active' ? ' (inactive)' : ''}
              </option>
            ))}
          </Select>
          <Select label="Academic year" value={yearId} disabled={options.loading} onChange={(e) => updateParams({ year: e.target.value })}>
            {options.years.map((y) => (
              <option key={y.id} value={y.id}>
                {yearOptionLabel(y)}
              </option>
            ))}
          </Select>
          <Select label="Routines" value={status} onChange={(e) => updateParams({ status: e.target.value })}>
            <option value="">Drafts and published</option>
            <option value="published">Published only</option>
            <option value="draft">Drafts only</option>
            <option value="archived">Archived (history)</option>
          </Select>
        </Card>
      )}
      {!teacherId ? null : state.error ? (
        <Card>
          <ErrorState title="Couldn't load the schedule" message={state.error} />
        </Card>
      ) : state.loading || !data ? (
        <Skeleton className="h-72" />
      ) : (
        <>
          <div className="hidden print:block">
            <PrintHeading title={`${data.teacher.full_name} — teaching schedule`} lines={[data.teacher.designation, `Academic year ${data.academic_year?.name ?? ''}`]} />
          </div>
          <p className="text-sm text-slate-600 print:hidden">
            <span className="font-medium text-slate-900">{data.teacher.full_name}</span> · {data.teacher.designation} · {data.periods} class period
            {data.periods === 1 ? '' : 's'} a week{teacher?.status === 'inactive' ? ' · inactive' : ''}
          </p>
          <TeacherScheduleView items={data.items} today={today} emptyTitle="No periods" emptyDescription="This teacher has no periods in the selected routines." />
        </>
      )}
    </div>
  )
}
