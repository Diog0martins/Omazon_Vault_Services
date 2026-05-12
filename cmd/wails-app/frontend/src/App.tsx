import { useCallback, useEffect, useState } from "react"
import { Toaster, toast } from "sonner"
import { App as WailsApp, onEvent } from "@/wails-bindings"
import type { SessionStatus } from "@/wails-bindings"
import { LoginScreen } from "@/screens/LoginScreen"
import { Dashboard } from "@/screens/Dashboard"
import { VaultBootSplash } from "@/components/VaultBootSplash"

/**
 * Root shell.
 *
 * Flow:
 *   1. Ask Go for the current session status (IPC: GetSessionStatus).
 *   2. If not authenticated OR not unlocked -> show LoginScreen.
 *   3. Once `session.unlocked === true`, show the Dashboard.
 *
 * The frontend NEVER derives keys and NEVER contacts the API server —
 * it simply reflects whatever Go tells it.
 */
export function App() {
  const [booting, setBooting] = useState(true)
  const [session, setSession] = useState<SessionStatus>({
    authenticated: false,
    unlocked: false,
  })

  const refreshSession = useCallback(async () => {
    try {
      // IPC: ask Go for the current session state.
      const s = await WailsApp.GetSessionStatus()
      setSession(s)
    } catch (err) {
      console.error("[v0] GetSessionStatus failed", err)
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    ;(async () => {
      await refreshSession()
      if (!cancelled) {
        // Small delay so the boot splash doesn't flash.
        setTimeout(() => setBooting(false), 400)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [refreshSession])

  useEffect(() => {
    const off = onEvent("vault:session-expired", () => {
      // Alert the user
      toast.error("Session Expired", { 
        description: "Your security token has expired. Please log in again to continue." 
      })
      // Lock the vault and trigger the LoginScreen render
      setSession({ authenticated: false, unlocked: false })
    })

    // Clean up the listener if the component unmounts
    return off
  }, [])

  const handleLogout = useCallback(async () => {
    try {
      // IPC: Go wipes master key from RAM, clears credentials/session.json.
      await WailsApp.Logout()
      setSession({ authenticated: false, unlocked: false })
      toast.success("Session terminated. Master key wiped from memory.")
    } catch (err) {
      toast.error("Logout failed", {
        description: err instanceof Error ? err.message : String(err),
      })
    }
  }, [])

  return (
    <>
      {booting ? (
        <VaultBootSplash />
      ) : !session.unlocked ? (
        <LoginScreen session={session} onSessionChange={setSession} />
      ) : (
        <Dashboard session={session} onLogout={handleLogout} onSessionChange={setSession} />
      )}

      <Toaster
        theme="dark"
        position="bottom-right"
        richColors
        closeButton
        toastOptions={{
          style: {
            background: "var(--color-card)",
            border: "1px solid var(--color-border)",
            color: "var(--color-foreground)",
          },
        }}
      />
    </>
  )
}
