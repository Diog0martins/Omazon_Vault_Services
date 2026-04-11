package api

import (
	"context"
	"log"
	"net/http"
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

		// Continue to the next middleware or route handler.
		c.Next()
	}
}
