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
		return errors.New("The connection to postgres was not established")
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
    CREATE EXTENSION IF NOT EXISTS "pgcrypto";

    CREATE TABLE IF NOT EXISTS users (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        oidc_subject VARCHAR(255) UNIQUE NOT NULL,
        email VARCHAR(255) UNIQUE NOT NULL,
        public_key TEXT NOT NULL,                
        encrypted_private_key TEXT NOT NULL,                                           
        role VARCHAR(50) DEFAULT 'user',
        salt TEXT NOT NULL,           
        created_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0)
    );

    CREATE TABLE IF NOT EXISTS files (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        encrypted_metadata TEXT NOT NULL, 
        encrypted_file_key TEXT NOT NULL,
		nonce_metadata BYTEA NOT NULL,    
		nonce_file_key BYTEA NOT NULL,       
        created_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0)
    );

    CREATE TABLE IF NOT EXISTS file_chunks (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
        chunk_index INTEGER NOT NULL,
        minio_object_key TEXT NOT NULL,              
        nonce TEXT NOT NULL,                         
        UNIQUE (file_id, chunk_index)
    );

    CREATE TABLE IF NOT EXISTS file_permission (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
        user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        permission_type VARCHAR(50) NOT NULL CHECK (permission_type IN ('READ', 'WRITE')),
        encrypted_file_key TEXT NOT NULL,            
        created_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0),
        updated_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0),
        UNIQUE (file_id, user_id)
    );

    CREATE TABLE IF NOT EXISTS share_links (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
        hash_token TEXT NOT NULL UNIQUE,            
        encrypted_file_key TEXT,                     
        is_anonymous BOOLEAN DEFAULT TRUE,
        created_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0),
        expires_at TIMESTAMP(0) DEFAULT NULL
    );

    CREATE TABLE IF NOT EXISTS audit_logs (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        actor_id UUID REFERENCES users(id) ON DELETE SET NULL, 
        target_id UUID,                                                                                                                 
        action VARCHAR(100) NOT NULL,
        justification TEXT,                                                                                                             
        created_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0)
    );

    CREATE TABLE IF NOT EXISTS sessions (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        jwt_token TEXT,                                                              
        is_revoked BOOLEAN DEFAULT FALSE,
        created_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0),
        expires_at TIMESTAMP(0) NOT NULL
    );
    `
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

func CheckUserExists(email string) (bool, error) {
	var exists bool
	query := "SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)"

	err := DBConn.QueryRow(query, email).Scan(&exists)
	return exists, err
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
