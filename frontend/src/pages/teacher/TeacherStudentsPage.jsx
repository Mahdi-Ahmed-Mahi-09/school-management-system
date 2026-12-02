import { useEffect, useState } from 'react'
import { getErrorMessage } from '../../api/client'
import { teacherApi } from '../../api/services'
import { TeacherStudentList } from '../../components/teacher/TeacherStudentList'
import { Card, ErrorState, PageHeader } from '../../components/ui/Display'
import { Select } from '../../components/ui/Field'
import { sectionName } from '../../lib/teacher'

/** Every student of the teacher's sections, with a section switcher. */
export default function TeacherStudentsPage() {
  const [sections, setSections] = useState({ error: null, list: [] })
  const [section, setSection] = useState('')
  useEffect(() => {
    teacherApi.classes().then((list) => setSections({ error: null, list })).catch((err) => setSections({ error: getErrorMessage(err), list: [] }))
  }, [])
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="My students" description="Students enrolled in the sections you teach."
        actions={sections.list.length > 1 && (
          <Select label="Section" value={section} onChange={(e) => setSection(e.target.value)} className="sm:w-56" data-testid="section-filter">
            <option value="">All my sections</option>
            {sections.list.map((t) => <option key={t.section.id} value={t.section.id}>{sectionName(t)} · {t.academic_year.name}</option>)}
          </Select>
        )} />
      {sections.error ? <Card><ErrorState title="Couldn't load your sections" message={sections.error} /></Card> : (
        <Card><TeacherStudentList key={section} sectionId={section} showSection={!section} /></Card>
      )}
    </div>
  )
}
