import { useCallback, useEffect, useMemo, useState } from "react"
import { toast } from "sonner"
import { Loader2, Search, Upload, Link as LinkIcon} from "lucide-react"
import { App as WailsApp, onEvent } from "@/wails-bindings"
import type { ProgressEvent, SessionStatus, VaultFile } from "@/wails-bindings"
import { Sidebar, type NavKey } from "@/components/Sidebar"
import { FileTable } from "@/components/FileTable"
import { EmptyState } from "@/components/EmptyState"
import { ShareUserDialog } from "@/components/dialogs/ShareUserDialog"
import { PublicLinkDialog } from "@/components/dialogs/PublicLinkDialog"
import { DeleteConfirmDialog } from "@/components/dialogs/DeleteConfirmDialog"
import { SettingsPanel } from "@/components/SettingsPanel"
import { ProgressBanner } from "@/components/ProgressBanner"

type Props = {
  session: SessionStatus
  onSessionChange: (s: SessionStatus) => void
  onLogout: () => Promise<void>
}

export function Dashboard({ session, onSessionChange, onLogout }: Props) {
  const [active, setActive] = useState<NavKey>("vault")
  const [loading, setLoading] = useState(true)
  const [uploading, setUploading] = useState(false)
  const [downloadingId, setDownloadingId] = useState<string | null>(null)
  const [myFiles, setMyFiles] = useState<VaultFile[]>([])
  const [sharedFiles, setSharedFiles] = useState<VaultFile[]>([])
  const [query, setQuery] = useState("")
  const [progress, setProgress] = useState<ProgressEvent | null>(null)

  const [importedLinks, setImportedLinks] = useState<VaultFile[]>(() => {
    const saved = localStorage.getItem("omazon_public_links")
    return saved ? JSON.parse(saved) : []
  })

  useEffect(() => {
    localStorage.setItem("omazon_public_links", JSON.stringify(importedLinks))
  }, [importedLinks])

  // Dialog state
  const [shareTarget, setShareTarget] = useState<VaultFile | null>(null)
  const [publicTarget, setPublicTarget] = useState<VaultFile | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<VaultFile | null>(null)

  const reload = useCallback(async (isBackground = false) => {
    if (!isBackground) setLoading(true)
    try {
      const [mine, shared] = await Promise.all([
        WailsApp.ListFiles(0,50),
        WailsApp.ListSharedWithMe(),
      ])
      setMyFiles(mine || [])
      setSharedFiles(shared || [])
    } catch (err) {
      if (!isBackground) {
        toast.error("Failed to load files", {
          description: err instanceof Error ? err.message : String(err),
        })
      }
    } finally {
      if (!isBackground) setLoading(false)
    }
  }, [])

  useEffect(() => {
    void reload()
  }, [reload])

  useEffect(() => {
    if (active !== "shared") return;
    const interval = setInterval(() => {
      
      void reload(true)
    }, 10000)
    return () => clearInterval(interval)
  }, [active, reload])

  useEffect(() => {
    const off = onEvent("vault:progress", (evt) => {
      setProgress(evt)
      if (evt.phase === "done" || evt.phase === "error") {
        setTimeout(() => setProgress(null), 1500)
      }
    })
    return off
  }, [])

  const handleUpload = useCallback(async () => {
    setUploading(true)
    try {
      // IPC: Go opens native OS file dialog, encrypts locally, uploads chunks.
      const file = await WailsApp.UploadFile()
      setMyFiles((prev) => [file, ...prev.filter((f) => f.id !== file.id)])
      toast.success("File uploaded", { description: file.name })
    } catch (err) {
      toast.error("Upload failed", {
        description: err instanceof Error ? err.message : String(err),
      })
    } finally {
      setUploading(false)
    }
  }, [])

  const handleAddPublicLink = useCallback(() => {
    const url = window.prompt("Paste the Omazon Public Link (omazon://public/...):")
    if (!url) return
    if (!url.startsWith("omazon://public/")) {
      toast.error("Invalid link format. Must start with omazon://public/")
      return
    }

    const parts = url.replace("omazon://public/", "").split("#")
    const newFile: VaultFile = {
      id: parts[0] || "unknown",
      name: `Public Link: ${parts[0].substring(0, 8)}...`,
      size: 0,
      createdAt: new Date().toISOString(),
      shared: true,
      ownerEmail: "Public Link",
      isPublicLink: true,
      url: url,
    }

    setImportedLinks((prev) => [newFile, ...prev.filter(f => f.id !== newFile.id)])
    toast.success("Public link added to your shared files!")
  }, [])

  const handleDownload = useCallback(async (file: VaultFile) => {
    setDownloadingId(file.id)
    try {
      let path;
       if (file.isPublicLink && file.url) {
        path = await WailsApp.DownloadPublicLink(file.url)
      } else {
        path = await WailsApp.DownloadFile(file.id)
      }
      toast.success("Download complete", { description: path })
    } catch (err) {
      toast.error("Download failed", {
        description: err instanceof Error ? err.message : String(err),
      })
    } finally {
      setDownloadingId(null)
    }
  }, [])

  const confirmDelete = useCallback(async () => {
    if (!deleteTarget) return
    const target = deleteTarget
    setDeleteTarget(null)

    if (target.isPublicLink) {
      setImportedLinks((prev) => prev.filter((f) => f.id !== target.id))
      toast.success("Public link removed from your list")
      return
    }

    try {
      // IPC: Go tells the API to delete; local metadata is also purged.
      await WailsApp.DeleteFile(target.id)
      setMyFiles((prev) => prev.filter((f) => f.id !== target.id))
      toast.success("File deleted", { description: target.name })
    } catch (err) {
      toast.error("Delete failed", {
        description: err instanceof Error ? err.message : String(err),
      })
    }
  }, [deleteTarget])

  const visibleFiles = useMemo(() => {
    let source = myFiles
    if (active === "shared") {
      source = [...sharedFiles, ...importedLinks]
    }

    source.sort((a, b) => {
      const dateA = new Date(a.createdAt).getTime() || 0;
      const dateB = new Date(b.createdAt).getTime() || 0;
      
      // If dates are identical, fallback to alphabetical order by name
      if (dateA === dateB) {
        return a.name.localeCompare(b.name);
      }
      return dateB - dateA;
    });

    if (!query.trim()) return source
    const q = query.toLowerCase()
    return source.filter(
      (f) =>
        f.name.toLowerCase().includes(q) ||
        f.id.toLowerCase().includes(q) ||
        (f.ownerEmail?.toLowerCase().includes(q) ?? false)
    )
  }, [active, query, myFiles, sharedFiles, importedLinks])

  return (
    <div className="grid min-h-dvh grid-cols-[260px_1fr] bg-background">
      <Sidebar active={active} onChange={setActive} session={session} onLogout={onLogout} />

      <div className="flex min-w-0 flex-col">
        <TopBar
          title={
            active === "vault"
              ? "My Vault"
              : active === "shared"
                ? "Shared with me"
                : "Settings"
          }
          subtitle={
            active === "vault"
              ? `${myFiles.length} encrypted file${myFiles.length === 1 ? "" : "s"}`
              : active === "shared"
                ? `${sharedFiles.length + importedLinks.length} files available`
                : "Account and security preferences"
          }
          query={query}
          onQueryChange={setQuery}
          onUpload={handleUpload}
          onAddLink={handleAddPublicLink} // Passed down
          activeView={active} // Passed down
          uploading={uploading}
          showActions={active !== "settings"}
        />

        <main className="relative flex-1 overflow-auto p-6">
          {progress && <ProgressBanner progress={progress} />}

          {active === "settings" ? (
            <SettingsPanel
              session={session}
              onSessionChange={onSessionChange}
              onLogout={onLogout}
            />
          ) : loading ? (
            <div className="grid place-items-center py-24 text-muted-foreground">
              <div className="flex items-center gap-2 text-sm">
                <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                Decrypting metadata…
              </div>
            </div>
          ) : visibleFiles.length === 0 ? (
            <EmptyState
              variant={active === "shared" ? "shared" : "mine"}
              onUpload={active === "vault" ? handleUpload : undefined}
            />
          ) : (
            <FileTable
              files={visibleFiles}
              downloadingId={downloadingId}
              isSharedView={active === "shared"}
              onDownload={handleDownload}
              onShareUser={(f) => setShareTarget(f)}
              onPublicLink={(f) => setPublicTarget(f)}
              onDelete={(f) => setDeleteTarget(f)}
            />
          )}
        </main>
      </div>

      <ShareUserDialog file={shareTarget} onClose={() => setShareTarget(null)} />
      <PublicLinkDialog file={publicTarget} onClose={() => setPublicTarget(null)} />
      <DeleteConfirmDialog
        file={deleteTarget}
        onClose={() => setDeleteTarget(null)}
        onConfirm={confirmDelete}
      />
    </div>
  )
}

function TopBar({
  title,
  subtitle,
  query,
  onQueryChange,
  onUpload,
  onAddLink,
  activeView,
  uploading,
  showActions,
}: {
  title: string
  subtitle: string
  query: string
  onQueryChange: (q: string) => void
  onUpload: () => void
  onAddLink: () => void
  activeView: string
  uploading: boolean
  showActions: boolean
}) {
  return (
    <header className="sticky top-0 z-10 flex items-center gap-4 border-b border-border bg-background/80 px-6 py-4 backdrop-blur">
      <div className="min-w-0 flex-1">
        <h2 className="truncate text-lg font-semibold tracking-tight">{title}</h2>
        <p className="truncate text-xs text-muted-foreground">{subtitle}</p>
      </div>

      {showActions && (
        <>
          <div className="relative hidden w-72 md:block">
            <Search
              className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
              aria-hidden="true"
            />
            <input
              value={query}
              onChange={(e) => onQueryChange(e.target.value)}
              placeholder="Search by name or ID…"
              className="h-9 w-full rounded-lg border border-border bg-input/50 pl-9 pr-3 text-sm outline-none transition placeholder:text-muted-foreground focus:border-ring focus:ring-2 focus:ring-ring/30"
            />
          </div>

            {activeView === "vault" ? (
            <button
              type="button"
              onClick={onUpload}
              disabled={uploading}
              className="inline-flex items-center gap-2 rounded-lg bg-primary px-3.5 py-2 text-sm font-semibold text-primary-foreground shadow-sm transition hover:brightness-110 disabled:opacity-60"
            >
              {uploading ? (
                <><Loader2 className="h-4 w-4 animate-spin" /> Uploading…</>
              ) : (
                <><Upload className="h-4 w-4" /> Upload file</>
              )}
            </button>
          ) : (
            <button
              type="button"
              onClick={onAddLink}
              className="inline-flex items-center gap-2 rounded-lg border border-border bg-card px-3.5 py-2 text-sm font-semibold text-foreground shadow-sm transition hover:bg-accent"
            >
              <LinkIcon className="h-4 w-4" />
              Add Link
            </button>
          )}
        </>
      )}
    </header>
  )
}