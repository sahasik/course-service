// course-service/services/enrollment_service.go - Student Enrollment Business Logic
package services

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"gitlab.com/nodiviti/course-service/database"
	"gitlab.com/nodiviti/course-service/models"
)

type EnrollmentService struct {
	db *gorm.DB
}

func NewEnrollmentService() *EnrollmentService {
	return &EnrollmentService{
		db: database.GetDB(),
	}
}

// EnrollStudents enrolls multiple students to a course (Teacher only)
func (s *EnrollmentService) EnrollStudents(courseID uint, req *models.EnrollStudentsRequest, enrolledBy uint) error {
	// Check if course exists
	var course models.Course
	result := s.db.First(&course, courseID)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return fmt.Errorf("course not found")
		}
		return result.Error
	}

	// Use transaction to ensure all enrollments succeed or fail together
	return s.db.Transaction(func(tx *gorm.DB) error {
		var successCount int
		var errors []string

		for _, studentID := range req.StudentIDs {
			// Check if student is already enrolled in this course
			var existingEnrollment models.CourseStudent
			result := tx.Where("course_id = ? AND student_id = ?", courseID, studentID).
				First(&existingEnrollment)

			if result.Error == nil {
				errors = append(errors, fmt.Sprintf("Student ID %d already enrolled", studentID))
				continue
			}

			// Create enrollment
			enrollment := models.CourseStudent{
				CourseID:         courseID,
				StudentID:        studentID,
				ClassLevel:       req.ClassLevel,
				EnrollmentStatus: "enrolled",
				EnrolledBy:       enrolledBy,
			}

			result = tx.Create(&enrollment)
			if result.Error != nil {
				errors = append(errors, fmt.Sprintf("Failed to enroll student ID %d: %v", studentID, result.Error))
			} else {
				successCount++
			}
		}

		// If some students failed to enroll, return error with details
		if len(errors) > 0 {
			if successCount == 0 {
				// All failed
				return fmt.Errorf("failed to enroll all students: %v", errors)
			} else {
				// Partial success - in real app, you might want to handle this differently
				return fmt.Errorf("enrolled %d students, but %d failed: %v", successCount, len(errors), errors)
			}
		}

		return nil
	})
}

// RemoveStudent removes student from course (Teacher only)
func (s *EnrollmentService) RemoveStudent(courseID, studentID uint) error {
	result := s.db.Where("course_id = ? AND student_id = ?", courseID, studentID).
		Delete(&models.CourseStudent{})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("student enrollment not found")
	}

	return nil
}

// UpdateEnrollmentStatus updates student enrollment status (Teacher only)
func (s *EnrollmentService) UpdateEnrollmentStatus(courseID, studentID uint, status string) error {
	// Validate status
	validStatuses := map[string]bool{
		"enrolled":  true,
		"completed": true,
		"dropped":   true,
	}

	if !validStatuses[status] {
		return fmt.Errorf("invalid enrollment status: %s", status)
	}

	updateData := map[string]interface{}{
		"enrollment_status": status,
	}

	// Set completion timestamp if status is completed
	if status == "completed" {
		updateData["completed_at"] = time.Now()
	}

	result := s.db.Model(&models.CourseStudent{}).
		Where("course_id = ? AND student_id = ?", courseID, studentID).
		Updates(updateData)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("student enrollment not found")
	}

	return nil
}

// GetStudentEnrollments gets all courses a student is enrolled in
func (s *EnrollmentService) GetStudentEnrollments(studentID uint, status string) ([]models.CourseStudent, error) {
	var enrollments []models.CourseStudent
	query := s.db.Where("student_id = ?", studentID).Preload("Course")

	if status != "" {
		query = query.Where("enrollment_status = ?", status)
	}

	result := query.Order("enrolled_at DESC").Find(&enrollments)

	if result.Error != nil {
		return nil, result.Error
	}

	return enrollments, nil
}

// GetTeacherCourses gets all courses a teacher is assigned to
func (s *EnrollmentService) GetTeacherCourses(teacherID uint) ([]models.CourseTeacher, error) {
	var assignments []models.CourseTeacher
	result := s.db.Where("teacher_id = ?", teacherID).
		Preload("Course").
		Order("assigned_at DESC").
		Find(&assignments)

	if result.Error != nil {
		return nil, result.Error
	}

	return assignments, nil
}

// GetUserCourses gets courses for a user based on their role
func (s *EnrollmentService) GetUserCourses(userID uint, role string) (interface{}, error) {
	switch role {
	case "teacher":
		return s.GetTeacherCourses(userID)
	case "student":
		return s.GetStudentEnrollments(userID, "enrolled")
	case "admin":
		// Admin can see all courses they created
		var courses []models.Course
		result := s.db.Where("created_by = ? AND is_active = ?", userID, true).
			Order("created_at DESC").
			Find(&courses)
		return courses, result.Error
	default:
		return nil, fmt.Errorf("unsupported role: %s", role)
	}
}

// GetEnrollmentsByClass gets all enrollments for a specific class
func (s *EnrollmentService) GetEnrollmentsByClass(classLevel string, status string) ([]models.CourseStudent, error) {
	var enrollments []models.CourseStudent
	query := s.db.Where("class_level = ?", classLevel).Preload("Course")

	if status != "" {
		query = query.Where("enrollment_status = ?", status)
	}

	result := query.Order("course_id ASC, enrolled_at ASC").Find(&enrollments)

	if result.Error != nil {
		return nil, result.Error
	}

	return enrollments, nil
}

// GetEnrollmentStats gets enrollment statistics
func (s *EnrollmentService) GetEnrollmentStats() (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	// Total enrollments by status
	var enrolledCount, completedCount, droppedCount int64

	s.db.Model(&models.CourseStudent{}).Where("enrollment_status = ?", "enrolled").Count(&enrolledCount)
	s.db.Model(&models.CourseStudent{}).Where("enrollment_status = ?", "completed").Count(&completedCount)
	s.db.Model(&models.CourseStudent{}).Where("enrollment_status = ?", "dropped").Count(&droppedCount)

	stats["enrolled"] = enrolledCount
	stats["completed"] = completedCount
	stats["dropped"] = droppedCount
	stats["total"] = enrolledCount + completedCount + droppedCount

	// Enrollments by class level
	type ClassStats struct {
		ClassLevel string `json:"class_level"`
		Count      int64  `json:"count"`
	}

	var classStats []ClassStats
	s.db.Model(&models.CourseStudent{}).
		Select("class_level, COUNT(*) as count").
		Where("enrollment_status = ?", "enrolled").
		Group("class_level").
		Order("class_level").
		Find(&classStats)

	stats["by_class"] = classStats

	// Recent enrollments (last 7 days)
	var recentCount int64
	weekAgo := time.Now().AddDate(0, 0, -7)
	s.db.Model(&models.CourseStudent{}).
		Where("enrolled_at >= ?", weekAgo).
		Count(&recentCount)

	stats["recent_enrollments"] = recentCount

	return stats, nil
}

// BulkEnrollByClass enrolls all students from a class to multiple courses
func (s *EnrollmentService) BulkEnrollByClass(courseIDs []uint, classLevel string, enrolledBy uint) error {
	// This would be useful for enrolling all students in a class to their curriculum courses
	// Note: This assumes you have access to user-service to get students by class
	// For now, return not implemented
	return fmt.Errorf("bulk enrollment by class not implemented - requires integration with user-service")
}

// TransferStudent transfers student from one course to another (rare use case)
func (s *EnrollmentService) TransferStudent(studentID, fromCourseID, toCourseID uint, transferredBy uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		// Remove from old course
		result := tx.Where("course_id = ? AND student_id = ?", fromCourseID, studentID).
			Delete(&models.CourseStudent{})

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected == 0 {
			return fmt.Errorf("student not enrolled in source course")
		}

		// Check if already enrolled in target course
		var existing models.CourseStudent
		result = tx.Where("course_id = ? AND student_id = ?", toCourseID, studentID).
			First(&existing)

		if result.Error == nil {
			return fmt.Errorf("student already enrolled in target course")
		}

		// Enroll in new course (need to get student's class level)
		// For now, this is simplified - in real implementation you'd fetch student data
		enrollment := models.CourseStudent{
			CourseID:         toCourseID,
			StudentID:        studentID,
			ClassLevel:       "unknown", // This should be fetched from user-service
			EnrollmentStatus: "enrolled",
			EnrolledBy:       transferredBy,
		}

		result = tx.Create(&enrollment)
		if result.Error != nil {
			return fmt.Errorf("failed to enroll in target course: %v", result.Error)
		}

		return nil
	})
}
