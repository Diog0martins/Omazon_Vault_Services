import { FileLock2, Upload, Users } from "lucide-react"

type Props = {
  variant: "mine" | "shared"
  onUpload?: () => void
}

export function EmptyState({ variant, onUpload }: Props) {
  const isShared = variant === "shared"
  const Icon = isShared ? Users : FileLock2
  return (
    <div className="grid place-items-center rounded-xl border border-dashed border-border bg-card/30 py-20">
      <div className="flex max-w-md flex-col items-center text-center">
        <div className="grid h-14 w-14 place-items-center rounded-2xl border border-border bg-background">
          <Icon className="h-6 w-6 text-muted-foreground" aria-hidden="true" />
        </div>
        <h3 className="mt-4 text-base font-semibold">
          {isShared ? "No files shared with you yet" : "Your vault is empty"}
        </h3>
        <p className="mt-1 text-sm text-muted-foreground">
          {isShared
            ? "When someone shares an encrypted file with your account, it will appear here."
            : "Upload a file to encrypt it locally with XChaCha20-Poly1305 and store it safely."}
        </p>
        {onUpload && !isShared && (
          <button
            type="button"
            onClick={onUpload}
            className="mt-5 inline-flex items-center gap-2 rounded-lg bg-primary px-3.5 py-2 text-sm font-semibold text-primary-foreground shadow-sm transition hover:brightness-110 focus:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <Upload className="h-4 w-4" aria-hidden="true" />
            Upload your first file
          </button>
        )}
      </div>
    </div>
  )
}
