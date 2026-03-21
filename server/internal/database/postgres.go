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
