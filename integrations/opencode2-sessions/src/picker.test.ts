import assert from "node:assert/strict"
import { test } from "node:test"
import { ago, providersOf, referenceQuote, rowDirectory, visibleSessions } from "./picker.ts"
import type { Session } from "./ref.ts"

const session = (id: string, provider: string, title: string, project_path = ""): Session => ({ id, provider, title, project_path, updated_at: "2026-12-14T10:00:00Z" })

test("row directories hide the conversation root and show subdirectory or foreign tails", () => {
  assert.equal(rowDirectory("/work/app", "/work/app", false), "")
  assert.equal(rowDirectory("/work/app/", "/work/app", false), "")
  assert.equal(rowDirectory("/work/app/pkg/api", "/work/app", false), "pkg/api")
  assert.equal(rowDirectory("/work/app-sibling", "/work/app", false), "/work/app-sibling")
  assert.equal(rowDirectory("/work/app/pkg", "/work/app", true), "/work/app/pkg")
  assert.equal(rowDirectory("", "/work/app", false), "")
})

test("row directories fold Windows drive case and separators", () => {
  assert.equal(rowDirectory("C:\\Work\\App", "c:\\work\\app", false), "")
  assert.equal(rowDirectory("C:\\Work\\App\\pkg", "c:\\work\\app", false), "pkg")
  assert.equal(rowDirectory("C:\\Work\\AppX", "c:\\work\\app", false), "C:\\Work\\AppX")
  assert.equal(rowDirectory("D:\\other", "C:\\work", false), "D:\\other")
})

test("visible sessions exclude the current OpenCode conversation and match every filter word", () => {
  const all = [session("ses_me", "opencode", "Me"), session("ses_me", "codex", "Same id elsewhere"), session("a", "pi", "Fix login bug", "/x/auth"), session("b", "claude-code", "Docs")]
  assert.deepEqual(visibleSessions(all, { supervisor: "ses_me", filter: "" }).map(s => s.provider), ["codex", "pi", "claude-code"])
  assert.deepEqual(visibleSessions(all, { supervisor: "ses_me", filter: "login AUTH" }).map(s => s.id), ["a"])
  assert.deepEqual(visibleSessions(all, { supervisor: "ses_me", filter: "claude" }).map(s => s.id), ["b"])
  assert.deepEqual(visibleSessions(all, { supervisor: "ses_me", provider: "pi", filter: "" }).map(s => s.id), ["a"])
  assert.deepEqual(providersOf(all, "ses_me"), ["claude-code", "codex", "pi"])
})

test("ages are compact and fall back to a date", () => {
  const now = Date.parse("2026-12-14T12:00:00Z")
  assert.equal(ago("2026-12-14T12:00:20Z", now), "now")
  assert.equal(ago("2026-12-14T11:55:00Z", now), "5m")
  assert.equal(ago("2026-12-14T09:00:00Z", now), "3h")
  assert.equal(ago("2026-12-10T12:00:00Z", now), "4d")
  assert.equal(ago("2026-01-01T00:00:00Z", now), "2026-01-01")
  assert.equal(ago("bad", now), "")
})

test("reference quotes name the conversation for the model", () => {
  const quote = referenceQuote(session("abc", "codex", ""), "# Context\n\n", "c1", "bubble-5")
  assert.deepEqual(quote, {
    type: "quote", commentID: "c1", text: "# Context",
    source: { label: "Codex · abc", icon: "bubble-5", subject: "the Codex conversation \"abc\" (another context abc --provider codex)" },
  })
})
