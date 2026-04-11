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
        encrypted_metadata BYTEA NOT NULL, 
        encrypted_file_key BYTEA NOT NULL,
		nonce_metadata BYTEA NOT NULL,    
		nonce_file_key BYTEA NOT NULL,       
        created_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0)
    );

    CREATE TABLE IF NOT EXISTS file_chunks (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
        chunk_index INTEGER NOT NULL,
        minio_object_key BYTEA NOT NULL,              
        nonce BYTEA NOT NULL,                         
        UNIQUE (file_id, chunk_index)
    );

    CREATE TABLE IF NOT EXISTS file_permission (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,
        user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        permission_type VARCHAR(50) NOT NULL CHECK (permission_type IN ('READ', 'WRITE')),
        encrypted_file_key BYTEA NOT NULL,            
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

// SaveUser insere ou atualiza um utilizador na base de dados.
func SaveUser(ctx context.Context, oidcSubject, email, publicKey, encryptedPrivateKey, salt string) error {
	query := `
	INSERT INTO users (oidc_subject, email, public_key, encrypted_private_key, salt) 
	VALUES ($1, $2, $3, $4, $5)
	ON CONFLICT (email) DO UPDATE 
	SET oidc_subject = EXCLUDED.oidc_subject,
	    public_key = EXCLUDED.public_key, 
	    encrypted_private_key = EXCLUDED.encrypted_private_key, 
	    salt = EXCLUDED.salt;`

	_, err := DBConn.ExecContext(ctx, query, oidcSubject, email, publicKey, encryptedPrivateKey, salt)
	return err
}

func CheckUserExists(email string) (bool, error) {
	var exists bool
	query := "SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)"

	err := DBConn.QueryRow(query, email).Scan(&exists)
	return exists, err
}

func AddFile(ctx context.Context, ownerID string, encryptedMetadata []byte, encryptedFileKey []byte, nonce_metadata []byte, nonce_file_key []byte) (string, error) {

	query := `
		INSERT INTO files (owner_id, encrypted_metadata, encrypted_file_key, nonce_metadata, nonce_file_key) 
		VALUES ($1, $2, $3, $4, $5) 
		RETURNING id;
	`

	var fileID string
	err := DBConn.QueryRowContext(ctx, query, ownerID, encryptedMetadata, encryptedFileKey, nonce_metadata, nonce_file_key).Scan(&fileID)
	if err != nil {
		return "", err
	}

	return fileID, nil
}

type FilePostgres struct {
	ID                string
	OwnerID           string
	EncryptedMetadata []byte
	EncryptedFileKey  []byte
	Metadata_nonce    []byte
	File_key_nonce    []byte
	CreatedAt         time.Time
}

func GetFileByID(ctx context.Context, fileID string, ownerID string) (FilePostgres, error) {

	// Verify match of user_id + owner_id to avoid unrestrcited acces
	query := `
		SELECT id, owner_id, encrypted_metadata, encrypted_file_key, nonce_metadata, nonce_file_key, created_at 
		FROM files 
		WHERE id = $1 AND owner_id = $2;
	`

	var f FilePostgres
	err := DBConn.QueryRowContext(ctx, query, fileID, ownerID).Scan(
		&f.ID,
		&f.OwnerID,
		&f.EncryptedMetadata,
		&f.EncryptedFileKey,
		&f.Metadata_nonce,
		&f.File_key_nonce,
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
		SELECT id, owner_id, encrypted_metadata, encrypted_file_key, nonce_metadata, nonce_file_key, created_at 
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
			&f.Metadata_nonce,
			&f.File_key_nonce,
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

func GetUserIDByEmail(ctx context.Context, email string) (string, error) {
	var id string
	query := "SELECT id FROM users WHERE email = $1"
	err := DBConn.QueryRowContext(ctx, query, email).Scan(&id)
	return id, err
}

func AddFileChunk(ctx context.Context, fileID string, chunkIndex int, minioKey []byte, nonce []byte) error {
	query := `INSERT INTO file_chunks (file_id, chunk_index, minio_object_key, nonce) VALUES ($1, $2, $3, $4)`
	_, err := DBConn.ExecContext(ctx, query, fileID, chunkIndex, minioKey, nonce)
	return err
}

type ChunkPostgres struct {
	ChunkIndex int
	MinioKey   []byte
	Nonce      []byte
}

func GetFileChunks(ctx context.Context, fileID string) ([]ChunkPostgres, error) {
	query := `SELECT chunk_index, minio_object_key, nonce FROM file_chunks WHERE file_id = $1 ORDER BY chunk_index ASC`
	rows, err := DBConn.QueryContext(ctx, query, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chunks []ChunkPostgres
	for rows.Next() {
		var c ChunkPostgres
		if err := rows.Scan(&c.ChunkIndex, &c.MinioKey, &c.Nonce); err != nil {
			return nil, err
		}
		chunks = append(chunks, c)
	}
	return chunks, nil
}

func DeleteFile(ctx context.Context, fileID string, ownerID string) error {
	query := `DELETE FROM files WHERE id = $1 AND owner_id = $2`

	result, err := DBConn.ExecContext(ctx, query, fileID, ownerID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return errors.New("file not found or access denied")
	}

	return nil
}
