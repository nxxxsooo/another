import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { createRequire } from "node:module"
import { test } from "node:test"
import { inProject, listProjects } from "./format.ts"
import { directoryTail, providerName, truncate } from "./labels.ts"
import { checkSessions, parseReferenceInput } from "./ref.ts"
import { parseStatus } from "./watch.ts"

const require = createRequire(import.meta.url)
const lib = require("../gui/lib.js")

type Session = { id: string; provider: string; title: string; project_path: string; updated_at: string }
const session = (id: string, provider: string, title: string, project_path = ""): Session => ({ id, provider, title, project_path, updated_at: "2026-12-14T10:00:00Z" })

test("row directories hide the conversation root and show subdirectory or foreign tails", () => {
  assert.equal(lib.rowDirectory("/work/app", "/work/app", false), "")
  assert.equal(lib.rowDirectory("/work/app/", "/work/app", false), "")
  assert.equal(lib.rowDirectory("/work/app/pkg/api", "/work/app", false), "pkg/api")
  assert.equal(lib.rowDirectory("/work/app-sibling", "/work/app", false), "/work/app-sibling")
  assert.equal(lib.rowDirectory("/work/app/pkg", "/work/app", true), "/work/app/pkg")
  assert.equal(lib.rowDirectory("", "/work/app", false), "")
})

test("row directories fold Windows drive case and separators", () => {
  assert.equal(lib.rowDirectory("C:\\Work\\App", "c:\\work\\app", false), "")
  assert.equal(lib.rowDirectory("C:\\Work\\App\\pkg", "c:\\work\\app", false), "pkg")
  assert.equal(lib.rowDirectory("C:\\Work\\AppX", "c:\\work\\app", false), "C:\\Work\\AppX")
  assert.equal(lib.rowDirectory("D:\\other", "C:\\work", false), "D:\\other")
})

test("visible sessions exclude the current OpenCode conversation and match every filter word", () => {
  const all = [session("ses_me", "opencode", "Me"), session("ses_me", "codex", "Same id elsewhere"), session("a", "pi", "Fix login bug", "/x/auth"), session("b", "claude-code", "Docs")]
  assert.deepEqual(lib.visibleSessions(all, { supervisor: "ses_me", filter: "" }).map((s: Session) => s.provider), ["codex", "pi", "claude-code"])
  assert.deepEqual(lib.visibleSessions(all, { supervisor: "ses_me", filter: "login AUTH" }).map((s: Session) => s.id), ["a"])
  assert.deepEqual(lib.visibleSessions(all, { supervisor: "ses_me", filter: "claude" }).map((s: Session) => s.id), ["b"])
  assert.deepEqual(lib.visibleSessions(all, { supervisor: "ses_me", provider: "pi", filter: "" }).map((s: Session) => s.id), ["a"])
  assert.deepEqual(lib.providersOf(all, "ses_me"), ["claude-code", "codex", "pi"])
})

test("ages are compact and fall back to a date", () => {
  const now = Date.parse("2026-12-14T12:00:00Z")
  assert.equal(lib.ago("2026-12-14T12:00:20Z", now), "now")
  assert.equal(lib.ago("2026-12-14T11:55:00Z", now), "5m")
  assert.equal(lib.ago("2026-12-14T09:00:00Z", now), "3h")
  assert.equal(lib.ago("2026-12-10T12:00:00Z", now), "4d")
  assert.equal(lib.ago("2026-01-01T00:00:00Z", now), "2026-01-01")
  assert.equal(lib.ago("bad", now), "")
})

test("reference quotes name the conversation for the model", () => {
  assert.deepEqual(lib.referenceQuote(session("abc", "codex", ""), "# Context\n\n"), {
    text: "# Context",
    label: "Codex · abc",
    source: "the Codex conversation \"abc\" (another context abc --provider codex)",
  })
})

test("the GUI helper copies agree with the shared TypeScript modules", () => {
  for (const text of ["short", "a much longer title that has to be cut somewhere", "界面标题很长很长很长很长很长很长很长很长", "emoji 🙂 and e\u0301 marks"]) {
    for (const width of [0, 1, 8, 28, 60]) {
      assert.equal(lib.truncate(text, width), truncate(text, width))
      assert.equal(lib.truncate(text, width, true), truncate(text, width, true))
    }
  }
  for (const dir of ["/", "/a", "/Users/me/Documents/sync/GitHub/another", "C:\\Users\\me\\Work\\a-very-long-project-directory-name\\src", "/very-long-segment-name-one/very-long-segment-name-two/three/four"]) {
    assert.equal(lib.directoryTail(dir), directoryTail(dir))
    assert.equal(lib.directoryTail(dir, 2), directoryTail(dir, 2))
  }
  for (const id of ["opencode", "claude-code", "codex", "pi", "agy", "qwen", "cursor", "commandcode", "codem", "hermes", "doubao", "unknown-provider"]) assert.equal(lib.providerName(id), providerName(id))
  for (const input of ["", "  hello  ", "--all", "--all  --all x y", "--all-in-one", "pi --all"]) assert.deepEqual(lib.parseReferenceInput(input), parseReferenceInput(input))
  assert.throws(() => lib.parseReferenceInput("--tui x"), /does not support --tui/)
  assert.throws(() => parseReferenceInput("--tui x"), /does not support --tui/)
  const sessions = [{ id: "a", provider: "pi", title: "A", project_path: "/a", updated_at: "2026-01-01T00:00:00Z" }, { id: "b", provider: "codex", updated_at: "2026-02-01T00:00:00Z" }]
  assert.deepEqual(lib.checkSessions(sessions), checkSessions(sessions))
  for (const bad of [null, [{ id: 1, provider: "x" }], [{ id: "a", provider: "x", project_path: 3 }]]) {
    assert.throws(() => lib.checkSessions(bad), /Invalid another session list/)
    assert.throws(() => checkSessions(bad), /Invalid another session list/)
  }
  for (const status of [{ groups: {} }, { groups: { a: ["b"] } }]) assert.deepEqual(lib.parseStatus(status), parseStatus(status))
  for (const bad of [null, {}, { groups: [] }, { groups: { a: [1] } }]) {
    assert.throws(() => lib.parseStatus(bad))
    assert.throws(() => parseStatus(bad as never))
  }
})

// A stand-in for the Desktop window host: ui.* builds plain nodes, services
// record what the plugin asks of them, and init.js runs as the host would run it.
type Node = { t: string; a: any; b?: any }
const node = (t: string) => (a?: any, b?: any): Node => ({ t, a, b })
const ui = new Proxy({}, { get: (_, name: string) => node(name) }) as Record<string, (a?: any, b?: any) => Node>

function* walk(n: any): Generator<Node> {
  if (!n || typeof n !== "object") return
  if (Array.isArray(n)) { for (const child of n) yield* walk(child); return }
  if (typeof n.t !== "string") return
  yield n
  if (n.t === "virtualList") for (let i = 0; i < n.a.count; i++) yield* walk(n.a.renderRow(i))
  yield* walk(n.b)
}
const texts = (root: Node) => [...walk(root)].filter(n => n.t === "text").map(n => String(n.a))
const rowsOf = (root: Node) => [...walk(root)].filter(n => n.t === "option")
const rowTitles = (root: Node) => rowsOf(root).map(row => [...walk(row.b)].filter(n => n.t === "text")[1].a)
const press = (n: Node) => n.a.onPress()

function signal() {
  const listeners: Array<(...args: any[]) => void> = []
  let version = 0
  return { Connect: (fn: (...args: any[]) => void) => { listeners.push(fn) }, Fire: (...args: any[]) => { version++; for (const fn of listeners) fn(...args) }, Version: () => version }
}

type RpcCall = { rpc: string; method: string; input: any; options: any }
function host(options: { routed?: object | null; active?: boolean; quotable?: boolean; handlers: Record<string, (input: any) => any>; servers?: object[]; request?: (path: string, server: string) => any }) {
  const calls: RpcCall[] = []
  const toasts: any[] = []
  const quotes: any[] = []
  const inserted: string[] = []
  const log: string[] = []
  const contributions: { commands: any[]; dialogs: any[] } = { commands: [], dialogs: [] }
  const state = { routed: options.routed === undefined ? { id: "ses_me", directory: "/work/app", serverId: "local" } : options.routed, busy: new Set<string>() }
  const focused: string[] = []
  const makeEditor = (name: string) => {
    const text = { value: "" }, changed = signal(), keys = signal()
    return {
      Text: () => text.value, SetText: (value: string) => { text.value = value; changed.Fire(value) }, Version: () => changed.Version(), Focus: () => { focused.push(name) },
      Changed: changed, KeyPressed: keys, Submitted: signal(),
    }
  }
  const editors = [makeEditor("filter"), makeEditor("note")]
  let created = 0
  const sessionsChanged = signal()
  const services = {
    Server: {
      RpcAsync: async (rpc: string, method: string, input: any, opts: any) => {
        calls.push({ rpc, method, input, options: opts })
        return options.handlers[`${rpc}/${method}`](input)
      },
      RequestAsync: async (_method: string, path: string, _body: any, opts: any) => options.request!(path, opts.server),
      EncodeUri: encodeURIComponent,
    },
    Servers: { List: () => options.servers ?? [{ key: "local", name: "This Mac" }] },
    Sessions: { Routed: () => state.routed, Get: (id: string) => ({ id, busy: state.busy.has(id) }), Changed: sessionsChanged },
    Composer: {
      Active: () => options.active ?? true, Quotable: () => options.quotable ?? true,
      AttachQuote: (spec: any) => { log.push("attach"); quotes.push(spec) },
      InsertText: (text: string) => { log.push("insert"); inserted.push(text) },
      Focus: () => log.push("focus"),
    },
    Dialog: { Open: (id: string) => log.push(`open:${id}`), Close: () => log.push("close") },
    Toast: { Show: (spec: any) => toasts.push(spec) },
    App: { Platform: "macos" },
    Theme: { IsDark: () => false, Changed: signal() },
  }
  const ctx = {
    services, CreateSignal: signal, CreateEditor: () => editors[created++],
    AddCommand: (spec: any) => contributions.commands.push(spec), AddDialog: (spec: any) => contributions.dialogs.push(spec),
  }
  const source = readFileSync(new URL("../gui/init.js", import.meta.url), "utf8")
  const module = { exports: undefined as any }
  const modules: Record<string, unknown> = { "@opencode/plugin": { defineWindow: (setup: unknown) => setup }, "@opencode/ui": ui, "./lib": lib }
  new Function("require", "module", "task", source)((id: string) => modules[id], module, { defer: (fn: () => void) => fn() })
  module.exports(ctx)
  const [command] = contributions.commands, [dialog] = contributions.dialogs
  const render = () => dialog.render({ Memo: (_key: string, _version: unknown, build: () => Node) => build() }, {}) as Node
  return { calls, toasts, quotes, inserted, log, focused, command, dialog, render, editor: editors[0], note: editors[1], state, sessionsChanged }
}
const settle = async () => { for (let i = 0; i < 10; i++) await new Promise(resolve => setImmediate(resolve)) }
// The server wraps an RPC result as { output }; the host passes that body through as res.json.
const ok = (output: unknown) => ({ ok: true, status: 200, json: { output }, text: "" })
const sessions = [
  session("ses_me", "opencode", "This conversation", "/work/app"),
  session("ses_other", "opencode", "Other OpenCode", "/work/app/pkg"),
  { ...session("c1", "codex", "Fix login bug", "/work/app"), updated_at: "2026-12-14T11:00:00Z" },
]
const handlers = (overrides: Record<string, (input: any) => any> = {}) => ({
  "another.sessions.ref/list": () => ok({ sessions }),
  "another.sessions.ref/context": ({ id }: { id: string }) => ok({ text: `# ${sessions.find(s => s.id === id)?.title}\n\n` }),
  "another.sessions.watch/status": () => ok({ groups: {} }),
  "another.sessions.watch/add": ({ supervisor, member }: any) => ok({ groups: { [supervisor]: [member] } }),
  "another.sessions.watch/rm": () => ok({ groups: {} }),
  ...overrides,
})

test("the GUI registers /ref with the arguments slash and an x-large dialog", () => {
  const h = host({ handlers: handlers() })
  assert.equal(h.command.id, "ref")
  assert.deepEqual(h.command.slash, { name: "ref", arguments: true })
  assert.equal(h.dialog.id, "ref")
  assert.equal(h.dialog.size, "x-large")
})

test("/ref without a quotable conversation shows a notice and opens nothing", () => {
  for (const options of [{ routed: null }, { active: false }, { quotable: false }]) {
    const h = host({ ...options, handlers: handlers() })
    h.command.run("")
    assert.equal(h.log.length, 0)
    assert.equal(h.calls.length, 0)
    assert.equal(h.toasts.length, 1)
  }
  const h = host({ handlers: handlers() })
  h.command.run("--tui hello")
  assert.equal(h.log.length, 0)
  assert.match(h.toasts[0].title, /--tui/)
  assert.equal(h.toasts[0].variant, "error")
})

test("the picker lists this project's other conversations and quotes the picked one into the composer", async () => {
  const h = host({ handlers: handlers() })
  h.command.run("")
  await settle()
  assert.deepEqual(h.log, ["open:ref"])
  const list = h.calls.find(c => c.method === "list")!
  assert.deepEqual(list.input, { directory: "/work/app", all: false, query: "" })
  assert.deepEqual(list.options, { server: "local", directory: "/work/app" })
  const root = h.render()
  assert.deepEqual(rowTitles(root), ["Fix login bug", "Other OpenCode"])
  press(rowsOf(root)[0])
  assert.equal(h.quotes.length, 0, "picking only opens the comment step")
  attachButton(h.render()).a.onPress()
  await settle()
  assert.equal(h.calls.filter(c => c.method === "context").length, 1, "the preview's fetch is reused")
  assert.deepEqual(h.calls.find(c => c.method === "context")!.input, { directory: "/work/app", all: false, id: "c1", provider: "codex" })
  assert.deepEqual(h.log, ["open:ref", "close", "attach", "focus"])
  assert.deepEqual(h.quotes, [{
    text: "# Fix login bug", label: "Codex · Fix login bug",
    source: "the Codex conversation \"Fix login bug\" (another context c1 --provider codex)", focus: true,
  }])
  assert.deepEqual(h.inserted, [], "an empty comment inserts nothing")
})

const attachButton = (root: Node) => [...walk(root)].find(n => n.t === "button" && n.a.text === "Attach")!
const commentField = (root: Node) => [...walk(root)].find(n => n.t === "field" && n.a.multiline)!

test("picking a row opens a comment step naming the conversation, and Attach inserts the comment after the quote", async () => {
  const h = host({ handlers: handlers() })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[0])
  const root = h.render()
  assert.deepEqual(texts(root).slice(0, 5), ["Fix login bug", "Codex", "/work/app", "→", "this conversation"])
  const field = commentField(root)
  assert.equal(field.a.editor, h.note)
  assert.equal(field.a.placeholder, "How should the assistant use this conversation? (optional)")
  assert.deepEqual(field.a.keys, ["Escape"])
  assert.deepEqual(h.focused.at(-1), "note")
  assert.equal(rowsOf(root).length, 0, "the list is replaced")
  h.note.SetText("Use this to fix the login bug.\nKeep the tests.\n\n")
  field.a.onSubmit({ mod: true })
  await settle()
  assert.deepEqual(h.log, ["open:ref", "close", "attach", "insert", "focus"])
  assert.equal(h.quotes[0].label, "Codex · Fix login bug")
  assert.deepEqual(h.inserted, ["Use this to fix the login bug.\nKeep the tests."])
})

const long = [
  "# Context of c1", "", "- Agent: Codex", "- Turns: 40, 3 shown", "", "> Excerpt from another agent's session.", "",
  "## 1 · User · 2026-12-14 10:00 UTC", "", "First question", "", "## Heading in a message", "",
  "*… 37 turns omitted …*", "", "## 39 · Assistant", "", "  indented", "answer", "", "## 40 · User · 2026-12-14 11:00 UTC", "", "Last question", "",
].join("\n")
const previewBox = (root: Node) => [...walk(root)].find(n => n.t === "col" && n.a.label === "Preview")!
const previewTexts = (root: Node) => [...walk(previewBox(root).b)].filter(n => n.t === "text").map(n => String(n.a))

test("preview turns are the messages of a context, without its header and with the gaps between them", () => {
  assert.deepEqual(lib.previewTurns(long), [
    { role: "User", at: "2026-12-14T10:00:00Z", omitted: undefined, text: "First question\n\n## Heading in a message" },
    { role: "Assistant", at: "", omitted: 37, text: "indented\nanswer" },
    { role: "User", at: "2026-12-14T11:00:00Z", omitted: undefined, text: "Last question" },
  ])
  assert.deepEqual(lib.previewTurns("# Title\r\n\r\n## User\r\n\r\nhi\r\n\r\n*… turns omitted …*\r\n\r\n## Assistant\r\n\r\nyes\r\n").map((t: any) => [t.role, t.omitted, t.text]), [["User", undefined, "hi"], ["Assistant", true, "yes"]])
  assert.deepEqual(lib.previewTurns("# Only a header\n"), [])
})

test("the comment step centers a 720-wide column holding the header, preview, field and footer", async () => {
  const h = host({ handlers: handlers() })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[0])
  await settle()
  const root = h.render()
  assert.equal(root.a.align, "center")
  const column = root.b[0]
  assert.equal(column.a.maxW, 720)
  const inside = [...walk(column.b)]
  for (const t of ["field", "button"]) assert.ok(inside.some(n => n.t === t), `${t} is inside the column`)
  assert.ok(inside.includes(previewBox(root)))
  assert.equal(inside.filter(n => n.t === "button").length, 2)
})

test("picking shows a loader, then the turns, and Attach reuses the fetched context", async () => {
  let release!: (value: unknown) => void
  const pending = new Promise(resolve => { release = resolve })
  const h = host({ handlers: handlers({ "another.sessions.ref/context": () => pending }) })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[0])
  assert.ok([...walk(previewBox(h.render()).b)].some(n => n.t === "loader"))
  assert.equal(h.calls.filter(c => c.method === "context").length, 1)
  release(ok({ text: long }))
  await settle()
  const shown = previewTexts(h.render())
  assert.equal(shown[0], "You")
  assert.ok(shown.includes("37 turns omitted"))
  assert.equal(shown.at(-1), "Last question")
  assert.equal(previewBox(h.render()).b[0].a.stickBottom, true, "the preview opens at the latest turn")
  press(attachButton(h.render()))
  await settle()
  assert.equal(h.calls.filter(c => c.method === "context").length, 1, "Attach reuses the preview's fetch")
  assert.equal(h.quotes.length, 1)
  assert.match(h.quotes[0].text, /^# Context of c1\n\n- Agent: Codex/)
})

test("Attach while the preview is still loading waits for that fetch", async () => {
  let release!: (value: unknown) => void
  const pending = new Promise(resolve => { release = resolve })
  const h = host({ handlers: handlers({ "another.sessions.ref/context": () => pending }) })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[0])
  press(attachButton(h.render()))
  await settle()
  assert.equal(h.quotes.length, 0)
  release(ok({ text: long }))
  await settle()
  assert.equal(h.quotes.length, 1)
  assert.equal(h.calls.filter(c => c.method === "context").length, 1)
})

test("a failed preview shows a short error and Attach fetches again", async () => {
  let attempts = 0
  const h = host({ handlers: handlers({ "another.sessions.ref/context": () => ++attempts === 1 ? { ok: false, status: 500, json: { message: "boom" }, text: "", error: "boom" } : ok({ text: "# Retried\n" }) }) })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[0])
  await settle()
  assert.deepEqual(previewTexts(h.render()), ["Could not load a preview: context request to another.sessions.ref failed with HTTP 500: boom"])
  assert.equal(h.toasts.length, 0, "a failed preview is quiet; only Attach toasts")
  h.note.SetText("note")
  press(attachButton(h.render()))
  await settle()
  assert.equal(attempts, 2)
  assert.deepEqual(h.quotes.map(q => q.text), ["# Retried"])
  assert.deepEqual(h.inserted, ["note"])
})

test("Back drops the preview so the next pick fetches its own", async () => {
  const h = host({ handlers: handlers() })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[0])
  await settle()
  h.note.KeyPressed.Fire("Escape")
  press(rowsOf(h.render())[1])
  await settle()
  assert.deepEqual(h.calls.filter(c => c.method === "context").map(c => c.input.id), ["c1", "ses_other"])
})

test("the quote button and Shift+Enter attach straight from the list without a comment step", async () => {
  const h = host({ handlers: handlers() })
  h.command.run("")
  await settle()
  const quoteButton = (root: Node, index: number) => [...walk(rowsOf(root)[index].b)].find(n => n.t === "iconButton" && n.a.icon === "outline-quote")!
  press(quoteButton(h.render(), 1))
  await settle()
  assert.deepEqual(h.log, ["open:ref", "close", "attach", "focus"])
  assert.equal(h.quotes[0].label, "OpenCode · Other OpenCode")
  assert.deepEqual(h.inserted, [])
  assert.equal(h.focused.includes("note"), false)

  const h2 = host({ handlers: handlers() })
  h2.command.run("")
  await settle()
  const field = [...walk(h2.render())].find(n => n.t === "field")!
  field.a.onSubmit({ shift: true })
  await settle()
  assert.equal(h2.quotes.length, 1)
  assert.equal(h2.quotes[0].label, "Codex · Fix login bug")
  assert.deepEqual(h2.log, ["open:ref", "close", "attach", "focus"])
  assert.deepEqual(h2.calls.filter(c => c.method === "context").length, 1)

  const h3 = host({ handlers: handlers() })
  h3.command.run("")
  await settle()
  const plain = [...walk(h3.render())].find(n => n.t === "field")!
  plain.a.onSubmit({})
  assert.ok(commentField(h3.render()), "plain Enter still opens the comment step")
  assert.equal(h3.quotes.length, 0)
})

test("a failed direct attach toasts and leaves the list open", async () => {
  const h = host({ handlers: handlers({ "another.sessions.ref/context": () => ({ ok: false, status: 400, json: { message: "gone" }, text: "", error: "gone" }) }) })
  h.command.run("")
  await settle()
  const field = [...walk(h.render())].find(n => n.t === "field")!
  field.a.onSubmit({ shift: true })
  await settle()
  assert.equal(h.toasts.at(-1).title, "Reference failed")
  assert.equal(h.quotes.length, 0)
  assert.equal(rowsOf(h.render()).length, 2)
})

test("a whitespace-only comment inserts nothing and Attach works from the button", async () => {
  const h = host({ handlers: handlers() })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[1])
  h.note.SetText("  \n ")
  press(attachButton(h.render()))
  await settle()
  assert.equal(h.quotes.length, 1)
  assert.deepEqual(h.inserted, [])
})

test("Esc and Back return to the list with the filter intact and a fresh comment per pick", async () => {
  const h = host({ handlers: handlers() })
  h.command.run("")
  await settle()
  h.editor.SetText("login")
  press(rowsOf(h.render())[0])
  h.note.SetText("draft comment")
  h.note.KeyPressed.Fire("Escape")
  let root = h.render()
  assert.deepEqual(rowTitles(root), ["Fix login bug"])
  assert.equal(h.note.Text(), "")
  assert.equal(h.focused.at(-1), "filter")
  assert.deepEqual(h.log, ["open:ref"], "nothing was attached or closed")
  press(rowsOf(root)[0])
  h.note.SetText("second")
  press([...walk(h.render())].find(n => n.t === "button" && n.a.text === "Back")!)
  assert.equal(h.note.Text(), "")
  assert.deepEqual(rowTitles(h.render()), ["Fix login bug"])
  assert.equal(h.quotes.length, 0)
  press(rowsOf(h.render())[0])
  assert.equal(h.note.Text(), "")
})

test("a failed context fetch keeps the comment step and the typed comment", async () => {
  const h = host({ handlers: handlers({ "another.sessions.ref/context": () => ({ ok: false, status: 400, json: { message: "session not found" }, text: "", error: "session not found" }) }) })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[0])
  h.note.SetText("keep me")
  press(attachButton(h.render()))
  await settle()
  assert.equal(h.toasts.at(-1).title, "Reference failed")
  assert.match(h.toasts.at(-1).description, /HTTP 400: session not found/)
  assert.equal(h.quotes.length, 0)
  assert.equal(h.note.Text(), "keep me")
  assert.ok(commentField(h.render()))
})

test("reopening the picker shows a conversation's new title", async () => {
  let title = "First name"
  const h = host({ handlers: handlers({ "another.sessions.ref/list": () => ok({ sessions: [{ ...sessions.find(s => s.id === "c1")!, title }] }) }) })
  h.command.run("")
  await settle()
  const before = rowTitles(h.render())
  h.dialog.onDismiss()
  title = "Second name"
  h.command.run("")
  await settle()
  assert.deepEqual(before, ["First name"])
  assert.deepEqual(rowTitles(h.render()), ["Second name"])
})

test("the comment step and the quote use the title the conversation has now", async () => {
  const h = host({ handlers: handlers({ "another.sessions.ref/context": () => ok({ text: "# Renamed after listing\n\n- Agent: Codex\n" }) }) })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[0])
  await settle()
  assert.equal(texts(h.render())[0], "Renamed after listing")
  press([...walk(h.render())].find(n => n.t === "button" && n.a.text === "Back")!)
  assert.equal(rowTitles(h.render())[0], "Renamed after listing")
  press(rowsOf(h.render())[0])
  attachButton(h.render()).a.onPress()
  await settle()
  assert.equal(h.quotes[0].label, "Codex · Renamed after listing")
  assert.match(h.quotes[0].source, /"Renamed after listing"/)
})

test("filtering, the provider select and ⌘Enter search messages drive the list", async () => {
  const h = host({ handlers: handlers({ "another.sessions.ref/list": ({ query }: any) => ok({ sessions: query ? [sessions[2]] : sessions }) }) })
  h.command.run("--all")
  await settle()
  assert.deepEqual(h.calls[0].input, { directory: "/work/app", all: true, query: "" })
  h.editor.SetText("login")
  assert.deepEqual(rowTitles(h.render()), ["Fix login bug"])
  h.editor.SetText("other")
  assert.deepEqual(rowTitles(h.render()), ["Other OpenCode"])
  const selects = [...walk(h.render())].filter(n => n.t === "select")
  const provider = selects.find(n => n.a.label === "Provider")!
  assert.deepEqual(provider.a.options.map((o: any) => o.value), ["all", "codex", "opencode"])
  h.editor.SetText("")
  provider.a.onChange({ value: "codex" })
  assert.deepEqual(rowTitles(h.render()), ["Fix login bug"])
  h.editor.SetText("login")
  const field = [...walk(h.render())].find(n => n.t === "field")!
  assert.equal(field.a.editor, h.editor)
  field.a.onSubmit({ mod: true })
  await settle()
  const search = h.calls.filter(c => c.method === "list").at(-1)!
  assert.deepEqual(search.input, { directory: "/work/app", all: true, query: "login" })
  assert.equal(h.editor.Text(), "")
  assert.ok(texts(h.render()).some(t => t.includes("login")))
})

test("a failed list names the call, the HTTP status and the server's message", async () => {
  const h = host({ handlers: handlers({ "another.sessions.ref/list": () => ({ ok: false, status: 500, json: { type: "failed", message: "Not a directory: relative" }, text: "", error: "Not a directory: relative" }) }) })
  h.command.run("")
  await settle()
  assert.ok(texts(h.render()).includes("list request to another.sessions.ref failed with HTTP 500: Not a directory: relative"))
})

test("a malformed watch status becomes a toast, not an unhandled rejection", async () => {
  const h = host({ handlers: handlers({ "another.sessions.watch/status": () => ok({ nope: true }) }) })
  h.command.run("")
  await settle()
  assert.equal(h.toasts.at(-1).title, "Watch status unavailable")
})

test("an unauthorized or unreachable server is reported with its status or transport error", async () => {
  const denied = host({ handlers: handlers({ "another.sessions.ref/list": () => ({ ok: false, status: 401, json: { _tag: "UnauthorizedError", message: "Authentication required" }, text: "", error: "Authentication required" }) }) })
  denied.command.run("")
  await settle()
  assert.ok(texts(denied.render()).includes("list request to another.sessions.ref failed with HTTP 401: Authentication required"))
  const offline = host({ handlers: handlers({ "another.sessions.ref/list": () => ({ ok: false, status: 0, text: "", error: 'Server "local" is not connected' }) }) })
  offline.command.run("")
  await settle()
  assert.ok(texts(offline.render()).includes('list request to another.sessions.ref failed: Server "local" is not connected'))
  const bare = host({ handlers: handlers({ "another.sessions.ref/list": () => ({ ok: true, status: 200, json: { sessions: [] }, text: "" }) }) })
  bare.command.run("")
  await settle()
  assert.ok(texts(bare.render()).includes("list request to another.sessions.ref returned no output"))
})

test("watching marks running sessions, toggles the eye, and confirms across projects", async () => {
  const h = host({ handlers: handlers() })
  h.state.busy.add("ses_other")
  h.command.run("")
  await settle()
  const eye = (root: Node, title: string) => {
    const row = rowsOf(root).find(r => [...walk(r.b)].some(n => n.t === "text" && n.a === title))!
    return [...walk(row.b)].find(n => n.t === "iconButton" && n.a.icon === "outline-eye")
  }
  let root = h.render()
  assert.equal(eye(root, "Fix login bug"), undefined, "only OpenCode sessions can be watched")
  const dot = [...walk(rowsOf(root)[1].b)].find(n => n.t === "box")!
  assert.equal(dot.a.help, "Running")
  assert.equal(eye(root, "Other OpenCode")!.a.pressed, false)
  press(eye(root, "Other OpenCode")!)
  await settle()
  assert.deepEqual(h.calls.find(c => c.method === "add")!.input, { supervisor: "ses_me", member: "ses_other" })
  root = h.render()
  assert.equal(eye(root, "Other OpenCode")!.a.pressed, true)
  press(eye(root, "Other OpenCode")!)
  await settle()
  assert.deepEqual(h.calls.find(c => c.method === "rm")!.input, { supervisor: "ses_me", member: "ses_other" })
})

test("watching a session from another project asks inside the dialog first", async () => {
  const foreign = session("ses_far", "opencode", "Far away", "/elsewhere")
  const h = host({ handlers: handlers({ "another.sessions.ref/list": ({ all }: any) => ok({ sessions: all ? [...sessions, foreign] : sessions }) }) })
  h.command.run("--all")
  await settle()
  const row = rowsOf(h.render()).find(r => [...walk(r.b)].some(n => n.t === "text" && n.a === "Far away"))!
  press([...walk(row.b)].find(n => n.t === "iconButton" && n.a.icon === "outline-eye")!)
  await settle()
  assert.equal(h.calls.some(c => c.method === "add"), false)
  const root = h.render()
  assert.ok(texts(root).some(t => t.startsWith("Send watch reports about Far away from /elsewhere")))
  const buttons = [...walk(root)].filter(n => n.t === "button")
  press(buttons.find(n => n.a.text === "Watch")!)
  await settle()
  assert.deepEqual(h.calls.find(c => c.method === "add")!.input, { supervisor: "ses_me", member: "ses_far" })
})

test("a quote is refused when the conversation changed while the context loaded", async () => {
  const h = host({ handlers: handlers() })
  h.command.run("")
  await settle()
  press(rowsOf(h.render())[0])
  h.state.routed = { id: "ses_next", directory: "/work/app", serverId: "local" }
  press(attachButton(h.render()))
  await settle()
  assert.equal(h.quotes.length, 0)
  assert.equal(h.toasts.at(-1).title, "Reference failed")
})

const at = (minute: number) => Date.UTC(2026, 11, 24, 10, minute)
const remote = [
  { id: "ses_nas", title: "First pass", location: { directory: "/work/first-pass" }, time: { created: at(0), updated: at(5) } },
  { id: "ses_child", parentID: "ses_nas", title: "Child", time: { updated: at(6) } },
  { id: "ses_old", title: "Archived", time: { updated: at(1), archived: at(2) } },
]
const said = (n: number, type = "user") => type === "user"
  ? { id: `m${n}`, type, text: `turn ${n}`, time: { created: at(n) } }
  : { id: `m${n}`, type, content: [{ type: "reasoning", text: "hidden" }, { type: "text", text: `turn ${n}` }], time: { created: at(n) } }
const servers = [{ key: "local", name: "This Mac" }, { key: "http://nas", name: "NAS" }]
const scopeOf = (root: Node) => [...walk(root)].find(n => n.t === "select" && n.a.label === "Scope")!

test("another connected server is a scope whose conversations are read through its own API", async () => {
  const paths: string[] = []
  const h = host({ handlers: handlers(), servers, request: (path, server) => {
    paths.push(`${server} ${path}`)
    return { ok: true, status: 200, json: { data: path.includes("/message") ? [said(2, "assistant"), { id: "s", type: "synthetic", text: "injected" }, said(1)] : remote, cursor: {} } }
  } })
  h.command.run("")
  await settle()
  assert.deepEqual(scopeOf(h.render()).a.options.map((o: any) => o.label), ["This project", "All projects", "NAS"])
  scopeOf(h.render()).a.onChange({ value: "server:http://nas" })
  await settle()
  const root = h.render()
  assert.equal(scopeOf(root).a.value, "server:http://nas")
  assert.deepEqual(rowTitles(root), ["First pass"], "child and archived conversations stay out")
  assert.equal([...walk(rowsOf(root)[0].b)].find(n => n.t === "text")!.a, "NAS", "the row names its server")
  assert.equal([...walk(rowsOf(root)[0].b)].some(n => n.t === "iconButton" && n.a.icon === "outline-eye"), false, "watching stays on one server")
  assert.equal([...walk(root)].find(n => n.t === "button" && n.a.text === "Search messages")!.a.disabled, true)
  press(rowsOf(root)[0])
  press(attachButton(h.render()))
  await settle()
  assert.deepEqual(paths, ["http://nas /api/session?limit=200", "http://nas /api/session/ses_nas/message?limit=200&order=desc"])
  assert.equal(h.calls.some(c => c.method === "context"), false)
  assert.equal(h.quotes[0].label, "NAS · First pass")
  assert.match(h.quotes[0].source, /on another server, "NAS" \(session ses_nas/)
  assert.match(h.quotes[0].text, /## User · 2026-12-24 10:01 UTC\n\nturn 1\n\n## Assistant · 2026-12-24 10:02 UTC\n\nturn 2$/)
  assert.doesNotMatch(h.quotes[0].text, /hidden|injected|omitted/)
})

test("an unreachable server is named and the scope can be changed back", async () => {
  const h = host({ handlers: handlers(), servers, request: () => ({ ok: false, status: 0, text: "", error: "not connected" }) })
  h.command.run("")
  await settle()
  scopeOf(h.render()).a.onChange({ value: "server:http://nas" })
  await settle()
  assert.ok(texts(h.render()).includes("NAS: not connected"))
  scopeOf(h.render()).a.onChange({ value: "project" })
  await settle()
  assert.equal(rowsOf(h.render()).length, 2)
})

test("a server conversation keeps its opening and closing turns", () => {
  const nas = { ...session("ses_nas", "opencode", "Long"), server: "http://nas" }
  const turns = (text: string) => [...text.matchAll(/^turn (\d+)$/gm)].map(m => Number(m[1]))
  const all = Array.from({ length: 12 }, (_, i) => said(i + 1))
  const whole = lib.serverContext(nas, "NAS", undefined, all)
  assert.deepEqual(turns(whole), [1, 2, 3, 7, 8, 9, 10, 11, 12])
  assert.match(whole, /3 turns omitted/)
  const paged = lib.serverContext(nas, "NAS", all.slice(0, 4), all.slice(8))
  assert.deepEqual(turns(paged), [1, 2, 3, 9, 10, 11, 12])
  assert.match(paged, /… turns omitted/)
  assert.match(lib.serverContext(nas, "NAS", undefined, [{ ...said(1), text: "x".repeat(2010) }]), /10 more characters/)
})

test("the project select narrows all-projects lists and resets with scope and reload", async () => {
  const rows = [
    session("r", "opencode", "Root", "/a/foo"), session("n", "pi", "Nested", "/a/foo/pkg"),
    session("s", "pi", "Sibling", "/a/foobar"), session("l", "codex", "Loose"),
  ]
  const h = host({ handlers: handlers({ "another.sessions.ref/list": ({ query }: any) => ok({ sessions: query ? rows.slice(2) : rows }) }) })
  const select = (label: string) => [...walk(h.render())].find(n => n.t === "select" && n.a.label === label)
  h.command.run("")
  await settle()
  assert.equal(select("Project"), undefined)
  select("Scope")!.a.onChange({ value: "all" })
  await settle()
  assert.deepEqual(select("Project")!.a.options.map((o: any) => o.label), ["Any project", "foo (2)", "pkg (1)", "foobar (1)"])
  select("Project")!.a.onChange({ value: "/a/foo" })
  assert.deepEqual(rowTitles(h.render()), ["Root", "Nested"])
  select("Provider")!.a.onChange({ value: "pi" })
  assert.deepEqual(rowTitles(h.render()), ["Nested"])
  h.editor.SetText("root")
  assert.deepEqual(rowTitles(h.render()), [])
  h.editor.SetText("")
  select("Provider")!.a.onChange({ value: "all" })
  select("Scope")!.a.onChange({ value: "project" })
  await settle()
  select("Scope")!.a.onChange({ value: "all" })
  await settle()
  assert.equal(select("Project")!.a.value, "")
  select("Project")!.a.onChange({ value: "/a/foo" })
  h.editor.SetText("words")
  const field = [...walk(h.render())].find(n => n.t === "field")!
  field.a.onSubmit({ mod: true })
  await settle()
  assert.equal(select("Project")!.a.value, "")
  assert.deepEqual(rowTitles(h.render()), ["Sibling", "Loose"])
})

test("the GUI project helpers agree with the TUI's", () => {
  const rows = ["/w/one/app/pkg", "/w/two/app", "", "/w/one/app", "/w/two/app/", "C:\\Work\\A\\App", "c:/work/a/app", "/"].map(project_path => ({ project_path }))
  assert.deepEqual(lib.listProjects(rows), listProjects(rows))
  for (const { project_path } of rows) for (const { key } of listProjects(rows)) assert.equal(lib.inProject(project_path, key), inProject(project_path, key))
})
