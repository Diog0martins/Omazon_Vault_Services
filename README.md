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
- **Wails CLI:** For building and running the Desktop Frontend (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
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

# Database Configuration (PostgreSQL) - Configured for Docker Networking
DB_HOST="db"
DB_PORT="5432"
DB_USER="admin"
DB_PASSWORD="your-secure-db-password"
DB_NAME="storage_metadata"

# Storage Configuration (MinIO) - Configured for Docker Networking
MINIO_ENDPOINT="s3:9000"
MINIO_USER="admin"
MINIO_PASSWORD="your-secure-minio-password"
MINIO_USE_SSL="false"
MINIO_BUCKET="bucket-name"

# API Server Configuration
PORT="8080"

```

*NOTE: Ensure your passwords match in the `.env` file before starting the Docker containers for the first time.*

---

## 💻 Usage

To run the system, you must start the backend server infrastructure first, followed by your preferred client (CLI or Desktop GUI).

### 1. Start the Backend Infrastructure & API Server (Docker)

Initialize the PostgreSQL database, MinIO storage, and the Go API Server in one simple command. Ensure your Docker daemon is running.

```bash
# Clean up any existing volumes (optional, for a fresh start)
docker compose -f deploy/docker-compose.yml down -v

```

```bash
# Build and start all containers in detached mode using the .env file
docker compose -f deploy/docker-compose.yml up -d --build

```

You can verify that everything is running smoothly by checking the logs: `docker logs vault_api`.

### 2. Start the Client

You can interact with the Vault using either the interactive Command Line Interface (CLI) or the cross-platform Desktop Application built with Wails.

#### Option A: Desktop GUI Application (Wails)

The Desktop App provides a rich user interface. You can run it in development mode (with hot-reloading) or build it as a standalone native executable for your Operating System.

**Run in Development Mode:**
Navigate to the Wails application folder and start the dev server:

```bash
cd cmd/wails-app
wails dev -tags webkit2_41

```

*(Tip: If you are using ngrok to expose your API, prepend the command with your URL: `VAULT_API_URL=https://your-ngrok-url wails dev -tags webkit2_41`)*

**Build for Production (All OS):**
To compile the frontend into a standalone, native application executable (.exe for Windows, .app for macOS, binary for Linux):

```bash
cd cmd/wails-app
wails build -tags webkit2_41

```

**Run the Compiled Binary (Linux Example):**
Once built, you can run the application directly from the `build/bin` folder without needing the terminal or Go runtime:

```bash
./cmd/wails-app/build/bin/OmazonVault

```

#### Option B: Command Line Interface (CLI)

Open a new terminal window at the project root. Start the interactive CLI to log into the Vault:

```bash
go run ./cli login

```

This command will trigger the Google OIDC login flow in your web browser. Upon successful authentication, return to the terminal. You will be prompted to enter your Vault Password to derive your secure Master Key in RAM.

Once logged in, you will have access to the Interactive Menu:

```text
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

### 3. Setup Admin (Optional)

To configure the first administrative account, run the following command in a new terminal:

```bash
go run cli/main.go setup-admin

```

This will prompt you for the Bootstrap Token and target email to grant Admin privileges, unlocking the Admin Panel in the interactive menu.

---

### 🛡️ Security Note

* **Zero-Knowledge Architecture**: Your Vault Password is never sent to the server. Cryptographic keys are generated and used exclusively in your machine's RAM.
* **Container Security**: The deployment infrastructure is hardened using non-root containers, read-only filesystems, and temporary `tmpfs` mounts to prevent runtime privilege escalation.
* **Session Management**: Your session token and cryptographic keys are securely stored using your native OS Keyring (Windows Credential Manager, macOS Keychain, or Linux Secret Service). This ensures no sensitive data is ever written to disk in plaintext, providing enterprise-grade endpoint security.
