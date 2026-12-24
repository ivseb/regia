package setup

import (
	"context"
	"net/http"
	"net/netip"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/sandbox"
	"regia/internal/modules/setup"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// «Come un'altra mia organizzazione»: chi amministra due organizzazioni porta la configurazione della prima nella seconda,
// finché la seconda non ha persone né lavoro dentro.
//
//	GET    /api/v1/setup/copy            organizzazioni da cui si può copiare
//	GET    /api/v1/setup/copy/{tenant}   anteprima: che cosa arriva, senza scrivere
//	POST   /api/v1/setup/copy/{tenant}   copia
func (s *Server) copyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/setup/copy", shared.Can(rbac.TenantAdmin, s.copySources))
	mux.HandleFunc("GET /api/v1/setup/copy/{tenant}", shared.Can(rbac.TenantAdmin, s.copyPreview))
	mux.HandleFunc("POST /api/v1/setup/copy/{tenant}", shared.Can(rbac.TenantAdmin, s.copyApply))
}

type copySource struct {
	TenantID string `json:"tenant_id"`
	Name     string `json:"name"`
	memberID string
}

type copySourcesOut struct {
	Items []copySource `json:"items"`
}

// copyableFrom elenca le altre organizzazioni attive che chi chiede amministra. La transazione torna legata a quella attiva.
func copyableFrom(ctx context.Context, tx pgx.Tx, p *auth.Principal) ([]copySource, error) {
	out := []copySource{}
	for _, m := range p.Tenants {
		if m.TenantID == p.TenantID || !m.Active() {
			continue
		}
		if err := sandbox.BindTo(ctx, tx, m.TenantID); err != nil {
			return nil, err
		}
		perms, err := sandbox.PermsIn(ctx, tx, m.TenantID, m.MemberID)
		if err != nil {
			return nil, err
		}
		if sandbox.IsAdmin(perms) {
			out = append(out, copySource{TenantID: m.TenantID, Name: m.Name, memberID: m.MemberID})
		}
	}
	return out, sandbox.BindTo(ctx, tx, p.TenantID)
}

// copySources elenca le organizzazioni da cui copiare; è vuoto se qui c'è già qualcosa che la copia sovrascriverebbe.
func (s *Server) copySources(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*copySourcesOut, error) {
		ctx := r.Context()
		empty, err := setup.IsUnused(ctx, tx)
		if err != nil || !empty {
			return &copySourcesOut{Items: []copySource{}}, err
		}
		items, err := copyableFrom(ctx, tx, p)
		return &copySourcesOut{Items: items}, err
	})
}

// runCopy copia la configurazione dell'organizzazione indicata in quella attiva e dice che cosa è arrivato.
func (s *Server) runCopy(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, tenantID string) (*setupPreview, *copySource, error) {
	empty, err := setup.IsUnused(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	if !empty {
		return nil, nil, engine.InvalidCode("validation.setup.copy_not_empty", "tenant", "l'organizzazione ha già persone o lavoro dentro")
	}
	sources, err := copyableFrom(ctx, tx, p)
	if err != nil {
		return nil, nil, err
	}
	var from *copySource
	for i := range sources {
		if sources[i].TenantID == tenantID {
			from = &sources[i]
		}
	}
	if from == nil {
		return nil, nil, engine.ErrNotFound
	}
	if err := sandbox.BindTo(ctx, tx, from.TenantID); err != nil {
		return nil, nil, err
	}
	catalogs, err := setup.StarterCatalogs(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	if err := sandbox.CopyOrganization(ctx, tx, from.TenantID, p.TenantID, p.MemberID); err != nil {
		return nil, nil, err
	}
	// Le norme sono di ogni organizzazione: si riparte dalla libreria, con le sue regole e corrispondenze.
	for _, c := range catalogs {
		if _, err := s.GRC.ImportStarter(ctx, tx, actor, c.Starter, true); err != nil {
			return nil, nil, err
		}
	}
	rows, err := setup.CopiedConfiguration(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	off, err := shared.OffModules(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	out := &setupPreview{Key: "copy", Available: true, Items: []setupItem{}}
	// Un modulo di cui l'organizzazione non ha mai deciso è acceso: si guardano gli spenti, come fa l'elenco dei passi.
	for _, m := range shared.ModuleDefs {
		if !off[m.Key] {
			out.Items = append(out.Items, setupItem{Kind: "module", Key: m.Key, Name: m.Name, State: "new"})
		}
	}
	for _, row := range rows {
		out.Items = append(out.Items, setupItem{Kind: row.Kind, Key: row.Key, Name: row.Name, State: "new", Unverified: row.Unverified})
	}
	out.New = len(out.Items)
	sortPreviewItems(out.Items)
	if out.Story, err = s.story(ctx, tx, actor); err != nil {
		return nil, nil, err
	}
	return out, from, nil
}

// copyPreview dice che cosa arriverebbe dall'altra organizzazione: esegue la copia in un punto di salvataggio e lo annulla.
func (s *Server) copyPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*setupPreview, error) {
		ctx := r.Context()
		sp, err := tx.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = sp.Rollback(ctx) }()
		out, _, err := s.runCopy(ctx, sp, p, shared.ActorOf(r, p), r.PathValue("tenant"))
		return out, err
	})
}

// copyApply copia e lo scrive nel registro di tutte e due le organizzazioni.
func (s *Server) copyApply(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	defer s.Modules.Forget(p.TenantID)
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*setupPreview, error) {
		ctx := r.Context()
		out, from, err := s.runCopy(ctx, tx, p, shared.ActorOf(r, p), r.PathValue("tenant"))
		if err != nil {
			return nil, err
		}
		out.Applied = true
		if err := setup.SetStepReviewed(ctx, tx, stepStart, p.MemberID, true); err != nil {
			return nil, err
		}
		if err := setupAudit(ctx, tx, r, p, "setup.copy.apply", copyPayload{SourceTenantID: from.TenantID, Objects: out.New}); err != nil {
			return nil, err
		}
		if err := copySourceAudit(ctx, tx, p, from, shared.ClientIP(r), out.New); err != nil {
			return nil, err
		}
		return out, sandbox.BindTo(ctx, tx, p.TenantID)
	})
}

// copySourceAudit lascia traccia anche nell'organizzazione da cui si è copiato: è la sua configurazione che è uscita.
func copySourceAudit(ctx context.Context, tx pgx.Tx, p *auth.Principal, from *copySource, ip netip.Addr, objects int) error {
	if err := sandbox.BindTo(ctx, tx, from.TenantID); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "setup.copy.source", EntityType: "setup",
		ActorAccountID: p.AccountID, ActorMemberID: from.memberID, IP: ip}, copySourcePayload{TargetTenantID: p.TenantID, Objects: objects})
}
