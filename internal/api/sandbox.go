package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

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
	mux.HandleFunc("GET /api/v1/sandbox", inTenant(s.sandboxState))
	mux.HandleFunc("POST /api/v1/sandbox", can(rbac.TenantAdmin, s.sandboxCreate))
	mux.HandleFunc("POST /api/v1/sandbox/recreate", can(rbac.TenantAdmin, s.sandboxRecreate))
	mux.HandleFunc("GET /api/v1/sandbox/diff", can(rbac.TenantAdmin, s.sandboxDiff))
	mux.HandleFunc("POST /api/v1/sandbox/promote", can(rbac.TenantAdmin, s.sandboxPromote))
	mux.HandleFunc("GET /api/v1/sandbox/promotions", can(rbac.TenantAdmin, s.sandboxHistory))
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

func (s *Server) sandboxAudit(ctx context.Context, tx pgx.Tx, env *sandbox.Env, tenantID, action string, p *auth.Principal, ip netip.Addr, payload map[string]any) error {
	if err := sandbox.BindTo(ctx, tx, tenantID); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "sandbox", EntityID: tenantID, Payload: payload,
		ActorAccountID: p.AccountID, ActorMemberID: env.Member[tenantID], IP: ip})
}

// ---------------------------------------------------------------------
// Stato
// ---------------------------------------------------------------------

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

func (s *Server) sandboxState(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sandboxState, error) {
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

// ---------------------------------------------------------------------
// Crea e ricrea
// ---------------------------------------------------------------------

func (s *Server) sandboxCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Sample bool `json:"sample"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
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
	err := s.db.InTenant(ctx, p.TenantID, dbRO, func(tx pgx.Tx) error {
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
		s.engineError(w, r, err)
		return
	}
	currency, err = sandbox.BaseCurrency(ctx, s.db.Owner, p.TenantID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	base := mainSlug
	if len(base) > 57 {
		base = strings.TrimRight(base[:57], "-")
	}
	created, err := tenant.Create(ctx, s.db, tenant.CreateInput{Slug: base + "-prova", Name: mainName + " (prova)", AdminEmail: p.Email,
		AdminName: p.DisplayName, BaseCurrency: currency, Language: lang})
	if errors.Is(err, tenant.ErrSlugTaken) {
		s.engineError(w, r, engine.InvalidCode("validation.sandbox.slug_taken", "sandbox", "esiste già un tenant con l'identificativo della prova"))
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	ip := clientIP(r)
	err = s.db.InTenant(ctx, p.TenantID, dbRW, func(tx pgx.Tx) error {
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
		pl := map[string]any{"sandbox_tenant_id": created.TenantID, "sample": in.Sample, "objects": len(snap)}
		if err := s.sandboxAudit(ctx, tx, env, created.TenantID, "sandbox.create", p, ip, map[string]any{"main_tenant_id": p.TenantID, "sample": in.Sample}); err != nil {
			return err
		}
		return s.sandboxAudit(ctx, tx, env, p.TenantID, "sandbox.create", p, ip, pl)
	})
	if err != nil {
		// Si toglie il tenant appena creato: senza collegamento non servirebbe a niente.
		_ = sandbox.DeleteTenant(context.WithoutCancel(ctx), s.db.Owner, created.TenantID)
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"tenant_id": created.TenantID, "slug": base + "-prova"})
}

func baselineOf(snap sandbox.Snap) map[string]string {
	out := make(map[string]string, len(snap))
	for k, o := range snap {
		out[k] = o.Hash
	}
	return out
}

func (s *Server) sandboxRecreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	ip := clientIP(r)
	var out map[string]any
	err := s.db.InTenant(ctx, p.TenantID, dbRW, func(tx pgx.Tx) error {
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
		pl := map[string]any{"sandbox_tenant_id": env.SbxID, "objects": len(snap)}
		if err := s.sandboxAudit(ctx, tx, env, env.SbxID, "sandbox.recreate", p, ip, map[string]any{"main_tenant_id": env.MainID}); err != nil {
			return err
		}
		if err := s.sandboxAudit(ctx, tx, env, env.MainID, "sandbox.recreate", p, ip, pl); err != nil {
			return err
		}
		out = map[string]any{"objects": len(snap)}
		return sandbox.BindTo(ctx, tx, p.TenantID)
	})
	if errors.Is(err, sandbox.ErrPublishedScorecard) {
		const code = "conflict.sandbox_scorecard"
		writeProblem(w, r, http.StatusConflict, code, i18n.Tc(ctx, code))
		return
	}
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------------------------------------------------------------------
// Confronto, promozione, storico
// ---------------------------------------------------------------------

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

func (s *Server) sandboxDiff(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sandboxDiffOut, error) {
		ctx := r.Context()
		env, err := s.sandboxEnv(ctx, tx, p, clientIP(r))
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
		lang := i18n.Lang(langCtx(ctx, tx, p))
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

func (s *Server) sandboxPromote(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []sandboxPick `json:"items"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Items) == 0 {
		s.engineError(w, r, engine.InvalidCode("validation.sandbox.nothing_selected", "items", "scegli almeno un oggetto da promuovere"))
		return
	}
	ctx := r.Context()
	ip := clientIP(r)
	var promoted []sandbox.Item
	err := s.db.InTenant(ctx, p.TenantID, dbRW, func(tx pgx.Tx) error {
		env, err := s.sandboxEnv(ctx, tx, p, ip)
		if err != nil {
			return err
		}
		items, sbx, err := s.diffNow(ctx, tx, env)
		if err != nil {
			return err
		}
		byKey := map[string]sandbox.Item{}
		for _, it := range items {
			byKey[sandbox.SnapKey(it.Kind, it.Key)] = it
		}
		picked := map[string]sandbox.Item{}
		for _, pk := range in.Items {
			it, ok := byKey[sandbox.SnapKey(pk.Kind, pk.Key)]
			if !ok {
				return engine.InvalidCode("validation.sandbox.item_unknown", "items", "«%s» non è tra le differenze: ricarica il confronto", pk.Key)
			}
			picked[sandbox.SnapKey(pk.Kind, pk.Key)] = it
		}
		pm := &sandbox.Promoter{Eng: s.eng, Env: env, Sbx: sbx, ActorMain: env.Actor[env.MainID], ActorSbx: env.Actor[env.SbxID],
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
				promoted = append(promoted, it)
			}
		}
		// La baseline avanza per gli oggetti promossi: da ora il principale li ha uguali alla prova.
		base := env.Baseline
		for _, it := range promoted {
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
		list := make([]map[string]string, 0, len(promoted))
		summary := map[string]int{}
		for _, it := range promoted {
			list = append(list, map[string]string{"kind": it.Kind, "key": it.Key, "name": it.Name, "change": it.Change})
			summary[it.Change]++
		}
		if err := sandbox.BindTo(ctx, tx, env.MainID); err != nil {
			return err
		}
		raw, _ := json.Marshal(list)
		if err := sandbox.InsertPromotion(ctx, tx, env.SbxID, env.Member[env.MainID], raw, summary); err != nil {
			return err
		}
		if err := s.sandboxAudit(ctx, tx, env, env.MainID, "sandbox.promote", p, ip, map[string]any{"sandbox_tenant_id": env.SbxID, "items": list}); err != nil {
			return err
		}
		if err := s.sandboxAudit(ctx, tx, env, env.SbxID, "sandbox.promote", p, ip, map[string]any{"main_tenant_id": env.MainID, "items": list}); err != nil {
			return err
		}
		return sandbox.BindTo(ctx, tx, p.TenantID)
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"promoted": promoted})
}

func (s *Server) sandboxHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		ctx := r.Context()
		env, err := s.sandboxEnv(ctx, tx, p, clientIP(r))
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
		return map[string]any{"items": items}, sandbox.BindTo(ctx, tx, p.TenantID)
	})
}
