package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/nxxxsooo/another/internal/index"
	"github.com/nxxxsooo/another/internal/journal"
	"github.com/nxxxsooo/another/internal/migrate"
	"github.com/nxxxsooo/another/internal/model"
	"github.com/nxxxsooo/another/internal/provider"
	"github.com/nxxxsooo/another/internal/registry"
	"github.com/nxxxsooo/another/internal/sessiondelete"
	"github.com/nxxxsooo/another/internal/util"
	"github.com/spf13/cobra"
)

const (
	deleteStatusDeleted     = "deleted"
	deleteStatusWouldDelete = "would-delete"
	deleteStatusRefused     = "refused"
	deleteStatusNotFound    = "not-found"
	deleteStatusFailed      = "failed"
)

type deleteResult struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Error    string `json:"error,omitempty"`
	Warning  string `json:"warning,omitempty"`
}

func (r *deleteResult) fail(err error) {
	switch {
	case errors.Is(err, provider.ErrNotFound):
		r.Status = deleteStatusNotFound
	case errors.Is(err, sessiondelete.ErrUnsupported), errors.Is(err, sessiondelete.ErrRunning),
		errors.Is(err, provider.ErrRefused):
		r.Status = deleteStatusRefused
	default:
		r.Status = deleteStatusFailed
	}
	r.Error = err.Error()
}

type deleteTarget struct {
	result  deleteResult
	session *model.Summary
	agent   provider.Provider
}

func (a *App) deleteCmd() *cobra.Command {
	var from string
	var dryRun, yes, asJSON, refresh bool
	cmd := &cobra.Command{
		Use:   "delete <session-id>...",
		Short: "Delete sessions from their agent's own store",
		Long: "Delete sessions through the agent's native delete — the same operation d\n" +
			"performs in the TUI, recorded in the same action history. An agent with no\n" +
			"native delete is refused, and so is the session this process is running in.\n" +
			"Without a confirmation prompt (--yes, --json, or no terminal) it needs\n" +
			"--provider and full session ids.\n\n" +
			"One failure does not stop the rest; the exit status is non-zero if any\n" +
			"session was not deleted.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			interactive := !asJSON && stdinIsTerminal()
			if !dryRun && !yes && !interactive {
				return fmt.Errorf("pass --yes to delete non-interactively")
			}
			// Nobody reads the resolved list here, so the id given has to say
			// exactly what goes: a short id that is ambiguous across agents can
			// look unique in a stale index.
			unattended := yes || !interactive
			if unattended && from == "" {
				return fmt.Errorf("pass --provider to delete non-interactively")
			}
			if err := a.ensureIndex(ctx, from, refresh); err != nil {
				return err
			}

			// Every id is resolved before anything is deleted, so what is
			// confirmed is what goes, and a delete cannot change what a later
			// short id matches.
			var targets []*deleteTarget
			seen := map[string]bool{}
			eligible := 0
			for _, id := range args {
				t := &deleteTarget{result: deleteResult{ID: id, Provider: registry.NormalizeID(from)}}
				sm, p, err := migrate.ResolveSession(ctx, a.Registry, a.Index, id, from)
				if err != nil {
					t.result.fail(err)
					targets = append(targets, t)
					continue
				}
				if unattended && sm.ID != id {
					t.result.fail(provider.Refuse(fmt.Errorf("%q is not a full session id; non-interactive delete needs the whole id", id)))
					targets = append(targets, t)
					continue
				}
				key := sm.Provider + "\x00" + sm.ID
				if seen[key] {
					continue
				}
				seen[key] = true
				t.result = deleteResult{ID: sm.ID, Provider: sm.Provider, Title: sm.Title}
				if err := sessiondelete.Check(ctx, a.Index, p, *sm); err != nil {
					t.result.fail(err)
				} else {
					t.session, t.agent = sm, p
					eligible++
				}
				targets = append(targets, t)
			}

			if !dryRun && !yes && eligible > 0 {
				for _, t := range targets {
					if t.session != nil {
						fmt.Fprintf(os.Stderr, "%s  %s  %s\n", t.result.ID, t.result.Provider, t.result.Title)
					}
				}
				fmt.Fprintf(os.Stderr, "Delete %d session(s)? [y/N] ", eligible)
				if !readYes() {
					fmt.Println("cancelled")
					return nil
				}
			}

			// History is best-effort, as in the TUI.
			st, err := journal.Open()
			if err != nil {
				st = nil
			}
			touched := map[string]bool{}
			for _, t := range targets {
				switch {
				case t.session == nil:
				case dryRun:
					t.result.Status = deleteStatusWouldDelete
				default:
					res, err := sessiondelete.Delete(ctx, st, a.Index, t.agent, *t.session, false)
					if err != nil {
						t.result.fail(err)
						continue
					}
					t.result.Warning = res.Warning
					t.result.Status = deleteStatusDeleted
					touched[t.session.Provider] = true
				}
			}
			for providerID := range touched {
				if _, err := index.UpdateIncremental(ctx, a.Registry, a.Index, providerID); err != nil {
					fmt.Fprintf(os.Stderr, "⚠️  Warning: deleted, but index refresh failed: %s\n", err)
				}
			}

			results := make([]deleteResult, 0, len(targets))
			failed := 0
			for _, t := range targets {
				results = append(results, t.result)
				if s := t.result.Status; s != deleteStatusDeleted && s != deleteStatusWouldDelete {
					failed++
				}
			}
			if err := printDeleteResults(results, asJSON); err != nil {
				return err
			}
			if failed > 0 {
				return fmt.Errorf("%d of %d sessions could not be deleted", failed, len(results))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "provider", "", "source provider")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "resolve and check without deleting")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip confirmation")
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "refresh index before delete")
	return cmd
}

func printDeleteResults(results []deleteResult, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(results)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "STATUS\tID\tPROVIDER\tTITLE")
	for _, r := range results {
		detail := util.TruncateRunes(r.Title, 50)
		if note := r.Error + r.Warning; note != "" {
			detail = strings.TrimSpace(detail + " — " + note)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.Status, r.ID, r.Provider, detail)
	}
	return w.Flush()
}
