// Pure state helpers for the GUI reference picker; the window bundle has no Node built-ins.
import { directoryTail, providerName, truncate } from "./labels.ts"
import type { Session } from "./ref.ts"

const trimSeparators = (path: string) => path.length > 1 ? path.replace(/[\\/]+$/, "") : path
const windowsPath = (path: string) => /^(?:[a-z]:[\\/]|\\\\)/i.test(path)

// Mirrors format.ts scopeDirectory without node:path: sessions in the
// conversation's directory show nothing, subdirectories their relative tail.
export function rowDirectory(directory: string, cwd: string, all: boolean) {
  if (!directory) return ""
  if (all) return directoryTail(directory)
  const fold = windowsPath(cwd) ? (path: string) => path.replace(/\\/g, "/").toLowerCase() : (path: string) => path
  const dir = trimSeparators(directory), root = trimSeparators(cwd)
  if (fold(dir) === fold(root)) return ""
  const prefix = fold(root).endsWith("/") ? fold(root) : fold(root) + "/"
  if (fold(dir).startsWith(prefix)) return directoryTail(dir.slice(prefix.length))
  return directoryTail(dir)
}

export function visibleSessions(sessions: Session[], options: { supervisor?: string; provider?: string; filter: string }) {
  const words = options.filter.toLowerCase().split(/\s+/).filter(Boolean)
  return sessions.filter(s => !(s.provider === "opencode" && s.id === options.supervisor))
    .filter(s => !options.provider || s.provider === options.provider)
    .filter(s => {
      const haystack = `${s.title} ${s.id} ${s.project_path} ${providerName(s.provider)}`.toLowerCase()
      return words.every(word => haystack.includes(word))
    })
}

export const providersOf = (sessions: Session[], supervisor?: string) =>
  [...new Set(sessions.filter(s => !(s.provider === "opencode" && s.id === supervisor)).map(s => s.provider))].sort()

export function ago(updatedAt: string, now: number) {
  const at = Date.parse(updatedAt)
  if (Number.isNaN(at)) return ""
  const minutes = Math.max(0, Math.round((now - at) / 60_000))
  if (minutes < 1) return "now"
  if (minutes < 60) return `${minutes}m`
  const hours = Math.round(minutes / 60)
  if (hours < 24) return `${hours}h`
  const days = Math.round(hours / 24)
  if (days < 60) return `${days}d`
  return new Date(at).toISOString().slice(0, 10)
}

// The model reads "The user quoted the following from <subject>:" before the
// quoted lines, so the subject names the conversation and how to reread it.
export function referenceQuote<Icon extends string>(session: Session, text: string, commentID: string, icon: Icon) {
  const title = session.title || session.id
  return {
    type: "quote" as const,
    commentID,
    text: text.trimEnd(),
    source: {
      label: truncate(`${providerName(session.provider)} · ${title}`, 60),
      icon,
      subject: `the ${providerName(session.provider)} conversation "${title}" (another context ${session.id} --provider ${session.provider})`,
    },
  }
}

export const sessionKey = (session: Pick<Session, "id" | "provider">) => `${session.provider}:${session.id}`
