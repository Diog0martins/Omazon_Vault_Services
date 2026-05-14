// -----------------------------------------------------------------------------
// Single entry point for IPC. React code only imports from this file.
// Depending on the runtime we either bind to the REAL Wails-generated API
// (`window.go.main.App`) or to a local mock used for the v0 preview / browser.
// -----------------------------------------------------------------------------
import type { WailsAppAPI, ProgressEvent } from "./types"
import { mockApp, mockEvents } from "@/mocks/wails"


const wailsListeners = new Map<string, Map<any, (...args: unknown[]) => void>>();

declare global {
  interface Window {
    // Injected by Wails at runtime. `runtime` provides EventsOn/Off.
    runtime?: {
      EventsOn: (name: string, cb: (...args: unknown[]) => void) => void
      EventsOff: (name: string, ...callbacks: Array<(...args: unknown[]) => void>) => void    }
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
export function onEvent(
  name: "vault:session-expired",
  handler: () => void
): () => void;
export function onEvent(name: string, handler: (payload: any) => void): () => void {
  if (isWailsRuntime()) {
     const wrapper = (payload: unknown) => handler(payload)

    // Store the wrapper keyed by the original handler reference.
    if (!wailsListeners.has(name)) {
      wailsListeners.set(name, new Map())
    }
    wailsListeners.get(name)!.set(handler, wrapper)

    window.runtime!.EventsOn(name, wrapper)

    // Return a cleanup function that removes only this wrapper.
    return () => {
      const handlerMap = wailsListeners.get(name)
      if (!handlerMap) return
      const wrapper = handlerMap.get(handler)
      if (!wrapper) return
      // Pass the specific callback to EventsOff to remove only this one.
      window.runtime!.EventsOff(name, wrapper)
      handlerMap.delete(handler)
    }
  }
  return mockEvents.on(name, handler)
}

export type { WailsAppAPI, VaultFile, FileVersion, SessionStatus, ProgressEvent, PublicLink } from "./types"