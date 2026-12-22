package github

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/platform/db"
)

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func prBody(p *prepared) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Questa pull request è stata aperta da Regia per allineare la pipeline di **%s** alla politica centrale.\n\n", p.pv.Repository)
	fmt.Fprintf(&b, "- **Applicazione:** %s\n- **Classe:** %s (versione %d della politica)\n- **Profilo dei template:** %s\n\n", p.pv.Application, p.pv.Class, p.pv.PolicyVersion, p.pv.profileName)
	b.WriteString("### Controlli richiesti\n\n| Controllo | Modalità |\n|---|---|\n")
	for _, c := range p.pol.Controls {
		mode := map[string]string{"off": "spento", "warn": "avviso", "block": "bloccante"}[c.Mode]
		fmt.Fprintf(&b, "| %s | %s |\n", c.Name, mode)
	}
	b.WriteString("\n### File\n\n")
	for _, f := range p.pv.Files {
		if f.Status == "unchanged" {
			continue
		}
		fmt.Fprintf(&b, "- `%s` (%s)\n", f.Path, map[string]string{"new": "nuovo", "changed": "aggiornato"}[f.Status])
	}
	b.WriteString("\nIl workflow non contiene la logica della pipeline: richiama i workflow riusabili configurati nel profilo. ")
	b.WriteString("Dopo l'unione, gli esiti dei controlli arrivano a Regia con la pipeline e l'aderenza alla politica si aggiorna da sola.\n")
	return b.String()
}

// ensureNoOpenAdoption rifiuta se il repository ha già una pull request di adozione aperta.
func (s *Service) ensureNoOpenAdoption(ctx context.Context, tenantID string, p *prepared) error {
	var open int
	if err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		n, err := githubsql.New(tx).CountOpenAdoptions(ctx, githubsql.CountOpenAdoptionsParams{IntegrationID: &p.it.ID, Repository: p.pv.Repository})
		open = int(n)
		return err
	}); err != nil {
		return err
	}
	if open > 0 {
		return ErrAdoptionOpen
	}
	return nil
}

// adoptionGitHubError traduce un errore di GitHub in quello restituito a chi apre la pull request.
func adoptionGitHubError(err error) error {
	if ghapi.IsNoWrite(err) {
		return ErrNoWrite
	}
	return &Error{Status: 502, Code: "adoption.github", Msg: err.Error()}
}

// pushAdoption crea il branch, vi scrive i file cambiati e apre la pull request; restituisce
// la pull request, il nome del branch e il titolo.
func (s *Service) pushAdoption(ctx context.Context, cl, wc *ghapi.Client, p *prepared, changed []PreviewFile) (*ghapi.Pull, string, string, error) {
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	head, err := cl.BranchHead(cctx, p.pv.Repository, p.pv.DefaultBranch)
	if err != nil {
		return nil, "", "", adoptionGitHubError(err)
	}
	branch := "regia/pipeline-" + s.o.Now().UTC().Format("20060102") + "-" + randHex(2)
	if err := wc.CreateBranch(cctx, p.pv.Repository, branch, head); err != nil {
		return nil, "", "", adoptionGitHubError(err)
	}
	for _, f := range changed {
		var sha string
		if f.Status == "changed" {
			if _, sha, err = cl.File(cctx, p.pv.Repository, f.Path, p.pv.DefaultBranch); err != nil {
				return nil, "", "", adoptionGitHubError(err)
			}
		}
		msg := "Regia: aggiunge " + f.Path
		if f.Status == "changed" {
			msg = "Regia: aggiorna " + f.Path
		}
		if err := wc.PutFile(cctx, p.pv.Repository, branch, f.Path, msg, []byte(f.Content), sha); err != nil {
			return nil, "", "", adoptionGitHubError(err)
		}
	}
	title := fmt.Sprintf("Pipeline: allinea %s alla politica (classe %s)", p.pol.AppKey, p.pv.Class)
	pr, err := wc.CreatePull(cctx, p.pv.Repository, title, branch, p.pv.DefaultBranch, prBody(p))
	if err != nil {
		return nil, "", "", adoptionGitHubError(err)
	}
	return pr, branch, title, nil
}

// OpenAdoptionPR crea il branch, scrive i file e apre la pull request. Non fa commit sul
// branch principale e non unisce niente.
func (s *Service) OpenAdoptionPR(ctx context.Context, a Actor, in AdoptionInput) (*AdoptionPR, error) {
	p, err := s.prepare(ctx, a.TenantID, in, true)
	if err != nil {
		return nil, err
	}
	if p.it == nil {
		return nil, ErrNeedRepo
	}
	var changed []PreviewFile
	for _, f := range p.pv.Files {
		if f.Status != "unchanged" {
			changed = append(changed, f)
		}
	}
	if len(changed) == 0 {
		return nil, ErrAligned
	}
	// Una sola pull request aperta per repository.
	if err := s.ensureNoOpenAdoption(ctx, a.TenantID, p); err != nil {
		return nil, err
	}
	cl, err := s.client(p.it.ID, p.it.Config, p.sec)
	if err != nil {
		return nil, err
	}
	// Si legge con la App di lettura, si scrive con la App «azioni» se c'è.
	wc, err := s.writeClient(p.it, p.sec)
	if err != nil {
		return nil, err
	}
	pr, branch, title, err := s.pushAdoption(ctx, cl, wc, p, changed)
	if err != nil {
		return nil, err
	}
	files := make([]AdoptedFile, len(changed))
	for i, f := range changed {
		files[i] = AdoptedFile{Path: f.Path, Status: f.Status}
	}
	rawFiles, _ := json.Marshal(files)
	var out *AdoptionPR
	err = s.o.DB.InTenant(context.WithoutCancel(ctx), a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = recordAdoption(ctx, tx, a, p, pr, adoptionRecord{branch: branch, title: title, files: rawFiles, changed: len(changed)})
		return err
	})
	return out, err
}
