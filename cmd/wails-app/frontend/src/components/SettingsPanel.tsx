import { useState } from "react"
import { LogOut, RefreshCw, ShieldCheck } from "lucide-react"
import { toast } from "sonner"
import { App as WailsApp } from "@/wails-bindings"
import type { SessionStatus } from "@/wails-bindings"
import { formatDate } from "@/lib/utils"

type Props = {
  session: SessionStatus
  onSessionChange: (s: SessionStatus) => void
  onLogout: () => Promise<void>
}

export function SettingsPanel({ session, onSessionChange, onLogout }: Props) {
  const [refreshing, setRefreshing] = useState(false)

  const refresh = async () => {
    setRefreshing(true)
    try {
      // IPC: re-poll session state from Go.
      const s = await WailsApp.GetSessionStatus()
      onSessionChange(s)
      toast.success("Session refreshed")
    } catch (err) {
      toast.error("Refresh failed", {
        description: err instanceof Error ? err.message : String(err),
      })
    } finally {
      setRefreshing(false)
    }
  }

  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <Card title="Account" description="Your Google OIDC identity and Vault session.">
        <Row label="Email" value={session.email ?? "—"} />
        <Row label="Name" value={session.name ?? "—"} />
        <Row
          label="Token expires"
          value={session.expiresAt ? formatDate(session.expiresAt) : "—"}
        />
        <div className="flex items-center justify-between pt-3">
          <button
            type="button"
            onClick={refresh}
            disabled={refreshing}
            className="inline-flex items-center gap-2 rounded-lg border border-border bg-background px-3 py-1.5 text-xs font-medium transition hover:bg-accent disabled:opacity-60"
          >
            <RefreshCw className={refreshing ? "h-3.5 w-3.5 animate-spin" : "h-3.5 w-3.5"} aria-hidden="true" />
            Refresh session
          </button>
          <button
            type="button"
            onClick={onLogout}
            className="inline-flex items-center gap-2 rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-1.5 text-xs font-medium text-destructive transition hover:bg-destructive/20"
          >
            <LogOut className="h-3.5 w-3.5" aria-hidden="true" />
            Logout
          </button>
        </div>
      </Card>

      <Card
        title="Cryptography"
        description="All key derivation and symmetric encryption is performed locally by the Go backend."
      >
        <CryptoRow label="Key derivation" value="Argon2id" />
        <CryptoRow label="Symmetric encryption" value="XChaCha20-Poly1305" />
        <CryptoRow label="Key exchange" value="X25519" />
        <div className="mt-4 flex items-start gap-3 rounded-lg border border-primary/25 bg-primary/5 p-3 text-xs text-primary">
          <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <p className="leading-relaxed">
            The frontend bundle ships <strong>zero</strong> cryptographic code and makes
            <strong> zero</strong> outbound HTTP requests. All privileged operations cross
            the Wails IPC boundary into Go.
          </p>
        </div>
      </Card>
    </div>
  )
}

function Card({
  title,
  description,
  children,
}: {
  title: string
  description?: string
  children: React.ReactNode
}) {
  return (
    <section className="rounded-xl border border-border bg-card/40 p-5">
      <header className="mb-4">
        <h3 className="text-sm font-semibold tracking-tight">{title}</h3>
        {description && <p className="mt-1 text-xs text-muted-foreground">{description}</p>}
      </header>
      <div className="space-y-2">{children}</div>
    </section>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between border-b border-border/60 py-2 last:border-b-0">
      <span className="text-xs text-muted-foreground">{label}</span>
      <span className="text-sm font-medium">{value}</span>
    </div>
  )
}

function CryptoRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between rounded-md bg-background/60 px-3 py-2">
      <span className="text-xs text-muted-foreground">{label}</span>
      <span className="font-mono text-xs text-primary">{value}</span>
    </div>
  )
}
