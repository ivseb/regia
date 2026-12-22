package vulns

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
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/sqlval"
)

// Rami e pull request: una riga per ramo. La dice la pipeline (evento branches) o la legge un
// connettore; chi manda solo controlli e analisi di un ramo lo vede comparire lo stesso (source seen).
// L'ordine degli eventi non conta: vale la data dell'ultima attività.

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

// CleanRef toglie il prefisso di git. Vuoto se non è un ramo (un tag, il riferimento di una pull request).
func CleanRef(ref string) string {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "refs/heads/")
	if strings.HasPrefix(ref, "refs/") || versionTagRe.MatchString(ref) || strings.ContainsAny(ref, " \t\n") {
		return ""
	}
	return core.Clip(ref, 200)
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
		if err := s.normalizeBranch(i, &in.Items[i]); err != nil {
			return nil, err
		}
	}
	ref, err := s.EnsureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/branches/"+ref.ID); err != nil {
		return nil, err
	}
	q := vulnsql.New(tx)
	changed, refs, err := upsertBranches(ctx, q, ref.ID, in.Items, source)
	if err != nil {
		return nil, err
	}
	closed := 0
	if in.Complete {
		n, err := q.CloseMissingBranches(ctx, vulnsql.CloseMissingBranchesParams{ServiceID: ref.ID, Source: source, Refs: refs})
		if err != nil {
			return nil, err
		}
		closed = int(n)
	}
	return &Receipt{Kind: "branches", ID: ref.ID, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Created: changed > 0, Changed: changed+closed > 0,
		Summary: fmt.Sprintf("%s: %d rami aggiornati, %d chiusi", ref.Name, changed, closed)}, nil
}

// normalizeBranch ripulisce e convalida un ramo ricevuto (l'i-esimo dell'invio), completando i valori assenti.
func (s *Service) normalizeBranch(i int, b *contract.Branch) error {
	raw := b.Ref
	if b.Ref = core.Clip(strings.TrimPrefix(strings.TrimSpace(b.Ref), "refs/heads/"), 200); b.Ref == "" {
		return engine.InvalidValue("items", "ramo %d: serve ref", i+1)
	}
	b.Target = core.Clip(strings.TrimPrefix(strings.TrimSpace(b.Target), "refs/heads/"), 200)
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
		return engine.InvalidValue("items", "ramo %s: kind non ammesso (branch, pull_request)", raw)
	}
	if b.State = strings.ToLower(strings.TrimSpace(b.State)); b.State == "" {
		b.State = "open"
	}
	if !slices.Contains(branchStates, b.State) {
		return engine.InvalidValue("items", "ramo %s: state non ammesso (%s)", raw, strings.Join(branchStates, ", "))
	}
	switch b.Origin = strings.ToLower(strings.TrimSpace(b.Origin)); b.Origin {
	case "person", "bot":
	case "":
		b.Origin = "person"
	default:
		return engine.InvalidValue("items", "ramo %s: origin non ammesso (person, bot)", raw)
	}
	if b.At.IsZero() {
		b.At = s.NowUTC()
	}
	if b.Number < 0 || (b.Ahead != nil && *b.Ahead < 0) || (b.Behind != nil && *b.Behind < 0) {
		return engine.InvalidValue("items", "ramo %s: number, ahead e behind non sono negativi", raw)
	}
	return nil
}

// upsertBranches scrive i rami e restituisce quanti sono cambiati e i loro riferimenti, in ordine di arrivo.
func upsertBranches(ctx context.Context, q *vulnsql.Queries, serviceID string, items []contract.Branch, source string) (int, []string, error) {
	changed := 0
	refs := make([]string, 0, len(items))
	for _, b := range items {
		refs = append(refs, b.Ref)
		// Un evento più vecchio di ciò che Regia sa già non lo riscrive; una riga dedotta cede sempre.
		params, err := branchUpsertParams(serviceID, b, source)
		if err != nil {
			return 0, nil, err
		}
		n, err := q.UpsertBranch(ctx, params)
		if err != nil {
			return 0, nil, err
		}
		changed += int(n)
	}
	return changed, refs, nil
}

// SeeBranch prende nota di un ramo nominato da un controllo o da un'analisi. Se Regia lo conosce già
// aggiorna solo l'ultima attività e il commit: non riapre un ramo chiuso da un evento.
func SeeBranch(ctx context.Context, tx pgx.Tx, serviceID, branch, target, commit string, pr int, at time.Time) error {
	ref := CleanRef(branch)
	if ref == "" {
		return nil
	}
	kind := "branch"
	if pr > 0 {
		kind = "pull_request"
	}
	number, err := sqlval.Int32(max(pr, 0))
	if err != nil {
		return err
	}
	return vulnsql.New(tx).SeeBranch(ctx, vulnsql.SeeBranchParams{ServiceID: serviceID, Ref: ref, Kind: kind, Number: number,
		Target: CleanRef(target), Commit: core.Clip(commit, 80), LastAt: at.UTC()})
}

// ---------------------------------------------------------------------------
// Pipeline in corso

// IngestActiveRun salva una pipeline che non ha ancora un esito. Se l'esito è già arrivato non fa niente.
func (s *Service) IngestActiveRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, c contract.CheckRun, status string) (*Receipt, error) {
	commit := core.Clip(c.Commit, 80)
	for i := range c.Checks { // in corso: la fase che gira adesso non è un esito del contratto
		if o := strings.ToLower(strings.TrimSpace(c.Checks[i].Outcome)); o == "running" || o == "in_progress" || o == "queued" || o == "" {
			c.Checks[i].Outcome = "not_run"
			if o == "running" || o == "in_progress" {
				c.Checks[i].Summary = activeCheck
			}
		}
	}
	checks, err := NormChecks(c.Checks)
	if err != nil {
		return nil, err
	}
	for i := range checks {
		if checks[i].Summary == activeCheck {
			checks[i].Outcome, checks[i].Summary = "running", ""
		}
	}
	ref, err := s.EnsureService(ctx, tx, actor, c.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	at := c.At
	if at.IsZero() {
		at = s.NowUTC()
	}
	rc := &Receipt{Kind: "check_run", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Summary: fmt.Sprintf("%s: pipeline in corso", Short(commit))}
	runID := core.Clip(c.RunID, 120)
	q := vulnsql.New(tx)
	done, err := q.CheckRunDone(ctx, vulnsql.CheckRunDoneParams{ServiceID: ref.ID, Commit: commit, RunID: runID})
	if err != nil {
		return nil, err
	}
	if done {
		rc.Summary = fmt.Sprintf("%s: l'esito è già arrivato", Short(commit))
		return rc, nil
	}
	raw, _ := json.Marshal(checks)
	active, err := q.UpsertActiveCheckRun(ctx, vulnsql.UpsertActiveCheckRunParams{ServiceID: ref.ID, Commit: commit, RunID: runID,
		Ref: core.Clip(strings.TrimPrefix(c.Ref, "refs/heads/"), 200), Url: sqlval.OptionalString(strings.TrimSpace(CleanURL(c.URL))), Status: status, Checks: raw, At: at.UTC()})
	rc.ID, rc.Created = active.ID, active.Created
	if errors.Is(err, pgx.ErrNoRows) {
		return rc, nil // più vecchio di ciò che c'è
	}
	if err != nil {
		return nil, err
	}
	rc.Changed = true
	return rc, SeeBranch(ctx, tx, ref.ID, c.Ref, c.Target, commit, c.PullRequest, at)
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
		st.Name, st.Ref, st.Kind = core.Clip(strings.TrimSpace(st.Name), 80), core.Clip(strings.TrimSpace(st.Ref), 200), strings.ToLower(strings.TrimSpace(st.Kind))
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
	ref, err := s.EnsureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(out)
	updated, err := vulnsql.New(tx).SetServiceStages(ctx, vulnsql.SetServiceStagesParams{ID: ref.ID, Stages: raw})
	if err != nil {
		return nil, err
	}
	return &Receipt{Kind: "lifecycle", ID: ref.ID, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Changed: updated > 0,
		Summary: fmt.Sprintf("%s: percorso di %d tappe", ref.Name, len(out))}, nil
}

// branchUpsertParams prepara la riga di un ramo ricevuto. Numero, avanti e indietro arrivano dal chiamante senza un tetto:
// fuori dall'intervallo di un intero a 32 bit la scrittura fallisce, come faceva il database.
func branchUpsertParams(serviceID string, b contract.Branch, source string) (vulnsql.UpsertBranchParams, error) {
	number, err := sqlval.Int32(b.Number)
	if err != nil {
		return vulnsql.UpsertBranchParams{}, err
	}
	ahead, err := branchCount(b.Ahead)
	if err != nil {
		return vulnsql.UpsertBranchParams{}, err
	}
	behind, err := branchCount(b.Behind)
	if err != nil {
		return vulnsql.UpsertBranchParams{}, err
	}
	return vulnsql.UpsertBranchParams{ServiceID: serviceID, Ref: b.Ref, Kind: b.Kind, Number: number, Title: core.Clip(b.Title, 300), Target: b.Target,
		State: b.State, Origin: b.Origin, Commit: core.Clip(b.Commit, 80), Ahead: ahead, Behind: behind, IsDefault: b.Default,
		Environment: core.NormEnv(b.Environment), Url: sqlval.OptionalString(CleanURL(b.URL)), OpenedAt: b.OpenedAt, LastAt: b.At.UTC(), Source: source}, nil
}

// branchCount converte il numero di commit avanti o indietro di un ramo, assente se non dichiarato.
func branchCount(v *int) (*int32, error) {
	if v == nil {
		return nil, nil
	}
	n, err := sqlval.Int32(*v)
	return &n, err
}
