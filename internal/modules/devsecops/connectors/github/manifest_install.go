package github

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/platform/db"
)

// installCand è una App di un'integrazione del tenant a cui potrebbe appartenere una nuova installazione.
type installCand struct {
	it   *Integration
	sec  secrets
	kind string
}

// rank ordina i candidati: 0 l'integrazione del manifest in corso, 1 quelle con un'installazione in attesa, 2 le altre.
func (c installCand) rank(prefer string) int {
	r := 2
	if c.it.ID == prefer {
		r = 0
	} else if (c.kind == ManifestRead && c.it.Config.InstallationID == "") || (c.kind == ManifestActions && c.it.Config.ActionsInstallationID == "") {
		r = 1
	}
	return r
}

// installCandidates elenca le App (di lettura e «azioni») con chiave privata nelle integrazioni recenti del tenant.
func (s *Service) installCandidates(ctx context.Context, a Actor) ([]installCand, error) {
	var cands []installCand
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := githubsql.New(tx).ListRecentIntegrations(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			it, sec, err := s.scanIntegration(githubsql.ListIntegrationsRow(r))
			if err != nil {
				return err
			}
			if it.Config.ActionsAppID != "" && sec.ActionsPrivateKey != "" {
				cands = append(cands, installCand{it, sec, ManifestActions})
			}
			if it.Config.AppID != "" && sec.PrivateKey != "" {
				cands = append(cands, installCand{it, sec, ManifestRead})
			}
		}
		return nil
	})
	return cands, err
}

// installationBelongsTo prova con le credenziali della App candidata se l'installazione le appartiene; ogni errore vale «no».
func (s *Service) installationBelongsTo(ctx context.Context, c installCand, installationID string) bool {
	appID, pem := c.it.Config.AppID, c.sec.PrivateKey
	if c.kind == ManifestActions {
		appID, pem = c.it.Config.ActionsAppID, c.sec.ActionsPrivateKey
	}
	cfg := c.it.Config
	cfg.AuthMode = "app"
	hc, err := s.httpClient(s.policy(cfg), cfg.CACertificate)
	if err != nil {
		return false
	}
	cl, err := ghapi.New(ghapi.Options{BaseURL: cfg.BaseURL, HTTP: hc, Now: s.o.Now, Sleep: s.o.Sleep,
		Auth: ghapi.Auth{Mode: "app", AppID: appID, InstallationID: installationID, PrivateKeyPEM: pem}})
	if err != nil {
		return false
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	_, ierr := cl.Installation(cctx)
	cancel()
	return ierr == nil
}

// CompleteInstall registra l'installazione: con lo stato del manifest, se c'è, altrimenti
// cercando tra le App delle integrazioni del tenant quella a cui l'installazione appartiene.
// Restituisce l'integrazione e il tipo di App.
func (s *Service) CompleteInstall(ctx context.Context, a Actor, key, installationID string) (integrationID, kind string, err error) {
	if !numRe.MatchString(installationID) {
		return "", "", &Error{Status: 400, Code: "github_app.installation", Msg: "installation ID mancante o non valido"}
	}
	prefer := ""
	if key != "" {
		if st, err := s.getState(a, key); err == nil {
			prefer = st.integrationID
		}
	}
	cands, err := s.installCandidates(ctx, a)
	if err != nil {
		return "", "", err
	}
	// Prima l'integrazione del manifest in corso, poi quelle con un'installazione in attesa.
	for pass := 0; pass <= 2; pass++ {
		for _, c := range cands {
			if c.rank(prefer) != pass || !s.installationBelongsTo(ctx, c, installationID) {
				continue
			}
			if err := s.activate(ctx, a, c.it.ID, c.kind, installationID); err != nil {
				return "", "", err
			}
			return c.it.ID, c.kind, nil
		}
	}
	return "", "", errNotInstalled
}

func (s *Service) activate(ctx context.Context, a Actor, id, kind, installationID string) error {
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cur, sec, err := s.load(ctx, tx, id)
		if err != nil {
			return err
		}
		c := cur.Config
		var active *bool
		if kind == ManifestActions {
			c.ActionsInstallationID = installationID
		} else {
			// Da qui la App sostituisce il token, che non si conserva più.
			c.AuthMode, c.InstallationID = "app", installationID
			sec.Token = ""
			on := true
			active = &on
		}
		return s.saveConfig(ctx, tx, a, id, c, sec, active, "devsecops.github.app_installed", appInstalledAudit{Kind: kind, InstallationID: installationID})
	})
	if err == nil {
		s.tokens.Forget(id)
		s.tokens.Forget("actions:" + id)
		s.mu.Lock()
		delete(s.caps, id)
		s.mu.Unlock()
	}
	return err
}
