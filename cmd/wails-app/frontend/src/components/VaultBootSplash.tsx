import { Shield } from "lucide-react"

export function VaultBootSplash() {
  return (
    <div className="fixed inset-0 grid place-items-center bg-background vault-grid">
      <div className="flex flex-col items-center gap-4">
        <div className="relative">
          <div className="absolute inset-0 animate-ping rounded-full bg-primary/20" />
          <div className="relative grid h-16 w-16 place-items-center rounded-2xl border border-border bg-card">
            <Shield className="h-8 w-8 text-primary" aria-hidden="true" />
          </div>
        </div>
        <p className="text-sm font-medium tracking-wide text-muted-foreground">
          Unlocking Omazon Vault…
        </p>
      </div>
    </div>
  )
}
