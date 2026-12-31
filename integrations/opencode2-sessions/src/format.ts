import { posix, win32 } from "node:path"
import { directoryTail, providerName, textWidth, truncate } from "./labels.ts"

const pad = (text: string, width: number) => text + " ".repeat(Math.max(0, width - textWidth(text)))

export function scopeDirectory(directory: string, cwd: string, all: boolean) {
  if (!directory) return ""
  if (all) return directoryTail(directory)
  const paths = /^(?:[a-z]:[\\/]|\\\\)/i.test(cwd) ? win32 : posix
  const relative = paths.relative(cwd, directory)
  return relative ? directoryTail(paths.isAbsolute(relative) ? directory : relative) : ""
}

const windowsPath = (path: string) => /^(?:[a-z]:[\\/]|\\\\)/i.test(path)
const trimPath = (path: string) => path.replace(windowsPath(path) ? /(?<=.)[\\/]+$/ : /(?<=.)\/+$/, "")

// Comparison form of a project directory: Windows paths fold case and separators.
export function projectKey(directory: string) {
  const path = trimPath(directory)
  return windowsPath(directory) ? path.replace(/\\/g, "/").toLowerCase() : path
}

export function inProject(directory: string, key: string) {
  const path = projectKey(directory)
  return path === key || path.startsWith(key.endsWith("/") ? key : `${key}/`)
}

// Sessions arrive newest first, so projects come out by most recent activity,
// counting the sessions in directories below them.
export function listProjects(sessions: readonly { project_path: string }[]) {
  const paths = new Map<string, string>()
  for (const s of sessions) if (s.project_path && !paths.has(projectKey(s.project_path))) paths.set(projectKey(s.project_path), trimPath(s.project_path))
  const counts = new Map<string, number>()
  for (const s of sessions) {
    for (let key = projectKey(s.project_path), below = ""; key && key !== below;) {
      if (paths.has(key)) counts.set(key, (counts.get(key) ?? 0) + 1)
      const slash = key.lastIndexOf("/")
      below = key
      key = slash < 0 ? "" : key.slice(0, slash) || "/"
    }
  }
  const found = [...counts].map(([key, count]) => {
    const path = paths.get(key)!
    const slash = windowsPath(path) ? Math.max(path.lastIndexOf("/"), path.lastIndexOf("\\")) : path.lastIndexOf("/")
    return { key, count, name: path.slice(slash + 1) || path, parent: path.slice(0, Math.max(0, slash)) }
  })
  const names = new Map<string, number>()
  for (const p of found) names.set(p.name, (names.get(p.name) ?? 0) + 1)
  return found.map(p => ({ key: p.key, count: p.count, name: names.get(p.name)! > 1 && p.parent ? `${p.name} · ${directoryTail(p.parent)}` : p.name }))
}

export function sessionOption(session: { id: string; provider: string; title: string }, directory: string, directoryColumn: boolean, busy: boolean, watched: boolean, terminalWidth: number) {
  const footer = pad(`[${providerName(session.provider)}]`, 10) + (directoryColumn ? "  " + pad(directory, 28) : "")
  // The SDK's footer is a separate muted, non-shrinking column. Do not use
  // description: it is appended inside the title's text node and can collide.
  const markers = `${busy ? "●" : " "} ${watched ? "盯" : "  "}  `
  const rowWidth = Math.min(61, Math.max(1, Math.min(116, terminalWidth - 2) - 12 - textWidth(footer)))
  return { title: markers + truncate(session.title || session.id, Math.max(1, rowWidth - textWidth(markers))), value: `${session.provider}:${session.id}`, footer }
}

export function commentLayout(columns: number, rows: number, lines = 1) {
  const width = Math.max(1, Math.min(88, columns - 2) - 4)
  const maxRows = Math.max(1, Math.min(12, rows - 14))
  return { width, fieldRows: Math.min(maxRows, Math.max(5, lines)), maxRows }
}

// virtualLineCount can be viewport-limited by OpenTUI. Grow from document
// content instead, including wrapped CJK cells, not the current viewport.
export function commentLineCount(text: string, width: number) {
  return text.split(/\r?\n/).reduce((n, line) => n + Math.max(1, Math.ceil(textWidth(line) / Math.max(1, width))), 0)
}

export function commentHeader(source: string, destination: string, provider: string, directory: string, width: number) {
  const tail = directoryTail(directory)
  const suffix = ` · ${providerName(provider)}${tail ? ` · ${tail}` : ""}`
  return {
    title: truncate(`Reference into ${destination || "New session"}`, width),
    source: truncate(`From ${truncate(source, Math.max(1, width - 5 - textWidth(suffix)))}${suffix}`, width),
  }
}
