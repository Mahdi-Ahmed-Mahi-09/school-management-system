package models

import "testing"

func TestRolePermissions(t *testing.T) {
	for _, role := range Roles {
		for _, p := range []Permission{PermProfileRead, PermProfileUpdate, PermPasswordChange} {
			if !role.Can(p) {
				t.Errorf("%s should have %s", role, p)
			}
		}
	}
	for _, p := range userAdministration {
		if !RoleAdmin.Can(p) {
			t.Errorf("admin should have %s", p)
		}
		for _, role := range []Role{RoleTeacher, RoleStudent, RoleGuardian} {
			if role.Can(p) {
				t.Errorf("%s must not have %s", role, p)
			}
		}
	}
	for _, p := range teaching {
		for _, role := range []Role{RoleAdmin, RoleTeacher} {
			if !role.Can(p) {
				t.Errorf("%s should have %s", role, p)
			}
		}
		for _, role := range []Role{RoleStudent, RoleGuardian} {
			if role.Can(p) {
				t.Errorf("%s must not have %s", role, p)
			}
		}
	}
	// Feature 16: only guardians use the portal; nobody else gets it by default.
	for _, role := range Roles {
		if role.Can(PermGuardianPortal) != (role == RoleGuardian) {
			t.Errorf("%s: guardian:portal = %v", role, role.Can(PermGuardianPortal))
		}
	}
	for _, p := range []Permission{PermFinanceRead, PermFinanceCollect, PermResultsRead, PermAttendanceRead, PermStudentsRead, PermGuardianLinksManage} {
		if RoleGuardian.Can(p) {
			t.Errorf("guardian must not have %s", p)
		}
	}
	// Feature 17: only students use the student portal; guardians and
	// students never share each other's portal.
	for _, role := range Roles {
		if role.Can(PermStudentPortal) != (role == RoleStudent) {
			t.Errorf("%s: student:portal = %v", role, role.Can(PermStudentPortal))
		}
	}
	for _, p := range []Permission{PermGuardianPortal, PermFinanceRead, PermFinanceCollect, PermResultsRead, PermAttendanceRead,
		PermAttendanceMark, PermMarksEnter, PermStudentsRead, PermStudentsUpdate, PermStudentAccountsManage, PermGuardianLinksRead} {
		if RoleStudent.Can(p) {
			t.Errorf("student must not have %s", p)
		}
	}
	if !RoleAdmin.Can(PermStudentAccountsManage) || RoleTeacher.Can(PermStudentAccountsManage) || RoleGuardian.Can(PermStudentAccountsManage) {
		t.Error("only administrators link student accounts")
	}
	// Feature 18: only teachers use the teacher portal.
	for _, role := range Roles {
		if role.Can(PermTeacherPortal) != (role == RoleTeacher) {
			t.Errorf("%s: teacher:portal = %v", role, role.Can(PermTeacherPortal))
		}
	}
	for _, p := range []Permission{PermMarksVerify, PermMarksConfigure, PermResultsProcess, PermResultsPublish, PermExamsPublish, PermRoutinesManage,
		PermRoutinesPublish, PermTeacherAssignmentsUpdate, PermFinanceRead, PermFinanceCollect, PermStudentsUpdate, PermEnrollmentsUpdate, PermAttendanceCorrect} {
		if RoleTeacher.Can(p) {
			t.Errorf("teacher must not have %s", p)
		}
	}
	// Feature 19: only administrators manage notices; everyone has their own inbox.
	for _, role := range Roles {
		if !role.Can(PermNotificationsOwn) {
			t.Errorf("%s should have notifications:own", role)
		}
		for _, p := range []Permission{PermNoticesRead, PermNoticesManage, PermNoticesPublish, PermReportsRead, PermReportsExport, PermSettingsRead, PermSettingsManage, PermAuditRead, PermSystemRead} {
			if role.Can(p) != (role == RoleAdmin) {
				t.Errorf("%s: %s = %v", role, p, role.Can(p))
			}
		}
	}
	if Role("superuser").Can(PermUsersRead) {
		t.Error("unknown role must have no permissions")
	}
}

func TestPermissionsForReturnsCopy(t *testing.T) {
	perms := PermissionsFor(RoleStudent)
	perms[0] = PermUsersCreate
	if RoleStudent.Can(PermUsersCreate) {
		t.Fatal("mutating the returned slice changed the role's permissions")
	}
}

func TestParseRoleAndStatus(t *testing.T) {
	if r, ok := ParseRole(" Teacher "); !ok || r != RoleTeacher {
		t.Errorf("ParseRole = %v, %v", r, ok)
	}
	if _, ok := ParseRole("root"); ok {
		t.Error("ParseRole accepted an unknown role")
	}
	if _, ok := ParseStatus("banned"); ok {
		t.Error("ParseStatus accepted an unknown status")
	}
}
