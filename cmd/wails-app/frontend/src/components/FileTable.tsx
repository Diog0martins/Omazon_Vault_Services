import { useRef } from "react"
import {
  Check,
  Copy,
  Download,
  FileArchive,
  FileLock2,
  FileText,
  Image as ImageIcon,
  Link2,
  Loader2,
  MoreHorizontal,
  Share2,
  Trash2,
} from "lucide-react"
import type { VaultFile } from "@/wails-bindings"
import { cn, formatBytes, formatDate, shortId } from "@/lib/utils"
import { useState } from "react"

type Props = {
  files: VaultFile[]
  downloadingId: string | null
  isSharedView: boolean
  onDownload: (f: VaultFile) => void
  onShareUser: (f: VaultFile) => void
  onPublicLink: (f: VaultFile) => void
  onDelete: (f: VaultFile) => void
}

export function FileTable({
  files,
  downloadingId,
  isSharedView,
  onDownload,
  onShareUser,
  onPublicLink,
  onDelete,
}: Props) {
  const [openMenuId, setOpenMenuId] = useState<string | null>(null)

  return (
    <div className="overflow-hidden rounded-xl border border-border bg-card/40">
      <table className="w-full text-sm">
        <thead className="border-b border-border bg-background/50 text-left text-xs uppercase tracking-wider text-muted-foreground">
          <tr>
            <th scope="col" className="px-4 py-3 font-medium">
              Name
            </th>
            <th scope="col" className="px-4 py-3 font-medium">
              Size
            </th>
            <th scope="col" className="hidden px-4 py-3 font-medium md:table-cell">
              {isSharedView ? "Owner" : "Uploaded"}
            </th>
            <th scope="col" className="hidden px-4 py-3 font-medium lg:table-cell">
              File ID
            </th>
            <th scope="col" className="px-4 py-3 text-right font-medium">
              Actions
            </th>
          </tr>
        </thead>
        <tbody>
          {files.map((file) => {
            const Icon = iconFor(file)
            const isDownloading = downloadingId === file.id
            return (
              <tr
                key={file.id}
                className="border-b border-border/60 transition hover:bg-accent/40 last:border-b-0"
              >
                <td className="px-4 py-3">
                  <div className="flex items-center gap-3">
                    <div className="grid h-9 w-9 place-items-center rounded-lg bg-background/80 text-muted-foreground">
                      <Icon className="h-4 w-4" aria-hidden="true" />
                    </div>
                    <div className="min-w-0">
                      <p className="truncate font-medium">{file.name}</p>
                      <p className="truncate text-[11px] text-muted-foreground">
                        {file.mimeType ?? "encrypted blob"}
                      </p>
                    </div>
                  </div>
                </td>
                <td className="px-4 py-3 tabular-nums text-muted-foreground">
                  {formatBytes(file.size)}
                </td>
                <td className="hidden px-4 py-3 text-muted-foreground md:table-cell">
                  {isSharedView ? file.ownerEmail ?? "—" : formatDate(file.createdAt)}
                </td>
                <td className="hidden px-4 py-3 lg:table-cell">
                  <IdPill id={file.id} />
                </td>
                <td className="px-4 py-3">
                  <div className="flex items-center justify-end gap-1">
                    <button
                      type="button"
                      onClick={() => onDownload(file)}
                      disabled={isDownloading}
                      className="inline-flex items-center gap-1.5 rounded-md border border-border bg-background px-2.5 py-1.5 text-xs font-medium transition hover:bg-accent focus:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60"
                      aria-label={`Download ${file.name}`}
                    >
                      {isDownloading ? (
                        <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                      ) : (
                        <Download className="h-3.5 w-3.5" aria-hidden="true" />
                      )}
                      <span className="hidden sm:inline">
                        {isDownloading ? "Downloading…" : "Download"}
                      </span>
                    </button>

                    {!isSharedView && (
                      <RowMenu
                        open={openMenuId === file.id}
                        onOpenChange={(v) => setOpenMenuId(v ? file.id : null)}
                        onShareUser={() => {
                          setOpenMenuId(null)
                          onShareUser(file)
                        }}
                        onPublicLink={() => {
                          setOpenMenuId(null)
                          onPublicLink(file)
                        }}
                        onDelete={() => {
                          setOpenMenuId(null)
                          onDelete(file)
                        }}
                      />
                    )}
                  </div>
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}

function iconFor(f: VaultFile) {
  const mime = f.mimeType ?? ""
  const name = f.name.toLowerCase()
  if (mime.startsWith("image/") || /\.(png|jpe?g|gif|webp|avif)$/.test(name)) return ImageIcon
  if (mime === "application/pdf" || name.endsWith(".pdf")) return FileText
  if (mime === "application/zip" || /\.(zip|tar|gz|7z)$/.test(name)) return FileArchive
  if (mime.startsWith("text/")) return FileText
  return FileLock2
}

function IdPill({ id }: { id: string }) {
  const [copied, setCopied] = useState(false)
  const timer = useRef<number | null>(null)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(id)
      setCopied(true)
      if (timer.current) window.clearTimeout(timer.current)
      timer.current = window.setTimeout(() => setCopied(false), 1200)
    } catch {
      /* noop */
    }
  }
  return (
    <button
      type="button"
      onClick={copy}
      className="group inline-flex items-center gap-1.5 rounded-md border border-border bg-background/70 px-2 py-1 font-mono text-[11px] text-muted-foreground transition hover:text-foreground"
      title={id}
    >
      <span>{shortId(id)}</span>
      {copied ? (
        <Check className="h-3 w-3 text-primary" aria-hidden="true" />
      ) : (
        <Copy className="h-3 w-3 opacity-60 group-hover:opacity-100" aria-hidden="true" />
      )}
      <span className="sr-only">{copied ? "Copied" : "Copy file ID"}</span>
    </button>
  )
}

function RowMenu({
  open,
  onOpenChange,
  onShareUser,
  onPublicLink,
  onDelete,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  onShareUser: () => void
  onPublicLink: () => void
  onDelete: () => void
}) {
  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => onOpenChange(!open)}
        className={cn(
          "inline-flex h-7 w-7 items-center justify-center rounded-md border border-border bg-background text-muted-foreground transition hover:bg-accent hover:text-foreground focus:outline-none focus-visible:ring-2 focus-visible:ring-ring",
          open && "bg-accent text-foreground"
        )}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label="More actions"
      >
        <MoreHorizontal className="h-4 w-4" aria-hidden="true" />
      </button>
      {open && (
        <>
          <button
            type="button"
            className="fixed inset-0 z-10 cursor-default"
            onClick={() => onOpenChange(false)}
            aria-hidden="true"
            tabIndex={-1}
          />
          <div
            role="menu"
            className="absolute right-0 z-20 mt-1 w-56 overflow-hidden rounded-lg border border-border bg-popover p-1 shadow-xl"
          >
            <MenuItem icon={Share2} label="Share with user…" onClick={onShareUser} />
            <MenuItem icon={Link2} label="Create public link…" onClick={onPublicLink} />
            <div className="my-1 h-px bg-border" />
            <MenuItem
              icon={Trash2}
              label="Delete…"
              onClick={onDelete}
              destructive
            />
          </div>
        </>
      )}
    </div>
  )
}

function MenuItem({
  icon: Icon,
  label,
  onClick,
  destructive,
}: {
  icon: typeof Share2
  label: string
  onClick: () => void
  destructive?: boolean
}) {
  return (
    <button
      type="button"
      role="menuitem"
      onClick={onClick}
      className={cn(
        "flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-sm transition",
        destructive
          ? "text-destructive hover:bg-destructive/10"
          : "text-foreground hover:bg-accent"
      )}
    >
      <Icon className="h-4 w-4" aria-hidden="true" />
      <span>{label}</span>
    </button>
  )
}
