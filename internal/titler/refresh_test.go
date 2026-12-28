package titler_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/titler"
)

// shanghaiDay is 10:00 in Shanghai on the given September day.
func shanghaiDay(day int) time.Time {
	return time.Date(2026, 9, day, 2, 0, 0, 0, time.UTC)
}

func TestDecideRefreshesOnlyTitlesAnotherOwns(t *testing.T) {
	owned := "0901｜修复｜Stripe 重试"
	mark := &titler.Mark{Title: owned, UserTurns: 2}
	cases := []struct {
		name   string
		in     titler.Freshness
		plan   titler.Plan
		newDay bool
	}{
		{"untitled is named", titler.Freshness{Activity: shanghaiDay(1)}, titler.PlanName, false},
		{"same day, no new turns", titler.Freshness{Title: owned, Mark: mark, UserTurns: 2, Activity: shanghaiDay(1)}, titler.PlanSkip, false},
		{"two more turns is not yet drift", titler.Freshness{Title: owned, Mark: mark, UserTurns: 4, Activity: shanghaiDay(1)}, titler.PlanSkip, false},
		{"three more turns is checked", titler.Freshness{Title: owned, Mark: mark, UserTurns: 5, Activity: shanghaiDay(1)}, titler.PlanRefresh, false},
		{"one turn after an hour away is checked", titler.Freshness{Title: owned, Mark: mark, UserTurns: 3, Activity: shanghaiDay(1), Idle: time.Hour}, titler.PlanRefresh, false},
		{"a shorter break is not", titler.Freshness{Title: owned, Mark: mark, UserTurns: 3, Activity: shanghaiDay(1), Idle: 59 * time.Minute}, titler.PlanSkip, false},
		{"a rename by hand survives a break", titler.Freshness{Title: "my own name", Mark: mark, UserTurns: 3, Activity: shanghaiDay(1), Idle: 5 * time.Hour}, titler.PlanSkip, false},
		{"a later day is checked and redated", titler.Freshness{Title: owned, Mark: mark, UserTurns: 3, Activity: shanghaiDay(2)}, titler.PlanRefresh, true},
		{"shrunk history is recounted", titler.Freshness{Title: owned, Mark: mark, UserTurns: 1, Activity: shanghaiDay(1)}, titler.PlanAdopt, false},
		{"a policy title from before marks is adopted", titler.Freshness{Title: owned, UserTurns: 9, Activity: shanghaiDay(1)}, titler.PlanAdopt, false},
		{"a policy title from before marks still follows a new day", titler.Freshness{Title: owned, UserTurns: 9, Activity: shanghaiDay(3)}, titler.PlanRefresh, true},
		// The person's title follows the policy too: only the mark tells it apart.
		{"a policy-shaped rename by hand is kept", titler.Freshness{Title: "0901｜设计｜我自己 起的", Mark: mark, UserTurns: 20, Activity: shanghaiDay(5)}, titler.PlanSkip, false},
		{"a free-form rename by hand is kept", titler.Freshness{Title: "my own name", Mark: mark, UserTurns: 20, Activity: shanghaiDay(5), ReplaceNative: true}, titler.PlanSkip, false},
		{"an untouched agent title is kept by default", titler.Freshness{Title: "Fix stripe retries", Activity: shanghaiDay(1)}, titler.PlanSkip, false},
		// An old-looking title that satisfies the new contract is simply a
		// conforming title: no mark means adopt, not rename, when it is current.
		{"an unmarked old-looking title on the activity day is adopted", titler.Freshness{Title: "0901｜Fix｜Stripe retries", UserTurns: 4, Activity: shanghaiDay(1)}, titler.PlanAdopt, false},
		{"an untouched agent title is replaced when the agent names itself", titler.Freshness{Title: "Fix stripe retries", Activity: shanghaiDay(1), ReplaceNative: true}, titler.PlanName, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := titler.Decide(tc.in)
			if got.Plan != tc.plan || got.NewDay != tc.newDay {
				t.Fatalf("Decide = %+v, want plan %s newDay %v", got, tc.plan, tc.newDay)
			}
		})
	}
}

// A legacy title carries the retired shape and a topic the model must not be
// invited to repeat. It is renamed from scratch — never refreshed — so the
// name-from-scratch prompt is the one that runs.
func TestDecideRenamesLegacyTitles(t *testing.T) {
	const legacy = "0901｜Fix｜Stripe retries for webhooks"
	matching := &titler.Mark{Title: legacy, UserTurns: 2}
	different := &titler.Mark{Title: "0901｜Fix｜Something else", UserTurns: 2}
	cases := []struct {
		name   string
		in     titler.Freshness
		plan   titler.Plan
		reason string
	}{
		{"no mark is renamed from scratch", titler.Freshness{Title: legacy, Activity: shanghaiDay(1)}, titler.PlanName, "legacy policy title"},
		{"its own mark still needs the new shape", titler.Freshness{Title: legacy, Mark: matching, UserTurns: 2, Activity: shanghaiDay(1)}, titler.PlanName, "not a policy title"},
		{"a mark that no longer matches is a hand rename", titler.Freshness{Title: legacy, Mark: different, UserTurns: 9, Activity: shanghaiDay(5)}, titler.PlanSkip, "set by hand"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := titler.Decide(tc.in)
			if got.Plan != tc.plan || got.Reason != tc.reason {
				t.Fatalf("Decide = %+v, want plan %s reason %q", got, tc.plan, tc.reason)
			}
			if got.Plan == titler.PlanRefresh {
				t.Fatal("a legacy title was refreshed instead of renamed from scratch")
			}
		})
	}
	if titler.Conforms(titler.LangAuto, legacy) {
		t.Fatal("a legacy title conformed to the compact contract")
	}
}

func TestIsLegacy(t *testing.T) {
	legacy := []string{
		// Too many topic words for the new contract, under an old type word
		// that is also an action.
		"1210｜Fix｜Stripe retries for webhooks",
		// A retired type word under a two-word topic.
		"1210｜Explore｜x y",
		"1210｜功能｜会议 总结",
		"1210｜Optimize｜billing key",
		"  0901｜Research｜topic  ",
	}
	for _, title := range legacy {
		if !titler.IsLegacy(title) {
			t.Errorf("IsLegacy(%q) = false, want true", title)
		}
	}
	current := []string{
		"",
		// Old and new titles share the leading date: this one is conforming.
		"1210｜Fix｜Stripe retries",
		"1210｜修复｜Stripe 重试",
		"my own name",
		// The old shape needs a topic after its second separator.
		"0901｜Fix｜",
	}
	for _, title := range current {
		if titler.IsLegacy(title) {
			t.Errorf("IsLegacy(%q) = true, want false", title)
		}
	}
}

// The withdrawn draft put the date at the end. Nothing recognizes that form:
// it does not conform, it has no title day, and redating leaves it alone.
func TestTailDatedTitleIsNotRecognized(t *testing.T) {
	const tail = "Fix｜Go2 403｜1210"
	late := time.Date(2026, 9, 1, 17, 30, 0, 0, time.UTC)
	if titler.Conforms(titler.LangAuto, tail) {
		t.Fatal("a tail-dated title conformed to the contract")
	}
	if titler.IsLegacy(tail) {
		t.Fatal("a tail-dated title was read as a legacy title")
	}
	if got := titler.TitleDay(tail); got != "" {
		t.Fatalf("TitleDay(%q) = %q, want no title day", tail, got)
	}
	if got := titler.Topic(tail); got != tail {
		t.Fatalf("Topic(%q) = %q", tail, got)
	}
	if got := titler.Redate(tail, late); got != tail {
		t.Fatalf("Redate(%q) = %q", tail, got)
	}
	// Clean scans for the contract, so this line is not a suggestion either.
	if got := titler.Clean("修复｜清理 缓存｜0903", titler.LangChinese); got != "" {
		t.Fatalf("Clean accepted a tail-dated title: %q", got)
	}
}

// The date belongs to another, never to the model: a refreshed title carries
// the Shanghai date of the latest activity whatever the answer said.
func TestRedateKeepsTheTopicAndMovesTheDate(t *testing.T) {
	late := time.Date(2026, 9, 1, 17, 30, 0, 0, time.UTC) // 01:30 on 09-02 in Shanghai
	if got := titler.Redate("0901｜修复｜Stripe 重试", late); got != "0902｜修复｜Stripe 重试" {
		t.Fatalf("Redate = %q", got)
	}
	if got := titler.Redate("my own name", late); got != "my own name" {
		t.Fatalf("Redate touched a non-policy title: %q", got)
	}
	// A legacy title is not the new shape, so it has no title day and is not
	// redated until it is renamed.
	if got := titler.Redate("0901｜Fix｜Stripe retries for webhooks", late); got != "0901｜Fix｜Stripe retries for webhooks" {
		t.Fatalf("Redate touched a legacy title: %q", got)
	}
	if got := titler.Topic("0902｜Fix｜Stripe retries"); got != "Fix｜Stripe retries" {
		t.Fatalf("Topic = %q", got)
	}
	if got := titler.Topic("0902｜Fix｜Stripe retries for webhooks"); got != "0902｜Fix｜Stripe retries for webhooks" {
		t.Fatalf("Topic dropped the date from a legacy title: %q", got)
	}
	if got := titler.TitleDay("0902｜Fix｜Stripe retries"); got != "0902" {
		t.Fatalf("TitleDay = %q", got)
	}
	if got := titler.TitleDay("09a1｜Fix｜Stripe retries"); got != "" {
		t.Fatalf("TitleDay accepted a non-date: %q", got)
	}
	// A title without the new shape has no title day, whatever its date.
	if got := titler.TitleDay("0902｜Fix｜Stripe retries for webhooks"); got != "" {
		t.Fatalf("TitleDay read a legacy title: %q", got)
	}
}

func TestUserTurnsCountsOnlyWhatAPersonSaid(t *testing.T) {
	msgs := []model.Message{
		{Role: model.RoleUser, Content: "one"},
		{Role: model.RoleAssistant, Content: "reply"},
		{Role: model.RoleTool, Content: "output"},
		{Role: model.RoleUser, Content: "  "},
		{Role: model.RoleUser, Content: "two"},
	}
	if got := titler.UserTurns(msgs); got != 2 {
		t.Fatalf("UserTurns = %d, want 2", got)
	}
}

// A refresh asks about the session as it is now: the ending dominates, the
// date is the activity date, and repeating the current title is how the
// model keeps it.
func TestRefreshPromptWeightsTheEnding(t *testing.T) {
	var msgs []model.Message
	for i := 1; i <= 12; i++ {
		msgs = append(msgs, model.Message{Role: model.RoleUser, Content: "turn " + string(rune('A'+i))})
	}
	prompt := titler.BuildPrompt(titler.Request{
		Title: "0901｜修复｜Stripe 重试", CreatedAt: shanghaiDay(1), Date: shanghaiDay(2),
		Messages: msgs, Refresh: true,
	}, titler.LangChinese)
	for _, want := range []string{
		"MMDD is fixed to 0902",
		"repeat its action, object, and state unchanged",
		"Current title: 0901｜修复｜Stripe 重试",
		"turn B", "turn C", // the opening keeps its intent
		"turn H", "turn M", // the last six carry the rest
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("refresh prompt lacks %q", want)
		}
	}
	if strings.Contains(prompt, "turn D") {
		t.Error("refresh prompt kept the middle of the session over its ending")
	}

	first := titler.BuildPrompt(titler.Request{CreatedAt: shanghaiDay(1), Messages: msgs}, titler.LangChinese)
	if strings.Contains(first, "unchanged") || !strings.Contains(first, "MMDD is fixed to 0901") {
		t.Error("a first title must keep the creation date and the naming prompt")
	}
}

func TestIdleSinceMeasuresBreaksBeforeUnseenTurns(t *testing.T) {
	start := shanghaiDay(1)
	msg := func(role model.Role, minute int) model.Message {
		return model.Message{Role: role, Content: "x", Timestamp: start.Add(time.Duration(minute) * time.Minute)}
	}
	messages := []model.Message{
		msg(model.RoleUser, 0), msg(model.RoleAssistant, 50), // a long reply is activity
		msg(model.RoleUser, 100), msg(model.RoleAssistant, 101),
		msg(model.RoleSystem, 190), // injected context does not end the break
		msg(model.RoleUser, 191), msg(model.RoleAssistant, 192),
		msg(model.RoleUser, 193),
	}
	for _, tc := range []struct {
		seen int
		want time.Duration
	}{{0, 90 * time.Minute}, {1, 90 * time.Minute}, {2, 90 * time.Minute}, {3, time.Minute}, {4, 0}} {
		if got := titler.IdleSince(messages, &titler.Mark{UserTurns: tc.seen}); got != tc.want {
			t.Errorf("IdleSince after %d turns = %v, want %v", tc.seen, got, tc.want)
		}
	}
	if got := titler.IdleSince(messages, nil); got != 0 {
		t.Errorf("IdleSince without a mark = %v, want 0", got)
	}
	undated := []model.Message{{Role: model.RoleUser, Content: "x"}, msg(model.RoleUser, 0)}
	if got := titler.IdleSince(undated, &titler.Mark{}); got != 0 {
		t.Errorf("IdleSince with an undated message = %v, want 0", got)
	}
}
