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
        parent_id UUID REFERENCES files(id) ON DELETE CASCADE,
        version INTEGER DEFAULT 1,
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
		nonce_file_key BYTEA NOT NULL,           
        created_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0),
        updated_at TIMESTAMP(0) DEFAULT CURRENT_TIMESTAMP(0),
        UNIQUE (file_id, user_id)
    );

    CREATE TABLE IF NOT EXISTS share_links (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
        file_id UUID NOT NULL REFERENCES files(id) ON DELETE CASCADE,            
        encrypted_file_key BYTEA NOT NULL, 
		nonce_file_key BYTEA NOT NULL,                    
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

func AddFile(ctx context.Context, ownerID string, encryptedMetadata []byte, encryptedFileKey []byte, nonce_metadata []byte, nonce_file_key []byte, parentID *string, version int) (string, error) {

	query := `
		INSERT INTO files (owner_id, encrypted_metadata, encrypted_file_key, nonce_metadata, nonce_file_key, parent_id, version) 
		VALUES ($1, $2, $3, $4, $5, $6, $7) 
		RETURNING id;
	`

	var fileID string
	err := DBConn.QueryRowContext(ctx, query, ownerID, encryptedMetadata, encryptedFileKey, nonce_metadata, nonce_file_key, parentID, version).Scan(&fileID)
	if err != nil {
		return "", err
	}

	return fileID, nil
}

type FilePostgres struct {
	ID                string
	OwnerID           string
	ParentID          *string // Pointer to allow NULL values
	Version           int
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

// GetAllUserFiles retrieves a paginated list of user files, ordered by newest first.
func GetAllUserFiles(ctx context.Context, ownerID string, limit int, offset int) ([]FilePostgres, error) {
	query := `
		SELECT id, owner_id, parent_id, version, encrypted_metadata, encrypted_file_key, nonce_metadata, nonce_file_key, created_at 
		FROM files 
		WHERE owner_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3;
	`

	rows, err := DBConn.QueryContext(ctx, query, ownerID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	files := make([]FilePostgres, 0)

	for rows.Next() {
		var f FilePostgres

		err := rows.Scan(
			&f.ID, &f.OwnerID, &f.ParentID, &f.Version,
			&f.EncryptedMetadata, &f.EncryptedFileKey,
			&f.Metadata_nonce, &f.File_key_nonce,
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

type FilePermissionPostgres struct {
	EncryptedFileKey []byte
	FileKeyNonce     []byte
}

func GetPublicKey(ctx context.Context, email string) (string, error) {
	var publicKey string

	query := "SELECT public_key FROM users WHERE email = $1"

	err := DBConn.QueryRowContext(ctx, query, email).Scan(&publicKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", errors.New("utilizador não encontrado")
		}
		return "", err
	}

	return publicKey, nil
}

func GetSharedPermission(ctx context.Context, fileID string, userID string) (FilePermissionPostgres, error) {
	query := `
        SELECT encrypted_file_key, nonce_file_key 
        FROM file_permission 
        WHERE file_id = $1 AND user_id = $2;
    `

	var p FilePermissionPostgres
	err := DBConn.QueryRowContext(ctx, query, fileID, userID).Scan(
		&p.EncryptedFileKey,
		&p.FileKeyNonce,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return FilePermissionPostgres{}, errors.New("no shared permission found")
		}
		return FilePermissionPostgres{}, err
	}

	return p, nil
}

func GetFileByIDOnly(ctx context.Context, fileID string) (FilePostgres, error) {
	query := `
        SELECT id, owner_id, encrypted_metadata, nonce_metadata, created_at 
        FROM files 
        WHERE id = $1;
    `

	var f FilePostgres
	err := DBConn.QueryRowContext(ctx, query, fileID).Scan(
		&f.ID,
		&f.OwnerID,
		&f.EncryptedMetadata,
		&f.Metadata_nonce,
		&f.CreatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return FilePostgres{}, errors.New("file not found")
		}
		return FilePostgres{}, err
	}

	return f, nil
}

func AddFilePermission(ctx context.Context, fileID, userID, permType string, encKey, nonce []byte) error {
	query := `
        INSERT INTO file_permission (file_id, user_id, permission_type, encrypted_file_key, nonce_file_key)
        VALUES ($1, $2, $3, $4, $5)
        ON CONFLICT (file_id, user_id) DO UPDATE 
        SET encrypted_file_key = EXCLUDED.encrypted_file_key,
            nonce_file_key = EXCLUDED.nonce_file_key,
            updated_at = CURRENT_TIMESTAMP(0);
    `
	_, err := DBConn.ExecContext(ctx, query, fileID, userID, permType, encKey, nonce)
	return err
}

func GetAllSharedWithMe(ctx context.Context, userID string) ([]FilePostgres, error) {
	query := `
        SELECT f.id, f.owner_id, f.encrypted_metadata, fp.encrypted_file_key, 
               f.nonce_metadata, fp.nonce_file_key, f.created_at
        FROM files f
        JOIN file_permission fp ON f.id = fp.file_id
        WHERE fp.user_id = $1;
    `

	rows, err := DBConn.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	files := make([]FilePostgres, 0)
	for rows.Next() {
		var f FilePostgres
		err := rows.Scan(
			&f.ID, &f.OwnerID, &f.EncryptedMetadata,
			&f.EncryptedFileKey, &f.Metadata_nonce,
			&f.File_key_nonce, &f.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

type ShareLinkPostgres struct {
	ID               string
	FileID           string
	HashToken        string
	EncryptedFileKey []byte
	FileKeyNonce     []byte
}

func GetShareLinkByID(ctx context.Context, linkID string) (ShareLinkPostgres, error) {
	query := `
		SELECT id, file_id, encrypted_file_key, nonce_file_key 
		FROM share_links 
		WHERE id = $1;
	`
	var sl ShareLinkPostgres
	err := DBConn.QueryRowContext(ctx, query, linkID).Scan(
		&sl.ID,
		&sl.FileID,
		&sl.EncryptedFileKey,
		&sl.FileKeyNonce,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ShareLinkPostgres{}, errors.New("Link Expired or Not Found")
		}
		return ShareLinkPostgres{}, err
	}
	return sl, nil
}

func AddPublicLink(ctx context.Context, linkID, fileID string, encKey, nonce []byte) error {
	query := `
		INSERT INTO share_links (id, file_id, encrypted_file_key, nonce_file_key)
		VALUES ($1, $2, $3, $4)
	`

	_, err := DBConn.ExecContext(ctx, query, linkID, fileID, encKey, nonce)

	if err != nil {
		return err
	}

	return nil
}

func CheckFilePermission(ctx context.Context, fileID string, userID string) (string, error) {
	var ownerID string
	err := DBConn.QueryRowContext(ctx, "SELECT owner_id FROM files WHERE id = $1", fileID).Scan(&ownerID)
	if err != nil {
		return "", errors.New("file not found")
	}
	if ownerID == userID {
		return "OWNER", nil
	}

	var permType string
	err = DBConn.QueryRowContext(ctx, "SELECT permission_type FROM file_permission WHERE file_id = $1 AND user_id = $2", fileID, userID).Scan(&permType)
	if err != nil {
		return "", errors.New("access denied")
	}

	return permType, nil
}

type UserKeys struct {
	PublicKey           string `json:"public_key"`
	EncryptedPrivateKey string `json:"encrypted_private_key"`
	Salt                string `json:"salt"`
}

// GetUserKeys retrieves the user's salt and private key from PostgreSQL
func GetUserKeys(ctx context.Context, email string) (UserKeys, error) {
	var keys UserKeys
	query := "SELECT public_key, encrypted_private_key, salt FROM users WHERE email = $1"

	err := DBConn.QueryRowContext(ctx, query, email).Scan(&keys.PublicKey, &keys.EncryptedPrivateKey, &keys.Salt)
	return keys, err
}

func CheckIfAdminExists(ctx context.Context) (bool, error) {

	var count int

	err := DBConn.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE role = 'admin'").Scan(&count)

	if err != nil {
		return false, err
	}

	return count > 0, nil
}

func CreateFirstAdmin(ctx context.Context, email string) error {

	query := `UPDATE users 
		SET role = 'admin'
		WHERE email = $1
	`
	_, err := DBConn.ExecContext(ctx, query, email)
	return err
}

func LogAdminAction(ctx context.Context, adminID, targetEmail, actionType, reason string) error {
	query := `
		INSERT INTO audit_logs (actor_id, target_id, action, justification)
		SELECT $1, id, $2, $3
		FROM users
		WHERE email = $4
	`

	_, err := DBConn.ExecContext(ctx, query, adminID, actionType, reason, targetEmail)
	return err
}

type UserMetadataResponse struct {
	ID             string         `json:"id"`
	Email          string         `json:"email"`
	CreatedAt      time.Time      `json:"created_at"`
	FileCount      int            `json:"file_count"`
	TotalSizeBytes int64          `json:"total_size_bytes"`
	Files          []FileMetadata `json:"files"`
}

type FileMetadata struct {
	ID        string    `json:"id"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

func GetUserMetadataByEmail(ctx context.Context, email string) (*UserMetadataResponse, error) {

	var user UserMetadataResponse

	userQuery := `
		SELECT u.id, u.email, u.created_at, 
		       COUNT(f.id) as file_count
		FROM users u
		LEFT JOIN files f ON u.id = f.owner_id
		WHERE u.email = $1
		GROUP BY u.id, u.email, u.created_at
	`

	err := DBConn.QueryRowContext(ctx, userQuery, email).Scan(
		&user.ID, &user.Email, &user.CreatedAt, &user.FileCount,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	filesQuery := `
		SELECT id, created_at
		FROM files
		WHERE owner_id = $1
		ORDER BY created_at DESC
	`

	rows, err := DBConn.QueryContext(ctx, filesQuery, user.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	user.Files = []FileMetadata{}

	for rows.Next() {
		var f FileMetadata
		if err := rows.Scan(&f.ID, &f.CreatedAt); err != nil {
			return nil, err
		}
		user.Files = append(user.Files, f)
	}

	return &user, nil
}

type UserListItem struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

func GetAllUsersMetadata(ctx context.Context) ([]UserListItem, error) {
	query := `
		SELECT u.id, u.email, u.role, u.created_at
		FROM users u
		ORDER BY u.created_at DESC
	`

	rows, err := DBConn.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users = make([]UserListItem, 0)

	for rows.Next() {
		var u UserListItem

		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}

func DeleteUserCompletely(ctx context.Context, userID string) error {

	query := "DELETE FROM files WHERE owner_id = $1"
	_, err := DBConn.ExecContext(ctx, query, userID)
	if err != nil {
		return err
	}

	query1 := "DELETE FROM users WHERE id = $1"
	_, err = DBConn.ExecContext(ctx, query1, userID)
	return err
}

func GetUserRole(ctx context.Context, email string) (string, error) {
	query := `SELECT role FROM users WHERE email = $1`

	var role string
	err := DBConn.QueryRowContext(ctx, query, email).Scan(&role)
	if err != nil {

		if err == sql.ErrNoRows {
			return "user", nil
		}

		return "", err
	}

	if role == "" {
		return "user", nil
	}

	return role, nil
}

func UpdateUserRole(ctx context.Context, email, newRole string) error {

	query := `UPDATE users SET role = $1 WHERE email = $2`

	result, err := DBConn.ExecContext(ctx, query, newRole, email)
	if err != nil {
		return err
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return err
	}

	return nil
}

// GetFileVersions retrieves the base file and all its subsequent versions dynamically
func GetFileVersions(ctx context.Context, fileID string, ownerID string) ([]FilePostgres, error) {
	query := `
		WITH target_file AS (
			SELECT COALESCE(parent_id, id) AS family_id FROM files WHERE id = $1 AND owner_id = $2
		)
		SELECT id, owner_id, parent_id, version, encrypted_metadata, encrypted_file_key, nonce_metadata, nonce_file_key, created_at 
		FROM files 
		WHERE (id = (SELECT family_id FROM target_file) OR parent_id = (SELECT family_id FROM target_file)) 
		AND owner_id = $2
		ORDER BY version DESC;
	`

	rows, err := DBConn.QueryContext(ctx, query, fileID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []FilePostgres
	for rows.Next() {
		var f FilePostgres
		err := rows.Scan(
			&f.ID, &f.OwnerID, &f.ParentID, &f.Version,
			&f.EncryptedMetadata, &f.EncryptedFileKey,
			&f.Metadata_nonce, &f.File_key_nonce, &f.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// GetAffectedFilesForDelete retrieves the target file and any children that would be deleted by CASCADE
func GetAffectedFilesForDelete(ctx context.Context, fileID string) ([]string, error) {
	query := `SELECT id FROM files WHERE id = $1 OR parent_id = $1`

	rows, err := DBConn.QueryContext(ctx, query, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var affectedIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		affectedIDs = append(affectedIDs, id)
	}
	return affectedIDs, nil
}

// SharedFilePostgres extends FilePostgres with the shared DEK fields.
type SharedFilePostgres struct {
	FilePostgres
	// The DEK re-encrypted for the recipient (from file_permission table)
	SharedEncryptedFileKey []byte
	SharedFileKeyNonce     []byte
	OwnerEmail             string
}

// GetSharedFilesForUser returns all files that other users have shared with userID.
func GetSharedFilesForUser(ctx context.Context, userID string) ([]SharedFilePostgres, error) {
	query := `
        SELECT
            f.id,
            f.owner_id,
            f.parent_id,
            f.version,
            f.encrypted_metadata,
            f.nonce_metadata,
            f.created_at,
            fp.encrypted_file_key AS shared_file_key,
            fp.nonce_file_key     AS shared_file_key_nonce,
            u.email               AS owner_email
        FROM file_permission fp
        JOIN files f ON fp.file_id = f.id
        JOIN users u ON f.owner_id = u.id
        WHERE fp.user_id = $1
        ORDER BY f.created_at DESC;
    `

	rows, err := DBConn.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []SharedFilePostgres
	for rows.Next() {
		var f SharedFilePostgres
		err := rows.Scan(
			&f.ID,
			&f.OwnerID,
			&f.ParentID,
			&f.Version,
			&f.EncryptedMetadata,
			&f.Metadata_nonce,
			&f.CreatedAt,
			&f.SharedEncryptedFileKey,
			&f.SharedFileKeyNonce,
			&f.OwnerEmail, // NOVO: Scan do email
		)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}

	return files, rows.Err()
}

type PublicLinkMetadataPostgres struct {
	EncryptedFileKey  []byte
	FileKeyNonce      []byte
	EncryptedMetadata []byte
	MetadataNonce     []byte
	OwnerEmail        string
}

// GetPublicLinkMetadataDB retrieves only the metadata and keys for a public link
func GetPublicLinkMetadataDB(ctx context.Context, linkID string) (PublicLinkMetadataPostgres, error) {
	query := `
        SELECT
            sl.encrypted_file_key,
            sl.nonce_file_key,
            f.encrypted_metadata,
            f.nonce_metadata,
            u.email
        FROM share_links sl
        JOIN files f ON sl.file_id = f.id
        JOIN users u ON f.owner_id = u.id
        WHERE sl.id = $1;
    `
	var m PublicLinkMetadataPostgres
	err := DBConn.QueryRowContext(ctx, query, linkID).Scan(
		&m.EncryptedFileKey,
		&m.FileKeyNonce,
		&m.EncryptedMetadata,
		&m.MetadataNonce,
		&m.OwnerEmail,
	)
	return m, err
}
