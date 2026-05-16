# --- Stage 1: Builder ---
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy the code
COPY server/ ./server/ 

# Compile the binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o api-server ./server/cmd/api/main.go

# --- Stage 2: Final Image ---
FROM alpine:3.19

# Create a non-root user (security purposes) 
RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

# install certificates 
RUN apk --no-cache add ca-certificates

# Copy binary
COPY --from=builder /app/api-server .

# Change the user
USER appuser:appgroup

# Expose the port
EXPOSE 8080

# Start running
CMD ["./api-server"]
