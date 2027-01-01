package domain

import (
	"context"
	"slices"
	"strings"
)

// MoodleClassInfo merepresentasikan data kelas/cohort Go yang dikonsumsi Moodle LMS/CBT.
type MoodleClassInfo struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	GradeLevel   int    `json:"gradeLevel"`
	AcademicYear string `json:"academicYear"`
}

// MoodleUserProfile adalah payload profil pengguna & kelas yang disediakan Go untuk Moodle LMS/CBT.
type MoodleUserProfile struct {
	ID             string           `json:"id"`
	Username       string           `json:"username"`
	Email          string           `json:"email"`
	FullName       string           `json:"fullName"`
	IDNumber       string           `json:"idNumber"` // NISN/NIS untuk siswa, NIP untuk GTK
	Roles          []string         `json:"roles"`
	MoodleRole     string           `json:"moodleRole"` // student | editingteacher | manager
	IsActive       bool             `json:"isActive"`
	Class          *MoodleClassInfo `json:"class,omitempty"`
	CohortIDNumber string           `json:"cohortIdNumber,omitempty"`
}

// MapPortalRoleToMoodle memetakan daftar role portal sekolah ke role standar Moodle.
func MapPortalRoleToMoodle(roles []string) string {
	if slices.Contains(roles, "ADMIN") || slices.Contains(roles, "PRINCIPAL") || slices.Contains(roles, "VICE_PRINCIPAL_CURRICULUM") {
		return "manager"
	}
	if slices.Contains(roles, "TEACHER") || slices.Contains(roles, "HOMEROOM_TEACHER") || slices.Contains(roles, "COUNSELOR") {
		return "editingteacher"
	}
	return "student"
}

// FormatCohortIDNumber menghasilkan identifier cohort Moodle yang konsisten (mis. "2026-2027-7A").
func FormatCohortIDNumber(academicYear, className string) string {
	y := strings.ReplaceAll(strings.TrimSpace(academicYear), "/", "-")
	c := strings.ReplaceAll(strings.TrimSpace(className), " ", "-")
	if y == "" || c == "" {
		return ""
	}
	return y + "-" + c
}

// MoodleSyncRepository mendefinisikan query profil user + kelas untuk integrasi Moodle LMS/CBT.
type MoodleSyncRepository interface {
	GetMoodleUserByIdentifier(ctx context.Context, identifier string) (MoodleUserProfile, error)
	ListMoodleUsers(ctx context.Context, classID, roleCode string, p Pagination) ([]MoodleUserProfile, int, error)
}
