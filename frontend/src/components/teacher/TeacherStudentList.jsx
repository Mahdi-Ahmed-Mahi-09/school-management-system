import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Search, UsersRound } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { EnrollmentStatusBadge } from '../enrollments/EnrollmentBadges'
import { EmptyState, ErrorState, Skeleton } from '../ui/Display'
import { Pagination } from '../ui/Pagination'
import { PersonAvatar } from '../ui/PersonAvatar'
import { SearchInput } from '../ui/Table'

/** Students of the teacher's sections (one section when sectionId is set), paged and searchable. */
export function TeacherStudentList({ sectionId, showSection = false }) {
  const [q, setQ] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [s, setS] = useState({ loading: true, error: null, students: [], meta: null })
  useEffect(() => {
    const t = setTimeout(() => {
      setSearch(q.trim())
      setPage(1)
    }, 250)
    return () => clearTimeout(t)
  }, [q])
  const params = useMemo(() => ({ section_id: sectionId || undefined, search: search || undefined, page, page_size: 20 }), [sectionId, search, page])
  useEffect(() => {
    const c = new AbortController()
    setS((x) => ({ ...x, loading: true, error: null }))
    teacherApi.students(params, { signal: c.signal })
      .then((r) => setS({ loading: false, error: null, ...r }))
      .catch((err) => !c.signal.aborted && setS({ loading: false, error: getErrorMessage(err), students: [], meta: null }))
    return () => c.abort()
  }, [params])
  return (
    <div>
      <div className="border-b border-slate-100 p-4 sm:px-6">
        <SearchInput value={q} onChange={setQ} placeholder="Search by name or student ID" label="Search students" icon={Search} />
      </div>
      {s.error ? <ErrorState title="Couldn't load students" message={s.error} /> : s.loading && !s.students.length ? <div className="p-6"><Skeleton className="h-40" /></div> : s.students.length === 0 ? (
        <EmptyState icon={UsersRound} title={search ? 'No students match' : 'No students enrolled'} className="py-10" />
      ) : (
        <>
          <ul className="divide-y divide-slate-100" data-testid="teacher-students">
            {s.students.map((st) => (
              <li key={st.enrollment_id}>
                <Link to={`/teacher/students/${st.id}`} className="flex items-center gap-3 px-5 py-2.5 text-sm hover:bg-slate-50 sm:px-6" data-testid="teacher-student">
                  <span className="w-10 shrink-0 text-right text-xs font-semibold text-slate-500 tabular-nums">#{st.roll_number}</span>
                  <PersonAvatar person={st} size="sm" />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-medium text-slate-900">{st.full_name}</span>
                    <span className="block truncate text-xs text-slate-500">{st.admission_number}{showSection ? ` · ${st.class.name} – ${st.section.name}` : ''}</span>
                  </span>
                  <EnrollmentStatusBadge status={st.enrollment_status} />
                </Link>
              </li>
            ))}
          </ul>
          {s.meta && <Pagination page={s.meta.page} pageSize={s.meta.page_size} total={s.meta.total} totalPages={s.meta.total_pages} onPageChange={setPage} />}
        </>
      )}
    </div>
  )
}
