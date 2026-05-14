// -----------------------------------------------------------------------------
// MOCK Wails IPC — used only for the browser preview. Replaced at runtime by
// the real `window.go.main.App` bindings inside the Wails desktop shell.
//
// -----------------------------------------------------------------------------
import type { WailsAppAPI, VaultFile, FileVersion, SessionStatus, ProgressEvent, PublicLink } from "@/wails-bindings/types"

type Listener = (payload: any) => void

class EventBus {
  private listeners = new Map<string, Set<Listener>>()
  on(name: string, cb: Listener) {
    if (!this.listeners.has(name)) this.listeners.set(name, new Set())
    this.listeners.get(name)!.add(cb)
    return () => this.listeners.get(name)?.delete(cb)
  }
  emit(name: string, payload: unknown) {
    this.listeners.get(name)?.forEach((l) => l(payload))
  }
}

export const mockEvents = new EventBus()

let session: SessionStatus = {
  authenticated: false,
  unlocked: false,
}

const sampleFiles: VaultFile[] = [
  {
    id: "9f3a1c7e-1a11-4d23-a1a0-7b3c9e2a0001",
    name: "tax-return-2025.pdf",
    size: 2_418_176,
    createdAt: "2026-03-14T10:22:10Z",
    mimeType: "application/pdf",
    version: 1,
  },
  {
    id: "9f3a1c7e-1a11-4d23-a1a0-7b3c9e2a0002",
    name: "recovery-codes.txt",
    size: 1_024,
    createdAt: "2026-02-01T08:05:44Z",
    mimeType: "text/plain",
    version: 1,
  },
  {
    id: "9f3a1c7e-1a11-4d23-a1a0-7b3c9e2a0003",
    name: "vault-photo-vacation.zip",
    size: 48_235_110,
    createdAt: "2026-01-19T19:41:00Z",
    mimeType: "application/zip",
    version: 2,
  },
  {
    id: "9f3a1c7e-1a11-4d23-a1a0-7b3c9e2a0004",
    name: "contract-nda-signed.pdf",
    size: 512_000,
    createdAt: "2025-12-07T14:09:11Z",
    mimeType: "application/pdf",
    version: 1,
  },
]

const sharedFiles: VaultFile[] = [
  {
    id: "shared-aaaa-bbbb-cccc-000000000001",
    name: "team-access-keys.enc",
    size: 8_192,
    createdAt: "2026-04-02T11:10:00Z",
    shared: true,
    version: 1,
    ownerEmail: "ceo@omazon.dev",
  },
]

const mockVersions: Record<string, FileVersion[]> = {
  "9f3a1c7e-1a11-4d23-a1a0-7b3c9e2a0003": [
    { id: "9f3a1c7e-1a11-4d23-a1a0-7b3c9e2a0003", version: 2, createdAt: "2026-01-19T19:41:00Z" },
    { id: "9f3a1c7e-1a11-4d23-a1a0-aabbcc000003", version: 1, createdAt: "2025-11-05T09:00:00Z" },
  ],
}

const mockAdminUsers = [
  { id: "usr-001", email: "alice@omazon.dev", role: "admin", created_at: "2025-01-01T00:00:00Z" },
  { id: "usr-002", email: "bob@omazon.dev", role: "user", created_at: "2025-03-15T00:00:00Z" },
  { id: "usr-003", email: "carol@omazon.dev", role: "user", created_at: "2025-06-20T00:00:00Z" },
]

let myFiles = [...sampleFiles]

function wait(ms: number) {
  return new Promise((r) => setTimeout(r, ms))
}

async function simulateProgress(
  fileName: string,
  fileId: string,
  phases: ProgressEvent["phase"][]
) {
  for (const phase of phases) {
    for (let p = 0; p <= 1.0001; p += 0.1) {
      await wait(80)
      const evt: ProgressEvent = {
        fileId,
        fileName,
        phase,
        progress: Math.min(p, 1),
      }
      mockEvents.emit("vault:progress", evt)
    }
  }
  mockEvents.emit("vault:progress", {
    fileId,
    fileName,
    phase: "done",
    progress: 1,
  } satisfies ProgressEvent)
}

export const mockApp: WailsAppAPI = {
  async StartGoogleLogin() {
    await wait(800)
    const expiresAt = new Date(Date.now() + 60 * 60 * 1000).toISOString() // 1 hour
    session = {
      ...session,
      authenticated: true,
      email: "alice@omazon.dev",
      name: "Alice Carter",
      role: "user", 
      expiresAt,
    }
  },
  
  async UnlockVaultFirstTime(vaultPassword: string) {
    await wait(1200)
    if (!vaultPassword || vaultPassword.length < 12) {
      throw new Error("Vault password must be at least 12 characters")
    }
    session = { ...session, authenticated: true, unlocked: true }
    return session
  },
  
  async UnlockVault(vaultPassword: string) {
    await wait(900)
    if (!vaultPassword || vaultPassword.length < 12) {
      throw new Error("Vault password must be at least 12 characters")
    }
    session = { ...session, authenticated: true, unlocked: true }
    return session
  },

  async GetSessionStatus() {
    return session
  },

  async Logout() {
    await wait(200)
    session = { authenticated: false, unlocked: false }
  },

  async ListFiles(offset: number, limit: number) {
    await wait(300)
    const start = offset ?? 0
    const end = start + (limit ?? 50)
    return myFiles.slice(start, end)
  },

  async ListSharedWithMe() {
    await wait(300)
    return [...sharedFiles]
  },

  async UploadFile() {
    // In Wails, Go opens the native file dialog. Here we fabricate a file.
    const id = crypto.randomUUID()
    const fake: VaultFile = {
      id,
      name: `new-upload-${Math.floor(Math.random() * 999)}.bin`,
      size: Math.floor(Math.random() * 5_000_000) + 100_000,
      createdAt: new Date().toISOString(),
      mimeType: "application/octet-stream",
      version: 1,
    }
    void simulateProgress(fake.name, fake.id, ["encrypting", "uploading"])
    await wait(2000)
    myFiles = [fake, ...myFiles]
    return fake
  },

  async DownloadFile(fileId: string) {
    const f = myFiles.find((x) => x.id === fileId) ?? sharedFiles.find((x) => x.id === fileId)
    if (!f) throw new Error("File not found")
    void simulateProgress(f.name, f.id, ["downloading", "decrypting"])
    await wait(2000)
    return `/Users/alice/Downloads/${f.name}`
  },

  async DeleteFile(fileId: string) {
    await wait(400)
    myFiles = myFiles.filter((x) => x.id !== fileId)
  },

  async ListFileVersions(fileId: string) {
    await wait(300)
    return mockVersions[fileId] ?? []
  },

  async ShareWithUser(_fileId: string, recipientEmail: string) {
    await wait(700)
    if (!recipientEmail.includes("@")) throw new Error("Invalid recipient email")
  },

  async CreatePublicLink(fileId: string): Promise<PublicLink> {
    await wait(800)
    const token = crypto.randomUUID().replace(/-/g, "")
    return {
      url: `omazon://public/${fileId.slice(0, 8)}#${token}`,
    }
  },
  DownloadPublicLink: async (url: string) => {
    await wait(1500)
    return `/mock/downloads/public_file_${Date.now()}.txt`
  },
  GetPublicLinkMetadata: async (url: string) => {
    await wait(800)
    
    return {
      id: "mock-public-id-123",
      name: "public_file.pdf",
      size: 3456789,
      createdAt: new Date().toISOString(),
      ownerEmail: "owner@omazon.com",
      mimeType: "application/pdf"
    }
  },
}

