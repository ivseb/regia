package shared

import (
	"cmp"
	"errors"
	"net/http"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/auth"
)

// ActorOf trasferisce al motore l’identità della persona e i suoi permessi, compresi quelli limitati alle unità organizzative.
func ActorOf(r *http.Request, p *auth.Principal) engine.Actor {
	return engine.Actor{AccountID: p.AccountID, MemberID: p.MemberID, Permissions: p.Permissions, Units: p.UnitPermissions, Reach: p.UnitReach, IP: ClientIP(r), Person: true, OnlyApplication: p.ApplicationID}
}

// InTenant richiede una sessione con un tenant attivo; i permessi fini li verifica il motore.
func InTenant(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Authed(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TenantID == "" {
			WriteProblem(w, r, http.StatusForbidden, "tenant.required", "nessun tenant attivo")
			return
		}
		h(w, r, p)
	})
}

// EngineError traduce gli errori del dominio in risposte HTTP.
func (s *State) EngineError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *engine.ValidationError
	var qe *engine.QueryError
	var cc *engine.ErrConfirmChange
	var tr *engine.TypeReadError
	switch {
	case errors.As(err, &tr):
		// Lettura per tipo (engine/type_reads.go): l'elemento c'è, manca il permesso di leggerne il tipo.
		params := map[string]any{"perm": tr.Perm, "type": tr.TypeKey}
		switch tr.TypeKey {
		case "risk":
			WriteProblemParams(w, r, http.StatusForbidden, "element.read_denied.risk", "Questo rischio "+tr.Error()+".", params)
		case "incident":
			WriteProblemParams(w, r, http.StatusForbidden, "element.read_denied.incident", "Questo incidente "+tr.Error()+".", params)
		case "ict_provider":
			WriteProblemParams(w, r, http.StatusForbidden, "element.read_denied.ict_provider", "Questo fornitore "+tr.Error()+".", params)
		default:
			WriteProblemParams(w, r, http.StatusForbidden, "element.read_denied", "Questo elemento "+tr.Error()+".", params)
		}
	case errors.As(err, &qe):
		// Errore della query con la posizione (unità UTF-16), per sottolinearlo nella barra.
		WriteProblemDetails(w, r, Problem{Status: http.StatusUnprocessableEntity, Detail: qe.Msg, Code: cmp.Or(qe.Code, "query.invalid"), Params: qe.Params, Field: "q", Pos: &qe.Pos, End: &qe.End})
	case errors.As(err, &ve):
		problemFieldParams(w, r, http.StatusUnprocessableEntity, cmp.Or(ve.Code, "validation"), ve.Error(), ve.Field, ve.Params)
	case errors.As(err, &cc):
		WriteProblemDetails(w, r, Problem{Status: http.StatusConflict, Detail: cc.Error(), Code: "element.confirm_change", Effects: cc.Effects})
	case errors.Is(err, engine.ErrNotFound):
		WriteProblem(w, r, http.StatusNotFound, "element.not_found", err.Error())
	case errors.Is(err, engine.ErrForbidden):
		WriteProblem(w, r, http.StatusForbidden, "auth.forbidden", err.Error())
	case errors.Is(err, engine.ErrProposalClosed):
		WriteProblem(w, r, http.StatusConflict, "four_eyes.closed", err.Error())
	case errors.Is(err, engine.ErrProposalStale):
		WriteProblem(w, r, http.StatusConflict, "four_eyes.stale", err.Error())
	case errors.Is(err, engine.ErrConflict):
		WriteProblem(w, r, http.StatusConflict, "element.version_conflict", err.Error())
	case errors.Is(err, approval.ErrNotPending), errors.Is(err, approval.ErrNotYourTurn):
		WriteProblem(w, r, http.StatusConflict, "approval.state", err.Error())
	default:
		s.Internal(w, r, err)
	}
}
