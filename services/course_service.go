// course-service/services/course_service.go - Course Business Logic
package services

import (
	"fmt"
	"strings"

	"gorm.io/gorm"

	"gitlab.com/nodiviti/course-service/database"
	"gitlab.com/nodiviti/course-service/models"
)

type CourseService struct {
	db *gorm.DB
}

func NewCourseService() *CourseService {
	return &CourseService{
		db: database.GetDB(),
	}
}

// GetAllCourses retrieves all active courses (PUBLIC endpoint)
func (s *CourseService) GetAllCourses(page, limit int, search string) ([]models.Course, int64, error) {
	var courses []models.Course
	var total int64

	query := s.db.Model(&models.Course{}).Where("is_active = ?", true)

	// Apply search filter if provided
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where(
			s.db.Where("LOWER(name) LIKE ?", searchPattern).
				Or("LOWER(code) LIKE ?", searchPattern).
				Or("LOWER(description) LIKE ?", searchPattern),
		)
	}

	// Get total count
	countResult := query.Count(&total)
	if countResult.Error != nil {
		return nil, 0, countResult.Error
	}

	// Get paginated data
	offset := (page - 1) * limit
	result := query.Offset(offset).Limit(limit).
		Order("name ASC").
		Preload("CourseTeachers"). // Load teacher assignments
		Preload("CourseStudents"). // Load student enrollments
		Find(&courses)

	if result.Error != nil {
		return nil, 0, result.Error
	}

	return courses, total, nil
}

// GetCourseByID retrieves course by ID (PUBLIC endpoint)
func (s *CourseService) GetCourseByID(id uint) (*models.Course, error) {
	var course models.Course
	result := s.db.Where("is_active = ?", true).
		Preload("CourseTeachers").
		Preload("CourseStudents").
		First(&course, id)

	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("course not found")
		}
		return nil, result.Error
	}

	return &course, nil
}

// CreateCourse creates a new course (Admin/Teacher only)
func (s *CourseService) CreateCourse(req *models.CreateCourseRequest, createdBy uint) (*models.Course, error) {
	// Check if course code already exists
	var existingCourse models.Course
	result := s.db.Where("code = ?", strings.ToUpper(req.Code)).First(&existingCourse)
	if result.Error == nil {
		return nil, fmt.Errorf("course code '%s' already exists", req.Code)
	}

	// Create course
	course := models.Course{
		Name:        req.Name,
		Code:        strings.ToUpper(req.Code),
		Description: req.Description,
		Credits:     req.Credits,
		Level:       req.Level,
		IsActive:    true,
		CreatedBy:   createdBy,
	}

	result = s.db.Create(&course)
	if result.Error != nil {
		return nil, fmt.Errorf("failed to create course: %v", result.Error)
	}

	return &course, nil
}

// UpdateCourse updates course (Admin/Teacher only)
func (s *CourseService) UpdateCourse(id uint, req *models.UpdateCourseRequest) (*models.Course, error) {
	var course models.Course
	result := s.db.First(&course, id)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("course not found")
		}
		return nil, result.Error
	}

	// Check if code is being changed and already exists
	if req.Code != nil && strings.ToUpper(*req.Code) != course.Code {
		var existingCourse models.Course
		result := s.db.Where("code = ? AND id != ?", strings.ToUpper(*req.Code), id).First(&existingCourse)
		if result.Error == nil {
			return nil, fmt.Errorf("course code '%s' already exists", *req.Code)
		}
	}

	// Update fields if provided
	updateData := make(map[string]interface{})

	if req.Name != nil {
		updateData["name"] = *req.Name
	}
	if req.Code != nil {
		updateData["code"] = strings.ToUpper(*req.Code)
	}
	if req.Description != nil {
		updateData["description"] = *req.Description
	}
	if req.Credits != nil {
		updateData["credits"] = *req.Credits
	}
	if req.Level != nil {
		updateData["level"] = *req.Level
	}
	if req.IsActive != nil {
		updateData["is_active"] = *req.IsActive
	}

	// Update course
	result = s.db.Model(&course).Updates(updateData)
	if result.Error != nil {
		return nil, fmt.Errorf("failed to update course: %v", result.Error)
	}

	// Fetch updated course with relationships
	s.db.Preload("CourseTeachers").Preload("CourseStudents").First(&course, id)

	return &course, nil
}

// DeleteCourse soft deletes course (Admin only)
func (s *CourseService) DeleteCourse(id uint) error {
	result := s.db.Delete(&models.Course{}, id)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("course not found")
	}

	return nil
}

// AssignTeacher assigns teacher to course (Admin only)
func (s *CourseService) AssignTeacher(courseID uint, req *models.AssignTeacherRequest, assignedBy uint) error {
	// Check if course exists
	var course models.Course
	result := s.db.First(&course, courseID)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return fmt.Errorf("course not found")
		}
		return result.Error
	}

	// Check if teacher is already assigned to this course (and class if specified)
	var existingAssignment models.CourseTeacher
	query := s.db.Where("course_id = ? AND teacher_id = ?", courseID, req.TeacherID)

	if req.ClassLevel != nil {
		query = query.Where("class_level = ?", *req.ClassLevel)
	} else {
		query = query.Where("class_level IS NULL")
	}

	result = query.First(&existingAssignment)
	if result.Error == nil {
		// Fixed: Use constant format string
		errorMsg := "teacher already assigned to this course"
		if req.ClassLevel != nil {
			errorMsg = fmt.Sprintf("teacher already assigned to this course for class %s", *req.ClassLevel)
		}
		return fmt.Errorf(errorMsg)
	}

	// If setting as primary, remove primary flag from other teachers for this course+class
	if req.IsPrimary {
		updateQuery := s.db.Model(&models.CourseTeacher{}).
			Where("course_id = ? AND is_primary = ?", courseID, true)

		if req.ClassLevel != nil {
			updateQuery = updateQuery.Where("class_level = ?", *req.ClassLevel)
		} else {
			updateQuery = updateQuery.Where("class_level IS NULL")
		}

		updateQuery.Update("is_primary", false)
	}

	// Create teacher assignment
	assignment := models.CourseTeacher{
		CourseID:   courseID,
		TeacherID:  req.TeacherID,
		ClassLevel: req.ClassLevel,
		IsPrimary:  req.IsPrimary,
		AssignedBy: assignedBy,
	}

	result = s.db.Create(&assignment)
	if result.Error != nil {
		return fmt.Errorf("failed to assign teacher: %v", result.Error)
	}

	return nil
}

// RemoveTeacher removes teacher from course (Admin only)
func (s *CourseService) RemoveTeacher(courseID, teacherID uint, classLevel *string) error {
	query := s.db.Where("course_id = ? AND teacher_id = ?", courseID, teacherID)

	if classLevel != nil {
		query = query.Where("class_level = ?", *classLevel)
	} else {
		query = query.Where("class_level IS NULL")
	}

	result := query.Delete(&models.CourseTeacher{})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("teacher assignment not found")
	}

	return nil
}

// GetCourseTeachers gets all teachers for a course
func (s *CourseService) GetCourseTeachers(courseID uint) ([]models.CourseTeacher, error) {
	var teachers []models.CourseTeacher
	result := s.db.Where("course_id = ?", courseID).
		Order("is_primary DESC, assigned_at ASC").
		Find(&teachers)

	if result.Error != nil {
		return nil, result.Error
	}

	return teachers, nil
}

// GetCourseStudents gets all students enrolled in a course
func (s *CourseService) GetCourseStudents(courseID uint, classLevel string, status string) ([]models.CourseStudent, error) {
	var students []models.CourseStudent
	query := s.db.Where("course_id = ?", courseID)

	if classLevel != "" {
		query = query.Where("class_level = ?", classLevel)
	}

	if status != "" {
		query = query.Where("enrollment_status = ?", status)
	}

	result := query.Order("enrolled_at ASC").Find(&students)

	if result.Error != nil {
		return nil, result.Error
	}

	return students, nil
}

// GetCourseStats returns course statistics
func (s *CourseService) GetCourseStats() (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	// Total active courses
	var totalCourses int64
	s.db.Model(&models.Course{}).Where("is_active = ?", true).Count(&totalCourses)
	stats["total_courses"] = totalCourses

	// Total teacher assignments
	var totalTeachers int64
	s.db.Model(&models.CourseTeacher{}).Count(&totalTeachers)
	stats["total_teacher_assignments"] = totalTeachers

	// Total student enrollments
	var totalStudents int64
	s.db.Model(&models.CourseStudent{}).Where("enrollment_status = ?", "enrolled").Count(&totalStudents)
	stats["total_student_enrollments"] = totalStudents

	// Most popular courses (by student count)
	type PopularCourse struct {
		CourseID     uint   `json:"course_id"`
		CourseName   string `json:"course_name"`
		CourseCode   string `json:"course_code"`
		StudentCount int    `json:"student_count"`
	}

	var popularCourses []PopularCourse
	s.db.Table("course_students cs").
		Select("cs.course_id, c.name as course_name, c.code as course_code, COUNT(*) as student_count").
		Joins("JOIN courses c ON cs.course_id = c.id").
		Where("cs.enrollment_status = ? AND c.is_active = ?", "enrolled", true).
		Group("cs.course_id, c.name, c.code").
		Order("student_count DESC").
		Limit(5).
		Find(&popularCourses)

	stats["popular_courses"] = popularCourses

	return stats, nil
}

// SearchCourses searches courses by name, code, or description
func (s *CourseService) SearchCourses(query string, limit int) ([]models.Course, error) {
	var courses []models.Course

	searchPattern := "%" + strings.ToLower(query) + "%"
	result := s.db.Where("is_active = ?", true).
		Where(
			s.db.Where("LOWER(name) LIKE ?", searchPattern).
				Or("LOWER(code) LIKE ?", searchPattern).
				Or("LOWER(description) LIKE ?", searchPattern),
		).
		Limit(limit).
		Order("name ASC").
		Find(&courses)

	if result.Error != nil {
		return nil, result.Error
	}

	return courses, nil
}

// GetCoursesByCreator gets courses created by specific user
func (s *CourseService) GetCoursesByCreator(creatorID uint) ([]models.Course, error) {
	var courses []models.Course
	result := s.db.Where("created_by = ? AND is_active = ?", creatorID, true).
		Order("created_at DESC").
		Find(&courses)

	if result.Error != nil {
		return nil, result.Error
	}

	return courses, nil
}
