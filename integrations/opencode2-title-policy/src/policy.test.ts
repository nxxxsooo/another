import assert from "node:assert/strict"
import test from "node:test"
import { mkdtempSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import {
  cleanGenerated,
  decideRefresh,
  fallbackTitle,
  firstTitle,
  finalizeTitle,
  isLegacyTitle,
  isPolicyTitle,
  isRefusal,
  loadLanguage,
  parseMark,
  parsePartialTitle,
  redate,
  refreshPrompt,
  idleSince,
  refreshTurns,
  repairPrompt,
  repairTitle,
  retryAttempts,
  sameLocation,
  titleContext,
  titleDay,
  titlePrompt,
  topicOf,
} from "./policy.ts"

test("prompt is strict and language-specific", () => {
  assert.match(titlePrompt("en"), /Design Build Iterate Fix Maint Ship Doc Ask Check/)
  assert.match(titlePrompt("zh"), /设计 构建 迭代 修复 维护 发布 文档 提问 检查/)
  assert.match(titlePrompt("auto"), /first user message contains any Han character/)
  assert.match(titlePrompt("en"), /exactly two words separated by one space: object, then state/)
})

test("prompt offers no refusal word", () => {
  for (const language of ["auto", "en", "zh"] as const) {
    assert.doesNotMatch(titlePrompt(language), /KEEP/)
    assert.match(titlePrompt(language), /Always output a title/)
  }
})

test("a refusal is recognized however it is written", () => {
  for (const value of ["KEEP", " keep ", "N/A", "none", "Untitled"]) assert.ok(isRefusal(value), value)
  for (const value of ["1210｜Fix｜KEEP alive", "提问｜会话 问候", "Keep-alive tuning"]) {
    assert.equal(isRefusal(value), false, value)
  }
})

test("a fallback has a recognizable dated shape", () => {
  const created = Date.parse("2026-09-04T23:30:00Z")
  assert.equal(fallbackTitle(created, "zh"), "0905｜提问｜会话 未命名")
  assert.equal(fallbackTitle(created, "en"), "0905｜Ask｜session untitled")
  assert.equal(fallbackTitle(created, "auto"), "0905｜Ask｜session untitled")
  const fallback = fallbackTitle(created, "en")!
  assert.equal(isRefusal(fallback), false)
  assert.equal(parsePartialTitle(fallback), undefined)
})

test("finalizes English and Chinese with Shanghai creation date", () => {
  const created = Date.parse("2026-09-04T23:30:00Z")
  assert.equal(finalizeTitle("Fix｜Cancel batch", created, "en"), "0905｜Fix｜Cancel batch")
  assert.equal(finalizeTitle("修复｜取消 批量", created, "zh"), "0905｜修复｜取消 批量")
  assert.equal(finalizeTitle("修复｜取消 批量", created, "en"), undefined)
})

test("English titles reject Chinese prose even with an English action", () => {
  const created = Date.parse("2026-10-14T00:00:00+08:00")
  const mixed = "Fix｜Argon 流量"
  assert.equal(finalizeTitle(mixed, created, "en"), undefined)
  assert.equal(repairTitle(mixed, created, "en"), undefined)
  assert.equal(firstTitle(mixed, created, "en"), "1014｜Ask｜session untitled")
  assert.equal(finalizeTitle("Fix｜Argon traffic", created, "en"), "1014｜Fix｜Argon traffic")
  assert.equal(finalizeTitle("修复｜Argon 流量", created, "zh"), "1014｜修复｜Argon 流量")
})

test("rejects drift", () => {
  for (const value of ["Other｜Cleanup tool", "Fix|Cleanup tool", "KEEP", "Fix｜Cleanup", "Fix｜one two three"]) {
    assert.equal(parsePartialTitle(value), undefined, value)
  }
})

// The caps follow the kind of word: a fixed letter budget per word, a smaller
// Han budget, and none at all for an identifier that names one concrete thing.
test("the two topic words are capped by what kind of word they are", () => {
  for (const value of [
    "Fix｜abcdefghijklmnop x",
    "Fix｜storyline-reference.md 403",
    "Fix｜89abc0123456789abcdef0123456789 x",
    "修复｜一二三四五六 鉴权",
    "Maint｜htmini freespace",
    "Doc｜page reportshow",
  ]) {
    assert.ok(parsePartialTitle(value), value)
  }
  assert.equal(parsePartialTitle("Fix｜abcdefghijklmnopq x"), undefined, "17 ASCII letters")
  assert.equal(parsePartialTitle("修复｜一二三四五六七 鉴权"), undefined, "7 Han characters")
})

// The rename the plugin performs raises another rename event. A dated title
// must therefore read as nothing to do, or the plugin renames in a loop.
test("an already dated title is left alone", () => {
  const created = Date.parse("2026-09-04T23:30:00Z")
  assert.equal(parsePartialTitle("0905｜修复｜取消 批量"), undefined)
  assert.equal(finalizeTitle("0905｜修复｜取消 批量", created, "zh"), undefined)
})

// The withdrawn tail-date form is not a title in any language: no shape check
// recognizes it, so nothing will ever write or adopt one.
test("the withdrawn tail-date form is not a policy title", () => {
  assert.equal(parsePartialTitle("Fix｜Go2 403｜1210"), undefined)
  assert.equal(isPolicyTitle("Fix｜Go2 403｜1210", "en"), false)
  assert.equal(isPolicyTitle("Fix｜Go2 403｜1210", "auto"), false)
  assert.equal(titleDay("Fix｜Go2 403｜1210"), undefined)
  assert.equal(topicOf("Fix｜Go2 403｜1210"), "Fix｜Go2 403｜1210")
})

test("missing config defaults to auto", () => {
  const root = mkdtempSync(join(tmpdir(), "another-missing-config-"))
  try { assert.equal(loadLanguage({ XDG_CONFIG_HOME: root }), "auto") }
  finally { rmSync(root, { recursive: true, force: true }) }
})

// The repair reads a model's answer directly instead of a rename event, so it
// has to survive the packaging a model puts around one line of text.
test("a generated answer is read through its packaging", () => {
  assert.equal(cleanGenerated("Fix｜Cancel batch"), "Fix｜Cancel batch")
  assert.equal(cleanGenerated('\n"Fix｜Cancel batch"\n'), "Fix｜Cancel batch")
  assert.equal(cleanGenerated("```\n修复｜取消 批量\n```"), "修复｜取消 批量")
  assert.equal(cleanGenerated("「修复｜取消 批量」"), "修复｜取消 批量")
  assert.equal(cleanGenerated("   \n\n"), "")
})

test("a repaired session is dated, and an unusable answer is declined", () => {
  const created = Date.parse("2026-09-04T23:30:00Z")
  assert.equal(repairTitle("Fix｜Cancel batch", created, "en"), "0905｜Fix｜Cancel batch")
  assert.equal(repairTitle(" KEEP ", created, "zh"), "0905｜提问｜会话 未命名")
  // Declined, not forced: the session stays nameless and the next idle retries.
  assert.equal(repairTitle("Here is a good title for you!", created, "auto"), undefined)
  assert.equal(repairTitle("", created, "auto"), undefined)
  // The repair must not re-date a title that already carries a date.
  assert.equal(repairTitle("0905｜修复｜取消 批量", created, "zh"), undefined)
})

test("first-title hook always supplies a dated title, even for invalid model output", () => {
  const created = Date.parse("2026-09-15T23:30:00Z")
  assert.equal(firstTitle("检查｜安装 分支", created, "auto"), "0916｜检查｜安装 分支")
  assert.equal(firstTitle("提问｜分支 数量", created, "auto"), "0916｜提问｜分支 数量")
  assert.equal(firstTitle("Here is a title", created, "zh"), "0916｜提问｜会话 未命名")
  assert.equal(firstTitle("", created, "auto"), "0916｜Ask｜session untitled")
  assert.equal(firstTitle("检查｜安装 分支", 0, "auto"), undefined)
})

test("the repair prompt carries the opening message, cut short", () => {
  const prompt = repairPrompt(`  ${"话".repeat(3000)}  `)
  assert.match(prompt, /Name the session that begins with this message/)
  assert.ok(prompt.endsWith("话".repeat(2000)), "the opening message is cut, not carried whole")
})

// OpenCode 2 stores the answer verbatim, so a dated request asks for the
// finished title and an undated one keeps the date out of the answer.
test("a dated prompt asks for the finished title", () => {
  const dated = titlePrompt("zh", "0916")
  assert.match(dated, /exact form 0916｜Action｜object state, starting with the date 0916/)
  assert.match(dated, /such as 0916｜提问｜会话 问候/)
  assert.doesNotMatch(dated, /without a date/)
  assert.match(titlePrompt("en"), /exact form Action｜object state \(without a date\)/)
  assert.match(titlePrompt("en", "0916"), /such as 0916｜Ask｜chat greeting/)
})

test("the refresh rule matches another rename --if-stale", () => {
  const now = Date.parse("2026-09-02T02:00:00Z") // 10:00 on 09-02 in Shanghai
  const owned = "0902｜修复｜Stripe 重试"
  const mark = { title: owned, userTurns: 2, at: now }
  // null means "no mark"; undefined would select the default.
  const decide = (title: string, userTurns: number, withMark: typeof mark | null = mark) =>
    decideRefresh({ title, mark: withMark ?? undefined, userTurns, now, language: "auto" }).plan
  assert.equal(decide(owned, 2), "skip")
  assert.equal(decide(owned, 4), "skip")
  assert.equal(decide(owned, 5), "refresh")
  assert.equal(decide(owned, 1), "adopt")
  assert.equal(decide(owned, 9, null), "adopt")
  assert.equal(decide("0901｜修复｜Stripe 重试", 2, { ...mark, title: "0901｜修复｜Stripe 重试" }), "refresh")
  assert.equal(decide("0901｜修复｜Stripe 重试", 2, null), "refresh")
  assert.equal(decide("Doc｜release notes", 20), "skip")
  assert.equal(decide("my own name", 20, null), "skip")
  assert.equal(refreshTurns, 3)
  const resumed = (title: string, idle: number) =>
    decideRefresh({ title, mark, userTurns: 3, now, idle, language: "auto" }).plan
  assert.equal(resumed(owned, 60 * 60 * 1000), "refresh")
  assert.equal(resumed(owned, 59 * 60 * 1000), "skip")
  assert.equal(resumed("my own name", 5 * 60 * 60 * 1000), "skip")
})

test("a break is measured between messages, before turns the mark has not seen", () => {
  const minute = 60 * 1000
  const at = (type: string, created: number, completed?: number) =>
    ({ type, text: "x", time: { created: created * minute, ...(completed ? { completed: completed * minute } : {}) } })
  const messages = [
    at("user", 1), at("assistant", 2, 80), // a long reply is activity
    at("user", 90), at("assistant", 91, 92),
    at("synthetic", 181), // injected context does not end the break
    at("user", 182), at("assistant", 183, 184),
    at("user", 185),
  ]
  assert.deepEqual([0, 1, 2, 3, 4].map((seen) => idleSince(messages, seen) / minute), [90, 90, 90, 1, 0])
  assert.equal(idleSince([{ type: "user", text: "x" }, at("user", 90)], 0), 0)
})

// An old-looking title that already satisfies the new contract is just a
// title: it is adopted when unmarked and refreshed by the normal rules.
test("a conforming title in the old-looking shape follows the normal rules", () => {
  const now = Date.parse("2026-12-10T02:00:00Z")
  const title = "1210｜Fix｜Stripe retries"
  assert.equal(isLegacyTitle(title), false)
  assert.equal(isPolicyTitle(title, "auto"), true)
  assert.equal(decideRefresh({ title, userTurns: 1, now, language: "auto" }).plan, "adopt")
  const mark = { title, userTurns: 1, at: now }
  assert.equal(decideRefresh({ title, mark, userTurns: 5, now, language: "auto" }).plan, "refresh")
})

test("a legacy title is renamed from scratch unless a person rewrote it", () => {
  const now = Date.parse("2026-12-10T02:00:00Z")
  const legacy = "1210｜Fix｜Stripe retries for webhooks"
  const base = { title: legacy, userTurns: 1, now, language: "auto" as const, turn: "msg_1" }
  assert.equal(decideRefresh(base).plan, "retry")
  assert.equal(decideRefresh(base).reason, "legacy title")
  assert.equal(decideRefresh({ ...base, mark: { title: legacy, userTurns: 1, at: now } }).plan, "retry")
  assert.equal(decideRefresh({ ...base, mark: { title: "Old name", userTurns: 1, at: now } }).reason, "set by hand")
  assert.equal(decideRefresh({ ...base, mark: { title: legacy, userTurns: 1, at: now, manual: true } }).reason, "set by hand")
  // A failed legacy rename retries through the same per-turn and per-budget guards.
  const failed = { title: legacy, userTurns: 1, at: now, provisional: true, attempts: 0 }
  assert.equal(decideRefresh({ ...base, mark: failed }).plan, "retry")
  assert.equal(decideRefresh({ ...base, mark: { ...failed, lastAttempt: "msg_1" } }).reason, "already attempted this turn")
  assert.equal(decideRefresh({ ...base, mark: { ...failed, attempts: retryAttempts, lastAttempt: "msg_0" } }).reason, "retry budget exhausted")
})

test("a legacy title is recognized only outside the new contract", () => {
  for (const title of ["1210｜Fix｜Stripe retries for webhooks", "1210｜Explore｜x y", "1210｜功能｜会议 总结", "1210｜Fix｜x"]) {
    assert.ok(isLegacyTitle(title), title)
  }
  for (const title of ["1210｜Fix｜Stripe retries", "1210｜Ask｜session untitled", "my own name", "1210｜Note｜x", "1210｜Fix｜"]) {
    assert.equal(isLegacyTitle(title), false, title)
  }
})

test("redate keeps the topic and only replaces a leading policy date", () => {
  const late = Date.parse("2026-09-01T17:30:00Z") // 01:30 on 09-02 in Shanghai
  assert.equal(redate("0901｜修复｜Stripe 重试", late), "0902｜修复｜Stripe 重试")
  assert.equal(redate("my own name", late), "my own name")
  assert.equal(topicOf("0902｜Fix｜Stripe retries"), "Fix｜Stripe retries")
  assert.equal(titleDay("0902｜Fix｜Stripe retries"), "0902")
  assert.equal(titleDay("0902｜Fix｜Stripe retries for webhooks"), undefined)
  assert.equal(titleDay("0902｜Fix｜09a2"), undefined)
  assert.equal(titleDay("Fix｜Stripe retries"), undefined)
  assert.equal(isPolicyTitle("0902｜修复｜Stripe 重试", "en"), false)
  assert.equal(isPolicyTitle("0902｜Fix｜错误 鉴权", "en"), false)
})

test("a stored mark is read only when it has the expected shape", () => {
  assert.deepEqual(parseMark({ title: "t", userTurns: 1, at: 2 }), { title: "t", userTurns: 1, at: 2 })
  for (const value of [undefined, null, "t", { title: "", userTurns: 1, at: 2 }, { title: "t", userTurns: "1", at: 2 }]) {
    assert.equal(parseMark(value), undefined)
  }
})

test("the refresh prompt weighs the latest messages and never offers a refusal", () => {
  const users = Array.from({ length: 10 }, (_, i) => `message ${i}`)
  const prompt = refreshPrompt("0901｜修复｜Stripe 重试", users)
  assert.match(prompt, /repeat its action, object, and state unchanged/)
  assert.match(prompt, /"修复｜Stripe 重试"/)
  assert.match(prompt, /message 0/)
  assert.match(prompt, /message 6[\s\S]*message 9/)
  assert.doesNotMatch(prompt, /message 3/)
  assert.doesNotMatch(prompt, /KEEP/)
})

test("provisional ownership takes precedence over title conformance, but never a manual rename", () => {
  const now = Date.parse("2026-11-05T02:00:00Z")
  for (const title of ["1105｜Ask｜session untitled", "1105｜not a title", "1105｜Fix｜错误 鉴权"]) {
    const mark = { title, userTurns: 1, at: now, provisional: true, attempts: 0 }
    const input = { title, mark, userTurns: 1, now, language: "en" as const, turn: "msg_1" }
    assert.equal(decideRefresh(input).plan, "retry")
    assert.equal(decideRefresh({ ...input, title: "Human title" }).plan, "skip")
    assert.equal(decideRefresh({ ...input, mark: { ...mark, manual: true } }).plan, "skip")
    assert.equal(decideRefresh({ ...input, mark: { ...mark, lastAttempt: "msg_1" } }).plan, "skip")
    const exhausted = { ...mark, attempts: retryAttempts, lastAttempt: "msg_previous" }
    assert.equal(decideRefresh({ ...input, mark: exhausted }).reason, "retry budget exhausted")
    assert.equal(decideRefresh({ ...input, mark: exhausted, userTurns: 4 }).plan, "retry")
    assert.equal(decideRefresh({ ...input, mark: exhausted, now: now + 86400000 }).plan, "retry")
  }
})

test("invalid persisted retry state is rejected at the storage boundary", () => {
  const mark = { title: "t", userTurns: 1, at: 2, provisional: true, attempts: 1, lastAttempt: "msg_1" }
  assert.deepEqual(parseMark(mark), mark)
  for (const invalid of [{ userTurns: NaN }, { at: Infinity }, { attempts: -1 }, { attempts: 0.5 }, { lastAttempt: {} }, { manual: "yes" }]) {
    assert.equal(parseMark({ ...mark, ...invalid }), undefined)
  }
})

test("context is bounded and excludes image bytes, URIs, tools, and reasoning", () => {
  const context = titleContext([
    { id: "msg_1", type: "user", text: "", files: [{ name: "capture.png", mime: "image/png", description: "Ghostty settings", data: "SECRET_IMAGE_BYTES", source: { uri: "https://secret.invalid" } }] },
    { id: "msg_2", type: "assistant", content: [{ type: "reasoning", text: "SECRET_REASONING" }, { type: "tool", text: "SECRET_TOOL" }, { type: "text", text: "Visible explanation " + "x".repeat(4000) }] },
  ] as Parameters<typeof titleContext>[0])
  assert.equal(context.users.length, 1)
  assert.match(context.users[0], /capture.png.*Ghostty settings/)
  assert.equal(context.needsContext, false)
  assert.equal(context.assistant.length, 1000)
  assert.doesNotMatch(JSON.stringify(context), /SECRET_|secret.invalid/)
  assert.equal(context.turn, "msg_1")
  assert.equal(titleContext([{ id: "msg_1", type: "user", text: "", files: [{ mime: "image/png" }] }]).needsContext, true)
  assert.equal(titleContext([{ type: "user", text: "Inspect this bug", files: [{ mime: "image/png" }] }]).needsContext, false)
  for (const text of ["Image 1", "[Image 1]", '"Image 1"', '""']) {
    assert.equal(titleContext([{ type: "user", text, files: [{ mime: "image/png" }] }]).needsContext, true)
  }
})

test("location matching is exact after native normalization and includes workspace identity", () => {
  const root = join(tmpdir(), "another-location-test")
  const location = { directory: root }
  assert.equal(sameLocation(location, { directory: join(root, ".") }), true)
  assert.equal(sameLocation(location, { directory: join(root, "child") }), false)
  assert.equal(sameLocation(location, { directory: root + "-sibling" }), false)
  assert.equal(sameLocation(location, { directory: join(root, "..", "outside") }), false)
  assert.equal(sameLocation(location, { directory: root, workspaceID: "different" }), false)
  if (process.platform === "win32") assert.equal(sameLocation(location, { directory: root.toUpperCase() }), true)
})
