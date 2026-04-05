package api

import (
	"net/http"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"

	"github.com/gin-gonic/gin"
)

type HealthResponse struct {
	Status  string `json:"status"`
	DB      string `json:"db"`
	MinIO   string `json:"minio"`
	Message string `json:"message"`
}

func getHealthData(c *gin.Context) {
	errDB := database.HealthCheck()
	errStorage := storage.HealthCheck()

	httpStatus := http.StatusOK
	answer := HealthResponse{
		Status: "ok",
		DB:     "connected",
		MinIO:  "connected",
	}

	if errDB != nil {
		answer.DB = "disconnected"
		answer.Status = "error"
		answer.Message += "DB Error: " + errDB.Error() + "; "
		httpStatus = http.StatusInternalServerError
	}

	if errStorage != nil {
		answer.MinIO = "disconnected"
		answer.Status = "error"
		answer.Message += "Storage Error: " + errStorage.Error() + "; "
		httpStatus = http.StatusInternalServerError
	}

	c.JSON(httpStatus, answer)
}
