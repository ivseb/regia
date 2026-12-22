package suppliers

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/change"
	"regia/internal/modules/sectest"
	"regia/internal/modules/suppliers"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// L'incarico è un canale separato dal perimetro applicativo del fornitore.
// Ai destinatari non si restituiscono neppure i riferimenti degli elementi interni.
func (s *Server) supplierSecurityRoutes(mux *http.ServeMux) {
	if s.SecurityTests == nil || s.Change == nil {
		return
	}
	const atTest = "/api/v1/security-tests/{ref}/supplier-work"
	const portal = "/api/v1/supplier-portal/security-work"
	mux.HandleFunc("GET "+atTest, shared.InTenant(s.securityWork))
	mux.HandleFunc("POST "+atTest, shared.InTenant(s.createSecurityWork))
	mux.HandleFunc("POST "+atTest+"/{id}/{decision}", shared.InTenant(s.reviewSecurityWork))
	mux.HandleFunc("GET "+portal, shared.InTenant(s.externalWork))
	mux.HandleFunc("POST "+portal+"/{id}/{decision}", shared.InTenant(s.deliverWork))
	mux.HandleFunc("GET /api/v1/changes/{ref}/external-reports", shared.InTenant(s.approvedReports))
}

type workOption = suppliers.WorkOption

type internalWork = suppliers.InternalWork

func securityWorkAllowed(ctx context.Context, tx pgx.Tx, p *auth.Principal) error {
	focus, features, err := shared.CveFocus(ctx, tx, p)
	if err != nil {
		return err
	}
	if focus && (!slices.Contains(features, "security_tests") || !slices.Contains(features, "changes")) {
		return engine.ErrNotFound
	}
	return nil
}

func (s *Server) workTest(r *http.Request, tx pgx.Tx, p *auth.Principal) (*sectest.View, error) {
	if err := securityWorkAllowed(r.Context(), tx, p); err != nil {
		return nil, err
	}
	v, err := s.SecurityTests.View(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	if err != nil {
		return nil, err
	}
	if !v.Can.Findings {
		return nil, engine.ErrForbidden
	}
	return v, nil
}

func (s *Server) workRecords(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, atChange bool) ([]internalWork, error) {
	records, err := suppliers.WorkRecords(ctx, tx, id, atChange)
	if err != nil {
		return nil, err
	}
	// Più incarichi puntano spesso allo stesso collaudo o cambiamento: la lettura si controlla una volta sola.
	out, readable := []internalWork{}, map[string]bool{}
	for _, rec := range records {
		ok, seen := readable[rec.OtherID]
		if !seen {
			if ok, err = s.Engine.CanRead(ctx, tx, a, rec.OtherID); err != nil {
				return nil, err
			}
			readable[rec.OtherID] = ok
		}
		if ok {
			out = append(out, rec)
		}
	}
	return out, nil
}

// securityWork elenca gli incarichi affidati ai fornitori su un collaudo di sicurezza, con le persone attive a cui affidarli e i cambiamenti collegati.
func (s *Server) securityWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	w.Header().Set("Cache-Control", "private, no-store")
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx, a := r.Context(), shared.ActorOf(r, p)
		test, err := s.workTest(r, tx, p)
		if err != nil {
			return nil, err
		}
		history, err := s.workRecords(ctx, tx, a, test.ID, false)
		if err != nil {
			return nil, err
		}
		people, err := suppliers.ActivePeople(ctx, tx)
		if err != nil {
			return nil, err
		}
		candidates, err := suppliers.LinkedChanges(ctx, tx, test.ID)
		if err != nil {
			return nil, err
		}
		choices := []workOption{}
		for _, c := range candidates {
			ok, err := s.Engine.CanRead(ctx, tx, a, c.ID)
			if err != nil {
				return nil, err
			}
			if ok {
				choices = append(choices, c)
			}
		}
		return securityWorkView{Items: history, People: people, Changes: choices}, nil
	})
}

func workAudit(ctx context.Context, tx pgx.Tx, r *http.Request, p *auth.Principal, action, id, testID string) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "sectest.supplier." + action, EntityType: "security_test", EntityID: testID,
		ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r)}, workAssignmentAudit{AssignmentID: id})
}

func validateWorkText(field, text string, max int, required bool) error {
	if required && text == "" {
		return engine.Required(field, "il testo è obbligatorio")
	}
	if utf8.RuneCountInString(text) > max {
		return engine.TooLong(field, max, "testo troppo lungo")
	}
	return nil
}

// createSecurityWork affida a una persona di un fornitore un incarico su un collaudo di sicurezza, legato a un cambiamento, con ambito, materiali e scadenza (futura, entro 366 giorni).
// Se il collaudo è concluso o l'incarico esiste già risponde con un conflitto.
func (s *Server) createSecurityWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ChangeID  string    `json:"change_id"`
		MemberID  string    `json:"member_id"`
		Scope     string    `json:"scope"`
		Materials string    `json:"materials"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		test, err := s.workTest(r, tx, p)
		if err != nil {
			return nil, err
		}
		if test.Stage == sectest.StageConcluded {
			return nil, engine.ErrConflict
		}
		in.Scope, in.Materials = strings.TrimSpace(in.Scope), strings.TrimSpace(in.Materials)
		if err := validateWorkText("scope", in.Scope, 2000, true); err != nil {
			return nil, err
		}
		if err := validateWorkText("materials", in.Materials, 10000, false); err != nil {
			return nil, err
		}
		now := time.Now()
		if !in.ExpiresAt.After(now) || in.ExpiresAt.After(now.Add(366*24*time.Hour)) {
			return nil, engine.InvalidValue("expires_at", "scadenza futura entro 366 giorni")
		}
		if !engine.IsUUID(in.MemberID) || !engine.IsUUID(in.ChangeID) {
			return nil, engine.ErrNotFound
		}
		ch, err := s.Engine.Get(ctx, tx, shared.ActorOf(r, p), in.ChangeID)
		if err != nil {
			return nil, err
		}
		if ch.TypeKey != change.TypeKey {
			return nil, engine.ErrNotFound
		}
		// Serializza anche il doppio invio della scheda.
		if err := suppliers.LockSecurityTest(ctx, tx, test.ID); err != nil {
			return nil, err
		}
		id, err := suppliers.CreateWork(ctx, tx, in.MemberID, test.ID, ch.ID, in.Scope, in.Materials, in.ExpiresAt, p.MemberID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrConflict
		}
		if err != nil {
			return nil, err
		}
		return createdID{ID: id}, workAudit(ctx, tx, r, p, "assign", id, test.ID)
	})
}

// reviewSecurityWork approva o revoca (`decision`: `approve` o `revoke`) un incarico ancora aperto di un collaudo di sicurezza. Se non è più aperto risponde con un conflitto.
func (s *Server) reviewSecurityWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		test, err := s.workTest(r, tx, p)
		if err != nil {
			return nil, err
		}
		id, decision := r.PathValue("id"), r.PathValue("decision")
		if !engine.IsUUID(id) {
			return nil, engine.ErrNotFound
		}
		changeID, err := suppliers.LockWorkChange(ctx, tx, id, test.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		if _, err := s.Engine.Get(ctx, tx, shared.ActorOf(r, p), changeID); err != nil {
			return nil, err
		}
		if decision != "approve" && decision != "revoke" {
			return nil, engine.ErrNotFound
		}
		changed, err := suppliers.ReviewWork(ctx, tx, id, test.ID, p.MemberID, decision == "approve")
		if err != nil {
			return nil, err
		}
		if changed != 1 {
			return nil, engine.ErrConflict
		}
		return nil, workAudit(ctx, tx, r, p, decision, id, test.ID)
	})
}

// approvedReports elenca gli incarichi approvati di un cambiamento, con i rapporti consegnati dai fornitori.
// Servono `element.read` e `devsecops.vuln` (o `tenant.admin`); senza, l'elenco è vuoto.
func (s *Server) approvedReports(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	w.Header().Set("Cache-Control", "private, no-store")
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx, a := r.Context(), shared.ActorOf(r, p)
		if err := securityWorkAllowed(ctx, tx, p); err != nil {
			return nil, err
		}
		el, err := s.Engine.Get(ctx, tx, a, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if el.TypeKey != change.TypeKey {
			return nil, engine.ErrNotFound
		}
		if !a.Has(rbac.ElementRead) || (!a.Has(rbac.DevsecopsVuln) && !a.Has(rbac.TenantAdmin)) {
			return itemsResponse[internalWork]{Items: []internalWork{}}, nil
		}
		records, err := s.workRecords(ctx, tx, a, el.ID, true)
		return itemsResponse[internalWork]{Items: records}, err
	})
}

// externalWork elenca gli incarichi di collaudo attivi della persona del fornitore che chiama. Solo per i fornitori.
func (s *Server) externalWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := suppliers.ExternalWork(r.Context(), tx, p.MemberID)
		return externalWorkView{Items: items, Now: time.Now().UTC()}, err
	})
}

// deliverWork prende in carico (`decision`: `take`) o consegna con il rapporto (`return`) un incarico di collaudo del fornitore che chiama. Solo per i fornitori.
func (s *Server) deliverWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	var in struct {
		Report string `json:"report"`
	}
	decision, id := r.PathValue("decision"), r.PathValue("id")
	if decision == "return" && !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		var testID string
		var err error
		switch decision {
		case "take":
			testID, err = suppliers.TakeWork(ctx, tx, p.MemberID, id)
		case "return":
			in.Report = strings.TrimSpace(in.Report)
			if err := validateWorkText("report", in.Report, 30000, true); err != nil {
				return nil, err
			}
			testID, err = suppliers.ReturnWork(ctx, tx, p.MemberID, id, in.Report)
		default:
			return nil, engine.ErrNotFound
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		return nil, workAudit(ctx, tx, r, p, decision, id, testID)
	})
}
