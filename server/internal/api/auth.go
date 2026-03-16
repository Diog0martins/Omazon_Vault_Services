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

func InitOIDC(clientID, clientSecret, redirectURL string) error {
	ctx := context.Background()

	provider, err := oidc.NewProvider(ctx, "https://accounts.google.com")
	if err != nil {
		return err
	}

	oidcVerifier = provider.Verifier(&oidc.Config{ClientID: clientID})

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

func HandleLogin(c *gin.Context) {
	b := make([]byte, 16)
	rand.Read(b)
	state := base64.URLEncoding.EncodeToString(b)

	url := oauth2Config.AuthCodeURL(state)
	c.Redirect(http.StatusTemporaryRedirect, url)
}

func HandleCallback(c *gin.Context) {
	ctx := context.Background()

	code := c.Query("code")
	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Código de autorização em falta"})
		return
	}

	oauth2Token, err := oauth2Config.Exchange(ctx, code)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao obter token: " + err.Error()})
		return
	}

	rawIDToken, ok := oauth2Token.Extra("id_token").(string)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Token OIDC não encontrado"})
		return
	}

	idToken, err := oidcVerifier.Verify(ctx, rawIDToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Token JWT inválido: " + err.Error()})
		return
	}

	var profile struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}

	if err := idToken.Claims(&profile); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao ler dados do utilizador"})
		return
	}

	err = database.SaveUser(profile.Email, profile.Name)
	if err != nil {
		log.Printf(" Erro ao guardar utilizador na BD: %v", err)
	} else {
		log.Printf(" Utilizador %s guardado/atualizado na BD com sucesso!", profile.Email)
	}

	cliRedirectURL := "http://localhost:9999/?token=" + rawIDToken
	c.Redirect(http.StatusTemporaryRedirect, cliRedirectURL)
}
