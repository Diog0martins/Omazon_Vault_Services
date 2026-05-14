import { useEffect, useState } from "react"
import { Loader2, Trash2, TriangleAlert } from "lucide-react"
import type { VaultFile } from "@/wails-bindings"
import { Modal } from "@/components/ui/Modal"
import { formatBytes } from "@/lib/utils"

type Props = {
  file: VaultFile | null
  onClose: () => void
  onConfirm: () => Promise<void> | void
}

export function DeleteConfirmDialog({ file, onClose, onConfirm }: Props) {
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!file) setLoading(false)
  }, [file])

  const confirm = async () => {
    setLoading(true)
    try {
      await onConfirm()
    } finally {
      setLoading(false)
    }
  }

  return (
    <Modal
      open={!!file}
      onClose={onClose}
      tone="destructive"
      title="Delete this file?"
      description="This permanently removes the encrypted blob and metadata from the server."
      icon={<TriangleAlert className="h-4 w-4" aria-hidden="true" />}
      footer={
        <>
          <button
            type="button"
            onClick={onClose}
            disabled={loading}
            className="rounded-lg border border-border bg-background px-3 py-1.5 text-xs font-medium transition hover:bg-accent disabled:opacity-60"
          >
            Cancel
          </button>
          <button
            type="button"
            onClick={confirm}
            disabled={loading}
            className="inline-flex items-center gap-2 rounded-lg bg-destructive px-3 py-1.5 text-xs font-semibold text-destructive-foreground transition hover:brightness-110 disabled:opacity-60"
          >
            {loading ? (
              <>
                <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                Deleting…
              </>
            ) : (
              <>
                <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                Delete permanently
              </>
            )}
          </button>
        </>
      }
    >
      {file && (
        <div className="rounded-lg border border-border bg-background/50 p-3">
          <p className="truncate text-sm font-medium">{file.name}</p>
          <p className="mt-1 text-[11px] text-muted-foreground">
            {formatBytes(file.size)} · {file.mimeType ?? "encrypted blob"}
          </p>
        </div>
      )}
      <p className="mt-3 text-[11px] leading-relaxed text-destructive">
        This cannot be undone. Anyone with an existing share link will lose access.
      </p>
    </Modal>
  )
}
