package file

import (
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Delete Resquest for now has no requests or responses

func DeleteFile(c *gin.Context) {
	file_id, err := strconv.Atoi(c.Param("id"))

	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "User ID not valid"})

		return
	}
	log.Println("Deleting File", file_id)

}
