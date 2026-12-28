package titler

import (
	"regexp"
	"strings"
	"time"

	"github.com/nxxxsooo/another/internal/model"
)

// RefreshTurns is how many new user turns make a title another wrote worth
// checking again on the same day. Fewer spends a title call on sessions that
// have not moved; more lets a session drift a long way under an old name.
const RefreshTurns = 3

// RefreshIdle is how long a session must sit untouched before the next user
// turn makes its title worth checking again, whatever the turn count: a person
// who comes back after a break often comes back with something else.
const RefreshIdle = time.Hour

// Mark is what another remembers about the last title it wrote for a session.
// It is the only way to tell a title another owns from one a person chose:
// both can follow the policy, and only the person's must never be replaced.
type Mark struct {
	Title     string    `json:"title"`
	UserTurns int       `json:"user_turns"`
	At        time.Time `json:"at"`
}

// Plan is what a stale-aware rename should do with one session.
type Plan string

const (
	// PlanSkip leaves the title and the mark alone.
	PlanSkip Plan = "skip"
	// PlanName asks for a first title: the session has none another owns.
	PlanName Plan = "name"
	// PlanRefresh asks again for a title another owns, allowing the model to
	// keep it when the session has not moved.
	PlanRefresh Plan = "refresh"
	// PlanAdopt records the current title as another's without a model call:
	// a policy title written before marks existed, or history that shrank.
	PlanAdopt Plan = "adopt"
)

// Freshness is the input to Decide. Activity is when the session last moved;
// its Shanghai date is the date a refreshed title carries.
type Freshness struct {
	Title     string
	Mark      *Mark
	UserTurns int
	Activity  time.Time
	// Idle is the longest silence before a user turn the mark has not seen.
	Idle     time.Duration
	Language Language
	// ReplaceNative treats a non-policy title on a session another has never
	// titled as the agent's own automatic name, which is safe to replace.
	// Callers set it only for agents that name sessions themselves; where a
	// name can only come from a person, it stays off.
	ReplaceNative bool
}

// Decision is Decide's verdict. NewDay says the title's date is behind the
// session's latest activity, so even a kept topic must be redated.
type Decision struct {
	Plan   Plan
	Reason string
	NewDay bool
}

// Decide applies the dynamic title rule. A title another owns is refreshed
// when the session moves to a later day, gains RefreshTurns user turns, or is
// picked up again after RefreshIdle; a title someone else set is never
// replaced, except an agent's own automatic name when the caller says the
// agent produces those, and a legacy title with no mark, which needs a new
// name in the compact shape.
func Decide(f Freshness) Decision {
	title := strings.TrimSpace(f.Title)
	if title == "" {
		return Decision{Plan: PlanName, Reason: "untitled"}
	}
	conforms := Conforms(f.Language, title)
	legacy := IsLegacy(title)
	switch {
	case f.Mark != nil && f.Mark.Title != title:
		// Agents name a session once, when it starts. A title that changed
		// after another wrote its own came from a person.
		return Decision{Plan: PlanSkip, Reason: "set by hand"}
	case legacy && f.Mark == nil:
		// A legacy title predates marks; before this change it was adopted as
		// another's. It carries the retired shape and a topic the model must
		// not be invited to repeat, so it is renamed from scratch.
		return Decision{Plan: PlanName, Reason: "legacy policy title"}
	case f.Mark == nil && !conforms:
		if f.ReplaceNative {
			return Decision{Plan: PlanName, Reason: "agent title"}
		}
		return Decision{Plan: PlanSkip, Reason: "set by hand"}
	case !conforms:
		// another wrote it, but it no longer passes the policy — a legacy
		// title it owns, or a language setting that changed since.
		return Decision{Plan: PlanName, Reason: "not a policy title"}
	}
	if day := MMDD(f.Activity); day != "" && day != TitleDay(title) {
		return Decision{Plan: PlanRefresh, Reason: "new day", NewDay: true}
	}
	if f.Mark == nil {
		return Decision{Plan: PlanAdopt, Reason: "first seen"}
	}
	switch moved := f.UserTurns - f.Mark.UserTurns; {
	case moved >= RefreshTurns:
		return Decision{Plan: PlanRefresh, Reason: "topic may have moved"}
	case moved < 0:
		// Compaction or a rewritten history: count from what is there now.
		return Decision{Plan: PlanAdopt, Reason: "history shrank"}
	case f.Idle >= RefreshIdle:
		return Decision{Plan: PlanRefresh, Reason: "resumed after a break"}
	}
	return Decision{Plan: PlanSkip, Reason: "fresh"}
}

// legacyTitle matches the retired title shape: a leading date, one of the eight
// old type words, then a topic. Old and new titles share the leading date, so a
// match alone is not enough — the title also has to fail the new contract.
var legacyTitle = regexp.MustCompile(`^[0-9]{4}｜(?:Feature|Design|Fix|Optimize|Release|Explore|Docs|Research|功能|设计|修复|优化|发布|探索|文档|研究)｜\S`)

// IsLegacy reports whether a title has the retired shape. Old and new titles
// both lead with the date, and four old type words are also actions, so a title
// that satisfies the new contract is simply conforming, not legacy.
func IsLegacy(title string) bool {
	title = strings.TrimSpace(title)
	return legacyTitle.MatchString(title) && !Conforms(LangAuto, title)
}

// TitleDay is the MMDD a compact title carries first, or "" for anything else.
func TitleDay(title string) string {
	title = strings.TrimSpace(title)
	if !titleShape.MatchString(title) {
		return ""
	}
	return title[:4]
}

// Redate puts day on a policy title, keeping its action and topic. The model is
// told the date, but nothing it returns is trusted to carry it.
func Redate(title string, day time.Time) string {
	title = strings.TrimSpace(title)
	date := MMDD(day)
	existing := TitleDay(title)
	if date == "" || existing == "" {
		return title
	}
	return date + strings.TrimPrefix(title, existing)
}

// Topic is a policy title without its date: the part a refresh may change.
func Topic(title string) string {
	title = strings.TrimSpace(title)
	day := TitleDay(title)
	if day == "" {
		return title
	}
	return strings.TrimPrefix(title, day+Separator)
}

// UserTurns counts what a person said, the unit the drift rule is measured in.
func UserTurns(messages []model.Message) int {
	n := 0
	for _, m := range messages {
		if m.Role == model.RoleUser && strings.TrimSpace(m.PlainText()) != "" {
			n++
		}
	}
	return n
}

// IdleSince is the longest silence before any user turn after the mark's. It is
// measured between messages, not from when the title was written, so a long
// unbroken conversation never counts as a break. Looking at every unseen turn
// covers agents whose hook runs only when the session exits.
func IdleSince(messages []model.Message, mark *Mark) time.Duration {
	if mark == nil {
		return 0
	}
	var last time.Time
	var longest time.Duration
	turns := 0
	for _, m := range messages {
		if m.Role == model.RoleSystem {
			continue
		}
		if m.Role == model.RoleUser && strings.TrimSpace(m.PlainText()) != "" {
			turns++
			if turns > mark.UserTurns && last.Unix() > 0 && m.Timestamp.Unix() > 0 {
				longest = max(longest, m.Timestamp.Sub(last))
			}
		}
		if m.Timestamp.After(last) {
			last = m.Timestamp
		}
	}
	return longest
}
