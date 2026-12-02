package models

// Permission is a single capability that can be granted to a role.
type Permission string

const (
	PermProfileRead    Permission = "profile:read"
	PermProfileUpdate  Permission = "profile:update"
	PermPasswordChange Permission = "password:change"

	PermUsersRead          Permission = "users:read"
	PermUsersCreate        Permission = "users:create"
	PermUsersUpdate        Permission = "users:update"
	PermUsersManageRoles   Permission = "users:manage_roles"
	PermUsersManageStatus  Permission = "users:manage_status"
	PermUsersResetPassword Permission = "users:reset_password"

	PermDashboardAdmin Permission = "dashboard:view_admin"

	PermStudentsRead   Permission = "students:read"
	PermStudentsCreate Permission = "students:create"
	PermStudentsUpdate Permission = "students:update"
	PermStudentsDelete Permission = "students:delete"

	PermTeachersRead       Permission = "teachers:read"
	PermTeachersCreate     Permission = "teachers:create"
	PermTeachersUpdate     Permission = "teachers:update"
	PermTeachersDelete     Permission = "teachers:delete"
	PermTeachersViewSalary Permission = "teachers:view_salary"

	PermAcademicYearsRead   Permission = "academic_years:read"
	PermAcademicYearsCreate Permission = "academic_years:create"
	PermAcademicYearsUpdate Permission = "academic_years:update"
	PermAcademicYearsDelete Permission = "academic_years:delete"
	// PermAcademicYearsManageStatus covers activating and completing years.
	PermAcademicYearsManageStatus Permission = "academic_years:manage_status"

	// Class and section update permissions also cover status and ordering.
	PermClassesRead    Permission = "classes:read"
	PermClassesCreate  Permission = "classes:create"
	PermClassesUpdate  Permission = "classes:update"
	PermClassesDelete  Permission = "classes:delete"
	PermSectionsRead   Permission = "sections:read"
	PermSectionsCreate Permission = "sections:create"
	PermSectionsUpdate Permission = "sections:update"
	PermSectionsDelete Permission = "sections:delete"

	// Subject update also covers status changes; subjects:assign covers
	// adding, editing and removing class-subject assignments.
	PermSubjectsRead   Permission = "subjects:read"
	PermSubjectsCreate Permission = "subjects:create"
	PermSubjectsUpdate Permission = "subjects:update"
	PermSubjectsDelete Permission = "subjects:delete"
	PermSubjectsAssign Permission = "subjects:assign"

	// Enrollment update also covers withdrawing and re-admitting; promotions
	// are previewed and executed with promotions:execute.
	PermEnrollmentsRead   Permission = "enrollments:read"
	PermEnrollmentsCreate Permission = "enrollments:create"
	PermEnrollmentsUpdate Permission = "enrollments:update"
	PermEnrollmentsDelete Permission = "enrollments:delete"
	PermPromotionsRead    Permission = "promotions:read"
	PermPromotionsExecute Permission = "promotions:execute"

	// Teacher assignment update also covers changing the teacher and
	// deactivating/reactivating assignments.
	PermTeacherAssignmentsRead   Permission = "teacher_assignments:read"
	PermTeacherAssignmentsCreate Permission = "teacher_assignments:create"
	PermTeacherAssignmentsUpdate Permission = "teacher_assignments:update"
	PermTeacherAssignmentsDelete Permission = "teacher_assignments:delete"

	// Attendance: read and mark are scoped for teachers to the sections they
	// are assigned to (Feature 09); correcting past days, reports and CSV
	// export are school-wide administrative actions.
	PermAttendanceRead    Permission = "attendance:read"
	PermAttendanceMark    Permission = "attendance:mark"
	PermAttendanceCorrect Permission = "attendance:correct"
	PermAttendanceReports Permission = "attendance:reports"
	PermAttendanceExport  Permission = "attendance:export"

	// Examinations: managed by administrators. Update also covers classes and
	// schedules; publish covers publishing, completing and cancelling.
	// Timetables of published examinations are readable by teachers, limited
	// to the classes they are assigned to (Feature 09).
	PermExamsRead          Permission = "examinations:read"
	PermExamsCreate        Permission = "examinations:create"
	PermExamsUpdate        Permission = "examinations:update"
	PermExamsDelete        Permission = "examinations:delete"
	PermExamsPublish       Permission = "examinations:publish"
	PermExamTimetablesRead Permission = "exam_timetables:read"

	// Marks and results. Teachers enter and submit marks for the papers and
	// sections they teach (Feature 09); configuring, verifying, processing
	// and publishing are administrative.
	PermMarksEnter     Permission = "marks:enter"
	PermMarksConfigure Permission = "marks:configure"
	PermMarksVerify    Permission = "marks:verify"
	PermResultsRead    Permission = "results:read"
	PermResultsProcess Permission = "results:process"
	PermResultsPublish Permission = "results:publish"

	// Class routines: created, edited, published and archived by
	// administrators. Teachers read their own published teaching schedule.
	PermRoutinesRead       Permission = "routines:read"
	PermRoutinesManage     Permission = "routines:manage"
	PermRoutinesPublish    Permission = "routines:publish"
	PermRoutineScheduleOwn Permission = "routines:view_own"

	// Fee structures (fee policies, not payments): administrators only.
	// Manage covers categories, structures, items and installment plans;
	// publish covers publishing, archiving and starting revisions.
	PermFeesRead    Permission = "fees:read"
	PermFeesManage  Permission = "fees:manage"
	PermFeesPublish Permission = "fees:publish"

	// Payments and finance (administrators only). Invoice covers generating
	// and cancelling invoices; collect covers recording, verifying, clearing
	// and bouncing payments; adjust covers discounts, refunds and reversals.
	PermFinanceRead     Permission = "finance:read"
	PermFinanceInvoice  Permission = "finance:invoice"
	PermFinanceCollect  Permission = "finance:collect"
	PermFinanceAdjust   Permission = "finance:adjust"
	PermFinanceExpense  Permission = "finance:expense"
	PermFinanceAccounts Permission = "finance:accounts"
	PermFinanceExport   Permission = "finance:export"

	// Guardian portal: guardians read the records of the students linked to
	// their own account (read-only). Administrators link guardian accounts
	// to students after verifying the relationship.
	PermGuardianPortal      Permission = "guardian:portal"
	PermGuardianLinksRead   Permission = "guardian_links:read"
	PermGuardianLinksManage Permission = "guardian_links:manage"

	// Student portal: students read their own records (the student record
	// linked to their own account). Administrators link student accounts to
	// student records after verifying them.
	PermStudentPortal         Permission = "student:portal"
	PermStudentAccountsManage Permission = "student_accounts:manage"

	// Teacher portal: teachers read their own assignments, classes,
	// students, routine, examinations and published results, limited to
	// their active assignments (Feature 09).
	PermTeacherPortal Permission = "teacher:portal"

	// Notices (Feature 19): administrators manage and publish official
	// notices; every role reads its own notices and in-app notifications.
	PermNoticesRead    Permission = "notices:read"
	PermNoticesManage  Permission = "notices:manage"
	PermNoticesPublish Permission = "notices:publish"

	// Feature 20: reports, settings, system overview and the audit log.
	PermReportsRead      Permission = "reports:read"
	PermReportsExport    Permission = "reports:export"
	PermSettingsRead     Permission = "settings:read"
	PermSettingsManage   Permission = "settings:manage"
	PermAuditRead        Permission = "audit:read"
	PermSystemRead       Permission = "system:read"
	PermNotificationsOwn Permission = "notifications:own"
)

// selfService permissions are granted to every authenticated role.
var selfService = []Permission{PermProfileRead, PermProfileUpdate, PermPasswordChange, PermNotificationsOwn}

var userAdministration = []Permission{
	PermUsersRead,
	PermUsersCreate,
	PermUsersUpdate,
	PermUsersManageRoles,
	PermUsersManageStatus,
	PermUsersResetPassword,
	PermDashboardAdmin,
	PermStudentsRead,
	PermStudentsCreate,
	PermStudentsUpdate,
	PermStudentsDelete,
	PermTeachersRead,
	PermTeachersCreate,
	PermTeachersUpdate,
	PermTeachersDelete,
	PermTeachersViewSalary,
	PermAcademicYearsRead,
	PermAcademicYearsCreate,
	PermAcademicYearsUpdate,
	PermAcademicYearsDelete,
	PermAcademicYearsManageStatus,
	PermClassesRead,
	PermClassesCreate,
	PermClassesUpdate,
	PermClassesDelete,
	PermSectionsRead,
	PermSectionsCreate,
	PermSectionsUpdate,
	PermSectionsDelete,
	PermSubjectsRead,
	PermSubjectsCreate,
	PermSubjectsUpdate,
	PermSubjectsDelete,
	PermSubjectsAssign,
	PermEnrollmentsRead,
	PermEnrollmentsCreate,
	PermEnrollmentsUpdate,
	PermEnrollmentsDelete,
	PermPromotionsRead,
	PermPromotionsExecute,
	PermTeacherAssignmentsRead,
	PermTeacherAssignmentsCreate,
	PermTeacherAssignmentsUpdate,
	PermTeacherAssignmentsDelete,
	PermAttendanceCorrect,
	PermAttendanceReports,
	PermAttendanceExport,
	PermExamsRead,
	PermExamsCreate,
	PermExamsUpdate,
	PermExamsDelete,
	PermExamsPublish,
	PermMarksConfigure,
	PermMarksVerify,
	PermResultsRead,
	PermResultsProcess,
	PermResultsPublish,
	PermRoutinesRead,
	PermRoutinesManage,
	PermRoutinesPublish,
	PermFeesRead,
	PermFeesManage,
	PermFeesPublish,
	PermFinanceRead,
	PermFinanceInvoice,
	PermFinanceCollect,
	PermFinanceAdjust,
	PermFinanceExpense,
	PermFinanceAccounts,
	PermFinanceExport,
	PermGuardianLinksRead,
	PermGuardianLinksManage,
	PermStudentAccountsManage,
	PermNoticesRead,
	PermNoticesManage,
	PermNoticesPublish,
	PermReportsRead,
	PermReportsExport,
	PermSettingsRead,
	PermSettingsManage,
	PermAuditRead,
	PermSystemRead,
}

// guardianPortal lets guardians view their own linked children.
var guardianPortal = []Permission{PermGuardianPortal}

// studentPortal lets students view their own records.
var studentPortal = []Permission{PermStudentPortal}

// teacherPortal lets teachers use their own portal.
var teacherPortal = []Permission{PermTeacherPortal}

// teaching permissions let teachers take attendance for their own sections.
var teaching = []Permission{PermAttendanceRead, PermAttendanceMark, PermExamTimetablesRead, PermMarksEnter, PermRoutineScheduleOwn}

// rolePermissions is the single source of truth for role-based access control.
var rolePermissions = map[Role][]Permission{
	RoleAdmin:    concat(selfService, teaching, userAdministration),
	RoleTeacher:  concat(selfService, teaching, teacherPortal),
	RoleStudent:  concat(selfService, studentPortal),
	RoleGuardian: concat(selfService, guardianPortal),
}

// PermissionsFor returns a copy of the permissions granted to a role.
func PermissionsFor(r Role) []Permission {
	return concat(rolePermissions[r])
}

// Can reports whether the role has been granted the permission.
func (r Role) Can(p Permission) bool {
	for _, granted := range rolePermissions[r] {
		if granted == p {
			return true
		}
	}
	return false
}

// RoleDefinition describes a role and the permissions it grants.
type RoleDefinition struct {
	Role        Role         `json:"role"`
	Permissions []Permission `json:"permissions"`
}

// RoleDefinitions lists every role with its permissions, in display order.
func RoleDefinitions() []RoleDefinition {
	out := make([]RoleDefinition, 0, len(Roles))
	for _, r := range Roles {
		out = append(out, RoleDefinition{Role: r, Permissions: PermissionsFor(r)})
	}
	return out
}

func concat(lists ...[]Permission) []Permission {
	out := []Permission{}
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}
