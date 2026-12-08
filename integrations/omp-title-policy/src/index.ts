import { spawn } from "node:child_process"

interface AgentEndEvent {
  willContinue?: boolean
}

interface ExtensionContext {
  cwd?: string
  agent?: {
    kind?: string
  }
  sessionManager?: {
    getSessionId?: () => string | undefined
    getSessionFile?: () => string | undefined
  }
}

interface ExtensionAPI {
  on(event: string, handler: (event: AgentEndEvent, ctx: ExtensionContext) => void | Promise<void>): void
  setSessionName(name: string): void | Promise<void>
}

interface SuggestDecision {
  action?: "skip" | "adopt" | "rename"
  title?: string
  turns?: number
}

function runSuggest(sessionId: string, sessionFile: string): Promise<SuggestDecision | null> {
  return new Promise((resolve) => {
    const child = spawn(
      "another",
      ["title-policy", "omp", "--suggest", sessionId, "--session-file", sessionFile],
      { stdio: ["ignore", "pipe", "ignore"] },
    )
    let stdout = ""
    child.stdout?.setEncoding("utf8")
    child.stdout?.on("data", (chunk: string) => {
      stdout += chunk
    })
    child.on("error", () => {
      resolve(null)
    })
    child.on("close", (code) => {
      if (code !== 0) {
        resolve(null)
        return
      }
      const trimmed = stdout.trim()
      if (!trimmed) {
        resolve(null)
        return
      }
      try {
        resolve(JSON.parse(trimmed) as SuggestDecision)
      } catch {
        resolve(null)
      }
    })
  })
}

function fireAndForgetMark(sessionId: string, title: string, turns: number | undefined): void {
  const args = ["title-policy", "omp", "--mark", sessionId, "--title", title]
  if (typeof turns === "number" && Number.isFinite(turns)) {
    args.push("--turns", String(turns))
  }
  const child = spawn("another", args, { detached: true, stdio: "ignore" })
  child.on("error", () => {
    // another is unavailable or failed to launch; never disrupt the active OMP session.
  })
  child.unref()
}

export default function register(pi: ExtensionAPI): void {
  const inflight = new Set<string>()

  const handleTurnEnd = async (event: AgentEndEvent, ctx: ExtensionContext): Promise<void> => {
    if (event?.willContinue === true) return
    if (ctx?.agent?.kind === "sub") return
    const sessionFile = ctx?.sessionManager?.getSessionFile?.()
    if (!sessionFile) return
    const sessionId = ctx?.sessionManager?.getSessionId?.()
    if (!sessionId) return
    if (inflight.has(sessionId)) return

    inflight.add(sessionId)
    try {
      const decision = await runSuggest(sessionId, sessionFile)
      if (!decision || !decision.action) return
      const title = typeof decision.title === "string" ? decision.title.trim() : ""
      if (decision.action === "rename" && title) {
        await pi.setSessionName(title)
        fireAndForgetMark(sessionId, title, decision.turns)
        return
      }
      if (decision.action === "adopt" && title) {
        fireAndForgetMark(sessionId, title, decision.turns)
      }
    } catch {
      // Never interrupt an interactive OMP session if title naming fails.
    } finally {
      inflight.delete(sessionId)
    }
  }

  pi.on("agent_end", (event, ctx) => {
    void handleTurnEnd(event, ctx)
  })
}
