// course-service/models/course.go - Simplified Course Models
package models

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// Course represents mata pelajaran (e.g., Matematika, Bahasa Indonesia)
type Course struct {
	ID        uint           `json:"id" gorm:"primarykey"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`

	// Course basic info
	Name        string  `json:"name" gorm:"size:255;not null;index"`         // "Matematika", "Bahasa Indonesia"
	Code        string  `json:"code" gorm:"size:50;uniqueIndex;not null"`    // "MATH", "BIND", "BING"
	Description string  `json:"description" gorm:"type:text"`                // Course description
	Credits     *int    `json:"credits,omitempty" gorm:"default:null"`       // Optional - SKS (for pesantren)
	Level       *string `json:"level,omitempty" gorm:"size:20;default:null"` // Optional - "beginner", etc
	IsActive    bool    `json:"is_active" gorm:"default:true;index"`

	// Metadata
	CreatedBy uint `json:"created_by" gorm:"not null;index"` // References users.id (admin/teacher)

	// Relationships
	CourseTeachers []CourseTeacher `json:"teachers,omitempty" gorm:"foreignKey:CourseID"`
	CourseStudents []CourseStudent `json:"students,omitempty" gorm:"foreignKey:CourseID"`
}

// CourseTeacher - M:N relationship (1 course, multiple teachers across different classes)
// Example: Matematika taught by Guru A (for class 5.1) and Guru B (for class 5.2)
type CourseTeacher struct {
	ID         uint      `json:"id" gorm:"primarykey"`
	CourseID   uint      `json:"course_id" gorm:"not null;index"`
	TeacherID  uint      `json:"teacher_id" gorm:"not null;index"`     // References users.id (role='teacher')
	ClassLevel *string   `json:"class_level,omitempty" gorm:"size:50"` // "5.1", "5.2", "ibtida.1", optional for course-wide
	IsPrimary  bool      `json:"is_primary" gorm:"default:false"`      // Main teacher for this course-class combo
	AssignedBy uint      `json:"assigned_by" gorm:"not null"`          // Admin who assigned
	AssignedAt time.Time `json:"assigned_at" gorm:"default:CURRENT_TIMESTAMP"`

	// Relationships
	Course Course `json:"course,omitempty" gorm:"foreignKey:CourseID"`
	// Teacher data fetched from user-service via TeacherID
}

// CourseStudent - M:N relationship (students enrolled in courses)
// Note: Student belongs to 1 class, but enrolled in multiple courses within that class
type CourseStudent struct {
	ID               uint       `json:"id" gorm:"primarykey"`
	CourseID         uint       `json:"course_id" gorm:"not null;index"`
	StudentID        uint       `json:"student_id" gorm:"not null;index"`    // References users.id (role='student')
	ClassLevel       string     `json:"class_level" gorm:"size:50;not null"` // Student's class: "5.1", "5.2", "ibtida.1"
	EnrollmentStatus string     `json:"enrollment_status" gorm:"size:20;default:'enrolled';check:enrollment_status IN ('enrolled','completed','dropped')"`
	EnrolledBy       uint       `json:"enrolled_by" gorm:"not null"` // Teacher/Admin who enrolled
	EnrolledAt       time.Time  `json:"enrolled_at" gorm:"default:CURRENT_TIMESTAMP"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`

	// Relationships
	Course Course `json:"course,omitempty" gorm:"foreignKey:CourseID"`
	// Student data fetched from user-service via StudentID
}

// Request/Response DTOs
type CreateCourseRequest struct {
	Name        string  `json:"name" validate:"required,min=3,max=255"`
	Code        string  `json:"code" validate:"required,min=2,max=50"`
	Description string  `json:"description" validate:"omitempty,max=1000"`
	Credits     *int    `json:"credits,omitempty" validate:"omitempty,min=1,max=10"` // Optional
	Level       *string `json:"level,omitempty" validate:"omitempty,max=50"`         // Optional
}

type UpdateCourseRequest struct {
	Name        *string `json:"name" validate:"omitempty,min=3,max=255"`
	Code        *string `json:"code" validate:"omitempty,min=2,max=50"`
	Description *string `json:"description" validate:"omitempty,max=1000"`
	Credits     *int    `json:"credits,omitempty" validate:"omitempty,min=1,max=10"`
	Level       *string `json:"level,omitempty" validate:"omitempty,max=50"`
	IsActive    *bool   `json:"is_active"`
}

// Teacher assignment - with optional class specification
type AssignTeacherRequest struct {
	TeacherID  uint    `json:"teacher_id" validate:"required,min=1"`
	ClassLevel *string `json:"class_level,omitempty" validate:"omitempty,max=50"` // "5.1", "5.2" - optional
	IsPrimary  bool    `json:"is_primary"`                                        // Primary teacher for this course(-class)
}

// Student enrollment - must specify class
type EnrollStudentsRequest struct {
	StudentIDs []uint `json:"student_ids" validate:"required,min=1,dive,min=1"`
	ClassLevel string `json:"class_level" validate:"required,max=50"` // Required: "5.1", "5.2", "ibtida.1"
}

// Response DTOs
type CourseResponse struct {
	ID          uint      `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	Description string    `json:"description"`
	Credits     *int      `json:"credits,omitempty"`
	Level       *string   `json:"level,omitempty"`
	IsActive    bool      `json:"is_active"`

	// Stats
	TeacherCount int `json:"teacher_count"`
	StudentCount int `json:"student_count"`

	// Populated from user-service (optional)
	CreatedByUser *UserBasic          `json:"created_by_user,omitempty"`
	Teachers      []TeacherAssignment `json:"teachers,omitempty"`
	ClassLevels   []string            `json:"class_levels,omitempty"` // Classes where this course is taught
}

type TeacherAssignment struct {
	ID         uint       `json:"id"`
	TeacherID  uint       `json:"teacher_id"`
	ClassLevel *string    `json:"class_level,omitempty"` // Which class this teacher teaches
	IsPrimary  bool       `json:"is_primary"`
	AssignedAt time.Time  `json:"assigned_at"`
	Teacher    *UserBasic `json:"teacher,omitempty"` // Populated from user-service
}

type StudentEnrollment struct {
	ID               uint       `json:"id"`
	StudentID        uint       `json:"student_id"`
	ClassLevel       string     `json:"class_level"` // Student's class
	EnrollmentStatus string     `json:"enrollment_status"`
	EnrolledAt       time.Time  `json:"enrolled_at"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	Student          *UserBasic `json:"student,omitempty"` // Populated from user-service
}

// UserBasic represents basic user info from user-service
type UserBasic struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	FullName string `json:"full_name,omitempty"`
	Role     string `json:"role"`

	// Teacher-specific (when role=teacher)
	EmployeeID     *string `json:"employee_id,omitempty"`
	Specialization *string `json:"specialization,omitempty"`

	// Student-specific (when role=student)
	StudentID  *string `json:"student_id,omitempty"`
	ClassLevel *string `json:"class_level,omitempty"` // Student's main class
}

// GORM Hooks
func (c *Course) BeforeCreate(tx *gorm.DB) error {
	// Auto-generate course code if empty
	if c.Code == "" {
		c.Code = generateCourseCode(c.Name)
	}
	// Ensure code is uppercase
	c.Code = strings.ToUpper(c.Code)
	return nil
}

func (c *Course) BeforeUpdate(tx *gorm.DB) error {
	// Ensure code is uppercase if being updated
	if c.Code != "" {
		c.Code = strings.ToUpper(c.Code)
	}
	return nil
}

// Helper function to generate course code
func generateCourseCode(name string) string {
	// Simple course code generation
	// "Matematika" -> "MATH"
	// "Bahasa Indonesia" -> "BIND"
	// "Bahasa Inggris" -> "BING"

	words := strings.Fields(strings.ToUpper(name))
	if len(words) == 0 {
		return "COURSE"
	}

	if len(words) == 1 {
		// Single word: take first 4 characters
		if len(words[0]) >= 4 {
			return words[0][:4]
		}
		return words[0]
	}

	// Multiple words: take first 2 chars from first 2 words
	code := ""
	for i, word := range words {
		if i >= 2 { // Only use first 2 words
			break
		}
		if len(word) >= 2 {
			code += word[:2]
		} else {
			code += word
		}
	}

	if len(code) < 2 {
		code = "COURSE"
	}

	return code
}
