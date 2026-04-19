package api

import (
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"

	"github.com/gin-gonic/gin"
)

type SetupAdminRequest struct {
	Email          string `json:"email" binding:"required"`
	BootstrapToken string `json:"bootstrap_token" binding:"required"`
}

func SetupAdminHandler(c *gin.Context) {

	if BootstrapToken == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "O sistema já foi inicializado. Registo bloqueado."})
		return
	}

	var req SetupAdminRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid Data " + err.Error()})
		return
	}

	if req.BootstrapToken != BootstrapToken {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid Token"})
		return
	}
	ctx := c.Request.Context()

	err := database.CreateFirstAdmin(ctx, req.Email)

	if err != nil {
		log.Printf("DB Error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error saving the data"})
		return
	}

	BootstrapToken = ""
	log.Printf("Token destroyed")

	c.String(http.StatusCreated, "Admin created with success")
}
