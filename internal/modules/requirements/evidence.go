package requirements

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/db"
)

// Verifica automatica dalle evidenze delle pipeline.
// Un requisito con criterio "da evidenza" e una chiave di controllo (verification_check) si
// verifica da solo quando il modulo devsecops riceve un rilascio dell'applicazione con quel
// controllo superato in modalità block. La verifica è firmata come quelle manuali, con
// metodo "automatic" e il raccoglitore (collector) al posto di chi verifica.

// PipelineEvidence è l'evidenza di un rilascio: l'applicazione, la richiesta collegata dal numero di
// change (facoltativa) e le chiavi di controllo che il rilascio soddisfa.
type PipelineEvidence struct {
	ApplicationID string
	// RequestID: se c'è, si verificano solo i requisiti degli impatti di quella richiesta;
	// altrimenti quelli di tutti gli impatti dell'applicazione ancora aperti.
	RequestID string
	// Checks sono le chiavi accettate (es. "secrets", "release.secrets", "secret_scan").
	Checks    []string
	Collector string   // es. "devsecops"
	Note      string   // descrizione leggibile dell'evidenza
	Links     []string // es. la pagina della Release
	Ref       string   // identificativo dell'evidenza (id del rilascio), firmato
}

// AutoVerified è una cella verificata automaticamente.
type AutoVerified struct {
	RequirementKey string `json:"requirement"`
	ImpactKey      string `json:"impact"`
	Check          string `json:"check"`
	VerificationID string `json:"verification_id"`
}

// VerifyFromEvidence verifica le celle aperte (accettate, non ancora verificate né in
// deroga) dei requisiti da evidenza che chiedono uno dei controlli indicati, sugli impatti
// dell'applicazione. Le celle già verificate restano come sono: la funzione è idempotente.
func (s *Service) VerifyFromEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, ev PipelineEvidence) ([]AutoVerified, error) {
	if ev.ApplicationID == "" || len(ev.Checks) == 0 {
		return nil, nil
	}
	if ev.Collector == "" {
		ev.Collector = "devsecops"
	}
	q := reqsql.New(tx)
	cells, err := q.EvidenceCells(ctx, reqsql.EvidenceCellsParams{Checks: ev.Checks, ApplicationID: ev.ApplicationID, RequestID: ev.RequestID})
	if err != nil {
		return nil, err
	}
	links := []string{}
	for _, l := range ev.Links {
		if l != "" && len(links) < 20 {
			links = append(links, l)
		}
	}
	note := ev.Note
	if len(note) > 10000 {
		note = note[:10000]
	}
	out := []AutoVerified{}
	touched := map[string]bool{}
	for _, c := range cells {
		id := db.NewID()
		at := s.Now().UTC().Truncate(time.Microsecond)
		// Mappa di proposito: la firma è l'hash del JSON con le chiavi in ordine alfabetico, e quell'ordine non va cambiato.
		signed, _ := json.Marshal(map[string]any{"verification": id, "requirement": c.RequirementID, "impact": c.ImpactID, "outcome": "verified",
			"method": "automatic", "collector": ev.Collector, "check": c.Check, "evidence": ev.Ref, "note": note, "links": links,
			"at": at.Format(time.RFC3339Nano)})
		sum := sha256.Sum256(signed)
		signature := hex.EncodeToString(sum[:])
		if err := q.InsertAutomaticVerification(ctx, reqsql.InsertAutomaticVerificationParams{ID: id, RequirementID: c.RequirementID, ImpactID: c.ImpactID,
			Collector: ev.Collector, Note: note, Links: links, VerifiedAt: at, Signature: signature}); err != nil {
			return nil, err
		}
		if err := q.MarkCellVerifiedAutomatically(ctx, reqsql.MarkCellVerifiedAutomaticallyParams{RequirementID: c.RequirementID, ImpactID: c.ImpactID,
			VerifiedAt: at, VerificationID: id}); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, c.RequirementID, actor.MemberID, "verification", "verified",
			automaticVerificationActivity{Impact: c.ImpactKey, Signature: signature, Method: "automatic", Check: c.Check, Links: len(links)}, nil); err != nil {
			return nil, err
		}
		if err := audited(ctx, tx, actor, "requirement.verify", TypeKey, c.RequirementID, automaticVerificationAudit{Verification: id, Impact: c.ImpactID,
			Outcome: "verified", Method: "automatic", Collector: ev.Collector, Check: c.Check, Evidence: ev.Ref, Signature: signature}); err != nil {
			return nil, err
		}
		touched[c.RequirementID] = true
		out = append(out, AutoVerified{RequirementKey: c.RequirementKey, ImpactKey: c.ImpactKey, Check: c.Check, VerificationID: id})
	}
	for reqID := range touched {
		if err := s.syncPhase(ctx, tx, actor, reqID); err != nil {
			return nil, err
		}
		if err := s.notifyRole(ctx, tx, actor, reqID, RoleOwner, automaticVerifiedNotice{Event: "verified", Method: "automatic"}); err != nil {
			return nil, err
		}
	}
	return out, nil
}
