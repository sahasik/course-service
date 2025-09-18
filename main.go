package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"

	"gitlab.com/nodiviti/course-service/config"
	"gitlab.com/nodiviti/course-service/database"
	"gitlab.com/nodiviti/course-service/handlers"
	"gitlab.com/nodiviti/course-service/middleware"
	"gitlab.com/nodiviti/course-service/services"
)

func main() {
	// Load configuration
	cfg := config.Load()

	// Set Gin mode
	gin.SetMode(cfg.GinMode)

	// Initialize database with GORM (shared database)
	if err := database.InitDatabase(cfg); err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// Run auto-migrations
	if err := database.AutoMigrate(); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	// Seed sample course data
	if err := database.SeedData(); err != nil {
		log.Fatalf("Failed to seed data: %v", err)
	}

	// Setup graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-quit
		log.Println("🛑 Shutting down course service...")
		database.Close()
		os.Exit(0)
	}()

	// Initialize services
	courseService := services.NewCourseService()
	enrollmentService := services.NewEnrollmentService()

	// Initialize handlers
	courseHandler := handlers.NewCourseHandler(cfg, courseService, enrollmentService)

	// Setup routes
	router := setupRoutes(courseHandler, cfg)

	// Start server
	log.Printf("🚀 Course Service starting on port %s", cfg.Port)
	log.Println("📊 Database: PostgreSQL with GORM (shared: pesantren_system)")
	log.Println("📋 Features: Course management, teacher assignment, student enrollment")
	log.Println("🌍 Public API: Course listing available without authentication")
	if err := router.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func setupRoutes(courseHandler *handlers.CourseHandler, cfg *config.Config) *gin.Engine {
	router := gin.New()

	// Middleware
	router.Use(gin.Logger())
	router.Use(gin.Recovery())

	// CORS middleware
	router.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	})

	// Health check
	router.GET("/health", courseHandler.HealthCheck)

	// API routes
	api := router.Group("/api/v1")

	// ===========================================
	// PUBLIC ENDPOINTS (No authentication required)
	// ===========================================
	public := api.Group("/courses")
	{
		public.GET("", courseHandler.GetAllCourses)        // GET /api/v1/courses
		public.GET("/:id", courseHandler.GetCourseByID)    // GET /api/v1/courses/1
		public.GET("/search", courseHandler.SearchCourses) // GET /api/v1/courses/search?q=math
	}

	// ===========================================
	// PROTECTED ENDPOINTS (Authentication required)
	// ===========================================
	protected := api.Group("/")
	protected.Use(middleware.AuthMiddleware(cfg))
	{
		// =======================================
		// ADMIN + TEACHER (Course Management)
		// =======================================
		adminTeacher := protected.Group("/")
		adminTeacher.Use(middleware.TeacherOnly()) // Admin or Teacher
		{
			courses := adminTeacher.Group("/courses")
			{
				courses.POST("", courseHandler.CreateCourse)                  // POST /api/v1/courses
				courses.PUT("/:id", courseHandler.UpdateCourse)               // PUT /api/v1/courses/1
				courses.GET("/:id/teachers", courseHandler.GetCourseTeachers) // GET /api/v1/courses/1/teachers
			}
		}

		// =======================================
		// ADMIN ONLY (Teacher Assignment)
		// =======================================
		admin := protected.Group("/")
		admin.Use(middleware.AdminOnly())
		{
			courses := admin.Group("/courses")
			{
				courses.DELETE("/:id", courseHandler.DeleteCourse)                       // DELETE /api/v1/courses/1
				courses.POST("/:id/teachers", courseHandler.AssignTeacher)               // POST /api/v1/courses/1/teachers
				courses.DELETE("/:id/teachers/:teacher_id", courseHandler.RemoveTeacher) // DELETE /api/v1/courses/1/teachers/5
				courses.GET("/stats", courseHandler.GetCourseStats)                      // GET /api/v1/courses/stats
			}
		}

		// =======================================
		// ALL AUTHENTICATED USERS
		// =======================================
		// User-specific course data will be handled by enrollment handlers
		// TODO: Add enrollment handlers for:
		// - GET /api/v1/my/courses (my courses based on role)
		// - POST /api/v1/courses/:id/students (teacher enrolls students)
		// - GET /api/v1/courses/:id/students (view course students)
	}

	return router
}
