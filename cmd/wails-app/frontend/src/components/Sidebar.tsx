import { LogOut, Settings, Shield, Users, Vault } from "lucide-react"
import type { SessionStatus } from "@/wails-bindings"
import { cn } from "@/lib/utils"

export type NavKey = "vault" | "shared" | "settings"

type Props = {
  active: NavKey
  onChange: (key: NavKey) => void
  session: SessionStatus
  onLogout: () => Promise<void>
}

const items: { key: NavKey; label: string; icon: typeof Vault }[] = [
  { key: "vault", label: "My Vault", icon: Vault },
  { key: "shared", label: "Shared with me", icon: Users },
  { key: "settings", label: "Settings", icon: Settings },
]

export function Sidebar({ active, onChange, session, onLogout }: Props) {
  return (
    <aside className="flex min-h-dvh flex-col border-r border-border bg-card/40">
      <div className="flex items-center gap-3 px-5 py-5">
        <div className="grid h-9 w-9 place-items-center rounded-lg border border-border bg-background">
          <Shield className="h-[18px] w-[18px] text-primary" aria-hidden="true" />
        </div>
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold tracking-tight">Omazon Vault</p>
          <p className="truncate text-[11px] text-muted-foreground">Zero-knowledge</p>
        </div>
      </div>

      <nav className="flex-1 px-3 py-2" aria-label="Primary">
        <ul className="space-y-1">
          {items.map((item) => {
            const Icon = item.icon
            const isActive = active === item.key
            return (
              <li key={item.key}>
                <button
                  type="button"
                  onClick={() => onChange(item.key)}
                  className={cn(
                    "group flex w-full items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition",
                    isActive
                      ? "bg-primary/10 text-primary"
                      : "text-muted-foreground hover:bg-accent hover:text-foreground"
                  )}
                  aria-current={isActive ? "page" : undefined}
                >
                  <Icon
                    className={cn(
                      "h-4 w-4 shrink-0",
                      isActive ? "text-primary" : "text-muted-foreground group-hover:text-foreground"
                    )}
                    aria-hidden="true"
                  />
                  <span className="truncate">{item.label}</span>
                </button>
              </li>
            )
          })}
        </ul>
      </nav>

      <div className="border-t border-border p-3">
        <div className="mb-2 rounded-lg border border-border bg-background/60 p-3">
          <div className="flex items-center gap-3">
            <div className="grid h-9 w-9 place-items-center rounded-full bg-primary/15 text-xs font-semibold text-primary">
              {(session.name ?? session.email ?? "U").slice(0, 1).toUpperCase()}
            </div>
            <div className="min-w-0">
              <p className="truncate text-sm font-medium">{session.name ?? "Vault user"}</p>
              <p className="truncate text-[11px] text-muted-foreground">
                {session.email ?? "not signed in"}
              </p>
            </div>
          </div>
          <div className="mt-2 flex items-center gap-1.5 text-[10px] text-muted-foreground">
            <span
              className={cn(
                "h-1.5 w-1.5 rounded-full",
                session.unlocked ? "bg-primary" : "bg-muted-foreground/60"
              )}
              aria-hidden="true"
            />
            <span>{session.unlocked ? "Master key in RAM" : "Locked"}</span>
          </div>
        </div>

        <button
          type="button"
          onClick={onLogout}
          className="inline-flex w-full items-center gap-2 rounded-lg px-3 py-2 text-sm font-medium text-muted-foreground transition hover:bg-destructive/10 hover:text-destructive focus:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <LogOut className="h-4 w-4" aria-hidden="true" />
          Logout
        </button>
      </div>
    </aside>
  )
}
