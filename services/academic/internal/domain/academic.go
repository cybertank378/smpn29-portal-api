package domain

import (
	"context"
	"slices"
	"time"
)

// ExecutiveKPI merangkum indikator utama Kepala Sekolah.
type ExecutiveKPI struct {
	ActiveStudents   int64 `json:"activeStudents"`
	TotalStaff       int64 `json:"totalStaff"`
	TotalClasses     int64 `json:"totalClasses"`
	PendingApprovals int64 `json:"pendingApprovals"`
	OpenEWSAlerts    int64 `json:"openEwsAlerts"`
}

// ApprovalItem merepresentasikan permintaan persetujuan pimpinan.
type ApprovalItem struct {
	ID         string     `json:"id"`
	EntityType string     `json:"entityType"`
	EntityID   string     `json:"entityId"`
	Title      string     `json:"title"`
	Status     string     `json:"status"`
	Notes      *string    `json:"notes,omitempty"`
	DecidedAt  *time.Time `json:"decidedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// EWSAlert merepresentasikan sinyal Early Warning System untuk siswa berisiko.
type EWSAlert struct {
	StudentProfileID string `json:"studentProfileId"`
	StudentName      string `json:"studentName"`
	AbsentDays30d    int64  `json:"absentDays30d"`
	ViolationPoints  int64  `json:"violationPoints"`
	RiskLevel        string `json:"riskLevel"`
}

// ScheduleItem merepresentasikan satu slot jadwal pelajaran.
type ScheduleItem struct {
	ID           string  `json:"id"`
	AcademicYear string  `json:"academicYear"`
	Semester     int     `json:"semester"`
	ClassID      string  `json:"classId"`
	SubjectID    string  `json:"subjectId"`
	TeacherID    string  `json:"teacherId"`
	RoomName     *string `json:"roomName,omitempty"`
	DayOfWeek    int     `json:"dayOfWeek"`
	StartTime    string  `json:"startTime"`
	EndTime      string  `json:"endTime"`
}

// TeachingDocumentSummary merepresentasikan ringkasan perangkat ajar guru.
type TeachingDocumentSummary struct {
	ID           string `json:"id"`
	TeacherID    string `json:"teacherId"`
	SubjectID    string `json:"subjectId"`
	GradeLevel   int    `json:"gradeLevel"`
	AcademicYear string `json:"academicYear"`
	Semester     int    `json:"semester"`
	DocType      string `json:"docType"`
	Title        string `json:"title"`
	Status       string `json:"status"`
}

// ReportCardProgress merangkum progres penerbitan e-Rapor per kelas.
type ReportCardProgress struct {
	ClassID   string `json:"classId"`
	ClassName string `json:"className"`
	Total     int64  `json:"total"`
	Published int64  `json:"published"`
}

// AttendanceInput adalah input pencatatan presensi harian siswa.
type AttendanceInput struct {
	StudentProfileID string  `json:"studentProfileId"`
	ClassID          *string `json:"classId,omitempty"`
	Date             string  `json:"date"`
	Status           string  `json:"status"`
	Notes            *string `json:"notes,omitempty"`
}

// LeaveRequest merepresentasikan pengajuan izin siswa oleh orang tua/wali.
type LeaveRequest struct {
	ID                string  `json:"id"`
	StudentProfileID  string  `json:"studentProfileId"`
	StartDate         string  `json:"startDate"`
	EndDate           string  `json:"endDate"`
	ReasonType        string  `json:"reasonType"`
	ReasonDetail      string  `json:"reasonDetail"`
	AttachmentFileKey *string `json:"attachmentFileKey,omitempty"`
	Status            string  `json:"status"`
}

// DisciplinePoint merepresentasikan catatan poin pelanggaran atau prestasi.
type DisciplinePoint struct {
	ID               string `json:"id"`
	StudentProfileID string `json:"studentProfileId"`
	PointType        string `json:"pointType"`
	Category         string `json:"category"`
	Points           int    `json:"points"`
	Description      string `json:"description"`
	OccurredOn       string `json:"occurredOn"`
}

// ExtracurricularItem merepresentasikan kegiatan ekstrakurikuler/OSIS.
type ExtracurricularItem struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Schedule *string `json:"schedule,omitempty"`
	IsActive bool    `json:"isActive"`
}

// CounselingLog merepresentasikan catatan BK yang terisolasi RBAC ketat.
type CounselingLog struct {
	ID               string  `json:"id"`
	StudentProfileID string  `json:"studentProfileId"`
	CounselorID      string  `json:"counselorId"`
	SessionDate      string  `json:"sessionDate"`
	Category         string  `json:"category"`
	RiskLevel        string  `json:"riskLevel"`
	Summary          string  `json:"summary"`
	ActionPlan       *string `json:"actionPlan,omitempty"`
	Status           string  `json:"status"`
}

// CounselingLogInput adalah input pembuatan log BK baru.
type CounselingLogInput struct {
	StudentProfileID string  `json:"studentProfileId"`
	SessionDate      string  `json:"sessionDate"`
	Category         string  `json:"category"`
	RiskLevel        string  `json:"riskLevel"`
	Summary          string  `json:"summary"`
	ActionPlan       *string `json:"actionPlan,omitempty"`
}

// AttendanceSummary merangkum jumlah kehadiran siswa pada tanggal tertentu.
type AttendanceSummary struct {
	Date       string `json:"date"`
	Present    int64  `json:"present"`
	Late       int64  `json:"late"`
	Sick       int64  `json:"sick"`
	Permission int64  `json:"permission"`
	Absent     int64  `json:"absent"`
}

// LessonJournal merepresentasikan jurnal mengajar guru.
type LessonJournal struct {
	ID          string  `json:"id"`
	ScheduleID  string  `json:"scheduleId"`
	TeacherID   string  `json:"teacherId"`
	LessonDate  string  `json:"lessonDate"`
	Topic       string  `json:"topic"`
	Notes       *string `json:"notes,omitempty"`
	AbsentCount int     `json:"absentCount"`
}

// HomeroomStudent merepresentasikan ringkasan siswa di dalam satu rombel.
type HomeroomStudent struct {
	ID       string  `json:"id"`
	NIS      string  `json:"nis"`
	FullName string  `json:"fullName"`
	Gender   string  `json:"gender"`
	ClassID  *string `json:"classId,omitempty"`
	Status   string  `json:"status"`
}

// StudentOverview adalah ringkasan harian untuk dashboard Siswa / Orang Tua.
type StudentOverview struct {
	StudentProfileID string         `json:"studentProfileId"`
	TodaySchedules   []ScheduleItem `json:"todaySchedules"`
	TodayAttendance  *string        `json:"todayAttendance,omitempty"`
	ViolationPoints  int64          `json:"violationPoints"`
	MeritPoints      int64          `json:"meritPoints"`
}

// ReportCardItem merepresentasikan daftar e-Rapor siswa.
type ReportCardItem struct {
	ID            string  `json:"id"`
	AcademicYear  string  `json:"academicYear"`
	Semester      int     `json:"semester"`
	FileKey       *string `json:"fileKey,omitempty"`
	HomeroomNotes *string `json:"homeroomNotes,omitempty"`
	IsPublished   bool    `json:"isPublished"`
}

// StudentProfile menyimpan data induk siswa yang sedang login beserta info rombel & Wali Kelas.
type StudentProfile struct {
	StudentProfileID     string  `json:"studentProfileId"`
	NIS                  string  `json:"nis"`
	NISN                 *string `json:"nisn,omitempty"`
	FullName             string  `json:"fullName"`
	Gender               string  `json:"gender"`
	ClassID              *string `json:"classId,omitempty"`
	ClassName            *string `json:"className,omitempty"`
	AcademicYear         *string `json:"academicYear,omitempty"`
	HomeroomTeacherName  *string `json:"homeroomTeacherName,omitempty"`
	HomeroomTeacherEmail *string `json:"homeroomTeacherEmail,omitempty"`
}

// ChildProfile menyimpan data induk anak beserta kontak Wali Kelas.
type ChildProfile struct {
	StudentProfileID     string  `json:"studentProfileId"`
	NIS                  string  `json:"nis"`
	NISN                 *string `json:"nisn,omitempty"`
	FullName             string  `json:"fullName"`
	ClassID              *string `json:"classId,omitempty"`
	ClassName            *string `json:"className,omitempty"`
	AcademicYear         *string `json:"academicYear,omitempty"`
	HomeroomTeacherName  *string `json:"homeroomTeacherName,omitempty"`
	HomeroomTeacherEmail *string `json:"homeroomTeacherEmail,omitempty"`
}

// ChildSummary merepresentasikan anak yang tertaut ke akun Orang Tua.
type ChildSummary struct {
	StudentProfileID string  `json:"studentProfileId"`
	FullName         string  `json:"fullName"`
	NIS              string  `json:"nis"`
	ClassName        *string `json:"className,omitempty"`
	Relationship     string  `json:"relationship"`
}

// CreateLeaveRequestInput adalah input pengajuan izin online oleh Orang Tua.
type CreateLeaveRequestInput struct {
	StudentProfileID  string  `json:"studentProfileId"`
	StartDate         string  `json:"startDate"`
	EndDate           string  `json:"endDate"`
	ReasonType        string  `json:"reasonType"`
	ReasonDetail      string  `json:"reasonDetail"`
	AttachmentFileKey *string `json:"attachmentFileKey,omitempty"`
}

// CanAccessCounseling menerapkan isolasi RBAC ketat untuk data BK:
// hanya izin eksplisit counseling.read / counseling.write atau role sistem COUNSELOR (tanpa bypass wildcard "*").
func CanAccessCounseling(roles, permissions []string) bool {
	if slices.Contains(roles, "COUNSELOR") {
		return true
	}
	return slices.Contains(permissions, "counseling.read") ||
		slices.Contains(permissions, "counseling.write")
}

// AcademicRepository mendefinisikan operasi database gabungan layanan akademik.
type AcademicRepository interface {
	// Executive
	GetExecutiveKPI(ctx context.Context) (ExecutiveKPI, error)
	ListApprovals(ctx context.Context, status string) ([]ApprovalItem, error)
	DecideApproval(ctx context.Context, id, approverID, status, notes string) error
	ListEWSAlerts(ctx context.Context) ([]EWSAlert, error)

	// Curriculum
	ListSchedules(ctx context.Context, classID, teacherID string) ([]ScheduleItem, error)
	HasScheduleConflict(ctx context.Context, item ScheduleItem) (bool, error)
	CreateSchedule(ctx context.Context, item ScheduleItem) (ScheduleItem, error)
	ListTeachingDocuments(ctx context.Context, status string) ([]TeachingDocumentSummary, error)
	GetReportCardProgress(ctx context.Context, academicYear string, semester int) ([]ReportCardProgress, error)

	// Student Affairs
	UpsertAttendance(ctx context.Context, input AttendanceInput, recordedBy string) error
	ListLeaveRequests(ctx context.Context, status string) ([]LeaveRequest, error)
	ListDisciplinePoints(ctx context.Context, studentProfileID string) ([]DisciplinePoint, error)
	ListExtracurriculars(ctx context.Context) ([]ExtracurricularItem, error)

	// Counseling (isolated RBAC)
	ListCounselingLogs(ctx context.Context, studentProfileID string) ([]CounselingLog, error)
	CreateCounselingLog(ctx context.Context, counselorID string, input CounselingLogInput) (CounselingLog, error)
	ListAtRiskStudents(ctx context.Context) ([]EWSAlert, error)

	// Extended Curriculum & Student Affairs
	VerifyTeachingDocument(ctx context.Context, id, reviewerID, status string) error
	GetAttendanceSummary(ctx context.Context, date string) (AttendanceSummary, error)
	CreateDisciplinePoint(ctx context.Context, recordedBy string, input DisciplinePoint) (DisciplinePoint, error)
	CreateExtracurricular(ctx context.Context, item ExtracurricularItem) (ExtracurricularItem, error)
	AddExtracurricularMember(ctx context.Context, extraID, studentProfileID, academicYear, role string) error

	// Teacher
	ListTeacherSchedulesToday(ctx context.Context, teacherID string, dayOfWeek int) ([]ScheduleItem, error)
	ListJournals(ctx context.Context, teacherID string) ([]LessonJournal, error)
	CreateJournal(ctx context.Context, teacherID string, journal LessonJournal) (LessonJournal, error)

	// Homeroom (scoped by classId)
	ListHomeroomStudents(ctx context.Context, classID string) ([]HomeroomStudent, error)
	ListHomeroomLeaveRequests(ctx context.Context, classID, status string) ([]LeaveRequest, error)
	ReviewLeaveRequest(ctx context.Context, id, classID, reviewerID, status string) error

	// Student
	GetStudentOverviewByUserID(ctx context.Context, userID string, dayOfWeek int) (StudentOverview, error)
	ListStudentReportCards(ctx context.Context, userID string) ([]ReportCardItem, error)

	// Parent (verified via parent_student_links)
	ListParentChildren(ctx context.Context, parentUserID string) ([]ChildSummary, error)
	IsParentOfStudent(ctx context.Context, parentUserID, studentProfileID string) (bool, error)
	GetChildOverview(ctx context.Context, studentProfileID string, dayOfWeek int) (StudentOverview, error)
	CreateLeaveRequest(ctx context.Context, parentUserID string, input CreateLeaveRequestInput) (LeaveRequest, error)
}
