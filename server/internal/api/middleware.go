package api

import (
	"context"
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"
	"strings"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware validates the Authorization header, verifies the OIDC token,
// extracts the user's email from the token claims, and stores it in the request context.
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Read the Authorization header sent by the client.
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			log.Println("[Auth Error] Access denied: missing Authorization header")
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Access denied: missing authentication token"})
			c.Abort()
			return
		}

		// The expected format is: Bearer <token>
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			log.Println("[Auth Error] Invalid token format. Expected 'Bearer <token>'")
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token format."})
			c.Abort()
			return
		}

		tokenString := parts[1]

		// Verify the received token using the configured OIDC verifier.
		idToken, err := oidcVerifier.Verify(context.Background(), tokenString)
		if err != nil {
			log.Printf("[Auth Error] Token verification failed: %v\n", err)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired token."})
			c.Abort()
			return
		}

		// Extract the email claim from the verified token.
		var claims struct {
			Email   string `json:"email"`
			Subject string `json:"sub"`
		}

		if err := idToken.Claims(&claims); err != nil {
			log.Printf("[Auth Error] Failed to read claims from token: %v\n", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read token data"})
			c.Abort()
			return
		}

		// Store the authenticated user's email in the Gin context
		// so it can be accessed by the next handlers.
		c.Set("userEmail", claims.Email)
		c.Set("userSub", claims.Subject)

		var userID string
		var userRole string

		query := `SELECT id, role FROM users WHERE email = $1`
		dbErr := database.DBConn.QueryRowContext(c.Request.Context(), query, claims.Email).Scan(&userID, &userRole)

		if dbErr != nil {

			userRole = "user"
		}

		c.Set("user_id", userID)
		c.Set("user_role", userRole)

		c.Next()
	}
}

// RequireFilePermission is a middleware that enforces authorization checks on file operations.
func RequireFilePermission(requiredPerm string) gin.HandlerFunc {
	return func(c *gin.Context) {
		fileID := c.Param("id")
		if fileID == "" {
			c.Next()
			return
		}

		userEmail, exists := c.Get("userEmail")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Access denied: unauthenticated"})
			c.Abort()
			return
		}

		userID, err := database.GetUserIDByEmail(c.Request.Context(), userEmail.(string))
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
			c.Abort()
			return
		}

		perm, err := database.CheckFilePermission(c.Request.Context(), fileID, userID)
		if err != nil {
			log.Printf("[AUTHZ] Access denied for user %s on file %s", userEmail, fileID)
			c.JSON(http.StatusForbidden, gin.H{"error": "Access denied for this file"})
			c.Abort()
			return
		}

		if perm == "OWNER" {
			c.Next()
			return
		}

		if requiredPerm == "OWNER" && perm != "OWNER" {
			c.JSON(http.StatusForbidden, gin.H{"error": "Only the file owner can perform this action"})
			c.Abort()
			return
		}

		if requiredPerm == "WRITE" && perm != "WRITE" {
			c.JSON(http.StatusForbidden, gin.H{"error": "Requires WRITE permission"})
			c.Abort()
			return
		}

		if requiredPerm == "READ" && (perm != "READ" && perm != "WRITE") {
			c.JSON(http.StatusForbidden, gin.H{"error": "Requires READ permission"})
			c.Abort()
			return
		}

		c.Next()
	}
}

func AdminOnly() gin.HandlerFunc {
	return func(c *gin.Context) {

		role, exists := c.Get("user_role")

		if !exists || role != "admin" {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "Access Denied: Administrator privileges required.",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}
