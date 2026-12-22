package governance

import (
	"context"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
)

// Stesso organo, quorum, autorizzazioni e verbale. Il percorso DevSecOps può
// lavorare soltanto con sedute CAB e con change o modelli di change.
func (s *Server) cabScopeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/cab/bodies/{id}/to-ratify", shared.InTenant(s.BodyToRatify))
	mux.HandleFunc("GET /api/v1/devsecops/cab/bodies", shared.InTenant(s.listBodies))
	mux.HandleFunc("POST /api/v1/devsecops/cab/bodies", shared.InTenant(s.createBody))
	mux.HandleFunc("PATCH /api/v1/devsecops/cab/bodies/{id}", shared.InTenant(s.updateBody))
	mux.HandleFunc("GET /api/v1/devsecops/cab/meetings", shared.InTenant(s.listMeetings))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings", shared.InTenant(s.createMeeting))
	mux.HandleFunc("GET /api/v1/devsecops/cab/meetings/{id}", shared.InTenant(s.getMeeting))
	mux.HandleFunc("PATCH /api/v1/devsecops/cab/meetings/{id}", shared.InTenant(s.updateMeeting))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/status", shared.InTenant(s.meetingStatus))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/items", shared.InTenant(s.addMeetingItem))
	mux.HandleFunc("DELETE /api/v1/devsecops/cab/meetings/{id}/items/{element}", shared.InTenant(s.removeMeetingItem))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/items/{element}/decision", shared.InTenant(s.meetingDecision))
	mux.HandleFunc("PUT /api/v1/devsecops/cab/meetings/{id}/attendance", shared.InTenant(s.meetingAttendance))
	mux.HandleFunc("PUT /api/v1/devsecops/cab/meetings/{id}/minutes", shared.InTenant(s.saveMinutes))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/minutes/approve", shared.InTenant(s.approveMinutes))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/compose", shared.InTenant(s.composeMeeting))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/items/{element}/correction", shared.InTenant(s.meetingCorrection))
	mux.HandleFunc("GET /api/v1/devsecops/cab/files/{ref}", shared.InTenant(s.cabFileView))
	mux.HandleFunc("POST /api/v1/devsecops/cab/files/{ref}/review", shared.InTenant(s.cabFileReview))
	mux.HandleFunc("GET /api/v1/devsecops/cab/inbox", shared.InTenant(s.cabInbox))
}

var cabKinds = []string{"cab", "cab_emergency"}

func cabPath(r *http.Request) bool {
	return strings.Contains(r.Pattern, "/devsecops/cab/") || strings.HasPrefix(r.URL.Path, "/api/v1/devsecops/cab/")
}

func cabSubject(kind string) bool { return kind == "change" || kind == "change_model" }

func requireCAB(ctx context.Context, tx pgx.Tx, id string, body bool) error {
	check := devsecops.IsCABMeeting
	if body {
		check = devsecops.IsCABBody
	}
	ok, err := check(ctx, tx, id)
	if err != nil {
		return err
	}
	if !ok {
		return engine.ErrNotFound
	}
	return nil
}

// La verifica a valle è nella stessa transazione dell'operazione, compresa
// l'eventuale composizione automatica dell'ordine del giorno.
func cabResult(v any) error {
	switch m := v.(type) {
	case *governance.Meeting:
		if !slices.Contains(cabKinds, m.BodyKind) {
			return engine.ErrNotFound
		}
		for _, i := range m.Items {
			if !cabSubject(i.TypeKey) {
				return engine.ErrNotFound
			}
		}
		m.Proposals = slices.DeleteFunc(m.Proposals, func(p governance.Proposal) bool { return !cabSubject(p.TypeKey) })
	case *governance.Body:
		if !slices.Contains(cabKinds, m.Kind) {
			return engine.ErrNotFound
		}
	}
	return nil
}
