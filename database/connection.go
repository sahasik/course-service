package database

import (
	"fmt"
	"log"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"gitlab.com/nodiviti/course-service/config"
	"gitlab.com/nodiviti/course-service/models"
)

var (
	DB *gorm.DB
)

func InitDatabase(cfg *config.Config) error {
	// PostgreSQL connection string (same database as user-service)
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
		cfg.Database.Host,
		cfg.Database.User,
		cfg.Database.Password,
		cfg.Database.Name, // pesantren_system - same as user-service!
		cfg.Database.Port,
		cfg.Database.SSLMode,
	)

	// GORM config
	var gormLogger logger.Interface
	if cfg.GinMode == "debug" {
		gormLogger = logger.Default.LogMode(logger.Info) // Show SQL queries in debug mode
	} else {
		gormLogger = logger.Default.LogMode(logger.Error)
	}

	var err error
	DB, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: gormLogger,
		NowFunc: func() time.Time {
			return time.Now().In(time.FixedZone("WIB", 7*3600)) // UTC+7 for Indonesia
		},
	})

	if err != nil {
		return fmt.Errorf("failed to connect to database: %v", err)
	}

	// Get underlying SQL DB for connection pool configuration
	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %v", err)
	}

	// Configure connection pool
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	// Test connection
	if err = sqlDB.Ping(); err != nil {
		return fmt.Errorf("failed to ping database: %v", err)
	}

	log.Println("✅ Connected to PostgreSQL with GORM (Course Service)")
	log.Printf("📊 Database: %s (shared with user-service)", cfg.Database.Name)
	return nil
}

// AutoMigrate runs database migrations for course tables
func AutoMigrate() error {
	log.Println("🔄 Running GORM auto-migrations for course tables...")

	// Auto migrate course-related tables
	err := DB.AutoMigrate(
		&models.Course{},
		&models.CourseTeacher{},
		&models.CourseStudent{},
		// Note: No Class table for now, focus on courses first
	)
	if err != nil {
		return fmt.Errorf("failed to auto-migrate course tables: %v", err)
	}

	// Create additional indexes for performance
	err = createAdditionalIndexes()
	if err != nil {
		return fmt.Errorf("failed to create additional indexes: %v", err)
	}

	log.Println("✅ GORM auto-migration completed successfully (course tables)")
	return nil
}

// createAdditionalIndexes creates additional database indexes for performance
func createAdditionalIndexes() error {
	// Composite indexes for common course queries
	indexes := []string{
		// Course indexes
		"CREATE INDEX IF NOT EXISTS idx_courses_name_active ON courses(name, is_active) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_courses_code_active ON courses(code, is_active) WHERE deleted_at IS NULL",
		"CREATE INDEX IF NOT EXISTS idx_courses_created_by ON courses(created_by) WHERE deleted_at IS NULL",

		// CourseTeacher indexes
		"CREATE INDEX IF NOT EXISTS idx_course_teachers_course_teacher ON course_teachers(course_id, teacher_id)",
		"CREATE INDEX IF NOT EXISTS idx_course_teachers_teacher_primary ON course_teachers(teacher_id, is_primary)",
		"CREATE INDEX IF NOT EXISTS idx_course_teachers_class_level ON course_teachers(class_level) WHERE class_level IS NOT NULL",

		// CourseStudent indexes
		"CREATE INDEX IF NOT EXISTS idx_course_students_course_student ON course_students(course_id, student_id)",
		"CREATE INDEX IF NOT EXISTS idx_course_students_student_status ON course_students(student_id, enrollment_status)",
		"CREATE INDEX IF NOT EXISTS idx_course_students_class_level ON course_students(class_level)",
		"CREATE INDEX IF NOT EXISTS idx_course_students_enrolled_at ON course_students(enrolled_at)",
	}

	for _, indexSQL := range indexes {
		result := DB.Exec(indexSQL)
		if result.Error != nil {
			log.Printf("Warning: Failed to create index: %v", result.Error)
			// Continue with other indexes
		}
	}

	log.Println("✅ Additional indexes created for course tables")
	return nil
}

// SeedData creates initial course data (optional)
func SeedData() error {
	log.Println("🌱 Checking for course seed data...")

	// Check if we have any courses
	var courseCount int64
	DB.Model(&models.Course{}).Count(&courseCount)

	if courseCount == 0 {
		log.Println("🌱 Creating sample courses...")

		// Create sample courses (common subjects)
		sampleCourses := []models.Course{
			{
				Name:        "Matematika",
				Code:        "MATH",
				Description: "Mata pelajaran matematika untuk semua tingkatan",
				IsActive:    true,
				CreatedBy:   1, // Assuming admin user ID = 1 exists from user-service
			},
			{
				Name:        "Bahasa Indonesia",
				Code:        "BIND",
				Description: "Mata pelajaran Bahasa Indonesia",
				IsActive:    true,
				CreatedBy:   1,
			},
			{
				Name:        "Bahasa Inggris",
				Code:        "BING",
				Description: "Mata pelajaran Bahasa Inggris",
				IsActive:    true,
				CreatedBy:   1,
			},
			{
				Name:        "Ilmu Pengetahuan Alam",
				Code:        "IPA",
				Description: "Mata pelajaran IPA (Fisika, Kimia, Biologi)",
				IsActive:    true,
				CreatedBy:   1,
			},
			{
				Name:        "Ilmu Pengetahuan Sosial",
				Code:        "IPS",
				Description: "Mata pelajaran IPS (Sejarah, Geografi, Ekonomi)",
				IsActive:    true,
				CreatedBy:   1,
			},
			{
				Name:        "Pendidikan Agama Islam",
				Code:        "PAI",
				Description: "Mata pelajaran Pendidikan Agama Islam",
				IsActive:    true,
				CreatedBy:   1,
			},
		}

		// Insert sample courses
		for _, course := range sampleCourses {
			result := DB.Create(&course)
			if result.Error != nil {
				log.Printf("Warning: Failed to create course %s: %v", course.Name, result.Error)
			} else {
				log.Printf("✅ Created course: %s (%s)", course.Name, course.Code)
			}
		}

		log.Printf("✅ Sample courses created")
	} else {
		log.Printf("⏭️  Found %d existing courses, skipping seed data", courseCount)
	}

	return nil
}

// GetDB returns the GORM database instance
func GetDB() *gorm.DB {
	return DB
}

// Close closes the database connection
func Close() error {
	if DB != nil {
		sqlDB, err := DB.DB()
		if err != nil {
			return err
		}

		err = sqlDB.Close()
		if err != nil {
			return err
		}

		log.Println("📦 Database connection closed (Course Service)")
	}
	return nil
}

// HealthCheck checks database connectivity
func HealthCheck() error {
	if DB == nil {
		return fmt.Errorf("database connection is nil")
	}

	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %v", err)
	}

	return sqlDB.Ping()
}
