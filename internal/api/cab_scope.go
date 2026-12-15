package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance"
)

// Stesso organo, quorum, autorizzazioni e verbale. Il percorso DevSecOps può
// lavorare soltanto con sedute CAB e con change o modelli di change.
func (s *Server) cabScopeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/cab/bodies/{id}/to-ratify", inTenant(s.bodyToRatify))
	mux.HandleFunc("GET /api/v1/devsecops/cab/bodies", inTenant(s.listBodies))
	mux.HandleFunc("POST /api/v1/devsecops/cab/bodies", inTenant(s.createBody))
	mux.HandleFunc("PATCH /api/v1/devsecops/cab/bodies/{id}", inTenant(s.updateBody))
	mux.HandleFunc("GET /api/v1/devsecops/cab/meetings", inTenant(s.listMeetings))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings", inTenant(s.createMeeting))
	mux.HandleFunc("GET /api/v1/devsecops/cab/meetings/{id}", inTenant(s.getMeeting))
	mux.HandleFunc("PATCH /api/v1/devsecops/cab/meetings/{id}", inTenant(s.updateMeeting))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/status", inTenant(s.meetingStatus))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/items", inTenant(s.addMeetingItem))
	mux.HandleFunc("DELETE /api/v1/devsecops/cab/meetings/{id}/items/{element}", inTenant(s.removeMeetingItem))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/items/{element}/decision", inTenant(s.meetingDecision))
	mux.HandleFunc("PUT /api/v1/devsecops/cab/meetings/{id}/attendance", inTenant(s.meetingAttendance))
	mux.HandleFunc("PUT /api/v1/devsecops/cab/meetings/{id}/minutes", inTenant(s.saveMinutes))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/minutes/approve", inTenant(s.approveMinutes))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/compose", inTenant(s.composeMeeting))
	mux.HandleFunc("POST /api/v1/devsecops/cab/meetings/{id}/items/{element}/correction", inTenant(s.meetingCorrection))
	mux.HandleFunc("GET /api/v1/devsecops/cab/files/{ref}", inTenant(s.cabFileView))
	mux.HandleFunc("POST /api/v1/devsecops/cab/files/{ref}/review", inTenant(s.cabFileReview))
	mux.HandleFunc("GET /api/v1/devsecops/cab/inbox", inTenant(s.cabInbox))
}

var cabKinds = []string{"cab", "cab_emergency", "cab_emergenza"}

func cabPath(r *http.Request) bool {
	return strings.Contains(r.Pattern, "/devsecops/cab/") || strings.HasPrefix(r.URL.Path, "/api/v1/devsecops/cab/")
}
func cabSubject(kind string) bool { return kind == "change" || kind == "change_model" }

func requireCAB(ctx context.Context, tx pgx.Tx, id string, body bool) error {
	var ok bool
	q := `select exists(select 1 from meetings m join governance_bodies b on b.tenant_id=m.tenant_id and b.id=m.body_id
 where m.id::text=$1 and b.kind=any($2) and not exists(
 select 1 from meeting_items i join elements e on e.tenant_id=i.tenant_id and e.id=i.element_id
 join element_types t on t.tenant_id=e.tenant_id and t.id=e.type_id
 where i.meeting_id=m.id and t.key not in ('change','change_model')))`
	if body {
		q = `select exists(select 1 from governance_bodies where id::text=$1 and kind=any($2))`
	}
	if err := tx.QueryRow(ctx, q, id, cabKinds).Scan(&ok); err != nil {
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
