import assert from "node:assert/strict"
import { test } from "node:test"
import type { Plugin } from "@opencode/plugin"
import type { OpenCodeEvent } from "@opencode/client"
import serverPlugin, { setupRefServer, setupServer, setupWatchServer, WatchService } from "./server.ts"
import indexPlugin from "./index.ts"
import { watchRPC } from "./watch.ts"

test("both conventional server entrypoints expose one default definition", () => {
  assert.equal(serverPlugin, indexPlugin)
  assert.equal(serverPlugin.id, "another.sessions")
  assert.equal(serverPlugin.setup, setupServer)
})

test("RPC uses supported primitive input schemas; native ID validation is at the handler boundary", () => {
  // OpenCode 2.2's RPC JSON-schema validator disables pattern evaluation.
  assert.deepEqual(watchRPC.methods.add.input.properties.supervisor, { type: "string" })
  assert.deepEqual(watchRPC.methods.add.input.properties.member, { type: "string" })
})

function fixture() {
  const stored = new Map<string, any>()
  const sessions = new Map<string, any>(["ses_super", "ses_member", "ses_other"].map(id => [id, { id, title: id, time: { busy: 10, idle: 20 } }]))
  const cards: any[] = [], failures = new Set<string>()
  const context = {
    storage: { async get(key: string) { return structuredClone(stored.get(key)) }, async set(key: string, value: any) { stored.set(key, structuredClone(value)) } },
    session: {
      async get({ sessionID }: any) {
        if (failures.has(sessionID)) throw new Error("temporary session failure")
        if (!sessions.has(sessionID)) throw Object.assign(new Error("not found"), { _tag: "SessionNotFoundError" })
        return sessions.get(sessionID)
      },
      async synthetic(input: any) { cards.push(input) },
    },
  } as unknown as Plugin.Context
  const service = new WatchService(context, "groups-test")
  return { context, service, stored, sessions, cards, failures }
}

let ordinal = 0
function event(type: string, id: string, status?: string): OpenCodeEvent {
  return { type, id: `event_${++ordinal}`, created: 1794450000000 + ordinal,
    location: { directory: "another-project" },
    data: type === "form.created" ? { form: { sessionID: id } } : { sessionID: id, ...(status ? { status: { type: status } } : {}) },
  } as unknown as OpenCodeEvent
}

test("busy to idle fires exactly once, idle to idle none, unwatched sessions ignored", async () => {
  const f = fixture(); await f.service.change("ses_super", "ses_member", true)
  assert.equal(f.cards[0].description, "Watch supervision started"); f.cards.length = 0
  await f.service.event(event("session.status", "ses_member", "idle"))
  assert.equal(f.cards.length, 0)
  await f.service.event(event("session.execution.started", "ses_member"))
  await f.service.event(event("session.status", "ses_member", "busy"))
  await f.service.event(event("session.idle", "ses_member"))
  await f.service.event(event("session.status", "ses_member", "idle"))
  await f.service.event(event("session.idle", "ses_member"))
  await f.service.event(event("session.status", "ses_other", "busy"))
  await f.service.event(event("session.idle", "ses_other"))
  assert.equal(f.cards.length, 1)
  assert.equal(f.cards[0].sessionID, "ses_super"); assert.equal(f.cards[0].delivery, "queue")
  assert.match(f.cards[0].description, /turn ended · idle$/)
  assert.match(f.cards[0].text, /another context ses_member --provider opencode --all/)
})

test("permission and question waits report blocked, errors report once without a following idle duplicate", async () => {
  const f = fixture(); await f.service.change("ses_super", "ses_member", true); f.cards.length = 0
  await f.service.event(event("session.status", "ses_member", "busy"))
  await f.service.event(event("permission.asked", "ses_member"))
  await f.service.event(event("permission.asked", "ses_member"))
  await f.service.event(event("session.status", "ses_member", "busy"))
  await f.service.event(event("form.created", "ses_member"))
  await f.service.event(event("session.execution.failed", "ses_member"))
  await f.service.event(event("session.execution.failed", "ses_member"))
  await f.service.event(event("session.idle", "ses_member"))
  assert.deepEqual(f.cards.map(card => card.description.split(" · ").at(-1)), ["blocked", "blocked", "error"])
})

test("native terminal execution events report idle without legacy status events and deduplicate subsequent idle", async () => {
  const f = fixture(); await f.service.change("ses_super", "ses_member", true); f.cards.length = 0
  await f.service.event(event("session.execution.started", "ses_member"))
  await f.service.event(event("session.execution.succeeded", "ses_member"))
  await f.service.event(event("session.idle", "ses_member"))
  await f.service.event(event("session.execution.started", "ses_member"))
  await f.service.event(event("session.execution.interrupted", "ses_member"))
  await f.service.event(event("session.status", "ses_member", "idle"))
  assert.equal(f.cards.length, 2)
  assert.ok(f.cards.every(card => card.description.endsWith(" · idle")))
})

test("groups survive a storage round trip, busy baselines survive reload, intro only for first member", async () => {
  const f = fixture()
  await f.service.change("ses_super", "ses_member", true)
  await f.service.change("ses_super", "ses_other", true)
  await f.service.change("ses_super", "ses_member", true)
  assert.equal(f.cards.length, 1)
  f.sessions.get("ses_member").time = { busy: 30, idle: 20 }
  const restored = new WatchService(f.context, "groups-test")
  assert.deepEqual((await restored.status()).groups, { ses_super: ["ses_member", "ses_other"] })
  await restored.event(event("session.idle", "ses_member"))
  assert.equal(f.cards.length, 2)
  await restored.change("ses_super", "ses_member", false)
  await restored.event(event("session.execution.failed", "ses_member"))
  assert.equal(f.cards.length, 2)
  assert.deepEqual(f.stored.get("groups-test"), { ses_super: ["ses_other"] })
})

test("deleted supervisors prune groups and deleted members are dropped, including missed deletion events", async () => {
  const f = fixture()
  await f.service.change("ses_super", "ses_member", true)
  await f.service.change("ses_super", "ses_other", true)
  await f.service.event(event("session.deleted", "ses_member"))
  assert.deepEqual((await f.service.status()).groups, { ses_super: ["ses_other"] })
  f.sessions.delete("ses_super")
  await f.service.reconcile()
  assert.deepEqual((await f.service.status()).groups, {})
  const restored = new WatchService(f.context, "groups-test")
  assert.deepEqual((await restored.status()).groups, {})
  f.sessions.set("ses_super", { id: "ses_super", time: {} })
  await restored.change("ses_super", "ses_other", true)
  f.sessions.delete("ses_other")
  await restored.reconcile()
  assert.deepEqual((await restored.status()).groups, {})
})

test("invalid/self/missing sessions rejected, transient read failures do not silently prune", async () => {
  const f = fixture()
  for (const member of ["ses_super", "ses_missing", "not-an-opencode-id"]) await assert.rejects(f.service.change("ses_super", member, true))
  await f.service.change("ses_super", "ses_member", true)
  f.failures.add("ses_super")
  await assert.rejects(f.service.reconcile(), /temporary/)
  f.failures.clear()
  assert.deepEqual((await f.service.status()).groups, { ses_super: ["ses_member"] })
})

test("status and unrelated events do not wait for slow watched-event I/O", async () => {
  const f = fixture(); await f.service.change("ses_super", "ses_member", true)
  let unblock!: () => void, entered!: () => void
  const blocked = new Promise<void>(resolve => { unblock = resolve })
  const started = new Promise<void>(resolve => { entered = resolve })
  ;(f.context.session as any).synthetic = async () => { entered(); await blocked }
  const delivery = f.service.event(event("session.execution.failed", "ses_member"))
  await started
  let statusDone = false, unrelatedDone = false
  const status = f.service.status().then(value => { statusDone = true; assert.deepEqual(value.groups, { ses_super: ["ses_member"] }) })
  const unrelated = f.service.event(event("session.deleted", "ses_unrelated")).then(() => { unrelatedDone = true })
  try {
    await new Promise(resolve => setImmediate(resolve))
    assert.equal(statusDone, true)
    assert.equal(unrelatedDone, true)
  } finally { unblock(); await delivery; await status; await unrelated }
})

test("location RPC registrations share one service and event subscriber; standalone namespaces stay separate", async () => {
  const f = fixture()
  let subscriptions = 0
  const handlers: any[] = []
  const make = () => ({ ...f.context,
    rpc: { async register(definition: any, implementation: any) {
      assert.equal(definition.id, "another.sessions.watch"); handlers.push(implementation)
      return { async dispose() {} }
    } },
    event: { async *subscribe({ signal }: any) {
      subscriptions++
      await new Promise<void>(resolve => { if (signal.aborted) resolve(); else signal.addEventListener("abort", () => resolve(), { once: true }) })
    } },
  }) as unknown as Plugin.Context
  const first = await setupWatchServer(make()), second = await setupWatchServer(make())
  let replacement: (() => Promise<void>) | undefined
  try {
    assert.equal(subscriptions, 1)
    await handlers[0].add({ supervisor: "ses_super", member: "ses_member" })
    assert.deepEqual((await handlers[1].status({})).groups, { ses_super: ["ses_member"] })
    replacement = await setupWatchServer(make(), "new-installed-revision")
    assert.equal(subscriptions, 2) // The first stream is aborted, not left running alongside the replacement.
    assert.deepEqual((await handlers[2].status({})).groups, { ses_super: ["ses_member"] })
    await handlers[1].rm({ supervisor: "ses_super", member: "ses_member" })
    assert.deepEqual((await handlers[0].status({})).groups, {})
    const privateServer = new WatchService(f.context, "different-server-groups")
    assert.deepEqual((await privateServer.status()).groups, {})
  } finally { await first(); await second(); await replacement?.() }
})

test("ref RPC runs the CLI in the conversation directory and rejects non-directories", async () => {
  const { mkdtemp, rm, writeFile } = await import("node:fs/promises")
  const { tmpdir } = await import("node:os")
  const { join } = await import("node:path")
  const directory = await mkdtemp(join(tmpdir(), "another-ref-"))
  try {
    const calls: { args: string[]; cwd: string }[] = []
    let handlers: any, disposed = false
    const run = async (args: string[], cwd: string) => {
      calls.push({ args, cwd })
      if (args[0] === "search") return JSON.stringify({ results: [{ session: { id: "b", provider: "codex", title: "B", updated_at: "2026-01-01T00:00:00Z" } }] })
      if (args[0] === "list") return JSON.stringify([
        { id: "a", provider: "pi", title: "A", project_path: directory, updated_at: "2026-01-01T00:00:00Z" },
        { id: "c", provider: "opencode", updated_at: "2026-02-01T00:00:00Z" },
      ])
      return "# context"
    }
    const stop = await setupRefServer({ rpc: { async register(definition: any, implementation: any) {
      assert.equal(definition.id, "another.sessions.ref"); handlers = implementation
      return { dispose: async () => { disposed = true } }
    } } } as any, run)
    const call = { signal: new AbortController().signal, error: (type: string, message: string, data: unknown) => ({ failure: type, message, data }) }
    const listed = await handlers.list({ directory, all: true, query: "" }, call)
    assert.deepEqual(listed.sessions.map((s: any) => s.id), ["c", "a"])
    assert.equal(listed.sessions[0].title, "")
    const found = await handlers.list({ directory, all: false, query: " needle " }, call)
    assert.deepEqual(found.sessions.map((s: any) => s.id), ["b"])
    assert.deepEqual(await handlers.context({ directory, all: true, id: "a", provider: "pi" }, call), { text: "# context" })
    assert.deepEqual(calls, [
      { args: ["list", "--json", "--cached", "--all"], cwd: directory },
      { args: ["search", "--json", "--cached", "--no-wait", "--", "needle"], cwd: directory },
      { args: ["context", "a", "--provider", "pi", "--cached", "--all"], cwd: directory },
    ])
    const file = join(directory, "file.txt")
    await writeFile(file, "")
    // Failures are declared RPC errors so the GUI can show the real message.
    assert.deepEqual(await handlers.list({ directory: file, all: false, query: "" }, call), { failure: "failed", message: `Not a directory: ${file}`, data: null })
    assert.deepEqual(await handlers.list({ directory: "relative", all: false, query: "" }, call), { failure: "failed", message: "Not a directory: relative", data: null })
    assert.match((await handlers.context({ directory: join(directory, "missing"), all: false, id: "a", provider: "pi" }, call)).message, /Not a directory/)
    assert.equal(calls.length, 3)
    const broken = await setupRefServer({ rpc: { async register(_definition: any, implementation: any) { handlers = implementation; return { dispose: async () => {} } } } } as any, async () => "not json")
    assert.equal((await handlers.list({ directory, all: false, query: "" }, call)).failure, "failed")
    await broken()
    await stop()
    assert.equal(disposed, true)
  } finally { await rm(directory, { recursive: true, force: true }) }
})
