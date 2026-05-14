import { useEffect, useState } from "react"
import { Loader2, Mail, Share2 } from "lucide-react"
import { toast } from "sonner"
import { App as WailsApp } from "@/wails-bindings"
import type { VaultFile } from "@/wails-bindings"
import { Modal } from "@/components/ui/Modal"

type Props = {
  file: VaultFile | null
  onClose: () => void
}

export function ShareUserDialog({ file, onClose }: Props) {
  const [email, setEmail] = useState("")
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!file) {
      setEmail("")
      setLoading(false)
    }
  }, [file])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!file) return
    if (!email.trim()) {
      toast.error("Please enter a recipient email")
      return
    }
    setLoading(true)
    try {
      // IPC: Go fetches recipient's public key, re-wraps the file key with X25519,
      // and POSTs the wrapped key to the share endpoint.
      await WailsApp.ShareWithUser(file.id, email.trim())
      toast.success("File shared", {
        description: `${file.name} → ${email.trim()}`,
      })
      onClose()
    } catch (err) {
      toast.error("Share failed", {
        description: err instanceof Error ? err.message : String(err),
      })
    } finally {
      setLoading(false)
    }
  }

  return (
    <Modal
      open={!!file}
      onClose={onClose}
      title="Share with a user"
      description={file ? `Share "${file.name}" with another Omazon Vault account.` : undefined}
      icon={<Share2 className="h-4 w-4" aria-hidden="true" />}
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
            type="submit"
            form="share-user-form"
            disabled={loading}
            className="inline-flex items-center gap-2 rounded-lg bg-primary px-3 py-1.5 text-xs font-semibold text-primary-foreground transition hover:brightness-110 disabled:opacity-60"
          >
            {loading ? (
              <>
                <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                Sharing…
              </>
            ) : (
              <>
                <Share2 className="h-3.5 w-3.5" aria-hidden="true" />
                Share
              </>
            )}
          </button>
        </>
      }
    >
      <form id="share-user-form" onSubmit={submit} className="space-y-3">
        <div className="space-y-1.5">
          <label htmlFor="recipient-email" className="text-xs font-medium text-muted-foreground">
            Recipient email
          </label>
          <div className="relative">
            <Mail
              className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
              aria-hidden="true"
            />
            <input
              id="recipient-email"
              type="email"
              autoComplete="off"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="name@company.com"
              className="h-10 w-full rounded-lg border border-border bg-input/50 pl-9 pr-3 text-sm outline-none transition placeholder:text-muted-foreground focus:border-ring focus:ring-2 focus:ring-ring/30"
              autoFocus
              required
            />
          </div>
        </div>
        <p className="rounded-md bg-muted/40 px-3 py-2 text-[11px] leading-relaxed text-muted-foreground">
          The recipient must have an existing Vault account. Their public key will be
          fetched and used by Go to encrypt a copy of the file key.
        </p>
      </form>
    </Modal>
  )
}
