package api

import (
	"io"
	"log"
	"os"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
)

type RedactingWriter struct {
	Out io.Writer
}

var (
	emailRegex = regexp.MustCompile(`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`)
	jwtRegex   = regexp.MustCompile(`Bearer\s+([a-zA-Z0-9\-_]+\.[a-zA-Z0-9\-_]+\.[a-zA-Z0-9\-_]+)`)
)

func maskSensitiveData(input string) string {
	if input == "" {
		return input
	}

	masked := jwtRegex.ReplaceAllString(input, "Bearer [REDACTED_TOKEN]")
	masked = emailRegex.ReplaceAllString(masked, "[REDACTED_EMAIL]")

	return masked
}

func RedactedLoggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		rawQuery := c.Request.URL.RawQuery
		c.Next()
		latency := time.Since(start)
		clientIP := c.ClientIP()
		method := c.Request.Method
		statusCode := c.Writer.Status()
		errorMessage := c.Errors.ByType(gin.ErrorTypePrivate).String()
		safePath := maskSensitiveData(path)
		safeQuery := maskSensitiveData(rawQuery)

		if safeQuery != "" {
			safePath = safePath + "?" + safeQuery
		}

		if errorMessage != "" {
			log.Printf("[API-SEC] %3d | %13v | %15s | %-7s %s | ERROR: %s",
				statusCode, latency, clientIP, method, safePath, errorMessage)
		} else {
			log.Printf("[API-SEC] %3d | %13v | %15s | %-7s %s",
				statusCode, latency, clientIP, method, safePath)
		}
	}
}

func (w *RedactingWriter) Write(p []byte) (n int, err error) {
	masked := maskSensitiveData(string(p))
	_, err = w.Out.Write([]byte(masked))
	if err != nil {
		return 0, err
	}

	return len(p), nil
}

func InitGlobalLogger() {
	log.SetOutput(&RedactingWriter{
		Out: os.Stdout,
	})
	log.Println("[+] Global Security Logging Initialized.")
}
