// OpenCode Desktop entry for /ref. Built into dist/gui-experimental.cjs by
// `npm run build:gui`; the window has no Node built-ins, so the CLI runs in
// the server part (ref.ts refRPC) and watching reuses watchRPC.
import { createEffect, createMemo, createSignal, For, onCleanup, onMount, Show } from "solid-js"
import { Command, Plugin, Style, type IconName } from "@opencode/plugin/gui"
import { providerName } from "./labels.ts"
import { ago, providersOf, referenceQuote, rowDirectory, sessionKey, visibleSessions } from "./picker.ts"
import { checkSessions, parseReferenceInput, refRPC, type Session } from "./ref.ts"
import { parseStatus, watchRPC, type WatchStatus } from "./watch.ts"

type Ctx = Parameters<Plugin.Setup>[0]
type Mounted = NonNullable<ReturnType<Ctx["sessions"]["current"]>>
type Screen = NonNullable<ReturnType<Ctx["screen"]["current"]>>

const limit = 200
// x-large is a fixed 880×680; the picker scales with the window instead
// (70% × 75%, never below x-large's size or past a 32px margin).
const css = `
[data-component=dialog-v2][data-size=x-large]:has(.another-ref) [data-slot=dialog-container] { --dialog-height: min(calc(100vh - 64px), max(680px, 75vh)); width: min(calc(100vw - 64px), max(880px, 70vw)); }
.another-ref { display: flex; flex-direction: column; gap: 8px; min-height: 0; height: 100%; }
.another-ref-bar { display: flex; align-items: center; gap: 8px; }
.another-ref-bar > :first-child { flex: 1; min-width: 0; }
.another-ref-query { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--v2-text-text-muted); }
.another-ref-list { flex: 1; min-height: 240px; height: calc(var(--dialog-height, 680px) - 190px); overflow-y: auto; display: flex; flex-direction: column; gap: 1px; }
.another-ref-row { flex-shrink: 0; display: flex; align-items: center; gap: 10px; height: 34px; padding-inline: 8px; border-radius: 6px; cursor: default; font-size: 13px; line-height: var(--line-height-compact); scroll-margin-block: 8px; }
.another-ref-row[data-active] { background: var(--v2-overlay-simple-overlay-hover); }
.another-ref-dot { width: 6px; height: 6px; border-radius: 50%; flex-shrink: 0; background: transparent; }
.another-ref-dot[data-busy] { background: var(--v2-icon-icon-accent); }
.another-ref-provider { flex-shrink: 0; width: 68px; color: var(--v2-text-text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.another-ref-title { flex: 1; min-width: 0; color: var(--v2-text-text-base); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 440; }
.another-ref-dir, .another-ref-time { flex-shrink: 0; color: var(--v2-text-text-muted); white-space: nowrap; }
.another-ref-dir { max-width: 320px; overflow: hidden; text-overflow: ellipsis; }
.another-ref-time { width: 72px; text-align: end; }
.another-ref-watch { flex-shrink: 0; width: 28px; display: flex; justify-content: center; }
.another-ref-empty { flex: 1; display: grid; place-items: center; min-height: 160px; color: var(--v2-text-text-muted); font-size: 13px; }
.another-ref-hint { color: var(--v2-text-text-faint); font-size: 12px; margin-inline-end: auto; }
`

export default Plugin.define({
  setup(ctx) {
    ctx.add(Style, css)
    const cache = new Map<string, { at: number; value: Promise<Session[]> }>()
    let active = false
    const notice = (title: string, error = false) => ctx.toast.show({ title, variant: error ? "error" : "default" })

    async function open(input = "") {
      if (active) return
      const session = ctx.sessions.current(), screen = ctx.screen.current()
      if (!session || !screen || !session.location) return notice("Open a conversation first, then use /ref.")
      if (!screen.composer.quotable()) return notice("This conversation cannot take a reference right now.")
      let initial
      try { initial = parseReferenceInput(input) } catch (error) { return notice(error instanceof Error ? error.message : String(error), true) }
      active = true
      // Escape or a click outside unmounts the picker without calling close().
      ctx.dialogs.open(dialog => <Picker ctx={ctx} cache={cache} session={session} screen={screen} initial={initial} close={dialog.close} disposed={() => { active = false }} />)
    }

    ctx.add(Command, (): Command => ({
      id: "ref",
      title: "Reference or watch a session",
      description: "Quote another agent conversation into this one",
      group: "another",
      keywords: "another reference watch session conversation context",
      section: "session",
      slash: { name: "ref", arguments: true },
      run: input => { void open(input) },
    }))
  },
})

function Picker(props: { ctx: Ctx; cache: Map<string, { at: number; value: Promise<Session[]> }>; session: Mounted; screen: Screen; initial: { query: string; all: boolean }; close: () => void; disposed: () => void }) {
  const { ctx, session } = props
  const ui = ctx.ui
  const directory = session.directory
  const location = session.location!
  const supervisor = session.id
  const rpc = () => session.server.client.rpc(refRPC)
  const watch = () => session.server.client.rpc(watchRPC)

  const [all, setAll] = createSignal(props.initial.all)
  const [query, setQuery] = createSignal(props.initial.query)
  const [filter, setFilter] = createSignal("")
  const [provider, setProvider] = createSignal("all")
  const [sessions, setSessions] = createSignal<Session[]>([])
  const [loading, setLoading] = createSignal(true)
  const [failure, setFailure] = createSignal<string>()
  const [highlight, setHighlight] = createSignal(0)
  const [live, setLive] = createSignal<WatchStatus>()
  const [working, setWorking] = createSignal<string>()
  const rows: HTMLElement[] = []
  onCleanup(props.disposed)

  const load = (scope: boolean, text: string) => {
    const key = JSON.stringify([session.server.id, directory, scope, text])
    const cached = props.cache.get(key)
    if (cached && Date.now() - cached.at < 30_000) return cached.value
    if (props.cache.size >= 32) props.cache.delete(props.cache.keys().next().value!)
    const value = rpc().list({ directory, all: scope, query: text }, { location }).then(result => checkSessions((result as { sessions: unknown }).sessions))
    props.cache.set(key, { at: Date.now(), value })
    void value.catch(() => { if (props.cache.get(key)?.value === value) props.cache.delete(key) })
    return value
  }

  let generation = 0
  createEffect(() => {
    const scope = all(), text = query(), mine = ++generation
    setLoading(true); setFailure(undefined)
    load(scope, text).then(list => { if (mine === generation) { setSessions(list); setHighlight(0) } })
      .catch(error => { if (mine === generation) { setSessions([]); setFailure(error instanceof Error ? error.message : String(error)) } })
      .finally(() => { if (mine === generation) setLoading(false) })
  })
  onMount(() => {
    watch().status({}, { location }).then(value => setLive(parseStatus(value)))
      .catch(error => ctx.toast.show({ title: "Watch status unavailable", description: error instanceof Error ? error.message : String(error), variant: "error" }))
  })

  const providers = createMemo(() => providersOf(sessions(), supervisor))
  const visible = createMemo(() => visibleSessions(sessions(), { supervisor, provider: provider() === "all" ? undefined : provider(), filter: filter() }))
  const shown = createMemo(() => visible().slice(0, limit))
  createEffect(() => { if (provider() !== "all" && !providers().includes(provider())) setProvider("all") })
  createEffect(() => { filter(); provider(); setHighlight(0) })
  createEffect(() => rows[highlight()]?.scrollIntoView({ block: "nearest" }))

  const watched = (s: Session) => s.provider === "opencode" && !!live()?.groups[supervisor]?.includes(s.id)
  const busy = (s: Session) => s.provider === "opencode" && session.server.data.session.status(s.id) === "running"

  async function toggleWatch(s: Session) {
    const status = live()
    if (!status || working()) return
    const removing = watched(s)
    try {
      if (all() && !removing && !(await load(false, "")).some(x => sessionKey(x) === sessionKey(s))) {
        const ok = await ctx.dialogs.confirm({ title: "Watch another project?", description: `Send watch reports about ${s.title || s.id} from ${s.project_path} to this conversation?`, confirm: "Watch" })
        if (!ok) return
      }
      setWorking(`watch:${sessionKey(s)}`)
      const next = await watch()[removing ? "rm" : "add"]({ supervisor, member: s.id }, { location })
      setLive(parseStatus(next))
    } catch (error) {
      ctx.toast.show({ title: "Watch failed", description: error instanceof Error ? error.message : String(error), variant: "error" })
    } finally { setWorking(undefined) }
  }

  async function choose(s: Session | undefined) {
    if (!s || working()) return
    setWorking(sessionKey(s))
    try {
      const { text } = await rpc().context({ directory, all: all(), id: s.id, provider: s.provider }, { location }) as { text: string }
      if (ctx.sessions.current()?.key !== session.key) throw new Error("The conversation changed; open /ref again.")
      const composer = props.screen.composer
      const commentID = crypto.randomUUID()
      props.close()
      composer.attach(referenceQuote(s, text, commentID, "bubble-5" as IconName))
      composer.focus(commentID)
    } catch (error) {
      ctx.toast.show({ title: "Reference failed", description: error instanceof Error ? error.message : String(error), variant: "error" })
    } finally { setWorking(undefined) }
  }

  const searchMessages = () => {
    const text = filter().trim()
    if (!text) return
    setFilter(""); setQuery(text)
  }

  const onKeyDown = (event: KeyboardEvent) => {
    if (event.isComposing) return
    const count = shown().length
    if (event.key === "ArrowDown" && count) { event.preventDefault(); setHighlight(i => Math.min(count - 1, i + 1)) }
    else if (event.key === "ArrowUp" && count) { event.preventDefault(); setHighlight(i => Math.max(0, i - 1)) }
    else if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) { event.preventDefault(); searchMessages() }
  }

  return <ui.Dialog title={`Reference / watch · ${all() ? "All projects" : "This project"}`} size="x-large"
    footer={<>
      <span class="another-ref-hint">↑↓ move · Enter quote into this conversation · {ctx.keybinds.keys("mod+enter").join("")} search messages · eye watches an OpenCode session</span>
      <ui.Button variant="ghost" onClick={props.close}>Close</ui.Button>
    </>}>
    <div class="another-ref" onKeyDown={onKeyDown}>
      <div class="another-ref-bar">
        <ui.TextInput label="Filter conversations" placeholder="Filter by title, directory or provider" type="search" size="large" autofocus
          value={filter()} onInput={setFilter} onSubmit={() => void choose(shown()[highlight()])} />
        <ui.Button icon="magnifying-glass" disabled={!filter().trim()} onClick={searchMessages}>Search messages</ui.Button>
        <ui.Select label="Scope" value={all() ? "all" : "project"} onChange={value => setAll(value === "all")}
          options={[{ value: "project", label: "This project" }, { value: "all", label: "All projects" }]} />
        <ui.Select label="Provider" value={provider()} onChange={setProvider}
          options={[{ value: "all", label: "All providers" }, ...providers().map(p => ({ value: p, label: providerName(p) }))]} />
      </div>
      <Show when={query()}>
        <div class="another-ref-query">
          <span>Messages matching “{query()}”</span>
          <ui.IconButton icon="close-small" size="small" label="Clear message search" onClick={() => setQuery("")} />
        </div>
      </Show>
      <div class="another-ref-list" role="listbox" aria-label="Conversations">
        <Show when={!loading()} fallback={<div class="another-ref-empty"><ui.Loader size="large" /></div>}>
          <Show when={!failure()} fallback={<div class="another-ref-empty">{failure()}</div>}>
            <Show when={shown().length} fallback={<div class="another-ref-empty">No conversations{filter() || query() ? " match" : ""}.</div>}>
              <For each={shown()}>{(s, i) => {
                const dir = rowDirectory(s.project_path, directory, all())
                return <div class="another-ref-row" role="option" ref={el => { rows[i()] = el }}
                  data-active={highlight() === i() ? "" : undefined} aria-selected={highlight() === i()}
                  title={s.project_path} onMouseMove={() => setHighlight(i())} onClick={() => void choose(s)}>
                  <span class="another-ref-dot" data-busy={busy(s) ? "" : undefined} title={busy(s) ? "Running" : undefined} />
                  <span class="another-ref-provider">{providerName(s.provider)}</span>
                  <span class="another-ref-title">{s.title || s.id}</span>
                  <Show when={dir}><span class="another-ref-dir">{dir}</span></Show>
                  <span class="another-ref-time">{working() === sessionKey(s) ? <ui.Loader size="small" /> : ago(s.updated_at, Date.now())}</span>
                  <span class="another-ref-watch" onClick={event => event.stopPropagation()}>
                    <Show when={s.provider === "opencode" && live()}>
                      <ui.Tooltip value={watched(s) ? "Stop watching" : "Watch: report its turn ends here"}>
                        <ui.IconButton icon="outline-eye" size="small" pressed={watched(s)}
                          busy={working() === `watch:${sessionKey(s)}`} label={watched(s) ? "Stop watching" : "Watch"} onClick={() => void toggleWatch(s)} />
                      </ui.Tooltip>
                    </Show>
                  </span>
                </div>
              }}</For>
              <Show when={visible().length > limit}>
                <div class="another-ref-empty">Showing {limit} of {visible().length}; refine the filter.</div>
              </Show>
            </Show>
          </Show>
        </Show>
      </div>
    </div>
  </ui.Dialog>
}
