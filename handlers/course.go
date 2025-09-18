// course-service/handlers/course.go - Course REST API Handlers
package handlers

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"gitlab.com/nodiviti/course-service/config"
	"gitlab.com/nodiviti/course-service/models"
	"gitlab.com/nodiviti/course-service/services"
)

type CourseHandler struct {
	cfg               *config.Config
	validator         *validator.Validate
	courseService     *services.CourseService
	enrollmentService *services.EnrollmentService
}

func NewCourseHandler(cfg *config.Config, courseService *services.CourseService, enrollmentService *services.EnrollmentService) *CourseHandler {
	return &CourseHandler{
		cfg:               cfg,
		validator:         validator.New(),
		courseService:     courseService,
		enrollmentService: enrollmentService,
	}
}

// GetAllCourses retrieves all courses (PUBLIC - No auth required)
func (h *CourseHandler) GetAllCourses(c *gin.Context) {
	// Parse query parameters
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	search := c.Query("search")

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	courses, total, err := h.courseService.GetAllCourses(page, limit, search)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve courses",
		})
		return
	}

	// Convert to response format (basic info only for public endpoint)
	var courseResponses []models.CourseResponse
	for _, course := range courses {
		courseResponses = append(courseResponses, models.CourseResponse{
			ID:           course.ID,
			CreatedAt:    course.CreatedAt,
			UpdatedAt:    course.UpdatedAt,
			Name:         course.Name,
			Code:         course.Code,
			Description:  course.Description,
			Credits:      course.Credits,
			Level:        course.Level,
			IsActive:     course.IsActive,
			TeacherCount: len(course.CourseTeachers),
			StudentCount: len(course.CourseStudents),
		})
	}

	// Calculate pagination info
	totalPages := int((total + int64(limit) - 1) / int64(limit))

	c.JSON(http.StatusOK, gin.H{
		"message": "Courses retrieved successfully",
		"data":    courseResponses,
		"pagination": gin.H{
			"page":        page,
			"limit":       limit,
			"total":       total,
			"total_pages": totalPages,
		},
		"filters": gin.H{
			"search": search,
		},
	})
}

// GetCourseByID retrieves course by ID (PUBLIC - No auth required)
func (h *CourseHandler) GetCourseByID(c *gin.Context) {
	courseIDStr := c.Param("id")
	courseID, err := strconv.ParseUint(courseIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid course ID",
		})
		return
	}

	course, err := h.courseService.GetCourseByID(uint(courseID))
	if err != nil {
		if err.Error() == "course not found" {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Course not found",
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to retrieve course",
			})
		}
		return
	}

	// Convert to response format
	courseResponse := models.CourseResponse{
		ID:           course.ID,
		CreatedAt:    course.CreatedAt,
		UpdatedAt:    course.UpdatedAt,
		Name:         course.Name,
		Code:         course.Code,
		Description:  course.Description,
		Credits:      course.Credits,
		Level:        course.Level,
		IsActive:     course.IsActive,
		TeacherCount: len(course.CourseTeachers),
		StudentCount: len(course.CourseStudents),
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Course retrieved successfully",
		"data":    courseResponse,
	})
}

// SearchCourses searches courses (PUBLIC - No auth required)
func (h *CourseHandler) SearchCourses(c *gin.Context) {
	query := c.Query("q")
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Search query is required",
		})
		return
	}

	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit > 50 {
		limit = 50
	}

	courses, err := h.courseService.SearchCourses(query, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to search courses",
		})
		return
	}

	// Convert to response format
	var courseResponses []models.CourseResponse
	for _, course := range courses {
		courseResponses = append(courseResponses, models.CourseResponse{
			ID:          course.ID,
			Name:        course.Name,
			Code:        course.Code,
			Description: course.Description,
			Credits:     course.Credits,
			Level:       course.Level,
			IsActive:    course.IsActive,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Search completed successfully",
		"data":    courseResponses,
		"query":   query,
		"count":   len(courseResponses),
	})
}

// CreateCourse creates a new course (Admin/Teacher only)
func (h *CourseHandler) CreateCourse(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User ID not found in context",
		})
		return
	}

	var req models.CreateCourseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request format",
		})
		return
	}

	// Validate request
	if err := h.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Validation failed",
			"details": err.Error(),
		})
		return
	}

	course, err := h.courseService.CreateCourse(&req, uint(userID.(int)))
	if err != nil {
		if err.Error() == fmt.Sprintf("course code '%s' already exists", req.Code) {
			c.JSON(http.StatusConflict, gin.H{
				"error": err.Error(),
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to create course",
			})
		}
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Course created successfully",
		"data":    course,
	})
}

// UpdateCourse updates a course (Admin/Teacher only)
func (h *CourseHandler) UpdateCourse(c *gin.Context) {
	courseIDStr := c.Param("id")
	courseID, err := strconv.ParseUint(courseIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid course ID",
		})
		return
	}

	var req models.UpdateCourseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request format",
		})
		return
	}

	// Validate request
	if err := h.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Validation failed",
			"details": err.Error(),
		})
		return
	}

	course, err := h.courseService.UpdateCourse(uint(courseID), &req)
	if err != nil {
		if err.Error() == "course not found" {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Course not found",
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to update course",
			})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Course updated successfully",
		"data":    course,
	})
}

// DeleteCourse deletes a course (Admin only)
func (h *CourseHandler) DeleteCourse(c *gin.Context) {
	courseIDStr := c.Param("id")
	courseID, err := strconv.ParseUint(courseIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid course ID",
		})
		return
	}

	err = h.courseService.DeleteCourse(uint(courseID))
	if err != nil {
		if err.Error() == "course not found" {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Course not found",
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to delete course",
			})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Course deleted successfully",
	})
}

// AssignTeacher assigns teacher to course (Admin only)
func (h *CourseHandler) AssignTeacher(c *gin.Context) {
	courseIDStr := c.Param("id")
	courseID, err := strconv.ParseUint(courseIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid course ID",
		})
		return
	}

	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User ID not found in context",
		})
		return
	}

	var req models.AssignTeacherRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request format",
		})
		return
	}

	// Validate request
	if err := h.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Validation failed",
			"details": err.Error(),
		})
		return
	}

	err = h.courseService.AssignTeacher(uint(courseID), &req, uint(userID.(int)))
	if err != nil {
		if err.Error() == "course not found" {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Course not found",
			})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": err.Error(),
			})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Teacher assigned successfully",
	})
}

// RemoveTeacher removes teacher from course (Admin only)
func (h *CourseHandler) RemoveTeacher(c *gin.Context) {
	courseIDStr := c.Param("id")
	courseID, err := strconv.ParseUint(courseIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid course ID",
		})
		return
	}

	teacherIDStr := c.Param("teacher_id")
	teacherID, err := strconv.ParseUint(teacherIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid teacher ID",
		})
		return
	}

	// Optional class level from query params
	classLevel := c.Query("class")
	var classLevelPtr *string
	if classLevel != "" {
		classLevelPtr = &classLevel
	}

	err = h.courseService.RemoveTeacher(uint(courseID), uint(teacherID), classLevelPtr)
	if err != nil {
		if err.Error() == "teacher assignment not found" {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Teacher assignment not found",
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to remove teacher",
			})
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Teacher removed successfully",
	})
}

// GetCourseTeachers gets all teachers for a course (Auth required)
func (h *CourseHandler) GetCourseTeachers(c *gin.Context) {
	courseIDStr := c.Param("id")
	courseID, err := strconv.ParseUint(courseIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid course ID",
		})
		return
	}

	teachers, err := h.courseService.GetCourseTeachers(uint(courseID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve course teachers",
		})
		return
	}

	// Convert to response format
	var teacherResponses []models.TeacherAssignment
	for _, teacher := range teachers {
		teacherResponses = append(teacherResponses, models.TeacherAssignment{
			ID:         teacher.ID,
			TeacherID:  teacher.TeacherID,
			ClassLevel: teacher.ClassLevel,
			IsPrimary:  teacher.IsPrimary,
			AssignedAt: teacher.AssignedAt,
			// Teacher user data would be populated from user-service here
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Course teachers retrieved successfully",
		"data":    teacherResponses,
		"count":   len(teacherResponses),
	})
}

// GetCourseStats gets course statistics (Admin only)
func (h *CourseHandler) GetCourseStats(c *gin.Context) {
	stats, err := h.courseService.GetCourseStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve course statistics",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Course statistics retrieved successfully",
		"data":    stats,
	})
}

// HealthCheck returns service health status
func (h *CourseHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":   "healthy",
		"service":  h.cfg.ServiceName,
		"version":  h.cfg.Version,
		"database": "gorm+postgresql",
		"features": []string{
			"course management",
			"teacher assignment",
			"student enrollment",
			"public course listing",
		},
	})
}
