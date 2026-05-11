# Omazon Vault Services

---

<p align="center">
  <img src="images/ows.png" width=50% />
</p>

---

## 📖 Overview

Omazon Vault Services is a secure, Zero-Knowledge file storage application. It features end-to-end encryption (E2EE) using XChaCha20-Poly1305 and X25519, local key derivation via Argon2id, and strict logical separation between tenants. It also includes File Versioning capabilities and a Role-Based Admin Panel for support staff. Authentication is handled via Google OpenID Connect (OIDC).

## 📋 Prerequisites

Before you begin, ensure you have the following installed on your system:

- **Go:** Version 1.26 or higher
- **Docker:** Docker Engine and Docker Compose
- **Git:** For version control
- **Google Cloud Console Account:** To generate OIDC credentials (Client ID and Secret)

## ⚙️ Configuration

The system requires environment variables to configure the Database (PostgreSQL), Storage (MinIO), and Google OIDC.

Create a `.env` file in the root directory of the project and paste the following template, replacing the placeholders with your actual values:

```env
# Google OIDC Configuration
GOOGLE_CLIENT_ID="your-google-client-id.apps.googleusercontent.com"
GOOGLE_CLIENT_SECRET="your-google-client-secret"
GOOGLE_REDIRECT_URL="http://localhost:8080/auth/callback"

# Database Configuration (PostgreSQL)
DB_HOST="127.0.0.1"
DB_PORT="5433"
DB_USER="admin"
DB_PASSWORD="your-secure-db-password"
DB_NAME="storage_metadata"

# Storage Configuration (MinIO)
MINIO_ENDPOINT="localhost:9000"
MINIO_USER="admin"
MINIO_PASSWORD="your-secure-minio-password"
MINIO_USE_SSL="false"
MINIO_BUCKET="bucket-name"

# API Server Configuration
PORT="8080"
```

_NOTE: Ensure your passwords match in the `.env` file before starting the Docker containers for the first time._

---

## 💻 Usage

To run the system, you must start the components in the specific order: **Containers** $\rightarrow$ **Server** $\rightarrow$ **Client**.

### 1\. Start the Infrastructure (Docker)

Initialize the PostgreSQL database and MinIO storage containers. Ensure your Docker daemon is running.

```bash
# Clean up any existing volumes (optional, for a fresh start)
docker-compose -f deploy/docker-compose.yml down -v
```

```bash
# Start the containers in detached mode using the .env file
docker-compose --env-file .env -f deploy/docker-compose.yml up -d
```

### 2\. Start the API Server

Once the containers are up and running, start the Go backend server. The server will automatically connect to the database, verify the schema, and connect to MinIO.

```bash
go run server/cmd/api/main.go
```

You should see logs confirming connections to PostgreSQL and MinIO, and the server listening on port 8080.

### 3\. Start the Client (CLI)

Open a new terminal window (keep the server running in the previous one). Start the interactive Command Line Interface to interact with the Vault.

```bash
go run ./cli login
```

This command will trigger the Google OIDC login flow in your web browser. Upon successful authentication, return to the terminal. You will be prompted to enter your Vault Password to derive your secure Master Key in RAM.

Once logged in, you will have access to the Interactive Menu:

```go
--- OMAZON VAULT ---
 1. Upload a File
 2. Download a File
 3. Share Files with User
 4. Share Anonymous link
 5. List Files (Head View)
 6. Delete File
 7. Session Status
 8. View File History
 9. Admin Panel (If authorized)
 10. Logout
>
```

### 4\. Setup Admin (Optional)

To configure the first administrative account, ensure the server is running with a valid Bootstrap Token and run the following command in a new terminal:

```bash
go run cli/main.go setup-admin
```

This will prompt you for the Bootstrap Token and target email to grant Admin privileges, unlocking the Admin Panel in the interactive menu.

---

### 🛡️ Security Note

- **Zero-Knowledge Architecture**: Your Vault Password is never sent to the server. Cryptographic keys are generated and used exclusively in your machine's RAM.

- **Session Management**: Your session token and cryptographic keys are securely stored using your native OS Keyring (Windows Credential Manager, macOS Keychain, or Linux Secret Service). This ensures no sensitive data is ever written to disk in plaintext, providing enterprise-grade endpoint security.
