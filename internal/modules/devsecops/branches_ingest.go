package devsecops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/sqlval"
)

// Rami e pull request: una riga per ramo. La dice la pipeline (evento branches) o la legge un
// connettore; chi manda solo controlli e analisi di un ramo lo vede comparire lo stesso (source seen).
// L'ordine degli eventi non conta: vale la data dell'ultima attività.

var _ contract.BranchIngestor = (*Service)(nil)

const maxPushBranches = 2000

// Origini di una riga. Un elenco completo chiude solo le righe della sua stessa origine.
const (
	branchEvent     = "event"
	branchConnector = "connector"
	branchSeen      = "seen"
)

var branchStates = []string{"open", "draft", "merged", "closed", "deleted"}

// versionTagRe riconosce i riferimenti che sono versioni, non rami (v1.2.3, 2026.11).
var versionTagRe = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+)+`)

// cleanRef toglie il prefisso di git. Vuoto se non è un ramo (un tag, il riferimento di una pull request).
func cleanRef(ref string) string {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "refs/heads/")
	if strings.HasPrefix(ref, "refs/") || versionTagRe.MatchString(ref) || strings.ContainsAny(ref, " \t\n") {
		return ""
	}
	return clip(ref, 200)
}

// PushBranches salva i rami mandati da una pipeline.
func (s *Service) PushBranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.BranchSet) (*Receipt, error) {
	if len(in.Items) == 0 && !in.Complete {
		return nil, engine.Required("items", "serve almeno un ramo (o complete, se non ce ne sono)")
	}
	return s.ingestBranches(ctx, tx, actor, in, branchEvent)
}

// IngestBranches salva i rami letti da un connettore.
func (s *Service) IngestBranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.BranchSet) error {
	_, err := s.ingestBranches(ctx, tx, actor, in, branchConnector)
	return err
}

func (s *Service) ingestBranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.BranchSet, source string) (*Receipt, error) {
	if len(in.Items) > maxPushBranches {
		return nil, engine.InvalidValue("items", "al massimo %d rami per invio", maxPushBranches)
	}
	for i := range in.Items {
		b := &in.Items[i]
		raw := b.Ref
		if b.Ref = clip(strings.TrimPrefix(strings.TrimSpace(b.Ref), "refs/heads/"), 200); b.Ref == "" {
			return nil, engine.InvalidValue("items", "ramo %d: serve ref", i+1)
		}
		b.Target = clip(strings.TrimPrefix(strings.TrimSpace(b.Target), "refs/heads/"), 200)
		b.Kind = strings.ToLower(strings.TrimSpace(b.Kind))
		switch b.Kind {
		case "branch", "pull_request":
		case "":
			b.Kind = "branch"
			if b.Number > 0 {
				b.Kind = "pull_request"
			}
		case "merge_request":
			b.Kind = "pull_request"
		default:
			return nil, engine.InvalidValue("items", "ramo %s: kind non ammesso (branch, pull_request)", raw)
		}
		if b.State = strings.ToLower(strings.TrimSpace(b.State)); b.State == "" {
			b.State = "open"
		}
		if !slices.Contains(branchStates, b.State) {
			return nil, engine.InvalidValue("items", "ramo %s: state non ammesso (%s)", raw, strings.Join(branchStates, ", "))
		}
		switch b.Origin = strings.ToLower(strings.TrimSpace(b.Origin)); b.Origin {
		case "person", "bot":
		case "":
			b.Origin = "person"
		default:
			return nil, engine.InvalidValue("items", "ramo %s: origin non ammesso (person, bot)", raw)
		}
		if b.At.IsZero() {
			b.At = s.now()
		}
		if b.Number < 0 || (b.Ahead != nil && *b.Ahead < 0) || (b.Behind != nil && *b.Behind < 0) {
			return nil, engine.InvalidValue("items", "ramo %s: number, ahead e behind non sono negativi", raw)
		}
	}
	ref, err := s.ensureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	if err := lock(ctx, tx, "dso/branches/"+ref.ID); err != nil {
		return nil, err
	}
	changed := 0
	refs := make([]string, 0, len(in.Items))
	for _, b := range in.Items {
		refs = append(refs, b.Ref)
		// Un evento più vecchio di ciò che Regia sa già non lo riscrive; una riga dedotta cede sempre.
		tag, err := tx.Exec(ctx, `insert into branches (tenant_id, service_id, ref, kind, number, title, target, state, origin, commit, ahead, behind,
				is_default, environment, url, opened_at, last_at, source)
			values (app_tenant(), $1, $2, $3, nullif($4, 0), $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
			on conflict (tenant_id, service_id, ref) do update set kind = excluded.kind, number = excluded.number, title = excluded.title, target = excluded.target,
				state = excluded.state, origin = excluded.origin, commit = coalesce(nullif(excluded.commit, ''), branches.commit), ahead = excluded.ahead, behind = excluded.behind,
				is_default = excluded.is_default or (branches.is_default and excluded.source <> 'connector'),
				environment = coalesce(nullif(excluded.environment, ''), branches.environment), url = coalesce(excluded.url, branches.url),
				opened_at = coalesce(excluded.opened_at, branches.opened_at), last_at = greatest(excluded.last_at, branches.last_at), source = excluded.source, received_at = now()
			where branches.source = 'seen' or (excluded.last_at >= branches.last_at and (branches.source <> 'event' or excluded.source = 'event'))`,
			ref.ID, b.Ref, b.Kind, b.Number, clip(b.Title, 300), b.Target, b.State, b.Origin, clip(b.Commit, 80), b.Ahead, b.Behind, b.Default,
			normEnv(b.Environment), sqlval.NullableTrim(cleanURL(b.URL)), b.OpenedAt, b.At.UTC(), source)
		if err != nil {
			return nil, err
		}
		changed += int(tag.RowsAffected())
	}
	closed := 0
	if in.Complete {
		tag, err := tx.Exec(ctx, `update branches set state = 'closed', received_at = now()
			where service_id = $1 and source = $2 and state in ('open', 'draft') and ref <> all($3::text[])`, ref.ID, source, refs)
		if err != nil {
			return nil, err
		}
		closed = int(tag.RowsAffected())
	}
	return &Receipt{Kind: "branches", ID: ref.ID, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Created: changed > 0, Changed: changed+closed > 0,
		Summary: fmt.Sprintf("%s: %d rami aggiornati, %d chiusi", ref.Name, changed, closed)}, nil
}

// seeBranch prende nota di un ramo nominato da un controllo o da un'analisi. Se Regia lo conosce già
// aggiorna solo l'ultima attività e il commit: non riapre un ramo chiuso da un evento.
func seeBranch(ctx context.Context, tx pgx.Tx, serviceID, branch, target, commit string, pr int, at time.Time) error {
	ref := cleanRef(branch)
	if ref == "" {
		return nil
	}
	kind := "branch"
	if pr > 0 {
		kind = "pull_request"
	}
	_, err := tx.Exec(ctx, `insert into branches (tenant_id, service_id, ref, kind, number, target, commit, last_at, source)
		values (app_tenant(), $1, $2, $3, nullif($4, 0), $5, $6, $7, 'seen')
		on conflict (tenant_id, service_id, ref) do update set last_at = greatest(branches.last_at, excluded.last_at),
			commit = case when excluded.last_at >= branches.last_at and excluded.commit <> '' then excluded.commit else branches.commit end,
			target = case when branches.target = '' then excluded.target else branches.target end,
			number = coalesce(branches.number, excluded.number), kind = case when branches.source = 'seen' and excluded.kind = 'pull_request' then excluded.kind else branches.kind end`,
		serviceID, ref, kind, max(pr, 0), cleanRef(target), clip(commit, 80), at.UTC())
	return err
}

// ---------------------------------------------------------------------------
// Pipeline in corso

// ingestActiveRun salva una pipeline che non ha ancora un esito. Se l'esito è già arrivato non fa niente.
func (s *Service) ingestActiveRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, c contract.CheckRun, status string) (*Receipt, error) {
	commit := clip(c.Commit, 80)
	for i := range c.Checks { // in corso: la fase che gira adesso non è un esito del contratto
		if o := strings.ToLower(strings.TrimSpace(c.Checks[i].Outcome)); o == "running" || o == "in_progress" || o == "queued" || o == "" {
			c.Checks[i].Outcome = "not_run"
			if o == "running" || o == "in_progress" {
				c.Checks[i].Summary = activeCheck
			}
		}
	}
	checks, err := normChecks(c.Checks)
	if err != nil {
		return nil, err
	}
	for i := range checks {
		if checks[i].Summary == activeCheck {
			checks[i].Outcome, checks[i].Summary = "running", ""
		}
	}
	ref, err := s.ensureService(ctx, tx, actor, c.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	at := c.At
	if at.IsZero() {
		at = s.now()
	}
	rc := &Receipt{Kind: "check_run", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Summary: fmt.Sprintf("%s: pipeline in corso", short(commit))}
	runID := clip(c.RunID, 120)
	var done bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from check_runs where service_id = $1 and commit = $2 and run_id = $3)", ref.ID, commit, runID).Scan(&done); err != nil {
		return nil, err
	}
	if done {
		rc.Summary = fmt.Sprintf("%s: l'esito è già arrivato", short(commit))
		return rc, nil
	}
	raw, _ := json.Marshal(checks)
	err = tx.QueryRow(ctx, `insert into check_runs_active (tenant_id, service_id, commit, run_id, ref, url, status, checks, at)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8)
		on conflict (tenant_id, service_id, commit, run_id) do update set ref = excluded.ref, url = coalesce(excluded.url, check_runs_active.url),
			status = excluded.status, checks = excluded.checks, at = excluded.at, received_at = now()
		where check_runs_active.at <= excluded.at
		returning id::text, (xmax = 0)`, ref.ID, commit, runID, clip(strings.TrimPrefix(c.Ref, "refs/heads/"), 200), sqlval.NullableTrim(cleanURL(c.URL)), status, raw, at.UTC()).Scan(&rc.ID, &rc.Created)
	if errors.Is(err, pgx.ErrNoRows) {
		return rc, nil // più vecchio di ciò che c'è
	}
	if err != nil {
		return nil, err
	}
	rc.Changed = true
	return rc, seeBranch(ctx, tx, ref.ID, c.Ref, c.Target, commit, c.PullRequest, at)
}

const activeCheck = "\x00running"

// ---------------------------------------------------------------------------
// Percorso dichiarato

// PushLifecycle salva il percorso di un servizio. Un elenco vuoto lo toglie: Regia torna a ricavarlo.
func (s *Service) PushLifecycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Lifecycle) (*Receipt, error) {
	if len(in.Stages) > 20 {
		return nil, engine.InvalidValue("stages", "al massimo 20 tappe")
	}
	out := make([]contract.Stage, 0, len(in.Stages))
	for i, st := range in.Stages {
		st.Name, st.Ref, st.Kind = clip(strings.TrimSpace(st.Name), 80), clip(strings.TrimSpace(st.Ref), 200), strings.ToLower(strings.TrimSpace(st.Kind))
		if st.Name == "" {
			st.Name = st.Ref
		}
		if st.Name == "" {
			return nil, engine.InvalidValue("stages", "tappa %d: serve il nome", i+1)
		}
		if !slices.Contains([]string{"branch", "environment", "approval", "release"}, st.Kind) {
			return nil, engine.InvalidValue("stages", "tappa %s: kind non ammesso (branch, environment, approval, release)", st.Name)
		}
		out = append(out, st)
	}
	ref, err := s.ensureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(out)
	tag, err := tx.Exec(ctx, "update services set stages = $2 where id = $1 and stages <> $2::jsonb", ref.ID, raw)
	if err != nil {
		return nil, err
	}
	return &Receipt{Kind: "lifecycle", ID: ref.ID, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Changed: tag.RowsAffected() > 0,
		Summary: fmt.Sprintf("%s: percorso di %d tappe", ref.Name, len(out))}, nil
}
