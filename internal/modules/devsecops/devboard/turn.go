package devboard

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/devboardsql"
)

// Chi deve muoversi perché un ramo vada avanti.
const (
	TurnBroken = "broken" // il ramo principale non passa i controlli: viene prima di tutto
	TurnReview = "review" // ha passato i controlli e aspetta chi la guarda
	TurnFix    = "fix"    // tocca a chi l'ha scritta
	TurnGoing  = "going"  // ci si lavora ancora
)

// Result è l'esito dei controlli su un commit.
type Result struct {
	At     time.Time `json:"at"`
	Failed bool      `json:"failed"`
}

// turnOf legge gli stessi motivi di Attention. Un ramo di lavoro senza pull request che non passa i controlli non
// chiede niente a nessuno: chi ci lavora lo sa già. connected: del servizio è arrivato almeno un controllo; altrimenti
// una pipeline mai partita non è colpa di chi ha scritto la modifica.
func turnOf(r *DevBranch, connected bool) string {
	proposed := r.Kind == "pull_request" && r.State == "open"
	if r.Default {
		if r.Pipeline.State == PipelineFailed {
			return TurnBroken
		}
		return ""
	}
	if a := r.Attention; a != nil {
		switch a.Code {
		case "new_vulns", "failed":
			if proposed || r.Lasting {
				return TurnFix
			}
		case "never_ran":
			if proposed && connected {
				return TurnFix
			}
		case "blocked", "hotfix", "unmerged":
			return TurnFix
		}
	}
	switch {
	case proposed && r.Pipeline.State == PipelinePassed:
		return TurnReview
	case r.Lasting:
		return ""
	}
	return TurnGoing
}

// resultsRead: quanti esiti del ramo principale si leggono.
const resultsRead = 10

// boardMainResults legge gli ultimi esiti del ramo principale di ogni servizio.
func boardMainResults(ctx context.Context, tx pgx.Tx, by map[string]*BoardService, _ []string) error {
	var ids, refs []string
	for id, b := range by {
		if d := b.defaultBranch(); d != nil && b.anyRun {
			ids, refs = append(ids, id), append(refs, d.Ref)
		}
	}
	rows, err := devboardsql.New(tx).MainRuns(ctx, devboardsql.MainRunsParams{Services: ids, Refs: refs, Most: resultsRead})
	if err != nil {
		return err
	}
	for _, r := range rows {
		b := by[r.ServiceID]
		b.Results = append(b.Results, Result{At: r.At.Time.UTC(), Failed: r.Failed})
	}
	return nil
}

// FailingSince è il primo controllo fallito di fila sul ramo principale; nil se l'ultimo è passato. atLeast: anche il più
// vecchio degli esiti letti era fallito, quindi è rotto almeno da allora.
func (b *BoardService) FailingSince() (since *time.Time, atLeast bool) {
	for i, x := range b.Results {
		if !x.Failed {
			break
		}
		since, atLeast = &b.Results[i].At, i == resultsRead-1
	}
	return since, atLeast
}
