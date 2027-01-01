package domain_test

import (
	"slices"
	"testing"

	"github.com/smpn29jkt/smpn29-portal-api/services/auth/internal/domain"
)

// TestPermissionsForRoles_Blackbox menguji perilaku publik pemetaan RBAC (blackbox)
// dengan pola AAA (Arrange, Act, Assert) untuk kasus positif dan negatif.
func TestPermissionsForRoles_Blackbox(t *testing.T) {
	t.Run("Positive_CombinesMultiRolePermissionsWithoutDuplicates", func(t *testing.T) {
		// Arrange
		roles := []string{"TEACHER", "HOMEROOM_TEACHER"}

		// Act
		perms := domain.PermissionsForRoles(roles)

		// Assert
		if !slices.Contains(perms, "journals.write") || !slices.Contains(perms, "reports.view") {
			t.Fatalf("izin gabungan multi-role tidak lengkap: %v", perms)
		}
		count := 0
		for _, p := range perms {
			if p == "attendance.write" {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("izin attendance.write seharusnya unik (tidak duplikat), dapat %d: %v", count, perms)
		}
	})

	t.Run("Positive_AdminHasWildcardPermission", func(t *testing.T) {
		// Arrange
		user := domain.AuthUser{
			Roles:       []string{"ADMIN"},
			Permissions: domain.PermissionsForRoles([]string{"ADMIN"}),
		}

		// Act
		allowed := user.HasPermission("admin:manage")

		// Assert
		if !allowed {
			t.Fatal("ADMIN seharusnya memiliki izin admin:manage melalui wildcard")
		}
	})

	t.Run("Negative_UnknownRoleHasNoPermissions", func(t *testing.T) {
		// Arrange
		roles := []string{"ROLE_TIDAK_DIKENAL"}

		// Act
		perms := domain.PermissionsForRoles(roles)

		// Assert
		if len(perms) != 0 {
			t.Fatalf("role tidak dikenal seharusnya tidak memiliki izin, dapat %v", perms)
		}
	})

	t.Run("Negative_StudentDeniedAdminAndCounselingPermissions", func(t *testing.T) {
		// Arrange
		user := domain.AuthUser{
			Roles:       []string{"STUDENT"},
			Permissions: domain.PermissionsForRoles([]string{"STUDENT"}),
		}

		// Act
		canManage := user.HasPermission("admin:manage")
		canCounsel := user.HasPermission("counseling.read")

		// Assert
		if canManage || canCounsel {
			t.Fatalf("STUDENT tidak boleh memiliki izin admin atau BK (manage=%v, counsel=%v)", canManage, canCounsel)
		}
	})
}
