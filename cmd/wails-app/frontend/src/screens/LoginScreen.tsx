import { useEffect, useState } from "react"
import { toast } from "sonner"
import { Eye, EyeOff, KeyRound, Loader2, Lock, Shield, ShieldCheck } from "lucide-react"
import { App as WailsApp, onEvent } from "@/wails-bindings"
import type { SessionStatus } from "@/wails-bindings"
import { cn } from "@/lib/utils"

type Props = {
  session: SessionStatus
  onSessionChange: (s: SessionStatus) => void
}

/**
 * Two-step login:
 *   Step 1 — Google OIDC via Go (opens system browser).
 *   Step 2 — Vault password -> Go derives Master Key in RAM (Argon2id).
 *
 * The password NEVER leaves this process boundary: we just forward it to Go
 * via IPC. Go keeps it only long enough to derive keys, then zeroes it.
 */
export function LoginScreen({ session, onSessionChange }: Props) {
  const [googleLoading, setGoogleLoading] = useState(false)
  const [unlockLoading, setUnlockLoading] = useState(false)
  const [password, setPassword] = useState("")
  const [showPassword, setShowPassword] = useState(false)
  const [isFirstTime, setIsFirstTime] = useState(false)

  // Listen for the Go backend signalling a new-user registration flow.
  useEffect(() => {
    const unsub = onEvent("vault:first-time-setup" as any, () => {
      setIsFirstTime(true)
    })
    return unsub
  }, [])

  const handleGoogleLogin = async () => {
    setGoogleLoading(true)
    try {
      // IPC: Go opens the default browser, spins up :9999, waits for callback,
      // and persists credentials/session.json. We simply await completion.
      await WailsApp.StartGoogleLogin()
      const status = await WailsApp.GetSessionStatus()
      onSessionChange(status)
      toast.success("Google sign-in complete", {
        description: "Now enter your Vault password to derive your master key.",
      })
    } catch (err) {
      toast.error("Google sign-in failed", {
        description: err instanceof Error ? err.message : String(err),
      })
    } finally {
      setGoogleLoading(false)
    }
  }

  const handleUnlock = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!password) {
      toast.error("Vault password required")
      return
    }
    setUnlockLoading(true)
    try {
      // IPC: Argon2id derivation happens in Go. The master key is kept in
      // Go RAM only — never returned to the frontend.
      const status = isFirstTime
        ? await WailsApp.UnlockVaultFirstTime(password)
        : await WailsApp.UnlockVault(password)
      onSessionChange(status)
      toast.success(isFirstTime ? "Vault created and unlocked" : "Vault unlocked")
      setPassword("")
    } catch (err) {
      toast.error("Unlock failed", {
        description: err instanceof Error ? err.message : String(err),
      })
    } finally {
      setUnlockLoading(false)
    }
  }

  return (
    <main className="relative min-h-dvh w-full overflow-hidden">
      {/* Background texture */}
      <div className="absolute inset-0 vault-grid opacity-40" aria-hidden="true" />
      <div
        className="absolute inset-0"
        style={{
          background:
            "radial-gradient(ellipse at 20% 0%, oklch(0.28 0.08 160 / 0.25), transparent 50%), radial-gradient(ellipse at 80% 100%, oklch(0.28 0.08 235 / 0.25), transparent 55%)",
        }}
        aria-hidden="true"
      />

      <div className="relative z-10 grid min-h-dvh place-items-center p-6">
        <div className="w-full max-w-md">
          {/* Brand */}
          <header className="mb-8 flex items-center gap-3">
            <div className="grid h-11 w-11 place-items-center rounded-xl border border-border bg-card shadow-sm">
              <Shield className="h-5 w-5 text-primary" aria-hidden="true" />
            </div>
            <div>
              <h1 className="text-lg font-semibold tracking-tight">Omazon Vault</h1>
              <p className="text-xs text-muted-foreground">Zero-knowledge secure storage</p>
            </div>
          </header>

          <section
            className="rounded-2xl border border-border bg-card/70 p-6 shadow-xl backdrop-blur"
            aria-labelledby="auth-title"
          >
            <div className="mb-6 flex items-center gap-2">
              <h2 id="auth-title" className="text-base font-semibold">
                {session.authenticated
                  ? isFirstTime
                    ? "Create your Vault password"
                    : "Unlock your Vault"
                  : "Sign in"}
              </h2>
              <StepBadge
                active={!session.authenticated}
                done={session.authenticated}
                label="Step 1"
              />
              <StepBadge active={session.authenticated} done={false} label="Step 2" />
            </div>

            {/* Step 1: Google */}
            <div
              className={cn(
                "space-y-3 transition-opacity",
                session.authenticated && "opacity-50 pointer-events-none"
              )}
            >
              <p className="text-sm text-muted-foreground">
                Authenticate with Google OpenID Connect. The browser will open and
                return a token to the local Wails process.
              </p>
              <button
                type="button"
                onClick={handleGoogleLogin}
                disabled={googleLoading || session.authenticated}
                className="group inline-flex w-full items-center justify-center gap-3 rounded-lg border border-border bg-background px-4 py-2.5 text-sm font-medium transition hover:bg-accent focus:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-60"
              >
                {googleLoading ? (
                  <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                ) : session.authenticated ? (
                  <ShieldCheck className="h-4 w-4 text-primary" aria-hidden="true" />
                ) : (
                  <GoogleMark />
                )}
                <span>
                  {session.authenticated
                    ? `Signed in${session.email ? ` as ${session.email}` : ""}`
                    : googleLoading
                      ? "Opening browser…"
                      : "Sign in with Google"}
                </span>
              </button>
            </div>

            {/* Divider */}
            <div className="my-6 flex items-center gap-3">
              <span className="h-px flex-1 bg-border" />
              <span className="text-[10px] font-medium uppercase tracking-[0.18em] text-muted-foreground">
                and then
              </span>
              <span className="h-px flex-1 bg-border" />
            </div>

            {/* Step 2: Vault password */}
            <form
              onSubmit={handleUnlock}
              className={cn(
                "space-y-4 transition-opacity",
                !session.authenticated && "opacity-50 pointer-events-none"
              )}
              aria-disabled={!session.authenticated}
            >
              <div className="space-y-1.5">
                <label
                  htmlFor="vault-password"
                  className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground"
                >
                  <KeyRound className="h-3.5 w-3.5" aria-hidden="true" />
                  {isFirstTime ? "Create Vault Password" : "Vault Password"}
                </label>
                <div className="relative">
                  <Lock
                    className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                    aria-hidden="true"
                  />
                  <input
                    id="vault-password"
                    type={showPassword ? "text" : "password"}
                    autoComplete={isFirstTime ? "new-password" : "current-password"}
                    spellCheck={false}
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder={
                      isFirstTime
                        ? "Choose a strong Vault password"
                        : "Enter your Vault password"
                    }
                    className="h-10 w-full rounded-lg border border-border bg-input/50 pl-9 pr-10 text-sm outline-none transition placeholder:text-muted-foreground focus:border-ring focus:ring-2 focus:ring-ring/30"
                    disabled={!session.authenticated}
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword((v) => !v)}
                    className="absolute right-2 top-1/2 -translate-y-1/2 rounded-md p-1.5 text-muted-foreground transition hover:bg-accent hover:text-foreground"
                    aria-label={showPassword ? "Hide password" : "Show password"}
                    tabIndex={-1}
                  >
                    {showPassword ? (
                      <EyeOff className="h-4 w-4" aria-hidden="true" />
                    ) : (
                      <Eye className="h-4 w-4" aria-hidden="true" />
                    )}
                  </button>
                </div>
                <p className="pt-1 text-[11px] leading-relaxed text-muted-foreground">
                  {isFirstTime
                    ? "This password encrypts your private key locally. It is never sent to the server."
                    : <>Your password is used locally by the Go backend to derive your master key via Argon2id. It is <span className="font-medium text-foreground">never</span> sent to the server.</>}
                </p>
              </div>

              <button
                type="submit"
                disabled={unlockLoading || !session.authenticated}
                className="inline-flex w-full items-center justify-center gap-2 rounded-lg bg-primary px-4 py-2.5 text-sm font-semibold text-primary-foreground shadow-sm transition hover:brightness-110 focus:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-60"
              >
                {unlockLoading ? (
                  <>
                    <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                    {isFirstTime ? "Creating vault…" : "Deriving master key…"}
                  </>
                ) : (
                  <>
                    <ShieldCheck className="h-4 w-4" aria-hidden="true" />
                    {isFirstTime ? "Create Vault" : "Unlock Vault"}
                  </>
                )}
              </button>
            </form>
          </section>

          <footer className="mt-6 flex items-center justify-center gap-2 text-[11px] text-muted-foreground">
            <Lock className="h-3 w-3" aria-hidden="true" />
            <span>
              End-to-end encrypted · XChaCha20-Poly1305 · X25519 · Argon2id
            </span>
          </footer>
        </div>
      </div>
    </main>
  )
}

function StepBadge({
  active,
  done,
  label,
}: {
  active: boolean
  done: boolean
  label: string
}) {
  return (
    <span
      className={cn(
        "rounded-full border px-2 py-0.5 text-[10px] font-medium uppercase tracking-wider",
        done && "border-primary/40 bg-primary/10 text-primary",
        active && !done && "border-secondary/40 bg-secondary/10 text-secondary",
        !active && !done && "border-border bg-muted/40 text-muted-foreground"
      )}
    >
      {label}
    </span>
  )
}

function GoogleMark() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true">
      <path
        d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z"
        fill="#4285F4"
      />
      <path
        d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z"
        fill="#34A853"
      />
      <path
        d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z"
        fill="#FBBC05"
      />
      <path
        d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z"
        fill="#EA4335"
      />
    </svg>
  )
}
