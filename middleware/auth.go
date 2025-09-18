// course-service/middleware/auth.go - Authentication & Authorization Middleware
package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"gitlab.com/nodiviti/course-service/config"
)

// UserClaims represents the user information from auth service
type UserClaims struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	FullName string `json:"full_name,omitempty"`

	// Role-specific data
	EmployeeID *string `json:"employee_id,omitempty"` // Teacher
	StudentID  *string `json:"student_id,omitempty"`  // Student
	ClassLevel *string `json:"class_level,omitempty"` // Student's class
}

// AuthResponse represents the response from auth service
type AuthResponse struct {
	Valid bool        `json:"valid"`
	User  *UserClaims `json:"user,omitempty"`
	Error string      `json:"error,omitempty"`
}

// AuthMiddleware validates JWT tokens with auth service
func AuthMiddleware(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Extract token from Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Authorization header required",
			})
			c.Abort()
			return
		}

		// Check Bearer prefix
		tokenParts := strings.Split(authHeader, " ")
		if len(tokenParts) != 2 || tokenParts[0] != "Bearer" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid authorization format. Use: Bearer <token>",
			})
			c.Abort()
			return
		}

		token := tokenParts[1]

		// Verify token with auth service
		user, err := verifyTokenWithAuthService(cfg, token)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid or expired token",
			})
			c.Abort()
			return
		}

		// Store user information in context
		c.Set("user_id", user.ID)
		c.Set("user_role", user.Role)
		c.Set("user_data", user)
		c.Set("username", user.Username)

		c.Next()
	}
}

// AdminOnly middleware - only allows admin users
func AdminOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, exists := c.Get("user_role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "User role not found in context",
			})
			c.Abort()
			return
		}

		if role != "admin" {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "Admin access required",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// TeacherOnly middleware - allows admin and teacher users
func TeacherOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, exists := c.Get("user_role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "User role not found in context",
			})
			c.Abort()
			return
		}

		roleStr := role.(string)
		if roleStr != "admin" && roleStr != "teacher" {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "Teacher or admin access required",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// StudentOnly middleware - allows admin, teacher, and student users (for student endpoints)
func StudentOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, exists := c.Get("user_role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "User role not found in context",
			})
			c.Abort()
			return
		}

		roleStr := role.(string)
		if roleStr != "admin" && roleStr != "teacher" && roleStr != "student" {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "Access denied",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// verifyTokenWithAuthService verifies JWT token with auth service
func verifyTokenWithAuthService(cfg *config.Config, token string) (*UserClaims, error) {
	// Create request payload
	payload := map[string]string{
		"token": token,
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal payload: %v", err)
	}

	// Create HTTP request
	ctx, cancel := context.WithTimeout(context.Background(), cfg.AuthService.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(
		ctx,
		"POST",
		cfg.AuthService.URL+"/api/v1/auth/verify",
		bytes.NewBuffer(payloadBytes),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")

	// Send request
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request to auth service: %v", err)
	}
	defer resp.Body.Close()

	// Parse response
	var authResp AuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&authResp); err != nil {
		return nil, fmt.Errorf("failed to decode auth response: %v", err)
	}

	// Check if token is valid
	if !authResp.Valid {
		return nil, fmt.Errorf("token validation failed: %s", authResp.Error)
	}

	if authResp.User == nil {
		return nil, fmt.Errorf("user data not provided by auth service")
	}

	return authResp.User, nil
}

// GetUserFromContext extracts user data from gin context
func GetUserFromContext(c *gin.Context) (*UserClaims, error) {
	userData, exists := c.Get("user_data")
	if !exists {
		return nil, fmt.Errorf("user data not found in context")
	}

	user, ok := userData.(*UserClaims)
	if !ok {
		return nil, fmt.Errorf("invalid user data type in context")
	}

	return user, nil
}

// RequireRole creates a middleware that requires specific roles
func RequireRole(allowedRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, exists := c.Get("user_role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "User role not found in context",
			})
			c.Abort()
			return
		}

		roleStr := role.(string)
		for _, allowedRole := range allowedRoles {
			if roleStr == allowedRole {
				c.Next()
				return
			}
		}

		c.JSON(http.StatusForbidden, gin.H{
			"error": fmt.Sprintf("Access denied. Required roles: %v", allowedRoles),
		})
		c.Abort()
	}
}

// OptionalAuth middleware - sets user data if token is provided but doesn't require it
func OptionalAuth(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.Next()
			return
		}

		tokenParts := strings.Split(authHeader, " ")
		if len(tokenParts) != 2 || tokenParts[0] != "Bearer" {
			c.Next()
			return
		}

		token := tokenParts[1]
		user, err := verifyTokenWithAuthService(cfg, token)
		if err != nil {
			// Invalid token, but continue without auth
			c.Next()
			return
		}

		// Store user information in context
		c.Set("user_id", user.ID)
		c.Set("user_role", user.Role)
		c.Set("user_data", user)
		c.Set("username", user.Username)

		c.Next()
	}
}
