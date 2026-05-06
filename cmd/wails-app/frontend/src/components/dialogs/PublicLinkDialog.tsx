import { useEffect, useState } from "react"
import { Check, Copy, Link2, Loader2, Sparkles } from "lucide-react"
import { toast } from "sonner"
import { App as WailsApp } from "@/wails-bindings"
import type { PublicLink, VaultFile } from "@/wails-bindings"
import { Modal } from "@/components/ui/Modal"
import { formatDate } from "@/lib/utils"

type Props = {
  file: VaultFile | null
  onClose: () => void
}

export function PublicLinkDialog({ file, onClose }: Props) {
  const [loading, setLoading] = useState(false)
  const [link, setLink] = useState<PublicLink | null>(null)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (!file) {
      setLink(null)
      setLoading(false)
      setCopied(false)
    }
  }, [file])

  const generate = async () => {
    if (!file) return
    setLoading(true)
    try {
      // IPC: Go creates an anonymous wrapping key and posts it to the API,
      // returning a shareable URL.
      const l = await WailsApp.CreatePublicLink(file.id)
      setLink(l)
      toast.success("Public link created")
    } catch (err) {
      toast.error("Failed to create link", {
        description: err instanceof Error ? err.message : String(err),
      })
    } finally {
      setLoading(false)
    }
  }

  const copy = async () => {
    if (!link) return
    try {
      await navigator.clipboard.writeText(link.url)
      setCopied(true)
      toast.success("Link copied to clipboard")
      setTimeout(() => setCopied(false), 1500)
    } catch {
      toast.error("Clipboard unavailable")
    }
  }

  return (
    <Modal
      open={!!file}
      onClose={onClose}
      title="Share a public link"
      description={
        file
          ? `Generate an anonymous link for "${file.name}". Anyone with the link can decrypt it.`
          : undefined
      }
      icon={<Link2 className="h-4 w-4" aria-hidden="true" />}
      footer={
        link ? (
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg border border-border bg-background px-3 py-1.5 text-xs font-medium transition hover:bg-accent"
          >
            Done
          </button>
        ) : (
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
              onClick={generate}
              disabled={loading}
              className="inline-flex items-center gap-2 rounded-lg bg-primary px-3 py-1.5 text-xs font-semibold text-primary-foreground transition hover:brightness-110 disabled:opacity-60"
            >
              {loading ? (
                <>
                  <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                  Generating…
                </>
              ) : (
                <>
                  <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
                  Generate link
                </>
              )}
            </button>
          </>
        )
      }
    >
      {!link ? (
        <div className="rounded-lg border border-amber-500/25 bg-amber-500/5 p-3 text-xs leading-relaxed text-amber-200">
          <p className="font-medium">Heads up — anonymous access.</p>
          <p className="mt-1 text-amber-200/80">
            A public link lets anyone holding the URL decrypt this file without signing
            in. Only share it with trusted parties.
          </p>
        </div>
      ) : (
        <div className="space-y-3">
          <div className="space-y-1.5">
            <label htmlFor="public-url" className="text-xs font-medium text-muted-foreground">
              Public URL
            </label>
            <div className="flex items-center gap-2">
              <input
                id="public-url"
                readOnly
                value={link.url}
                className="h-10 w-full truncate rounded-lg border border-border bg-input/50 px-3 font-mono text-xs outline-none focus:border-ring focus:ring-2 focus:ring-ring/30"
                onFocus={(e) => e.currentTarget.select()}
              />
              <button
                type="button"
                onClick={copy}
                className="inline-flex h-10 items-center gap-1.5 rounded-lg border border-border bg-background px-3 text-xs font-medium transition hover:bg-accent"
                aria-label="Copy link"
              >
                {copied ? (
                  <>
                    <Check className="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                    Copied
                  </>
                ) : (
                  <>
                    <Copy className="h-3.5 w-3.5" aria-hidden="true" />
                    Copy
                  </>
                )}
              </button>
            </div>
          </div>
          {link.expiresAt && (
            <p className="text-[11px] text-muted-foreground">
              Expires: <span className="text-foreground">{formatDate(link.expiresAt)}</span>
            </p>
          )}
        </div>
      )}
    </Modal>
  )
}
