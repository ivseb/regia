package github

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/db"
)

// Renovate governato: il connettore legge il file di configurazione di
// Renovate dal ramo principale e, se la GitHub App ha i permessi facoltativi «Contents» e «Pull
// requests» in scrittura, propone quello generato da Regia con una pull request. Come
// l'adozione guidata: un branch nuovo, un commit, una pull request; mai scritture sul ramo
// principale, mai unioni.

var (
	// ErrRenovateAligned: il repository ha già la configurazione di Renovate generata da Regia (409).
	ErrRenovateAligned = &Error{Status: 409, Code: "renovate.aligned", Msg: "il repository ha già questa configurazione: non c'è niente da proporre"}
	// ErrRenovateNoWrite: la GitHub App non può scrivere sul repository (403): il file si copia e la pull request si apre a mano.
	ErrRenovateNoWrite = &Error{Status: 403, Code: "renovate.no_write", Msg: ghapi.ErrNoWrite.Error() + ". Copia il file e apri la pull request a mano"}
)

// renovatePaths sono i posti in cui Renovate cerca la configurazione (solo JSON).
var renovatePaths = []string{"renovate.json", ".github/renovate.json", ".renovaterc.json", ".renovaterc"}

type renovateRepo struct {
	integrationID, fullName, branch string
}

func (s *Service) renovateRepo(ctx context.Context, tenantID, repository string) (*renovateRepo, *Integration, secrets, error) {
	var r renovateRepo
	var it *Integration
	var sec secrets
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		row, err := githubsql.New(tx).ActiveRepositoryByName(ctx, repository)
		r = renovateRepo{integrationID: row.IntegrationID, fullName: row.FullName, branch: row.DefaultBranch}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRepoNotFound
		}
		if err != nil {
			return err
		}
		it, sec, err = s.load(ctx, tx, r.integrationID)
		return err
	})
	return &r, it, sec, err
}

// RenovateFile legge dal ramo principale il file di configurazione di Renovate. found false: nessuno.
func (s *Service) RenovateFile(ctx context.Context, tenantID, repository string) (path, content string, found bool, err error) {
	r, it, sec, err := s.renovateRepo(ctx, tenantID, repository)
	if err != nil {
		return "", "", false, err
	}
	cl, err := s.client(r.integrationID, it.Config, sec)
	if err != nil {
		return "", "", false, err
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	f, err := readRenovateFile(cctx, cl, r.fullName, r.branch)
	if err != nil {
		return "", "", false, &Error{Status: 502, Code: "renovate.github", Msg: err.Error()}
	}
	return f.Path, f.Content, f.Found, nil
}

// readRenovateFile cerca il file di Renovate nei posti noti del ramo; Found falso: nessuno.
func readRenovateFile(ctx context.Context, cl *ghapi.Client, full, branch string) (*contract.RenovateFile, error) {
	for _, p := range renovatePaths {
		b, _, err := cl.FileOrNil(ctx, full, p, branch)
		if err != nil {
			return nil, err
		}
		if b != nil {
			return &contract.RenovateFile{Path: p, Content: string(b), Found: true}, nil
		}
	}
	return &contract.RenovateFile{}, nil
}

// RenovatePR è la pull request aperta.
type RenovatePR struct {
	Repository string `json:"repository"`
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	Number     int    `json:"number"`
	URL        string `json:"url"`
}

// ProposeRenovate apre una pull request che scrive content in path (il file esistente, se c'è,
// altrimenti renovate.json) a partire dal ramo principale.
func (s *Service) ProposeRenovate(ctx context.Context, a Actor, repository, path string, content []byte, title, body string) (*RenovatePR, error) {
	r, it, sec, err := s.renovateRepo(ctx, a.TenantID, repository)
	if err != nil {
		return nil, err
	}
	cl, err := s.client(r.integrationID, it.Config, sec)
	if err != nil {
		return nil, err
	}
	// Si legge con la App di lettura, si scrive con la App «azioni» se c'è.
	wc, err := s.writeClient(it, sec)
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	wrap := func(err error) error {
		if ghapi.IsNoWrite(err) {
			return ErrRenovateNoWrite
		}
		return &Error{Status: 502, Code: "renovate.github", Msg: err.Error()}
	}
	if path == "" {
		path = "renovate.json"
	}
	old, sha, err := cl.FileOrNil(cctx, r.fullName, path, r.branch)
	if err != nil {
		return nil, wrap(err)
	}
	if old != nil && bytes.Equal(bytes.TrimSpace(old), bytes.TrimSpace(content)) {
		return nil, ErrRenovateAligned
	}
	head, err := cl.BranchHead(cctx, r.fullName, r.branch)
	if err != nil {
		return nil, wrap(err)
	}
	branch := "regia/renovate-" + s.o.Now().UTC().Format("20060102") + "-" + randHex(2)
	if err := wc.CreateBranch(cctx, r.fullName, branch, head); err != nil {
		return nil, wrap(err)
	}
	msg := "Regia: aggiunge " + path
	if old != nil {
		msg = "Regia: aggiorna " + path
	}
	if err := wc.PutFile(cctx, r.fullName, branch, path, msg, content, sha); err != nil {
		return nil, wrap(err)
	}
	pr, err := wc.CreatePull(cctx, r.fullName, title, branch, r.branch, body)
	if err != nil {
		return nil, wrap(err)
	}
	return &RenovatePR{Repository: r.fullName, Path: path, Branch: branch, Number: pr.Number, URL: pr.HTMLURL}, nil
}
