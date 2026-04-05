package database

import (
	"context"
	"database/sql"
	"errors"
	"log"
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
	);
	
	CREATE TABLE IF NOT EXISTS files (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		encrypted_metadata BYTEA NOT NULL,
		encrypted_file_key BYTEA NOT NULL,
		nonce BYTEA NOT NULL,
		created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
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

func AddFile(ctx context.Context, ownerID string, encryptedMetadata []byte, encryptedFileKey []byte, nonce []byte) (string, error) {

	query := `
		INSERT INTO files (owner_id, encrypted_metadata, encrypted_file_key, nonce) 
		VALUES ($1, $2, $3, $4) 
		RETURNING id;
	`

	var fileID string
	err := DBConn.QueryRowContext(ctx, query, ownerID, encryptedMetadata, encryptedFileKey, nonce).Scan(&fileID)
	if err != nil {
		return "", err
	}

	return fileID, nil
}

type FilePostgres struct {
	ID                string
	OwnerID           int
	EncryptedMetadata []byte
	EncryptedFileKey  []byte
	Nonce             []byte
	CreatedAt         time.Time
}

func GetFileByID(ctx context.Context, fileID string, ownerID string) (FilePostgres, error) {

	// Verify match of user_id + owner_id to avoid unrestrcited acces
	query := `
		SELECT id, owner_id, encrypted_metadata, encrypted_file_key, nonce, created_at 
		FROM files 
		WHERE id = $1 AND owner_id = $2;
	`

	var f FilePostgres
	err := DBConn.QueryRowContext(ctx, query, fileID, ownerID).Scan(
		&f.ID,
		&f.OwnerID,
		&f.EncryptedMetadata,
		&f.EncryptedFileKey,
		&f.Nonce,
		&f.CreatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return FilePostgres{}, errors.New("file not found or without access")
		}
		return FilePostgres{}, err
	}

	return f, nil
}

func GetAllUserFiles(ctx context.Context, ownerID string) ([]FilePostgres, error) {
	query := `
		SELECT id, owner_id, encrypted_metadata, encrypted_file_key, nonce, created_at 
		FROM files 
		WHERE owner_id = $1;
	`

	rows, err := DBConn.QueryContext(ctx, query, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	files := make([]FilePostgres, 0)

	for rows.Next() {
		var f FilePostgres

		err := rows.Scan(
			&f.ID,
			&f.OwnerID,
			&f.EncryptedMetadata,
			&f.EncryptedFileKey,
			&f.Nonce,
			&f.CreatedAt,
		)

		if err != nil {
			log.Printf("Error reading database line: %v", err)
			return nil, err
		}

		files = append(files, f)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return files, nil
}
