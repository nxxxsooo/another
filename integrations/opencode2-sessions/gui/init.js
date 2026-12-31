// OpenCode Desktop entry for /ref. The window half has no Node built-ins, so
// the another CLI runs in the server part (ref.ts) and watching reuses its
// watch RPC; both are called through Server.RpcAsync.
const plugin = require("@opencode/plugin")
const ui = require("@opencode/ui")
const lib = require("./lib")

const REF = "another.sessions.ref"
const WATCH = "another.sessions.watch"
const DIALOG = "ref"
const ROW = 34
const LIMIT = 200
const FRESH = 30_000
const COLUMN = 720
const PAGE = 200
const PAGES = 5
// another's source violet and target mint. The host theme colors everything else;
// text needs its own shades, because the brand pair is unreadable on some grounds.
const MARK = "#6B50FF"
/** @type {Record<"light" | "dark", { source: HexColor, target: HexColor }>} */
const INK = { light: { source: "#5A3FE0", target: "#00704F" }, dark: { source: "#A08FFF", target: "#00FFB2" } }

module.exports = plugin.defineWindow((ctx) => {
  const { Server, Servers, Sessions, Composer, Dialog, Toast, App, Theme } = ctx.services
  const changed = ctx.CreateSignal()
  const filter = ctx.CreateEditor()
  const note = ctx.CreateEditor()
  const modifier = App.Platform === "macos" ? "⌘" : "Ctrl+"
  const cache = new Map()

  let rev = 0
  let st = fresh()
  let listed = { key: "", visible: [], providers: [], projects: [] }

  function fresh(session, initial) {
    return {
      open: false, session, directory: session?.directory ?? "", serverId: session?.serverId,
      all: initial?.all ?? false, server: "", query: initial?.query ?? "", provider: "all", project: "",
      sessions: [], loading: true, failure: undefined, listRev: 0,
      highlight: 0, scrollTo: 0, live: undefined, working: undefined, confirm: undefined, picked: undefined, preview: undefined, generation: 0,
    }
  }
  function touch() { rev++; changed.Fire() }
  const ink = () => INK[Theme.IsDark() ? "dark" : "light"]
  const message = (error) => error instanceof Error ? error.message : String(error)
  const notice = (title, error = false) => Toast.Show({ title, variant: error ? "error" : "default" })

  // The server answers an RPC call as { output } (or { type, message, data } for a
  // declared error); the host hands that body over as res.json without unwrapping it.
  function failure(rpc, method, res) {
    const body = res.json
    const detail = body && typeof body === "object" ? body.message ?? body.error?.message ?? body.error : undefined
    const reason = typeof detail === "string" && detail ? detail : res.error || res.text || "no details"
    return res.status ? `${method} request to ${rpc} failed with HTTP ${res.status}: ${reason}` : `${method} request to ${rpc} failed: ${reason}`
  }
  async function call(rpc, method, input) {
    const res = await Server.RpcAsync(rpc, method, input, { server: st.serverId, directory: st.directory })
    if (!res.ok) throw new Error(failure(rpc, method, res))
    const output = res.json?.output
    if (!output || typeof output !== "object") throw new Error(`${method} request to ${rpc} returned no output`)
    return output
  }

  async function read(server, path) {
    const res = await Server.RequestAsync("GET", path, undefined, { server })
    if (!res.ok) throw new Error(`${serverName(server)}: ${res.json?.message || res.error || `HTTP ${res.status}`}`)
    if (!Array.isArray(res.json?.data)) throw new Error(`${serverName(server)} returned no list`)
    return res.json
  }

  const serverName = (key) => Servers.List().find((s) => s.key === key)?.name || key
  const otherServers = () => Servers.List().filter((s) => s.key !== st.serverId)

  async function listServer(server) {
    const found = []
    let cursor
    for (let page = 0; page < PAGES; page++) {
      const body = await read(server, `/api/session?limit=${PAGE}${cursor ? `&cursor=${Server.EncodeUri(cursor)}` : ""}`)
      found.push(...body.data)
      cursor = body.cursor?.next
      if (!cursor || body.data.length < PAGE) break
    }
    return lib.serverSessions(found, server)
  }

  async function serverContext(s) {
    const path = `/api/session/${Server.EncodeUri(s.id)}/message?limit=${PAGE}`
    const last = (await read(s.server, `${path}&order=desc`)).data
    const first = last.length < PAGE ? undefined : (await read(s.server, `${path}&order=asc`)).data
    return { text: lib.serverContext(s, serverName(s.server), first, last.reverse()) }
  }

  function load(all, query, server = "") {
    const key = JSON.stringify([st.serverId, st.directory, all, query, server])
    const cached = cache.get(key)
    if (cached && Date.now() - cached.at < FRESH) return cached.value
    if (cache.size >= 32) cache.delete(cache.keys().next().value)
    const value = server ? listServer(server) : call(REF, "list", { directory: st.directory, all, query }).then((result) => lib.checkSessions(result.sessions))
    cache.set(key, { at: Date.now(), value })
    value.catch(() => { if (cache.get(key)?.value === value) cache.delete(key) })
    return value
  }

  function refresh() {
    const mine = ++st.generation
    st.loading = true; st.failure = undefined; touch()
    load(st.all, st.query, st.server).then((list) => {
      if (mine !== st.generation) return
      st.sessions = list; st.listRev++; st.highlight = 0; st.scrollTo = 0; st.loading = false
      if (st.provider !== "all" && !lib.providersOf(list, st.session.id).includes(st.provider)) st.provider = "all"
      if (st.project && !projectsOf(list).some((p) => p.key === st.project)) st.project = ""
      touch()
    }, (error) => {
      if (mine !== st.generation) return
      st.sessions = []; st.listRev++; st.failure = message(error); st.loading = false; touch()
    })
  }

  const projectsOf = (list) => lib.listProjects(lib.visibleSessions(list, { supervisor: st.session.id, filter: "" }))

  function derive() {
    const text = filter.Text()
    const key = `${st.listRev}|${text}|${st.provider}|${st.project}`
    if (listed.key !== key) {
      const supervisor = st.session.id
      listed = {
        key,
        providers: lib.providersOf(st.sessions, supervisor),
        projects: projectsOf(st.sessions),
        visible: lib.visibleSessions(st.sessions, { supervisor, provider: st.provider === "all" ? undefined : st.provider, project: st.project, filter: text }),
      }
    }
    return listed
  }

  const isWatched = (s) => s.provider === "opencode" && !s.server && !!st.live?.groups[st.session.id]?.includes(s.id)
  const isBusy = (s) => s.provider === "opencode" && !!Sessions.Get(s.id, s.server || st.serverId)?.busy

  async function setWatch(s, removing) {
    st.working = `watch:${lib.sessionKey(s)}`; touch()
    try {
      st.live = lib.parseStatus(await call(WATCH, removing ? "rm" : "add", { supervisor: st.session.id, member: s.id }))
    } catch (error) {
      Toast.Show({ title: "Watch failed", description: message(error), variant: "error" })
    } finally { st.working = undefined; touch() }
  }

  async function toggleWatch(s) {
    if (!st.live || st.working || st.confirm) return
    const removing = isWatched(s)
    try {
      if (st.all && !removing && !(await load(false, "")).some((x) => lib.sessionKey(x) === lib.sessionKey(s))) {
        st.confirm = s; touch()
        return
      }
    } catch (error) {
      Toast.Show({ title: "Watch failed", description: message(error), variant: "error" })
      return
    }
    await setWatch(s, removing)
  }

  function retitle(s, title) {
    if (title === s.title) return
    s.title = title; st.listRev++
  }

  // The conversation's context is fetched once per pick: it feeds the preview
  // and, when attached, the quote. A failed fetch is retried by the next attach.
  function contextOf(s) {
    const key = JSON.stringify([st.serverId, st.directory, st.all, lib.sessionKey(s)])
    if (st.preview?.key === key && st.preview.status !== "error") return st.preview
    const entry = { key, status: "loading", text: "", turns: [], error: "" }
    const live = () => st.open && st.preview === entry
    const fetched = s.server ? serverContext(s) : call(REF, "context", { directory: st.directory, all: st.all, id: s.id, provider: s.provider })
    entry.promise = fetched.then(({ text }) => {
      entry.text = text; entry.turns = lib.previewTurns(text); entry.status = "ready"
      retitle(s, lib.contextTitle(text, s.title))
      if (live()) touch()
      return text
    }, (error) => {
      entry.status = "error"; entry.error = message(error)
      if (live()) touch()
      throw error
    })
    entry.promise.catch(() => {})
    st.preview = entry
    return entry
  }

  // Picking a row opens the comment step in this dialog: Composer.AttachQuote
  // returns no handle, so the comment is typed here and inserted into the composer.
  function pick(s) {
    if (!s || st.working || st.confirm) return
    st.picked = s
    note.SetText("")
    contextOf(s); touch()
    task.defer(() => note.Focus())
  }

  function back() {
    if (!st.picked || st.working) return
    st.picked = undefined; st.preview = undefined
    note.SetText(""); touch()
    task.defer(() => filter.Focus())
  }

  // From the comment step this inserts the typed comment; attachNow skips the step.
  async function attach(s = st.picked, withComment = true) {
    if (!s || st.working || st.confirm) return
    st.working = lib.sessionKey(s); touch()
    try {
      const text = await contextOf(s).promise
      if (Sessions.Routed()?.id !== st.session.id) throw new Error("The conversation changed; open /ref again.")
      const comment = withComment ? note.Text().trimEnd() : ""
      close()
      Composer.AttachQuote({ ...lib.referenceQuote(s, text, s.server && serverName(s.server)), focus: true })
      if (comment.trim()) Composer.InsertText(comment)
      Composer.Focus()
    } catch (error) {
      Toast.Show({ title: "Reference failed", description: message(error), variant: "error" })
    } finally { st.working = undefined; if (st.open) touch() }
  }

  const attachNow = (s) => attach(s, false)

  function close() { st.open = false; Dialog.Close() }

  function searchMessages() {
    const text = filter.Text().trim()
    if (!text || st.server) return
    filter.SetText("")
    st.query = text; refresh()
  }

  function move(delta) {
    const count = Math.min(derive().visible.length, LIMIT)
    if (!count) return
    st.highlight = Math.max(0, Math.min(count - 1, st.highlight + delta)); st.scrollTo = st.highlight; touch()
  }

  filter.Changed.Connect(() => {
    if (!st.open) return
    st.highlight = 0; st.scrollTo = 0; touch()
  })
  filter.KeyPressed.Connect((key) => {
    if (!st.open) return
    if (key === "ArrowDown") move(1)
    else if (key === "ArrowUp") move(-1)
  })
  note.KeyPressed.Connect((key) => {
    if (st.open && key === "Escape") back()
  })
  Theme.Changed.Connect(() => { if (st.open) touch() })
  Sessions.Changed.Connect((session) => {
    if (st.open && st.sessions.some((s) => s.provider === "opencode" && s.id === session.id)) touch()
  })

  function open(input) {
    if (st.open) return
    const session = Sessions.Routed()
    if (!session || !Composer.Active()) return notice("Open a conversation first, then use /ref.")
    if (!Composer.Quotable()) return notice("This conversation cannot take a reference right now.")
    let initial
    try { initial = lib.parseReferenceInput(input ?? "") } catch (error) { return notice(message(error), true) }
    st = fresh(session, initial)
    st.open = true
    // Both are reused only while the picker is open, so titles are current.
    cache.clear()
    listed = { key: "", visible: [], providers: [], projects: [] }
    filter.SetText("")
    Dialog.Open(DIALOG)
    refresh()
    call(WATCH, "status", {}).then((value) => { st.live = lib.parseStatus(value); touch() }).catch((error) => {
      if (st.open) Toast.Show({ title: "Watch status unavailable", description: message(error), variant: "error" })
    })
  }

  function listRow(s, index) {
    const key = lib.sessionKey(s)
    const busy = isBusy(s), watched = isWatched(s)
    const dir = lib.rowDirectory(s.project_path, st.directory, st.all || !!s.server)
    const cells = [
      ui.text(s.server ? serverName(s.server) : lib.providerName(s.provider), { w: 72, color: st.highlight === index ? ink().source : s.server ? "text-interactive" : "text-weak", truncate: true }),
      ui.text(s.title || s.id, { grow: 1, shrink: true, color: "text-base", truncate: true }),
    ]
    if (dir) cells.push(ui.text(dir, { w: 210, color: "text-weak", truncate: true }))
    cells.push(st.working === key
      ? ui.row({ w: 72, justify: "end" }, [ui.loader({ size: 14 })])
      : ui.row({ w: 72, gap: 6, justify: "end", align: "center" }, [
          ...(busy ? [ui.box({ w: 6, h: 6, radius: 3, fill: "accent", help: "Running" })] : []),
          ui.text(lib.ago(s.updated_at, Date.now()), { color: "text-weak", noWrap: true }),
        ]))
    cells.push(ui.row({ w: 28, justify: "center" }, [ui.iconButton({
      icon: "outline-quote", size: "small", label: "Quote without a comment",
      help: `Quote now, skipping the comment (Shift+Enter)`, disabled: !!st.working,
      onPress: () => { void attachNow(s) },
    })]))
    cells.push(ui.row({ w: 28, justify: "center" }, s.provider === "opencode" && !s.server && st.live ? [ui.iconButton({
      icon: "outline-eye", size: "small", pressed: watched, label: watched ? "Stop watching" : "Watch",
      help: watched ? "Stop watching" : "Watch: report its turn ends here", disabled: !!st.working,
      onPress: () => { void toggleWatch(s) },
    })] : []))
    /** @type {UiOptionProps} */
    const props = {
      key, direction: "row", h: ROW, px: 10, gap: 12, align: "center", radius: 6, hover: "surface-hover", selected: st.highlight === index,
      onHover: (event) => { if (event.entered && st.highlight !== index) { st.highlight = index; touch() } },
      onPress: () => { pick(s) },
    }
    if (s.project_path) props.help = s.project_path
    return ui.option(props, cells)
  }

  function listBody(shown, total) {
    if (st.loading) return ui.row({ grow: 1, center: true }, [ui.loader({ size: 20 })])
    if (st.failure) return ui.box({ grow: 1, center: true }, [ui.text(st.failure, { color: "text-weak" })])
    if (!shown.length) return ui.box({ grow: 1, center: true }, [ui.text(`No conversations${filter.Text() || st.query ? " match" : ""}.`, { color: "text-weak" })])
    const list = ui.virtualList({
      grow: 1, minH: 0, count: shown.length, estimatedRowHeight: ROW, gap: 1, version: `${rev}`,
      scrollToIndex: st.scrollTo, rowKey: (i) => lib.sessionKey(shown[i]), renderRow: (i) => listRow(shown[i], i),
    })
    return total > LIMIT
      ? ui.col({ grow: 1, minH: 0, gap: 4 }, [list, ui.text(`Showing ${LIMIT} of ${total}; refine the filter.`, { color: "text-weak", textAlign: "center" })])
      : list
  }

  function confirmBody() {
    const s = st.confirm
    return ui.col({ grow: 1, center: true, gap: 12 }, [
      ui.text("Watch another project?", { size: 15, color: "text-strong" }),
      ui.text(`Send watch reports about ${s.title || s.id} from ${s.project_path} to this conversation?`, { color: "text-weak", textAlign: "center" }),
      ui.row({ gap: 8 }, [
        ui.button({ text: "Cancel", variant: "ghost", autofocus: true, onPress: () => { st.confirm = undefined; touch() } }),
        ui.button({ text: "Watch", variant: "primary", onPress: () => { st.confirm = undefined; void setWatch(s, false) } }),
      ]),
    ])
  }

  function previewTurn(turn) {
    const mine = turn.role === "User"
    return ui.col({ w: "full", gap: 4 }, [
      ...(turn.omitted ? [ui.text(turn.omitted === true ? "Some turns omitted" : `${turn.omitted} turns omitted`, { w: "full", size: 12, color: "text-weaker", textAlign: "center", mb: 8 })] : []),
      ui.row({ gap: 8, align: "center" }, [
        ui.text(mine ? "You" : "Assistant", { size: 12, weight: "medium", color: mine ? "text-strong" : "text-weak" }),
        ...(turn.at ? [ui.text(lib.ago(turn.at, Date.now()), { size: 12, color: "text-weaker" })] : []),
      ]),
      ui.text(lib.truncate(turn.text, 600), { w: "full", color: mine ? "text-base" : "text-weak", wrap: true, maxLines: 6 }),
    ])
  }

  // Opens at the latest turns, which say best what the conversation is about now.
  function previewBox() {
    const p = st.preview
    /** @type {UiBoxProps} */
    const props = { w: "full", grow: 1, minH: 0, fill: "surface-1", border: "border-weak", radius: 8, clip: 8, label: "Preview" }
    /** @param {UiNode} node */
    const only = (node) => ui.col({ ...props, pad: 14, center: true }, [node])
    if (!p || p.status === "loading") return only(ui.row({ gap: 8, align: "center" }, [ui.loader({ size: 14 }), ui.text("Loading the conversation…", { color: "text-weak" })]))
    if (p.status === "error") return only(ui.text(`Could not load a preview: ${lib.truncate(p.error, 200)}`, { color: "text-weak" }))
    if (!p.turns.length) return only(ui.text("This conversation has no text yet.", { color: "text-weak" }))
    return ui.col(props, [ui.col({ w: "full", grow: 1, minH: 0, pad: 14, gap: 16, scrollY: true, stickBottom: true }, p.turns.map(previewTurn))])
  }

  function commentBody() {
    const s = st.picked
    const tail = lib.directoryTail(s.project_path)
    const busy = st.working === lib.sessionKey(s)
    return ui.col({ w: "full", h: "full", pad: 16, align: "center" }, [
      ui.col({ w: "full", h: "full", maxW: COLUMN, gap: 12 }, [
        ui.row({ gap: 10, align: "center" }, [
          ui.box({ w: 3, h: 38, radius: 2, fill: MARK }),
          ui.col({ gap: 2, grow: 1, minW: 0 }, [
            ui.text(s.title || s.id, { size: 15, color: "text-strong", truncate: true }),
            ui.row({ gap: 6, align: "center" }, [
              ui.text(s.server ? serverName(s.server) : lib.providerName(s.provider), { color: ink().source, noWrap: true }),
              ...(tail ? [ui.text(tail, { color: "text-weak", shrink: true, truncate: true })] : []),
              ui.text("→", { color: "text-weaker", noWrap: true }),
              ui.text("this conversation", { color: ink().target, noWrap: true }),
            ]),
          ]),
        ]),
        previewBox(),
        ui.field({
          editor: note, multiline: true, w: "full", minH: 72, maxH: 200, label: "Comment", keys: ["Escape"],
          placeholder: "How should the assistant use this conversation? (optional)", readOnly: busy,
          onSubmit: () => { void attach() },
        }),
        ui.row({ gap: 8, align: "center" }, [
          ui.text(`${modifier}Enter attach · Enter newline · Esc back · nothing is sent`, { size: 12, color: "text-weaker", grow: 1, truncate: true }),
          ui.button({ text: "Back", variant: "ghost", disabled: busy, onPress: back }),
          ui.button({ text: "Attach", variant: "primary", loading: busy, onPress: () => { void attach() } }),
        ]),
      ]),
    ])
  }

  function body() {
    if (st.picked) return commentBody()
    const { visible, providers, projects } = derive()
    const shown = visible.slice(0, LIMIT)
    const text = filter.Text()
    const search = [
      ui.field({
        editor: filter, placeholder: "Filter by title, directory or provider", size: "large", icon: "magnifying-glass",
        clearable: text.length > 0, grow: 1, keys: ["ArrowUp", "ArrowDown"], label: "Filter conversations",
        onSubmit: (event) => { if (event.mod) searchMessages(); else if (event.shift) void attachNow(shown[st.highlight]); else pick(shown[st.highlight]) },
      }),
      ui.button({ text: "Search messages", icon: "magnifying-glass", disabled: !text.trim() || !!st.server, onPress: searchMessages }),
    ]
    const filters = [
      ui.select({
        key: "scope", label: "Scope", value: st.server ? `server:${st.server}` : st.all ? "all" : "project",
        options: [
          { value: "project", label: "This project" }, { value: "all", label: "All projects" },
          ...otherServers().map((s) => ({ value: `server:${s.key}`, label: s.name || s.key })),
        ],
        onChange: (event) => {
          st.server = event.value.startsWith("server:") ? event.value.slice("server:".length) : ""
          st.all = event.value === "all"
          st.project = ""
          if (st.server) st.query = ""
          refresh()
        },
      }),
    ]
    if (st.all || st.server) filters.push(ui.select({
      key: "project", maxW: 260, label: "Project", value: st.project,
      options: [{ value: "", label: "Any project" }, ...projects.map((p) => ({ value: p.key, label: `${p.name} (${p.count})` }))],
      onChange: (event) => { st.project = event.value; st.highlight = 0; st.scrollTo = 0; touch() },
    }))
    filters.push(
      ui.select({
        key: "provider", label: "Provider", value: st.provider,
        options: [{ value: "all", label: "All providers" }, ...providers.map((p) => ({ value: p, label: lib.providerName(p) }))],
        onChange: (event) => { st.provider = event.value; st.highlight = 0; st.scrollTo = 0; touch() },
      }),
      ui.box({ grow: 1 }),
      ui.text(st.loading || st.failure ? "" : `${visible.length} conversation${visible.length === 1 ? "" : "s"}`, { size: 12, color: "text-weaker", noWrap: true, px: 10 }),
    )
    const rows = [ui.row({ gap: 8, align: "center" }, search), ui.row({ gap: 4, align: "center" }, filters)]
    if (st.query) rows.push(ui.row({ gap: 6, align: "center" }, [
      ui.text(`Messages matching “${st.query}”`, { size: 12, color: "text-weak" }),
      ui.iconButton({ icon: "close-small", size: "small", label: "Clear message search", onPress: () => { st.query = ""; refresh() } }),
    ]))
    rows.push(st.confirm ? confirmBody() : listBody(shown, visible.length))
    rows.push(ui.row({ gap: 8, align: "center" }, [
      ui.text(`↑↓ move · Enter comment, then quote · Shift+Enter quote now · ${modifier}Enter search messages · eye watches`, { size: 12, color: "text-weaker", grow: 1, truncate: true }),
      ui.button({ text: "Close", variant: "ghost", onPress: close }),
    ]))
    return ui.col({ w: "full", h: "full", pad: 16, gap: 8 }, rows)
  }

  ctx.AddDialog({
    id: DIALOG,
    title: "Reference or watch a session",
    size: "x-large",
    onDismiss: () => { st.open = false },
    render: (view) => view.Memo("picker", `${rev}:${changed.Version()}:${filter.Version()}:${note.Version()}`, body),
  })

  ctx.AddCommand({
    id: "ref",
    title: "Reference or watch a session",
    description: "Quote another agent conversation into this one",
    group: "another",
    keywords: "another reference watch session conversation context",
    section: "session",
    slash: { name: "ref", arguments: true },
    run: (input) => { open(input) },
  })
})
