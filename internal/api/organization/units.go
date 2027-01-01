package organization

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	elementshttp "regia/internal/api/elements"
	"regia/internal/api/shared"
	"regia/internal/modules/demand"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

type choiceList[T any] struct {
	Items []T `json:"items"`
}

// listOrgUnits elenca le unità dell'albero gestionale, con ricerca nel nome o nel codice (q), massimo di righe (limit) e restrizione a certi identificativi (ids).
func (s *Server) listOrgUnits(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var items []demand.OrgUnit
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		q, limit, ids := shared.SearchParams(r)
		items, err = demand.SearchOrgUnits(r.Context(), tx, shared.LikeEscape(q), limit, ids)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, choiceList[demand.OrgUnit]{Items: items})
}

// createOrgUnit crea un'unità dell'albero gestionale; solo chi amministra l'organizzazione.
// Il tipo non indicato vale reparto; i tipi ammessi sono società, divisione, reparto e programma.
func (s *Server) createOrgUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in demand.OrgUnit
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		in, err = demand.CreateOrgUnit(r.Context(), tx, shared.ActorOf(r, p), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, in)
}

// listMembers elenca le persone dell'organizzazione per sceglierle in un campo, con ricerca per nome (q), massimo di righe (limit) e restrizione a certi identificativi (ids).
// L'email la vedono solo i membri standard; il richiedente del portale, senza una ricerca o voci già scelte, vede solo le persone delle sue richieste.
func (s *Server) listMembers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var items []elementshttp.MemberView
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		q, limit, ids := shared.SearchParams(r)
		// q cerca nel nome, ids restringe a quelle voci, limit 0 = tutti.
		showEmail := p.MemberType == "" || p.MemberType == "standard"
		// Il richiedente del portale non sfoglia l'elenco: senza una ricerca per nome o voci già scelte gli
		// restano le persone delle sue richieste (chi le ha in carico, gli stakeholder, chi vi ha commentato).
		restricted, search := shared.PortalNamesOnly(p, q, ids)
		mine := restricted && !search
		if restricted && search && len(ids) == 0 {
			limit = 20
		}
		var err error
		items, err = admin.MemberChoices(r.Context(), tx, admin.MemberChoiceFilter{Pattern: shared.LikeEscape(q), IDs: ids, Limit: limit,
			ShowEmail: showEmail, OnlyRelated: mine, Viewer: p.MemberID})
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, choiceList[elementshttp.MemberView]{Items: items})
}
