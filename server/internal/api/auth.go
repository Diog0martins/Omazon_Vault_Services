package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log"
	"net/http"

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
	b := make([]byte, 16)

	if _, err := rand.Read(b); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate state"})
		return
	}

	state := base64.URLEncoding.EncodeToString(b)

	// Store the state temporarily in a cookie
	c.SetCookie("oauth_state", state, 300, "/", "localhost", false, true)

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
	if !exists {
		isNewStr = "true"
		log.Printf("New user detected: %s. Waiting for keys from the CLI.", profile.Email)
	} else {
		log.Printf("Existing user: %s", profile.Email)
	}

	//cliRedirectURL := "http://localhost:9999/?token=" + rawIDToken + "&is_new=" + isNewStr
	//c.Redirect(http.StatusTemporaryRedirect, cliRedirectURL)

	// Instead of redirecting, we send an HTML form that auto-submits the token to the CLI's local server.
	htmlForm := `
	<!DOCTYPE html>
	<html>
	<head><title>Authenticating...</title></head>
	<body onload="document.forms[0].submit()">
		<p>Authentication successful! Sending credentials to terminal...</p>
		<form method="POST" action="http://localhost:9999/">
			<input type="hidden" name="token" value="` + rawIDToken + `">
			<input type="hidden" name="is_new" value="` + isNewStr + `">
		</form>
	</body>
	</html>`

	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(htmlForm))
}
