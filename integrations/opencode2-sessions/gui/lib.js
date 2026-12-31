// Pure helpers for the Desktop /ref picker. The GUI half is plain CommonJS that
// OpenCode Desktop loads as written, so it cannot import the TypeScript modules
// the server and TUI parts share; src/gui.test.ts keeps these copies in step
// with labels.ts, ref.ts and watch.ts.

// Cell-width/directory-tail rules ported from Annotate's reference picker.
const wide = /[\u1100-\u115F\u2E80-\uA4CF\uAC00-\uD7A3\uF900-\uFAFF\uFE10-\uFE19\uFE30-\uFE6F\uFF00-\uFF60\uFFE0-\uFFE6\u{1F300}-\u{1FAFF}\u{20000}-\u{3FFFD}]/u
const zeroWidth = /[\p{Mark}\u200D\uFE0F]/u
const characterWidth = (c) => zeroWidth.test(c) ? 0 : wide.test(c) ? 2 : 1
const textWidth = (text) => Array.from(text).reduce((n, c) => n + characterWidth(c), 0)

function truncate(text, width, left = false) {
  if (width <= 0) return ""
  if (textWidth(text) <= width) return text
  let result = "", used = 0
  for (const c of left ? Array.from(text).reverse() : Array.from(text)) {
    const next = characterWidth(c)
    if (used + next > width - 1) break
    result = left ? c + result : result + c
    used += next
  }
  return left ? `…${result}` : `${result}…`
}

function directoryTail(directory, depth = 3) {
  const separator = directory.includes("\\") && !directory.includes("/") ? "\\" : "/"
  const parts = directory.split(/[\\/]/).filter(Boolean)
  if (parts.length <= depth && textWidth(directory) <= 28) return directory
  const kept = parts.slice(-depth)
  while (kept.length > 1 && textWidth(kept.join(separator)) > 28) {
    let widest = 0
    for (let i = 1; i < kept.length - 1; i++) if (textWidth(kept[i]) > textWidth(kept[widest])) widest = i
    kept.splice(widest, 1)
  }
  return truncate(kept.join(separator), 28, true)
}

const providers = {
  opencode: "OpenCode", "claude-code": "Claude", codex: "Codex", pi: "Pi", agy: "agy",
  qwen: "Qwen", cursor: "Cursor", commandcode: "Command", codem: "CodeM", hermes: "Hermes", doubao: "Doubao",
}
const providerName = (id) => providers[id] ?? truncate(id, 8)

function parseReferenceInput(input) {
  let query = input.trim(), all = false
  while (/^--all(?:\s|$)/.test(query)) { all = true; query = query.replace(/^--all\s*/, "") }
  if (/^--tui(?:\s|$)/.test(query)) throw new Error("/ref does not support --tui or inline annotation.")
  return { query, all }
}

function checkSessions(value) {
  if (!Array.isArray(value) || value.some(s => !s || typeof s.id !== "string" || typeof s.provider !== "string" || (s.project_path !== undefined && typeof s.project_path !== "string"))) throw new Error("Invalid another session list")
  return value.map(s => ({ ...s, project_path: s.project_path ?? "", title: s.title ?? "" })).sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at))
}

function parseStatus(value) {
  if (!value || typeof value !== "object") throw new Error("Invalid watch status")
  if (!value.groups || typeof value.groups !== "object" || Array.isArray(value.groups)) throw new Error("Invalid watch status")
  for (const members of Object.values(value.groups)) if (!Array.isArray(members) || members.some(id => typeof id !== "string")) throw new Error("Invalid watch group")
  return value
}

const trimSeparators = (path) => path.length > 1 ? path.replace(/[\\/]+$/, "") : path
const windowsPath = (path) => /^(?:[a-z]:[\\/]|\\\\)/i.test(path)

// Mirrors format.ts scopeDirectory without node:path: sessions in the
// conversation's directory show nothing, subdirectories their relative tail.
function rowDirectory(directory, cwd, all) {
  if (!directory) return ""
  if (all) return directoryTail(directory)
  const fold = windowsPath(cwd) ? (path) => path.replace(/\\/g, "/").toLowerCase() : (path) => path
  const dir = trimSeparators(directory), root = trimSeparators(cwd)
  if (fold(dir) === fold(root)) return ""
  const prefix = fold(root).endsWith("/") ? fold(root) : fold(root) + "/"
  if (fold(dir).startsWith(prefix)) return directoryTail(dir.slice(prefix.length))
  return directoryTail(dir)
}

const trimPath = (path) => path.replace(windowsPath(path) ? /(?<=.)[\\/]+$/ : /(?<=.)\/+$/, "")

// Comparison form of a project directory: Windows paths fold case and separators.
function projectKey(directory) {
  const path = trimPath(directory)
  return windowsPath(directory) ? path.replace(/\\/g, "/").toLowerCase() : path
}

function inProject(directory, key) {
  const path = projectKey(directory)
  return path === key || path.startsWith(key.endsWith("/") ? key : `${key}/`)
}

// Sessions arrive newest first, so projects come out by most recent activity,
// counting the sessions in directories below them.
function listProjects(sessions) {
  const paths = new Map()
  for (const s of sessions) if (s.project_path && !paths.has(projectKey(s.project_path))) paths.set(projectKey(s.project_path), trimPath(s.project_path))
  const counts = new Map()
  for (const s of sessions) {
    for (let key = projectKey(s.project_path), below = ""; key && key !== below;) {
      if (paths.has(key)) counts.set(key, (counts.get(key) ?? 0) + 1)
      const slash = key.lastIndexOf("/")
      below = key
      key = slash < 0 ? "" : key.slice(0, slash) || "/"
    }
  }
  const found = [...counts].map(([key, count]) => {
    const path = paths.get(key)
    const slash = windowsPath(path) ? Math.max(path.lastIndexOf("/"), path.lastIndexOf("\\")) : path.lastIndexOf("/")
    return { key, count, name: path.slice(slash + 1) || path, parent: path.slice(0, Math.max(0, slash)) }
  })
  const names = new Map()
  for (const p of found) names.set(p.name, (names.get(p.name) ?? 0) + 1)
  return found.map(p => ({ key: p.key, count: p.count, name: names.get(p.name) > 1 && p.parent ? `${p.name} · ${directoryTail(p.parent)}` : p.name }))
}

function visibleSessions(sessions, options) {
  const words = options.filter.toLowerCase().split(/\s+/).filter(Boolean)
  return sessions.filter(s => !(s.provider === "opencode" && s.id === options.supervisor))
    .filter(s => !options.provider || s.provider === options.provider)
    .filter(s => !options.project || inProject(s.project_path, options.project))
    .filter(s => {
      const haystack = `${s.title} ${s.id} ${s.project_path} ${providerName(s.provider)}`.toLowerCase()
      return words.every(word => haystack.includes(word))
    })
}

const providersOf = (sessions, supervisor) =>
  [...new Set(sessions.filter(s => !(s.provider === "opencode" && s.id === supervisor)).map(s => s.provider))].sort()

function ago(updatedAt, now) {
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

// The model reads "The user quoted the following from <source>:" before the
// quoted lines, so the source names the conversation and how to reread it.
function referenceQuote(session, text, serverName) {
  const title = session.title || session.id
  if (session.server) return {
    text: text.trimEnd(),
    label: truncate(`${serverName} · ${title}`, 60),
    source: `the OpenCode conversation "${title}" on another server, "${serverName}" (session ${session.id}; the another command here cannot read it)`,
  }
  return {
    text: text.trimEnd(),
    label: truncate(`${providerName(session.provider)} · ${title}`, 60),
    source: `the ${providerName(session.provider)} conversation "${title}" (another context ${session.id} --provider ${session.provider})`,
  }
}

const sessionKey = (session) => `${session.server ? `${session.server}/` : ""}${session.provider}:${session.id}`

// Conversations of another connected OpenCode server, read through its own API
// because the another CLI only knows the machine it runs on.
function serverSessions(entries, server) {
  if (!Array.isArray(entries) || entries.some(s => !s || typeof s.id !== "string")) throw new Error("Invalid server session list")
  return checkSessions(entries.filter(s => !s.parentID && !s.time?.archived).map(s => ({
    id: s.id, provider: "opencode", title: s.title ?? "", project_path: s.location?.directory ?? "",
    updated_at: new Date(s.time?.updated ?? 0).toISOString(), server,
  })))
}

// The bounds and layout of internal/recall's Mention view.
const HEAD = 3, TAIL = 6, PER_TURN = 2000
const stamp = (ms) => `${new Date(ms).toISOString().slice(0, 16).replace("T", " ")} UTC`

function dialogue(messages) {
  return messages.flatMap(m => {
    const text = m.type === "user" ? m.text : m.type === "assistant" ? (m.content ?? []).filter(p => p.type === "text").map(p => p.text).join("\n") : ""
    return text?.trim() ? [{ id: m.id, role: m.type === "user" ? "User" : "Assistant", at: m.time?.created, text: text.trim() }] : []
  })
}

// `last` is the closing page of messages in time order; `first` is the opening
// page when the conversation does not fit in one, so what lies between is unknown.
function serverContext(session, serverName, first, last) {
  const closing = dialogue(last)
  const head = (first ? dialogue(first) : closing).slice(0, HEAD)
  const tail = closing.filter(t => !head.some(h => h.id === t.id)).slice(-TAIL)
  const skipped = closing.length - head.length - tail.length
  const render = (turn) => {
    const chars = Array.from(turn.text)
    const text = chars.length > PER_TURN ? `${chars.slice(0, PER_TURN).join("")}\n\n*… ${chars.length - PER_TURN} more characters …*` : turn.text
    return `\n## ${turn.role}${turn.at ? ` · ${stamp(turn.at)}` : ""}\n\n${text}\n`
  }
  return [
    `# ${session.title || "Untitled session"}\n\n`,
    `- Agent: OpenCode on ${serverName}\n`,
    session.project_path ? `- Project on that server: \`${session.project_path}\`\n` : "",
    `- Session: \`${session.id}\`\n- Updated: ${stamp(Date.parse(session.updated_at))}\n`,
    ...head.map(render),
    first ? "\n*… turns omitted …*\n" : skipped > 0 ? `\n*… ${skipped} turns omitted …*\n` : "",
    ...tail.map(render),
  ].join("")
}

// A context is read after the list, so its heading holds the newer title.
const contextTitle = (text, fallback) => {
  const title = /^# (.+)/.exec(text)?.[1].trim()
  return title && title !== "Untitled session" ? title : fallback
}

// The turns of a conversation context, for a preview. `omitted` counts what the
// excerpt left out before a turn; it is true when the number is unknown.
function previewTurns(text) {
  const turns = []
  let turn, omitted
  const close = () => {
    if (!turn) return
    const gap = /(?:^|\n)\*… (?:(\d+) )?turns? omitted …\*\s*$/.exec(turn.text)
    if (gap) { turn.text = turn.text.slice(0, gap.index); omitted = gap[1] ? Number(gap[1]) : true }
    turn.text = turn.text.trim()
    if (turn.text) turns.push(turn)
  }
  for (const line of String(text).split(/\r?\n/)) {
    const head = /^## (?:\d+ · )?(User|Assistant)(?: · (\d{4}-\d\d-\d\d) (\d\d:\d\d) UTC)?$/.exec(line)
    if (head) {
      close()
      turn = { role: head[1], at: head[2] ? `${head[2]}T${head[3]}:00Z` : "", omitted, text: "" }
      omitted = undefined
    } else if (turn) turn.text += `${line}\n`
  }
  close()
  return turns
}

module.exports = { projectKey, inProject, listProjects, contextTitle, previewTurns, providerName, truncate, directoryTail, parseReferenceInput, checkSessions, parseStatus, rowDirectory, visibleSessions, providersOf, ago, referenceQuote, sessionKey, serverSessions, serverContext }
