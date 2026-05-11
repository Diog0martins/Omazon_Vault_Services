package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log"
	"net/http"
	"strings"

	"omazon-vault-services/server/internal/database"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

var (
	oauth2Config oauth2.Config
	oidcVerifier *oidc.IDTokenVerifier
)

// InitOIDC initializes the Google OIDC provider and prepares the OAuth2 configuration
// that will be used during the login flow.
func InitOIDC(clientID, clientSecret, redirectURL string) error {
	ctx := context.Background()

	// Create a new OIDC provider using Google's identity endpoint.
	provider, err := oidc.NewProvider(ctx, "https://accounts.google.com")
	if err != nil {
		return err
	}

	// Create a verifier to validate the ID token received from Google.
	oidcVerifier = provider.Verifier(&oidc.Config{ClientID: clientID})

	// Configure the OAuth2 client with the required settings and scopes.
	oauth2Config = oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
	}

	log.Println("[+] Google OIDC Provider initialized")
	return nil
}

// HandleLogin starts the login flow by generating a random state value
// and redirecting the user to Google's authentication page.
func HandleLogin(c *gin.Context) {
	cliPort := c.Query("cli_port")
	cliState := c.Query("cli_state")

	if cliPort == "" || cliState == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing CLI parameters for secure callback"})
		return
	}

	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate state"})
		return
	}

	state := base64.URLEncoding.EncodeToString(b)

	c.SetCookie("oauth_state", state, 300, "/", "localhost", false, true)
	c.SetCookie("cli_info", cliPort+"|"+cliState, 300, "/", "localhost", false, true)

	url := oauth2Config.AuthCodeURL(state)
	c.Redirect(http.StatusTemporaryRedirect, url)
}

// HandleCallback processes the callback received from Google after authentication.
// It exchanges the authorization code for tokens, validates the ID token,
// extracts user information, and redirects the user to the CLI application.
func HandleCallback(c *gin.Context) {
	ctx := context.Background()

	code := c.Query("code")
	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing authorization code"})
		return
	}

	returnedState := c.Query("state")
	if returnedState == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing state"})
		return
	}

	storedState, err := c.Cookie("oauth_state")
	if err != nil || storedState != returnedState {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid state"})
		return
	}

	oauth2Token, err := oauth2Config.Exchange(ctx, code)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to obtain token: " + err.Error()})
		return
	}

	rawIDToken, ok := oauth2Token.Extra("id_token").(string)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "OIDC token not found"})
		return
	}

	idToken, err := oidcVerifier.Verify(ctx, rawIDToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid JWT token: " + err.Error()})
		return
	}

	var profile struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}

	if err := idToken.Claims(&profile); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read user data"})
		return
	}

	exists, err := database.CheckUserExists(profile.Email)
	if err != nil {
		log.Printf("Error while checking user in the database: %v", err)
		exists = false
	}

	isNewStr := "false"
	userRole := "user"

	if !exists {
		isNewStr = "true"
		log.Printf("New user detected: %s. Waiting for keys from the CLI.", profile.Email)
	} else {
		log.Printf("Existing user: %s", profile.Email)
		roleFromDB, err := database.GetUserRole(ctx, profile.Email)
		if err == nil && roleFromDB != "" {
			userRole = roleFromDB
		}
	}

	cliInfo, err := c.Cookie("cli_info")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing CLI context in cookies"})
		return
	}

	parts := strings.Split(cliInfo, "|")
	if len(parts) != 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Corrupted CLI context"})
		return
	}
	cliPort, cliState := parts[0], parts[1]

	htmlForm := `
	<!DOCTYPE html>
	<html>
	<head><title>Authenticating...</title></head>
	<body onload="document.forms[0].submit()">
		<p>Authentication successful! Sending credentials securely to terminal...</p>
		<form method="POST" action="http://127.0.0.1:` + cliPort + `/">
			<input type="hidden" name="token" value="` + rawIDToken + `">
			<input type="hidden" name="is_new" value="` + isNewStr + `">
			<input type="hidden" name="role" value="` + userRole + `">
			<input type="hidden" name="state" value="` + cliState + `">
		</form>
	</body>
	</html>`

	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(htmlForm))
}

// RegisterRequest defines the expected JSON payload from the CLI
type RegisterRequest struct {
	PublicKey           string `json:"public_key" binding:"required"`
	EncryptedPrivateKey string `json:"encrypted_private_key" binding:"required"`
	Salt                string `json:"salt" binding:"required"`
}

// HandleRegister receives the cryptographic material from the CLI and saves the user in the database
func HandleRegister(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[Register Error] Invalid JSON payload from CLI: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload format"})
		return
	}

	emailStr, emailExists := c.Get("userEmail")
	subStr, subExists := c.Get("userSub")

	if !emailExists || !subExists {
		log.Printf("[Register Error] Missing identity in context. Email exists? %v | Sub exists? %v\n", emailExists, subExists)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User identity not found in context"})
		return
	}

	email := emailStr.(string)
	oidcSubject := subStr.(string)

	err := database.SaveUser(
		c.Request.Context(),
		oidcSubject,
		email,
		req.PublicKey,
		req.EncryptedPrivateKey,
		req.Salt,
	)

	if err != nil {
		log.Printf("[Register Error] Database insertion failed for %s: %v\n", email, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to register user in the database"})
		return
	}

	log.Printf("[+] User successfully registered and keys stored: %s", email)
	c.JSON(http.StatusCreated, gin.H{"message": "Tenant successfully created"})
}

// HandleGetKeys returns the cryptographic material for an existing user
func HandleGetKeys(c *gin.Context) {
	emailStr, exists := c.Get("userEmail")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User identity not found in context"})
		return
	}

	keys, err := database.GetUserKeys(c.Request.Context(), emailStr.(string))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to retrieve user keys from database"})
		return
	}

	c.JSON(http.StatusOK, keys)
}

func HandleCheckRole(c *gin.Context) {

	emailStr, exists := c.Get("userEmail")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User identity not found in context"})
		return
	}

	email := emailStr.(string)

	role, err := database.GetUserRole(c.Request.Context(), email)
	if err != nil {
		log.Printf("[Role Check Error] Failed to fetch role for %s: %v\n", email, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user role"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"role": role,
	})
}
