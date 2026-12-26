package github

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strings"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/contract"
)

// snapshotBytes è quanto testo di un repository si tiene in memoria durante un'indagine.
const snapshotBytes = 96 << 20

// Snapshot è il testo leggibile di un repository a un commit fissato. Web è l'indirizzo a cui aggiungere il percorso
// di un file; Partial dice che non ci stava tutto.
type Snapshot struct {
	Name, Commit, Web string
	Files             map[string]string
	Partial           bool
}

var errSnapshotFull = errors.New("repository più grande del limite")

// ReadSnapshot legge in memoria i file di codice e documentazione di un repository autorizzato, con gli stessi filtri
// delle altre letture della Discovery: niente segreti, file generati o dati. Chi chiama controlla prima e dopo che la
// persona possa leggere il repository.
func (s *Service) ReadSnapshot(ctx context.Context, tenant string, target SourceTarget) (*Snapshot, error) {
	hc, err := s.httpClient(ghapi.Public, "")
	if err != nil {
		return nil, err
	}
	client := *hc
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return s.readSnapshot(ctx, &client, tenant, target)
}

// readSnapshot usa public, senza credenziali e senza seguire redirect, solo per i repository pubblici.
func (s *Service) readSnapshot(ctx context.Context, public *http.Client, tenant string, target SourceTarget) (*Snapshot, error) {
	if !ValidSourceBranch(target.Branch) || target.Commit != "" && !commitHash.MatchString(target.Commit) {
		return nil, ErrRepoNotFound
	}
	snap := &Snapshot{Name: target.Name, Files: map[string]string{}}
	workflows := target.Ref != "" && (target.Role == contract.Pipeline || target.Role == contract.ApplicationCode)
	want := func(file string) bool {
		if workflowPath.MatchString(file) {
			return workflows && safeDiscoveryPath(file)
		}
		return safeDiscoveryPath(file) || configFile(file)
	}
	size := 0
	keep := func(file string, b []byte) error {
		if !safeContent(b) {
			return nil
		}
		if workflowPath.MatchString(file) {
			b = workflowOutline(b)
		} else if strings.EqualFold(path.Ext(file), ".csv") {
			b = codeTable(b)
		} else if configFile(file) {
			b = configOutline(b)
		}
		if size += len(b); size > snapshotBytes {
			snap.Partial = true
			return errSnapshotFull
		}
		if len(b) > 0 {
			snap.Files[file] = string(b)
		}
		return nil
	}
	var err error
	name, open := PublicDiscoveryRepo(target.Name)
	web := "https://github.com"
	if open {
		snap.Commit, err = s.publicSnapshot(ctx, public, tenant, name, target.Reference(), want, keep)
	} else {
		name = target.Name
		snap.Commit, web, err = s.connectedSnapshot(ctx, tenant, target, want, keep)
	}
	if err != nil && !errors.Is(err, errSnapshotFull) {
		return nil, err
	}
	snap.Web = web + "/" + name + "/blob/" + snap.Commit + "/"
	if len(snap.Files) == 0 {
		return nil, ErrRepoNotFound
	}
	return snap, nil
}

func (s *Service) connectedSnapshot(ctx context.Context, tenant string, target SourceTarget, want func(string) bool, keep func(string, []byte) error) (sha, web string, err error) {
	it, sec, err := s.sourceClient(ctx, tenant, target)
	if err != nil {
		return "", "", err
	}
	cl, err := s.client(it.ID, it.Config, sec)
	if err != nil {
		return "", "", err
	}
	sha = target.Commit
	if sha == "" {
		if sha, err = cl.BranchHead(ctx, target.Name, target.Branch); err != nil {
			return "", "", err
		}
	}
	if !commitHash.MatchString(sha) {
		return "", "", ErrRepoNotFound
	}
	return sha, webBase(it.Config.BaseURL), cl.Archive(ctx, target.Name, sha, want, keep)
}

// publicSnapshot legge un repository pubblico senza credenziali: una richiesta all'API per il commit e l'archivio,
// che non consuma la quota.
func (s *Service) publicSnapshot(ctx context.Context, client *http.Client, tenant, name, ref string, want func(string) bool, keep func(string, []byte) error) (string, error) {
	sha := ref
	if !commitHash.MatchString(sha) {
		var err error
		if sha, err = s.publicHead(ctx, client, tenant, name, ref); err != nil {
			return "", err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://codeload.github.com/"+name+"/tar.gz/"+sha, nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return "", ErrDiscoveryQuota
	}
	if res.StatusCode != http.StatusOK {
		return "", ErrRepoNotFound
	}
	return sha, ghapi.ReadArchive(res.Body, want, keep)
}
