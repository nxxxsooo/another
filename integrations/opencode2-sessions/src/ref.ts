// Shared by the server and TUI parts; gui/lib.js keeps a copy of the parsing
// helpers for the Desktop window, which cannot import TypeScript.
export type Session = { id: string; provider: string; title: string; project_path: string; updated_at: string }

export function parseReferenceInput(input: string) {
  let query = input.trim(), all = false
  while (/^--all(?:\s|$)/.test(query)) { all = true; query = query.replace(/^--all\s*/, "") }
  if (/^--tui(?:\s|$)/.test(query)) throw new Error("/ref does not support --tui or inline annotation.")
  return { query, all }
}

export function parseSessions(text: string, search = false): Session[] {
  const parsed = JSON.parse(text)
  if (search && (!parsed || typeof parsed !== "object" || !Object.hasOwn(parsed, "results") || (parsed.results !== null && !Array.isArray(parsed.results)))) throw new Error("Invalid another search results")
  const value = search ? (parsed.results ?? []).map((hit: { session?: unknown }) => hit?.session) : parsed ?? []
  return checkSessions(value)
}

export function checkSessions(value: unknown): Session[] {
  if (!Array.isArray(value) || value.some(s => !s || typeof s.id !== "string" || typeof s.provider !== "string" || (s.project_path !== undefined && typeof s.project_path !== "string"))) throw new Error("Invalid another session list")
  return value.map(s => ({ ...s, project_path: s.project_path ?? "", title: s.title ?? "" })).sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at))
}

export const listArgs = (all: boolean, query: string) => query
  ? ["search", "--json", "--cached", "--no-wait", ...(all ? ["--all"] : []), "--", query]
  : ["list", "--json", "--cached", ...(all ? ["--all"] : [])]

// A context is read after the list, so its heading holds the newer title.
export const contextTitle = (text: string, fallback: string) => {
  const title = /^# (.+)/.exec(text)?.[1].trim()
  return title && title !== "Untitled session" ? title : fallback
}

export const contextArgs = (session: Pick<Session, "id" | "provider">, all: boolean) =>
  ["context", session.id, "--provider", session.provider, "--cached", ...(all ? ["--all"] : [])]

const listInput = {
  type: "object", properties: { directory: { type: "string" }, all: { type: "boolean" }, query: { type: "string" } },
  required: ["directory", "all", "query"], additionalProperties: false,
} as const
const listOutput = {
  type: "object", properties: { sessions: { type: "array", items: { type: "object" } } },
  required: ["sessions"], additionalProperties: false,
} as const
const contextInput = {
  type: "object", properties: { directory: { type: "string" }, all: { type: "boolean" }, id: { type: "string" }, provider: { type: "string" } },
  required: ["directory", "all", "id", "provider"], additionalProperties: false,
} as const
const contextOutput = { type: "object", properties: { text: { type: "string" } }, required: ["text"], additionalProperties: false } as const
// A declared error carries its message to the client; an undeclared throw
// reaches it only as a generic "RPC call failed".
const errors = { failed: { type: "null" } } as const

// Desktop windows cannot spawn processes, so the server part runs the another CLI
// for them. The TUI keeps running it in its own process.
export const refRPC = {
  id: "another.sessions.ref",
  methods: { list: { input: listInput, output: listOutput, errors }, context: { input: contextInput, output: contextOutput, errors } },
  events: {},
} as const
