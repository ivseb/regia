package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/sandbox"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/tenant"
)

// Ambiente di prova e promuovi (migrazione 0065, docs/development/sandbox.md).
//
//	GET  /api/v1/sandbox               stato: nessuna prova, principale con la sua prova, oppure «sono nella prova»
//	POST /api/v1/sandbox               crea la prova collegata (dal principale), con o senza campione di elementi
//	POST /api/v1/sandbox/recreate        riallinea la prova dal principale (dall'uno o dall'altra)
//	GET  /api/v1/sandbox/diff    cosa cambia per oggetto: aggiunto, modificato, tolto
//	POST /api/v1/sandbox/promote      applica nel principale gli oggetti scelti, in una transazione
//	GET  /api/v1/sandbox/promotions    storico delle promozioni
//
// Creare, ricreare, confrontare e promuovere richiedono tenant.admin su entrambi i tenant.
func (s *Server) sandboxRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/sandbox", shared.InTenant(s.sandboxState))
	mux.HandleFunc("POST /api/v1/sandbox", shared.Can(rbac.TenantAdmin, s.sandboxCreate))
	mux.HandleFunc("POST /api/v1/sandbox/recreate", shared.Can(rbac.TenantAdmin, s.sandboxRecreate))
	mux.HandleFunc("GET /api/v1/sandbox/diff", shared.Can(rbac.TenantAdmin, s.sandboxDiff))
	mux.HandleFunc("POST /api/v1/sandbox/promote", shared.Can(rbac.TenantAdmin, s.sandboxPromote))
	mux.HandleFunc("GET /api/v1/sandbox/promotions", shared.Can(rbac.TenantAdmin, s.sandboxHistory))
}

var (
	dbRO = db.TenantOpts{ReadOnly: true}
	dbRW = db.TenantOpts{}
)

// sandboxEnv risolve la coppia dal tenant attivo e verifica tenant.admin su entrambi. Lascia la
// transazione legata al tenant attivo.
func (s *Server) sandboxEnv(ctx context.Context, tx pgx.Tx, p *auth.Principal, ip netip.Addr) (*sandbox.Env, error) {
	if err := sandbox.BindTo(ctx, tx, p.TenantID); err != nil {
		return nil, err
	}
	link, err := sandbox.ReadLink(ctx, tx)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, engine.InvalidCode("validation.sandbox.not_linked", "sandbox", "non c'è nessun ambiente di prova collegato")
	}
	env := &sandbox.Env{Role: link.Role, Member: map[string]string{}, Actor: map[string]engine.Actor{}}
	if link.Role == "main" {
		env.MainID, env.SbxID = p.TenantID, link.Linked
	} else {
		env.MainID, env.SbxID = link.Linked, p.TenantID
	}
	for _, id := range []string{env.MainID, env.SbxID} {
		var found bool
		for _, m := range p.Tenants {
			// Un'organizzazione sospesa non si usa, neanche come ambiente di prova collegato.
			if m.TenantID != id || !m.Active() {
				continue
			}
			found = true
			env.Member[id] = m.MemberID
			if id == env.MainID {
				env.MainName = m.Name
			} else {
				env.SbxName = m.Name
			}
		}
		if !found {
			return nil, engine.ErrForbidden
		}
		perms, err := sandbox.PermsIn(ctx, tx, id, env.Member[id])
		if err != nil {
			return nil, err
		}
		if !sandbox.IsAdmin(perms) {
			return nil, engine.ErrForbidden
		}
		env.Actor[id] = engine.Actor{AccountID: p.AccountID, MemberID: env.Member[id], Permissions: perms, IP: ip}
	}
	env.SbxAdminMember = env.Member[env.SbxID]
	// La baseline sta nella riga della prova.
	if err := sandbox.BindTo(ctx, tx, env.SbxID); err != nil {
		return nil, err
	}
	sl, err := sandbox.ReadLink(ctx, tx)
	if err != nil {
		return nil, err
	}
	if sl != nil {
		env.Baseline, env.WithSample = sl.Baseline, sl.WithSample
	}
	return env, sandbox.BindTo(ctx, tx, p.TenantID)
}

func (s *Server) sandboxAudit(ctx context.Context, tx pgx.Tx, env *sandbox.Env, tenantID, action string, p *auth.Principal, ip netip.Addr, payload any) error {
	if err := sandbox.BindTo(ctx, tx, tenantID); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "sandbox", EntityID: tenantID,
		ActorAccountID: p.AccountID, ActorMemberID: env.Member[tenantID], IP: ip}, payload)
}

type sandboxState struct {
	// Role: none | principale | prova.
	Role        string       `json:"role"`
	Linked      *sandboxPeer `json:"linked,omitempty"`
	WithSample  bool         `json:"with_sample"`
	CreatedAt   *time.Time   `json:"created_at,omitempty"`
	RefreshedAt *time.Time   `json:"refreshed_at,omitempty"`
	// CanManage: l'utente può creare e promuovere (tenant.admin qui).
	CanManage bool `json:"can_manage"`
}

type sandboxPeer struct {
	TenantID string `json:"tenant_id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
}

// sandboxState dice se l'organizzazione ha un ambiente di prova collegato: nessuno, principale con la sua prova, oppure «sono nella prova».
// Indica anche l'organizzazione collegata e se chi chiede può gestire la prova.
func (s *Server) sandboxState(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sandboxState, error) {
		out := &sandboxState{Role: "none", CanManage: p.Can(rbac.TenantAdmin)}
		l, err := sandbox.ReadLink(r.Context(), tx)
		if err != nil || l == nil {
			return out, err
		}
		out.Role, out.WithSample, out.CreatedAt, out.RefreshedAt = l.Role, l.WithSample, &l.CreatedAt, &l.RefreshedAt
		for _, m := range p.Tenants {
			if m.TenantID == l.Linked {
				out.Linked = &sandboxPeer{TenantID: m.TenantID, Slug: m.Slug, Name: m.Name}
			}
		}
		if out.Linked == nil {
			out.Linked = &sandboxPeer{TenantID: l.Linked}
		}
		return out, nil
	})
}

// sandboxCreate crea l'ambiente di prova collegato all'organizzazione principale, con o senza un campione di elementi.
// Riservato a chi amministra; è respinta se l'organizzazione è già un ambiente di prova.
func (s *Server) sandboxCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in createInput
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	var mainSlug, mainName string
	for _, m := range p.Tenants {
		if m.TenantID == p.TenantID {
			mainSlug, mainName = m.Slug, m.Name
		}
	}
	// Controlli preliminari, senza scrivere.
	var lang, currency string
	err := s.DB.InTenant(ctx, p.TenantID, dbRO, func(tx pgx.Tx) error {
		l, err := sandbox.ReadLink(ctx, tx)
		if err != nil {
			return err
		}
		if l != nil && l.Role == "sandbox" {
			return engine.InvalidCode("validation.sandbox.in_sandbox", "sandbox", "questo è già un ambiente di prova")
		}
		if l != nil {
			return engine.InvalidCode("validation.sandbox.exists", "sandbox", "esiste già un ambiente di prova collegato")
		}
		lang = sandbox.Locale(ctx, tx)
		return nil
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	currency, err = sandbox.BaseCurrency(ctx, s.DB.Owner, p.TenantID)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	base := mainSlug
	if len(base) > 57 {
		base = strings.TrimRight(base[:57], "-")
	}
	created, err := tenant.Create(ctx, s.DB, tenant.CreateInput{Slug: base + "-prova", Name: mainName + " (prova)", AdminEmail: p.Email,
		AdminName: p.DisplayName, BaseCurrency: currency, Language: lang})
	if errors.Is(err, tenant.ErrSlugTaken) {
		s.EngineError(w, r, engine.InvalidCode("validation.sandbox.slug_taken", "sandbox", "esiste già un tenant con l'identificativo della prova"))
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	ip := shared.ClientIP(r)
	err = s.DB.InTenant(ctx, p.TenantID, dbRW, func(tx pgx.Tx) error {
		if err := sandbox.InsertMainLink(ctx, tx, created.TenantID, in.Sample, p.MemberID); err != nil {
			return err
		}
		if err := sandbox.CopyConfig(ctx, tx, p.TenantID, created.TenantID, created.AdminMemberID, in.Sample); err != nil {
			return err
		}
		snap, err := sandbox.Snapshot(ctx, tx) // legato alla prova da copyConfig
		if err != nil {
			return err
		}
		if err := sandbox.InsertSandboxLink(ctx, tx, p.TenantID, in.Sample, created.AdminMemberID, baselineOf(snap)); err != nil {
			return err
		}
		env := &sandbox.Env{Member: map[string]string{p.TenantID: p.MemberID, created.TenantID: created.AdminMemberID}}
		if err := s.sandboxAudit(ctx, tx, env, created.TenantID, "sandbox.create", p, ip, createSandboxAudit{MainTenantID: p.TenantID, Sample: in.Sample}); err != nil {
			return err
		}
		return s.sandboxAudit(ctx, tx, env, p.TenantID, "sandbox.create", p, ip,
			createMainAudit{SandboxTenantID: created.TenantID, Sample: in.Sample, Objects: len(snap)})
	})
	if err != nil {
		// Si toglie il tenant appena creato: senza collegamento non servirebbe a niente.
		_ = sandbox.DeleteTenant(context.WithoutCancel(ctx), s.DB.Owner, created.TenantID)
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, createdResponse{TenantID: created.TenantID, Slug: base + "-prova"})
}

func baselineOf(snap sandbox.Snap) map[string]string {
	out := make(map[string]string, len(snap))
	for k, o := range snap {
		out[k] = o.Hash
	}
	return out
}

// sandboxRecreate riallinea l'ambiente di prova alla configurazione del principale: svuota la prova e la ricopia.
// Riservato a chi amministra entrambe le organizzazioni; ciò che era stato cambiato nella prova va perso.
func (s *Server) sandboxRecreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	ip := shared.ClientIP(r)
	var out recreatedResponse
	err := s.DB.InTenant(ctx, p.TenantID, dbRW, func(tx pgx.Tx) error {
		env, err := s.sandboxEnv(ctx, tx, p, ip)
		if err != nil {
			return err
		}
		if err := sandbox.ClearConfig(ctx, tx, env.MainID, env.SbxID); err != nil {
			return err
		}
		if err := sandbox.CopyConfig(ctx, tx, env.MainID, env.SbxID, env.SbxAdminMember, env.WithSample); err != nil {
			return err
		}
		snap, err := sandbox.Snapshot(ctx, tx)
		if err != nil {
			return err
		}
		if err := sandbox.RefreshBaseline(ctx, tx, baselineOf(snap)); err != nil {
			return err
		}
		if err := sandbox.BindTo(ctx, tx, env.MainID); err != nil {
			return err
		}
		if err := sandbox.TouchRefreshed(ctx, tx); err != nil {
			return err
		}
		if err := s.sandboxAudit(ctx, tx, env, env.SbxID, "sandbox.recreate", p, ip, recreateSandboxAudit{MainTenantID: env.MainID}); err != nil {
			return err
		}
		if err := s.sandboxAudit(ctx, tx, env, env.MainID, "sandbox.recreate", p, ip, recreateMainAudit{SandboxTenantID: env.SbxID, Objects: len(snap)}); err != nil {
			return err
		}
		out = recreatedResponse{Objects: len(snap)}
		return sandbox.BindTo(ctx, tx, p.TenantID)
	})
	if errors.Is(err, sandbox.ErrPublishedScorecard) {
		const code = "conflict.sandbox_scorecard"
		shared.WriteProblem(w, r, http.StatusConflict, code, i18n.Tc(ctx, code))
		return
	}
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

type sandboxDiffOut struct {
	MainName string         `json:"main_name"`
	SbxName  string         `json:"sandbox_name"`
	Items    []sandbox.Item `json:"items"`
}

// diffNow calcola le differenze correnti (la transazione finisce legata al tenant attivo).
func (s *Server) diffNow(ctx context.Context, tx pgx.Tx, env *sandbox.Env) ([]sandbox.Item, sandbox.Snap, error) {
	if err := sandbox.BindTo(ctx, tx, env.MainID); err != nil {
		return nil, nil, err
	}
	main, err := sandbox.Snapshot(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	if err := sandbox.BindTo(ctx, tx, env.SbxID); err != nil {
		return nil, nil, err
	}
	sbx, err := sandbox.Snapshot(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	return sandbox.ComputeDiff(main, sbx, env.Baseline), sbx, nil
}

// sandboxDiff confronta ambiente di prova e principale e dice, per oggetto, che cosa cambia: aggiunto, modificato, tolto.
// Riservato a chi amministra entrambe le organizzazioni.
func (s *Server) sandboxDiff(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sandboxDiffOut, error) {
		ctx := r.Context()
		env, err := s.sandboxEnv(ctx, tx, p, shared.ClientIP(r))
		if err != nil {
			return nil, err
		}
		items, _, err := s.diffNow(ctx, tx, env)
		if err != nil {
			return nil, err
		}
		if err := sandbox.BindTo(ctx, tx, p.TenantID); err != nil {
			return nil, err
		}
		// I nomi dei dati bloccati nella lingua di chi guarda.
		lang := i18n.Lang(shared.LangCtx(ctx, tx, p))
		for i := range items {
			for j := range items[i].Changes {
				if c := &items[i].Changes[j]; c.SubName != "" {
					c.SubName = i18n.Name(lang, c.SubName)
				}
			}
		}
		return &sandboxDiffOut{MainName: env.MainName, SbxName: env.SbxName, Items: items}, nil
	})
}

type sandboxPick struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
}

// sandboxPromote applica nel principale gli oggetti scelti della prova, in un'unica transazione, e restituisce quelli promossi.
// Serve scegliere almeno un oggetto; l'operazione è registrata nel registro di audit.
func (s *Server) sandboxPromote(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in promoteInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if len(in.Items) == 0 {
		s.EngineError(w, r, engine.InvalidCode("validation.sandbox.nothing_selected", "items", "scegli almeno un oggetto da promuovere"))
		return
	}
	ctx := r.Context()
	ip := shared.ClientIP(r)
	var promoted []sandbox.Item
	err := s.DB.InTenant(ctx, p.TenantID, dbRW, func(tx pgx.Tx) error {
		return s.promoteInTx(ctx, tx, p, ip, in, &promoted)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, promoteResponse{Promoted: promoted})
}

// promoteInTx applica nella principale gli oggetti scelti, avanza la baseline e scrive storico e registro.
func (s *Server) promoteInTx(ctx context.Context, tx pgx.Tx, p *auth.Principal, ip netip.Addr, in promoteInput, promoted *[]sandbox.Item) error {
	env, err := s.sandboxEnv(ctx, tx, p, ip)
	if err != nil {
		return err
	}
	items, sbx, err := s.diffNow(ctx, tx, env)
	if err != nil {
		return err
	}
	picked, err := pickPromoteItems(items, in.Items)
	if err != nil {
		return err
	}
	pm := &sandbox.Promoter{Eng: s.Engine, Env: env, Sbx: sbx, ActorMain: env.Actor[env.MainID], ActorSbx: env.Actor[env.SbxID],
		Remap: sandbox.Remapper{env.SbxID: env.MainID, env.SbxAdminMember: env.Member[env.MainID]}}
	for _, kind := range sandbox.Kinds {
		for _, it := range items {
			if it.Kind != kind {
				continue
			}
			if _, ok := picked[sandbox.SnapKey(it.Kind, it.Key)]; !ok {
				continue
			}
			if err := pm.Apply(ctx, tx, it); err != nil {
				return err
			}
			*promoted = append(*promoted, it)
		}
	}
	// La baseline avanza per gli oggetti promossi: da ora il principale li ha uguali alla prova.
	base := env.Baseline
	for _, it := range *promoted {
		k := sandbox.SnapKey(it.Kind, it.Key)
		if o := sbx[k]; o != nil {
			base[k] = o.Hash
		} else {
			delete(base, k)
		}
	}
	if err := sandbox.BindTo(ctx, tx, env.SbxID); err != nil {
		return err
	}
	if err := sandbox.SetBaseline(ctx, tx, base); err != nil {
		return err
	}
	return s.recordPromotion(ctx, tx, env, p, ip, *promoted)
}

// pickPromoteItems controlla che ogni oggetto scelto sia ancora tra le differenze.
func pickPromoteItems(items []sandbox.Item, picks []sandboxPick) (map[string]sandbox.Item, error) {
	byKey := map[string]sandbox.Item{}
	for _, it := range items {
		byKey[sandbox.SnapKey(it.Kind, it.Key)] = it
	}
	picked := map[string]sandbox.Item{}
	for _, pk := range picks {
		it, ok := byKey[sandbox.SnapKey(pk.Kind, pk.Key)]
		if !ok {
			return nil, engine.InvalidCode("validation.sandbox.item_unknown", "items", "«%s» non è tra le differenze: ricarica il confronto", pk.Key)
		}
		picked[sandbox.SnapKey(pk.Kind, pk.Key)] = it
	}
	return picked, nil
}

// recordPromotion scrive lo storico delle promozioni e le due righe di registro, poi riaggancia l'organizzazione di chi chiama.
func (s *Server) recordPromotion(ctx context.Context, tx pgx.Tx, env *sandbox.Env, p *auth.Principal, ip netip.Addr, promoted []sandbox.Item) error {
	list := make([]promotedItem, 0, len(promoted))
	summary := map[string]int{}
	for _, it := range promoted {
		list = append(list, promotedItem{Kind: it.Kind, Key: it.Key, Name: it.Name, Change: it.Change})
		summary[it.Change]++
	}
	if err := sandbox.BindTo(ctx, tx, env.MainID); err != nil {
		return err
	}
	raw, _ := json.Marshal(list)
	if err := sandbox.InsertPromotion(ctx, tx, env.SbxID, env.Member[env.MainID], raw, summary); err != nil {
		return err
	}
	if err := s.sandboxAudit(ctx, tx, env, env.MainID, "sandbox.promote", p, ip, promoteMainAudit{SandboxTenantID: env.SbxID, Items: list}); err != nil {
		return err
	}
	if err := s.sandboxAudit(ctx, tx, env, env.SbxID, "sandbox.promote", p, ip, promoteSandboxAudit{MainTenantID: env.MainID, Items: list}); err != nil {
		return err
	}
	return sandbox.BindTo(ctx, tx, p.TenantID)
}

// sandboxHistory elenca lo storico delle promozioni dalla prova al principale; riservato a chi amministra.
func (s *Server) sandboxHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*historyResponse, error) {
		ctx := r.Context()
		env, err := s.sandboxEnv(ctx, tx, p, shared.ClientIP(r))
		if err != nil {
			return nil, err
		}
		if err := sandbox.BindTo(ctx, tx, env.MainID); err != nil {
			return nil, err
		}
		items, err := sandbox.PromotionHistory(ctx, tx)
		if err != nil {
			return nil, err
		}
		return &historyResponse{Items: items}, sandbox.BindTo(ctx, tx, p.TenantID)
	})
}
