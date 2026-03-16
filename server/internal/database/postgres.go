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

func CreateSchema() error {
	query := `
	CREATE TABLE IF NOT EXISTS users (
		id SERIAL PRIMARY KEY,
		email VARCHAR(255) UNIQUE NOT NULL,
		name VARCHAR(255) NOT NULL,
		last_login TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
	);`

	_, err := DBConn.Exec(query)
	return err
}

func SaveUser(email, name string) error {
	query := `
	INSERT INTO users (email, name, last_login) 
	VALUES ($1, $2, CURRENT_TIMESTAMP)
	ON CONFLICT (email) DO UPDATE 
	SET name = EXCLUDED.name, last_login = CURRENT_TIMESTAMP;`

	_, err := DBConn.Exec(query, email, name)
	return err
}
