package tests

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"omazon-vault-services/server/internal/api"
	"omazon-vault-services/server/internal/api/file"
	"omazon-vault-services/server/internal/config"
	"omazon-vault-services/server/internal/database"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4/testutils/assert"
	"github.com/go-jose/go-jose/v4/testutils/require"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
)

func injectUser(email string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var role string
		err := database.DBConn.QueryRowContext(c.Request.Context(),
			"SELECT role FROM users WHERE email = $1", email,
		).Scan(&role)

		if err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}

		c.Set("userEmail", email)
		c.Set("user_role", role)
		c.Next()
	}
}
func seedUser(t *testing.T, ctx context.Context, suffix string) (string, string) {
	t.Helper()
	email := fmt.Sprintf("testuser-%s-%d@example.com", suffix, time.Now().UnixNano())
	err := database.SaveUser(ctx, uuid.NewString(), email, "pub-key", "enc-priv-key", "salt")
	require.NoError(t, err)

	id, err := database.GetUserIDByEmail(ctx, email)
	require.NoError(t, err)

	return id, email
}

func seedFile(t *testing.T, ctx context.Context, ownerID string) string {
	t.Helper()
	fileID, err := database.AddFile(
		ctx, ownerID,
		[]byte("encrypted-metadata"),
		[]byte("encrypted-file-key"),
		[]byte("nonce-meta-000000"),
		[]byte("nonce-key-0000000"),
		nil, 1,
	)
	require.NoError(t, err)

	return fileID
}

func TestDownloadFile_UnauthorizedUser(t *testing.T) {
	err := godotenv.Load("../../../.env")
	if err != nil {
		log.Println("Warning: Could not load .env file. Falling back to system environment variables.")
	}

	cfg := config.LoadConfig()

	err = database.InitDB(cfg.DBConnString)
	if err != nil {
		//t.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}

	err = database.CreateSchema()
	if err != nil {
		//t.Fatalf("Failed to create database schema: %v", err)
	}

	ctx := context.Background()

	ownerID, ownerEmail := seedUser(t, ctx, "owner")
	t.Cleanup(func() { database.DeleteUserCompletely(ctx, ownerEmail) })

	_, attackerEmail := seedUser(t, ctx, "attacker")
	t.Cleanup(func() { database.DeleteUserCompletely(ctx, attackerEmail) })

	fileID := seedFile(t, ctx, ownerID)
	t.Cleanup(func() { database.DeleteFile(ctx, fileID, ownerID) })

	gin.SetMode(gin.TestMode)
	r := gin.New()

	r.Use(injectUser(attackerEmail))
	r.Use(api.RequireFilePermission("READ"))
	r.GET("/files/:id", file.DownloadFile)

	req := httptest.NewRequest(http.MethodGet, "/files/"+fileID, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Log("Response body:", w.Body.String())
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestDownloadPublicFile_InvalidShareToken(t *testing.T) {
	err := godotenv.Load("../../../.env")
	if err != nil {
		log.Println("Warning: Could not load .env file. Falling back to system environment variables.")
	}

	cfg := config.LoadConfig()

	err = database.InitDB(cfg.DBConnString)
	if err != nil {
		//t.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}

	err = database.CreateSchema()
	if err != nil {
		//t.Fatalf("Failed to create database schema: %v", err)
	}

	ctx := context.Background()

	ownerID, ownerEmail := seedUser(t, ctx, "owner")
	t.Cleanup(func() { database.DeleteUserCompletely(ctx, ownerEmail) })

	fileID := seedFile(t, ctx, ownerID)
	t.Cleanup(func() { database.DeleteFile(ctx, fileID, ownerID) })

	forgedShareToken := uuid.NewString()

	gin.SetMode(gin.TestMode)
	r := gin.New()

	r.GET("/api/public-links/:id", file.DownloadPublicFile)

	req := httptest.NewRequest(http.MethodGet, "/api/public-links/"+forgedShareToken, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Log("Response body:", w.Body.String())
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestDeleteUser_UnauthorizedRole(t *testing.T) {
	err := godotenv.Load("../../../.env")
	if err != nil {
		log.Println("Warning: Could not load .env file. Falling back to system environment variables.")
	}

	cfg := config.LoadConfig()

	err = database.InitDB(cfg.DBConnString)
	if err != nil {
		t.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}

	ctx := context.Background()

	_, victimEmail := seedUser(t, ctx, "victim")
	t.Cleanup(func() { database.DeleteUserCompletely(ctx, victimEmail) })

	_, attackerEmail := seedUser(t, ctx, "attacker")
	t.Cleanup(func() { database.DeleteUserCompletely(ctx, attackerEmail) })

	gin.SetMode(gin.TestMode)
	r := gin.New()

	r.Use(injectUser(attackerEmail))
	r.DELETE("/api/admin/users/:email", api.AdminOnly(), api.AdminDeleteUser)

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/users/"+victimEmail, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Log("Response body:", w.Body.String())
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestSetupAdmin_TokenCanOnlyBeUsedOnce(t *testing.T) {
	err := godotenv.Load("../../../.env")
	if err != nil {
		log.Println("Warning: Could not load .env file. Falling back to system environment variables.")
	}

	cfg := config.LoadConfig()

	err = database.InitDB(cfg.DBConnString)
	if err != nil {
		t.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}

	ctx := context.Background()

	_, adminEmail := seedUser(t, ctx, "admin")
	t.Cleanup(func() { database.DeleteUserCompletely(ctx, adminEmail) })

	api.BootstrapToken = "test-bootstrap-token"

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/setup-admin", api.SetupAdminHandler)

	body := fmt.Sprintf(`{"email": "%s", "bootstrap_token": "test-bootstrap-token"}`, adminEmail)

	req1 := httptest.NewRequest(http.MethodPost, "/api/setup-admin", strings.NewReader(body))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	t.Log("First attempt body:", w1.Body.String())
	assert.Equal(t, http.StatusCreated, w1.Code)

	req2 := httptest.NewRequest(http.MethodPost, "/api/setup-admin", strings.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	t.Log("Second attempt body:", w2.Body.String())
	assert.Equal(t, http.StatusForbidden, w2.Code)
}

func TestSetupAdmin_InvalidToken(t *testing.T) {
	err := godotenv.Load("../../../.env")
	if err != nil {
		log.Println("Warning: Could not load .env file. Falling back to system environment variables.")
	}

	cfg := config.LoadConfig()

	err = database.InitDB(cfg.DBConnString)
	if err != nil {
		t.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}

	ctx := context.Background()

	_, adminEmail := seedUser(t, ctx, "admin")
	t.Cleanup(func() { database.DeleteUserCompletely(ctx, adminEmail) })

	api.BootstrapToken = "token-correto"
	t.Cleanup(func() { api.BootstrapToken = "" })

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/setup-admin", api.SetupAdminHandler)

	body := fmt.Sprintf(`{"email": "%s", "bootstrap_token": "token-errado"}`, adminEmail)

	req := httptest.NewRequest(http.MethodPost, "/api/setup-admin", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	t.Log("Response body:", w.Body.String())
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}
