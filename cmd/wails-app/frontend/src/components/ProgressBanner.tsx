import { Lock, Upload, Download, FileCheck2, TriangleAlert } from "lucide-react"
import type { ProgressEvent } from "@/wails-bindings"
import { cn } from "@/lib/utils"

type Props = { progress: ProgressEvent }

const phaseCopy: Record<ProgressEvent["phase"], { label: string; icon: typeof Lock }> = {
  encrypting: { label: "Encrypting", icon: Lock },
  uploading: { label: "Uploading", icon: Upload },
  downloading: { label: "Downloading", icon: Download },
  decrypting: { label: "Decrypting", icon: Lock },
  done: { label: "Complete", icon: FileCheck2 },
  error: { label: "Error", icon: TriangleAlert },
}

export function ProgressBanner({ progress }: Props) {
  const { label, icon: Icon } = phaseCopy[progress.phase]
  const pct = Math.round((progress.progress ?? 0) * 100)
  const isError = progress.phase === "error"

  return (
    <div
      role="status"
      aria-live="polite"
      className={cn(
        "mb-4 overflow-hidden rounded-xl border bg-card",
        isError ? "border-destructive/40" : "border-border"
      )}
    >
      <div className="flex items-center gap-3 px-4 py-3">
        <div
          className={cn(
            "grid h-8 w-8 place-items-center rounded-lg",
            isError ? "bg-destructive/15 text-destructive" : "bg-primary/15 text-primary"
          )}
        >
          <Icon className="h-4 w-4" aria-hidden="true" />
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex items-center justify-between gap-3 text-sm">
            <p className="truncate font-medium">
              <span className="text-muted-foreground">{label}:</span>{" "}
              <span>{progress.fileName ?? "file"}</span>
            </p>
            <span className="shrink-0 font-mono text-xs text-muted-foreground tabular-nums">
              {pct}%
            </span>
          </div>
          <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-muted">
            <div
              className={cn(
                "h-full rounded-full transition-all",
                isError ? "bg-destructive" : "bg-primary"
              )}
              style={{ width: `${pct}%` }}
              aria-hidden="true"
            />
          </div>
        </div>
      </div>
    </div>
  )
}
