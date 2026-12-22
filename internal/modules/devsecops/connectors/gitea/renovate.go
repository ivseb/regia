package gitea

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/gitea/giteaapi"
	"regia/internal/modules/devsecops/connectors/gitea/internal/giteasql"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/db"
)

// Renovate governato su Gitea, come nel connettore GitHub: il connettore
// legge il file di configurazione di Renovate dal ramo principale e propone quello generato da
// Regia con una pull request. Un branch nuovo con un commit (una sola chiamata, Gitea ≥ 1.20) e
// una pull request; mai scritture sul ramo principale, mai unioni. Per scrivere serve che il
// token dell'integrazione abbia il permesso di scrittura sul repository: senza, si copia il file.

var (
	// ErrRenovateAligned: il repository ha già la configurazione di Renovate generata da Regia (409): non c'è niente da proporre.
	ErrRenovateAligned = &Error{Status: 409, Code: "renovate.aligned", Msg: "il repository ha già questa configurazione: non c'è niente da proporre"}
	// ErrRenovateNoWrite: il token dell'integrazione non può scrivere sul repository (403): il file si copia e la pull request si apre a mano.
	ErrRenovateNoWrite = &Error{Status: 403, Code: "renovate.no_write", Msg: giteaapi.ErrNoWrite.Error() + ". Copia il file e apri la pull request a mano"}
)

// RenovatePR è la pull request aperta (stessa forma del connettore GitHub).
type RenovatePR = ghconn.RenovatePR

// renovatePaths sono i posti in cui Renovate cerca la configurazione su Gitea (solo JSON).
var renovatePaths = []string{"renovate.json", ".gitea/renovate.json", ".github/renovate.json", ".renovaterc.json", ".renovaterc"}

type renovateRepo struct {
	integrationID, fullName, branch string
}

func (s *Service) renovateRepo(ctx context.Context, tenantID, repository string) (*renovateRepo, *Integration, secrets, error) {
	var r renovateRepo
	var it *Integration
	var sec secrets
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		target, err := giteasql.New(tx).RenovateTarget(ctx, repository)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRepoNotFound
		}
		if err != nil {
			return err
		}
		r = renovateRepo{integrationID: target.IntegrationID, fullName: target.FullName, branch: target.Branch}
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
	cl, err := s.client(it.Config, sec)
	if err != nil {
		return "", "", false, err
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	f, err := readRenovateFile(cctx, cl, r.fullName, r.branch)
	if err != nil {
		return "", "", false, &Error{Status: 502, Code: "renovate.gitea", Msg: err.Error()}
	}
	return f.Path, f.Content, f.Found, nil
}

// readRenovateFile cerca il file di Renovate nei posti noti del ramo; Found falso: nessuno.
func readRenovateFile(ctx context.Context, cl *giteaapi.Client, full, branch string) (*contract.RenovateFile, error) {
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

// ProposeRenovate apre una pull request che scrive content in path (il file esistente, se c'è,
// altrimenti renovate.json) a partire dal ramo principale.
func (s *Service) ProposeRenovate(ctx context.Context, a Actor, repository, path string, content []byte, title, body string) (*RenovatePR, error) {
	r, it, sec, err := s.renovateRepo(ctx, a.TenantID, repository)
	if err != nil {
		return nil, err
	}
	cl, err := s.client(it.Config, sec)
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	wrap := func(err error) error {
		if giteaapi.IsNoWrite(err) {
			return ErrRenovateNoWrite
		}
		return &Error{Status: 502, Code: "renovate.gitea", Msg: err.Error()}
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
	branch := "regia/renovate-" + s.o.Now().UTC().Format("20060102") + "-" + randHex(2)
	change := giteaapi.FileChange{Operation: "create", Path: path, Content: content}
	msg := "Regia: aggiunge " + path
	if old != nil {
		change.Operation, change.SHA = "update", sha
		msg = "Regia: aggiorna " + path
	}
	if err := cl.ChangeFiles(cctx, r.fullName, r.branch, branch, msg, []giteaapi.FileChange{change}); err != nil {
		return nil, wrap(err)
	}
	pr, err := cl.CreatePull(cctx, r.fullName, title, branch, r.branch, body)
	if err != nil {
		return nil, wrap(err)
	}
	return &RenovatePR{Repository: r.fullName, Path: path, Branch: branch, Number: pr.Number, URL: pr.HTMLURL}, nil
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
