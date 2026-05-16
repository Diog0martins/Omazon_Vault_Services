// -----------------------------------------------------------------------------
// Contract between the React frontend (untrusted) and the Go backend (trusted).
//
// The Go `app.go` MUST implement methods that match these exact signatures so
// the Wails binding generator produces a compatible `wailsjs/go/main/App.ts`.
//
// SECURITY:
//   - No crypto lives in the frontend.
//   - No HTTP calls live in the frontend.
//   - All Vault operations are performed in Go and returned as plain JSON.
// -----------------------------------------------------------------------------

/** A file entry AFTER the Go backend has decrypted its metadata in RAM. */
export interface VaultFile {
  /** Server-side file identifier (UUID). */
  id: string
  /** Decrypted, human-readable filename. */
  name: string
  /** Decrypted plaintext size in bytes. */
  size: number
  /** ISO-8601 timestamp from the server. */
  createdAt: string
  /** MIME type derived from metadata, optional. */
  mimeType?: string
  /** True when this entry was shared with the current user by someone else. */
  shared?: boolean
  /** When `shared` is true, the email of the owner who shared the file. */
  ownerEmail?: string
  /** File version number (1 = original, 2+ = re-upload). */
  version?: number
  isPublicLink?: boolean 
  url?: string
}

export interface FileVersion {
  id: string
  version: number
  createdAt: string
}


/** Session information exposed to the UI. */
export interface SessionStatus {
  authenticated: boolean
  /** True once the user's Vault Password has been entered and the
   *  master key is held in Go RAM. */
  unlocked: boolean
  email?: string
  name?: string
  /** ISO-8601 expiry of the current token. */
  expiresAt?: string
  role?: string
}

/** Progress event payload emitted by Go via Wails runtime events. */
export interface ProgressEvent {
  fileId?: string
  fileName?: string
  phase: "encrypting" | "uploading" | "downloading" | "decrypting" | "done" | "error"
  /** 0..1 */
  progress: number
  message?: string
}

/** Public link returned after generating an anonymous share. */
export interface PublicLink {
  url: string
  expiresAt?: string
}

/** The complete set of IPC calls exposed by Go to React. */
export interface WailsAppAPI {
  // -------- Auth / session --------
  StartGoogleLogin: () => Promise<void>
  UnlockVault: (vaultPassword: string) => Promise<SessionStatus>
  GetSessionStatus: () => Promise<SessionStatus>
  Logout: () => Promise<void>

  // -------- Files --------
  ListFiles: (offset: number, limit: number) => Promise<VaultFile[]>
  ListSharedWithMe: () => Promise<VaultFile[]>
  /** Opens the OS-native file picker in Go, encrypts, uploads. */
  UploadFile: () => Promise<VaultFile>
  /** Opens a save dialog in Go, downloads + decrypts to the chosen path. */
  DownloadFile: (fileId: string) => Promise<string>
  DeleteFile: (fileId: string) => Promise<void>
  ListFileVersions: (fileId: string) => Promise<FileVersion[]>

  // -------- Sharing --------
  ShareWithUser: (fileId: string, recipientEmail: string) => Promise<void>
  CreatePublicLink: (fileId: string) => Promise<PublicLink>
  DownloadPublicLink(url: string): Promise<string>
  GetPublicLinkMetadata(url: string): Promise<VaultFile>
  
   /** Used during first-time registration — generates and stores keys. */
  UnlockVaultFirstTime: (vaultPassword: string) => Promise<SessionStatus>
}
