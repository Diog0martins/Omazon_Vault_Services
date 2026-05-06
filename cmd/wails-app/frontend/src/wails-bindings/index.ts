// -----------------------------------------------------------------------------
// Single entry point for IPC. React code only imports from this file.
// Depending on the runtime we either bind to the REAL Wails-generated API
// (`window.go.main.App`) or to a local mock used for the v0 preview / browser.
// -----------------------------------------------------------------------------
import type { WailsAppAPI, ProgressEvent } from "./types"
import { mockApp, mockEvents } from "@/mocks/wails"

declare global {
  interface Window {
    // Injected by Wails at runtime. `runtime` provides EventsOn/Off.
    runtime?: {
      EventsOn: (name: string, cb: (...args: unknown[]) => void) => void
      EventsOff: (name: string) => void
    }
    go?: {
      main?: {
        App?: WailsAppAPI
      }
    }
  }
}

function isWailsRuntime(): boolean {
  return typeof window !== "undefined" && !!window.go?.main?.App && !!window.runtime
}

/**
 * Typed handle to the Go backend. In a real Wails build this proxies to
 * `window.go.main.App`; in the browser preview it proxies to the mock.
 */
export const App: WailsAppAPI = new Proxy({} as WailsAppAPI, {
  get(_target, prop: string) {
    if (isWailsRuntime()) {
      // IPC — every method call below is a Wails IPC boundary.
      return (window.go!.main!.App as unknown as Record<string, unknown>)[prop]
    }
    return (mockApp as unknown as Record<string, unknown>)[prop]
  },
})

/**
 * Subscribes to a Go-emitted event (e.g. upload/download progress).
 * Returns an unsubscribe function.
 */
export function onEvent(
  name: "vault:progress",
  handler: (e: ProgressEvent) => void
): () => void
export function onEvent(name: string, handler: (payload: any) => void): () => void {
  if (isWailsRuntime()) {
    window.runtime!.EventsOn(name, (payload: unknown) => handler(payload))
    return () => window.runtime!.EventsOff(name)
  }
  return mockEvents.on(name, handler)
}

export type { WailsAppAPI, VaultFile, SessionStatus, ProgressEvent, PublicLink } from "./types"
