package admin

import (
	"net/http"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

// maxGroupImportBody limita il corpo dell'importazione dei gruppi.
const maxGroupImportBody = 1 << 20

// adminSetGroupUnit fa arrivare le persone del gruppo da un'unità dell'organigramma; con unit_id vuoto il gruppo torna a mano e chi c'è resta.
func (s *Server) adminSetGroupUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		UnitID     string `json:"unit_id"`
		IncludeSub bool   `json:"include_sub"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.SetGroupUnit(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in.UnitID, in.IncludeSub); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminPreviewGroupUnit dice chi entrerebbe nel gruppo e chi ne uscirebbe prendendo le persone da un'unità, senza cambiare nulla.
func (s *Server) adminPreviewGroupUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	out, err := s.Administration.Admin.PreviewGroupUnit(r.Context(), p.TenantID, r.PathValue("id"), q.Get("unit_id"), q.Get("include_sub") == "true")
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

type groupImportBody struct {
	CSV    string `json:"csv"`
	SHA256 string `json:"sha256"`
}

// adminGroupImportPreview mostra l'esito di un'importazione di gruppi da CSV senza salvare nulla.
func (s *Server) adminGroupImportPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.groupImport(w, r, p, false)
}

// adminGroupImportConfirm importa i gruppi da CSV; serve l'impronta SHA-256 del file mostrato in anteprima.
func (s *Server) adminGroupImportConfirm(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.groupImport(w, r, p, true)
}

func (s *Server) groupImport(w http.ResponseWriter, r *http.Request, p *auth.Principal, apply bool) {
	var in groupImportBody
	if !shared.DecodeJSONLimit(w, r, &in, maxGroupImportBody) {
		return
	}
	out, err := s.Administration.Admin.ImportGroups(r.Context(), shared.AdminActor(r, p), in.CSV, in.SHA256, apply)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}
