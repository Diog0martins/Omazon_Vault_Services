package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var DBConn *sql.DB

func InitDB(connString string) error {
	var err error

	DBConn, err = sql.Open("pgx", connString)
	if err != nil {
		return err
	}

	return DBConn.Ping()
}

func HealthCheck() error {
	// Verify if connection is Up
	if DBConn == nil {
		return errors.New("the connection to postgres was not established")
	}

	// Context for timeout
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Ping postgres for health check
	err := DBConn.PingContext(ctx)
	if err != nil {
		return err
	}

	return nil
}
