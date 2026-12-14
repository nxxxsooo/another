// Pure label helpers shared by the TUI and the GUI window bundle; no Node imports.
// Cell-width/directory-tail rules ported from Annotate's reference picker.
const wide = /[\u1100-\u115F\u2E80-\uA4CF\uAC00-\uD7A3\uF900-\uFAFF\uFE10-\uFE19\uFE30-\uFE6F\uFF00-\uFF60\uFFE0-\uFFE6\u{1F300}-\u{1FAFF}\u{20000}-\u{3FFFD}]/u
const zeroWidth = /[\p{Mark}\u200D\uFE0F]/u
const characterWidth = (c: string) => zeroWidth.test(c) ? 0 : wide.test(c) ? 2 : 1
export const textWidth = (text: string) => Array.from(text).reduce((n, c) => n + characterWidth(c), 0)

export function truncate(text: string, width: number, left = false) {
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

export function directoryTail(directory: string, depth = 3) {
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

const providers: Record<string, string> = {
  opencode: "OpenCode", "claude-code": "Claude", codex: "Codex", pi: "Pi", agy: "agy",
  qwen: "Qwen", cursor: "Cursor", commandcode: "Command", codem: "CodeM", hermes: "Hermes", doubao: "Doubao",
}
export const providerName = (id: string) => providers[id] ?? truncate(id, 8)
