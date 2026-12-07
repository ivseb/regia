package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
)

// Rami: il principale e quelli con una pull request aperta. Gli altri rami di lavoro si vedono quando una
// pipeline li nomina (controlli, analisi) o li manda (evento branches): leggerli tutti costerebbe troppe chiamate.

// MaxPullChecks è il tetto di pull request di cui si leggono i controlli a ogni sincronizzazione.
const MaxPullChecks = 15

// ForkPull: il ramo sta in un altro repository; il suo nome può coincidere con uno di questo.
func ForkPull(p ghapi.OpenPull) bool {
	return p.Head.Repo != nil && p.Base.Repo != nil && p.Head.Repo.FullName != "" && !strings.EqualFold(p.Head.Repo.FullName, p.Base.Repo.FullName)
}

// PullRef è il ramo di una pull request; per un fork «pr-numero», che non si confonde con i rami del repository.
func PullRef(p ghapi.OpenPull) string {
	if ForkPull(p) {
		return "pr-" + itoa(p.Number)
	}
	return strings.TrimSpace(p.Head.Ref)
}

// BuildBranches compone l'elenco completo dei rami letti e la sua impronta. headAt è la data dell'ultimo
// commit del ramo principale, se si conosce.
func BuildBranches(svc contract.Service, def, head string, headAt time.Time, pulls []ghapi.OpenPull, bots []string) (contract.BranchSet, string) {
	set := contract.BranchSet{Service: svc, Complete: true, Items: []contract.Branch{}}
	seen := map[string]bool{}
	if def != "" && !headAt.IsZero() {
		seen[def] = true
		set.Items = append(set.Items, contract.Branch{Ref: def, Kind: "branch", State: "open", Commit: head, Default: true, At: headAt.UTC()})
	}
	for _, p := range pulls {
		ref := PullRef(p)
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		b := contract.Branch{Ref: ref, Kind: "pull_request", Number: p.Number, Title: strings.TrimSpace(p.Title), Target: p.Base.Ref, State: "open",
			Origin: "person", Commit: p.Head.SHA, At: p.UpdatedAt.UTC(), URL: p.HTMLURL}
		if p.Draft {
			b.State = "draft"
		}
		if IsUpdateAuthor(p.User.Login, bots) || strings.HasSuffix(p.User.Login, "[bot]") {
			b.Origin = "bot"
		}
		if !p.CreatedAt.IsZero() {
			at := p.CreatedAt.UTC()
			b.OpenedAt = &at
			if p.UpdatedAt.IsZero() {
				b.At = at
			}
		}
		set.Items = append(set.Items, b)
	}
	raw, _ := json.Marshal(set.Items)
	sum := sha256.Sum256(raw)
	return set, hex.EncodeToString(sum[:16])
}

// PullChecks legge i controlli delle pull request il cui ultimo commit non è ancora stato letto fino in fondo.
// read restituisce i controlli di un commit. done: numero → commit con l'esito definitivo.
func PullChecks(ctx context.Context, svc contract.Service, def *profile.Definition, verdict string, pulls []ghapi.OpenPull, done map[string]string, now time.Time,
	read func(ctx context.Context, sha string) ([]profile.CheckRunInput, error)) ([]contract.CheckRun, map[string]string, error) {
	var out []contract.CheckRun
	next := map[string]string{}
	n := 0
	for _, p := range pulls {
		key, ref := itoa(p.Number), PullRef(p)
		if done[key] != "" && done[key] == p.Head.SHA {
			next[key] = p.Head.SHA
			continue
		}
		if p.Head.SHA == "" || ref == "" || n >= MaxPullChecks {
			continue
		}
		n++
		runs, err := read(ctx, p.Head.SHA)
		if err != nil {
			return out, next, err
		}
		cr, ready := def.BuildCheckRun(svc, p.Head.SHA, ref, runs, verdict)
		if len(cr.Checks) == 0 && !ready {
			continue
		}
		cr.Target, cr.PullRequest = p.Base.Ref, p.Number
		if cr.RunID == "" {
			cr.RunID = "pr-" + key
		}
		if ready {
			next[key] = p.Head.SHA
		} else {
			cr.Status, cr.Verdict, cr.At = "running", "", now
		}
		if cr.At.IsZero() {
			cr.At = now
		}
		out = append(out, cr)
	}
	return out, next, nil
}
