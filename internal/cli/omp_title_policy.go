package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/migrate"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/providers/omp"
	"github.com/nxxxsooo/another/internal/titlemark"
	"github.com/nxxxsooo/another/internal/titler"
	"github.com/spf13/cobra"
)

type ompSuggestResult struct {
	Action string `json:"action"`
	Title  string `json:"title,omitempty"`
	Turns  int    `json:"turns,omitempty"`
}

func (a *App) ompTitleHookCmd() *cobra.Command {
	var suggest, mark bool
	var sessionFile, title string
	var turns int
	cmd := &cobra.Command{
		Use:   "omp <session-id>",
		Short: "Suggest or record live-safe title updates for an OMP session",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if suggest == mark {
				return fmt.Errorf("pass exactly one of --suggest or --mark")
			}
			id := strings.TrimSpace(args[0])
			if id == "" {
				return fmt.Errorf("omp: session id must not be empty")
			}
			if mark {
				return a.runOMPMark(cmd.Context(), id, title, turns)
			}
			return a.runOMPSuggest(cmd.Context(), cmd.OutOrStdout(), id, sessionFile)
		},
	}
	cmd.Flags().BoolVar(&suggest, "suggest", false, "evaluate title policy and output JSON decision")
	cmd.Flags().BoolVar(&mark, "mark", false, "record titlemark ownership and refresh the OMP index")
	cmd.Flags().StringVar(&sessionFile, "session-file", "", "path to the OMP session JSONL file")
	cmd.Flags().StringVar(&title, "title", "", "title applied by OMP (with --mark)")
	cmd.Flags().IntVar(&turns, "turns", 0, "user turn count (with --mark)")
	return cmd
}

func (a *App) ompProvider() provider.Provider {
	if a.Registry != nil {
		if p, err := a.Registry.Get(omp.ProviderID); err == nil {
			return p
		}
	}
	return omp.New()
}

func (a *App) resolveOMPSession(ctx context.Context, id, sessionFile string) (*model.Conversation, string, error) {
	p := a.ompProvider()
	if sessionFile != "" {
		conv, err := p.Load(ctx, provider.SessionRef{
			ID:          id,
			Provider:    omp.ProviderID,
			StoragePath: sessionFile,
		})
		if err != nil {
			return nil, "", err
		}
		return conv, conv.StoragePath, nil
	}
	if conv, err := p.Load(ctx, provider.SessionRef{ID: id, Provider: omp.ProviderID}); err == nil {
		return conv, conv.StoragePath, nil
	}
	if a.Index != nil && a.Registry != nil {
		if err := a.ensureIndex(ctx, omp.ProviderID, true); err != nil {
			return nil, "", err
		}
		sm, regP, err := migrate.ResolveSession(ctx, a.Registry, a.Index, id, omp.ProviderID)
		if err != nil {
			return nil, "", err
		}
		conv, err := regP.Load(ctx, provider.SessionRef{
			ID:          sm.ID,
			Provider:    sm.Provider,
			StoragePath: sm.StoragePath,
			ProjectPath: sm.ProjectPath,
		})
		if err != nil {
			return nil, "", err
		}
		return conv, sm.StoragePath, nil
	}
	return nil, "", provider.ErrNotFound
}

func (a *App) runOMPSuggest(ctx context.Context, out io.Writer, id, sessionFile string) error {
	cfg, err := titleConfig()
	if err != nil {
		return err
	}
	conv, storagePath, err := a.resolveOMPSession(ctx, id, sessionFile)
	if err != nil {
		return err
	}
	if storagePath == "" {
		storagePath = sessionFile
	}
	nativeTitle, source, err := omp.TitleInfo(ctx, storagePath)
	if err != nil {
		return err
	}
	current := strings.TrimSpace(nativeTitle)
	sessionID := conv.ID
	if sessionID == "" {
		sessionID = id
	}
	activity := conv.UpdatedAt
	if activity.Unix() <= 0 {
		activity = conv.CreatedAt
	}
	if activity.Unix() <= 0 {
		return fmt.Errorf("session has no authoritative title date")
	}
	turns := titler.UserTurns(conv.Messages)
	mark := titlemark.Open().Load(omp.ProviderID, sessionID)
	decision := titler.Decide(titler.Freshness{
		Title:         current,
		Mark:          mark,
		UserTurns:     turns,
		Activity:      activity,
		Idle:          titler.IdleSince(conv.Messages, mark),
		Language:      cfg.Language,
		ReplaceNative: source != "user",
	})

	switch decision.Plan {
	case titler.PlanSkip:
		return writeOMPSuggestJSON(out, ompSuggestResult{Action: "skip"})
	case titler.PlanAdopt:
		return writeOMPSuggestJSON(out, ompSuggestResult{Action: "adopt", Title: current, Turns: turns})
	}

	refreshing := decision.Plan == titler.PlanRefresh
	suggestion, err := suggestRetrying(ctx, cfg, titler.Request{
		Title:       current,
		ProjectPath: conv.ProjectPath,
		CreatedAt:   conv.CreatedAt,
		Date:        activity,
		Messages:    conv.Messages,
		Refresh:     refreshing,
	})
	if err != nil {
		return err
	}
	nextTitle := titler.Redate(suggestion, activity)
	switch {
	case nextTitle == "" && !refreshing:
		return writeOMPSuggestJSON(out, ompSuggestResult{Action: "skip"})
	case refreshing && (nextTitle == "" || titler.Topic(nextTitle) == titler.Topic(current)):
		nextTitle = titler.Redate(current, activity)
	}
	if nextTitle == "" {
		return writeOMPSuggestJSON(out, ompSuggestResult{Action: "skip"})
	}
	if nextTitle == current {
		if refreshing {
			return writeOMPSuggestJSON(out, ompSuggestResult{Action: "adopt", Title: current, Turns: turns})
		}
		return writeOMPSuggestJSON(out, ompSuggestResult{Action: "skip"})
	}
	return writeOMPSuggestJSON(out, ompSuggestResult{Action: "rename", Title: nextTitle, Turns: turns})
}

func writeOMPSuggestJSON(w io.Writer, res ompSuggestResult) error {
	data, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}

func (a *App) runOMPMark(ctx context.Context, id, title string, turns int) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Errorf("omp: --title is required with --mark")
	}
	if err := titlemark.Open().Save(omp.ProviderID, id, titler.Mark{
		Title:     title,
		UserTurns: turns,
		At:        time.Now(),
	}); err != nil {
		return err
	}
	if a.Index != nil && a.Registry != nil {
		if _, err := index.UpdateIncremental(ctx, a.Registry, a.Index, omp.ProviderID); err != nil {
			return err
		}
	}
	return nil
}
