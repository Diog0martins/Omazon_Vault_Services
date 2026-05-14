// Package main is the Go side of the Wails application.
//
// This file is a TEMPLATE for the Wails `app.go`. Drop it into the Wails
// project root (next to main.go) and wire it up with:
//
//	err := wails.Run(&options.App{
//	    Title: "Omazon Vault",
//	    Bind:  []interface{}{app},
//	    ...
//	})
//
// The method set MUST match `src/wails-bindings/types.ts` on the React side.
//
// Security rules (must NOT be violated):
//   - Never return the master key / private key to the frontend.
//   - Never accept raw plaintext from the frontend that you'd then send
//     to the server unencrypted.
//   - All network I/O (localhost:8080) happens here, never in JS.
package main

import (
	"context"
	"fmt"

	// Import your existing CLI packages and reuse their logic verbatim.
	// "omazon-vault-services/cli/pkg/api"
	// "omazon-vault-services/cli/pkg/auth"
	// "omazon-vault-services/cli/pkg/crypto"
	// "omazon-vault-services/cli/pkg/handlers"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the single struct bound into the JS runtime.
// Fields are in-memory only; the master key is zeroed on Logout.
type App struct {
	ctx       context.Context
	masterKey []byte // lives ONLY in Go memory
}

func NewApp() *App { return &App{} }

// startup is called by Wails once the window is ready.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// ---------------------------------------------------------------------------
// Types returned to the frontend. Keep these in sync with
// src/wails-bindings/types.ts.
// ---------------------------------------------------------------------------

type SessionStatus struct {
	Authenticated bool   `json:"authenticated"`
	Unlocked      bool   `json:"unlocked"`
	Email         string `json:"email,omitempty"`
	Name          string `json:"name,omitempty"`
	ExpiresAt     string `json:"expiresAt,omitempty"`
}

type VaultFile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	CreatedAt  string `json:"createdAt"`
	MimeType   string `json:"mimeType,omitempty"`
	Shared     bool   `json:"shared,omitempty"`
	OwnerEmail string `json:"ownerEmail,omitempty"`
}

type PublicLink struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

// ---------------------------------------------------------------------------
// Auth / session
// ---------------------------------------------------------------------------

// StartGoogleLogin triggers the OIDC flow (reuse cli/pkg/ui.Login logic).
func (a *App) StartGoogleLogin() error {
	// TODO: port the OIDC callback server from cli/pkg/ui/menu.go::Login.
	// Persist the token to credentials/session.json just like the CLI does.
	return fmt.Errorf("not implemented")
}

// UnlockVault derives the master key via Argon2id using the user's password
// and the locally stored salt. The key never leaves this process.
func (a *App) UnlockVault(vaultPassword string) (SessionStatus, error) {
	// salt, encPriv := auth.ReadLocalCredentials()
	// a.masterKey = crypto.DeriveMasterKey([]byte(vaultPassword), salt)
	// priv, err := crypto.DecryptPrivateKey(encPriv, a.masterKey)
	// store priv in memory for later share operations ...
	return SessionStatus{Authenticated: true, Unlocked: true}, nil
}

func (a *App) GetSessionStatus() (SessionStatus, error) {
	// return whatever auth.Status() would report
	return SessionStatus{}, nil
}

func (a *App) Logout() error {
	// zero the master key
	for i := range a.masterKey {
		a.masterKey[i] = 0
	}
	a.masterKey = nil
	// auth.Logout()
	return nil
}

// ---------------------------------------------------------------------------
// Files
// ---------------------------------------------------------------------------

func (a *App) ListFiles() ([]VaultFile, error) {
	// port handlers.ListFiles, then decrypt metadata locally before returning.
	return []VaultFile{}, nil
}

func (a *App) ListSharedWithMe() ([]VaultFile, error) {
	return []VaultFile{}, nil
}

func (a *App) UploadFile() (VaultFile, error) {
	// 1. wailsruntime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{...})
	// 2. port handlers.UploadFile (encrypt chunks + metadata).
	// 3. emit "vault:progress" events during the upload.
	// wailsruntime.EventsEmit(a.ctx, "vault:progress", map[string]any{...})
	return VaultFile{}, nil
}

func (a *App) DownloadFile(fileID string) (string, error) {
	// 1. wailsruntime.SaveFileDialog(a.ctx, ...).
	// 2. port handlers.DownloadFile, decrypting to the chosen path.
	// 3. emit progress events.
	return "", nil
}

func (a *App) DeleteFile(fileID string) error {
	// port handlers.DeleteFile
	return nil
}

// ---------------------------------------------------------------------------
// Sharing
// ---------------------------------------------------------------------------

func (a *App) ShareWithUser(fileID, recipientEmail string) error {
	// port handlers.ShareInternal
	return nil
}

func (a *App) CreatePublicLink(fileID string) (PublicLink, error) {
	// port handlers.CreatePublicLink
	_ = wailsruntime.LogInfo
	return PublicLink{}, nil
}
