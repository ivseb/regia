package requirements

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// ReadyInput segnala che la cella è realizzata e pronta per la verifica.
type ReadyInput struct {
	Note string `json:"note"`
}

// Ready: chi realizza (il team dell'impatto, il responsabile del requisito, element.write)
// segna la cella come realizzata; i verificatori ricevono la notifica.
func (s *Service) Ready(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, impactRef string, in ReadyInput) (*View, error) {
	el, c, err := s.cell(ctx, tx, actor, ref, impactRef)
	if err != nil {
		return nil, err
	}
	owner, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleOwner})
	if err != nil {
		return nil, err
	}
	impl, err := implementer(ctx, tx, c.ImpactID, actor.MemberID, nil)
	if err != nil {
		return nil, err
	}
	if !owner && !impl && !actor.Has(rbac.ElementWrite) {
		return nil, engine.ErrForbidden
	}
	switch st := c.status(s.today()); {
	case st == "proposed":
		return nil, engine.InvalidCode("validation.requirements.accept_first", "stage", "il requisito va prima accettato")
	case st != "open":
		return nil, engine.InvalidParams("validation.requirements.cell_already", "status", map[string]any{"status": strings.ToLower(StatusLabels[st])}, "la cella è già %s", strings.ToLower(StatusLabels[st]))
	}
	note := strings.TrimSpace(in.Note)
	if len(note) > 5000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	if err := reqsql.New(tx).MarkCellReady(ctx, reqsql.MarkCellReadyParams{RequirementID: el.ID, ImpactID: c.ImpactID,
		ImplementedBy: sqlval.OptionalString(actor.MemberID), Note: note}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "requirement", "ready", readyActivity{Impact: c.ImpactKey, Note: note}, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "requirement.ready", TypeKey, el.ID, readyAudit{Impact: c.ImpactID}); err != nil {
		return nil, err
	}
	if err := s.syncPhase(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	if err := s.notifyRole(ctx, tx, actor, el.ID, RoleVerifier, toVerifyNotice{Event: "to_verify", Impact: c.ImpactKey, Application: c.Application}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// VerifyInput è la verifica di una cella: esito, evidenze e nota.
type VerifyInput struct {
	Outcome     string   `json:"outcome"` // verified | rejected
	Note        string   `json:"note"`
	Links       []string `json:"links"`
	Attachments []string `json:"attachments"`      // id degli allegati del requisito
	Evidence    string   `json:"evidence_element"` // chiave o id di un elemento (facoltativo)
}

// Verify registra la verifica firmata di una cella. La può fare solo un verificatore del
// requisito che non l'ha realizzata e non fa parte del team dell'impatto (separazione dei
// compiti). Esito positivo: la cella è verificata; negativo (con motivazione): torna da
// realizzare.
func (s *Service) Verify(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, impactRef string, in VerifyInput) (*View, error) {
	el, c, err := s.cell(ctx, tx, actor, ref, impactRef)
	if err != nil {
		return nil, err
	}
	in.Note = strings.TrimSpace(in.Note)
	if err := s.authorizeVerify(ctx, tx, actor, el, c, in); err != nil {
		return nil, err
	}
	links, atts, evidenceID, err := s.verifyEvidence(ctx, tx, actor, el, in)
	if err != nil {
		return nil, err
	}
	if err := s.signVerification(ctx, tx, actor, c, in, links, atts, evidenceID); err != nil {
		return nil, err
	}
	if err := s.syncPhase(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	members := []string{sqlval.Deref(c.ImplementedByID)}
	if err := s.notifyRole(ctx, tx, actor, el.ID, RoleOwner, verifiedNotice{Event: in.Outcome, Impact: c.ImpactKey}, members...); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// signVerification scrive la verifica firmata di una cella, ne aggiorna l'avanzamento e lascia traccia nella storia e
// nel registro. I controlli su chi verifica e sull'evidenza li ha già fatti chi la chiama (Verify, bulkVerify).
func (s *Service) signVerification(ctx context.Context, tx pgx.Tx, actor engine.Actor, c *cellRow, in VerifyInput,
	links []string, atts []reqsql.RequirementAttachmentsRow, evidenceID string) error {
	q := reqsql.New(tx)
	id := db.NewID()
	at := s.Now().UTC().Truncate(time.Microsecond)
	// Firma: SHA-256 del contenuto verificato, di chi lo firma e del momento.
	attIDs, attSHA := make([]string, len(atts)), make([]string, len(atts))
	for i, a := range atts {
		attIDs[i], attSHA[i] = a.ID, a.Sha256
	}
	// Mappa di proposito: la firma è l'hash del JSON con le chiavi in ordine alfabetico, e quell'ordine non va cambiato.
	signed, _ := json.Marshal(map[string]any{"verification": id, "requirement": c.ReqID, "impact": c.ImpactID, "outcome": in.Outcome,
		"note": in.Note, "links": links, "attachments": attSHA, "evidence": evidenceID, "verifier": actor.MemberID,
		"at": at.Format(time.RFC3339Nano)})
	sum := sha256.Sum256(signed)
	signature := hex.EncodeToString(sum[:])
	if err := q.InsertVerification(ctx, reqsql.InsertVerificationParams{ID: id, RequirementID: c.ReqID, ImpactID: c.ImpactID, Outcome: in.Outcome,
		Note: in.Note, Links: links, AttachmentIds: attIDs, EvidenceElementID: sqlval.OptionalString(evidenceID),
		VerifiedBy: sqlval.OptionalString(actor.MemberID), VerifiedAt: at, Signature: signature}); err != nil {
		return err
	}
	var err error
	if in.Outcome == "verified" {
		err = q.MarkCellVerified(ctx, reqsql.MarkCellVerifiedParams{RequirementID: c.ReqID, ImpactID: c.ImpactID,
			VerifiedBy: sqlval.OptionalString(actor.MemberID), VerifiedAt: at, VerificationID: id})
	} else {
		err = q.MarkCellRejected(ctx, reqsql.MarkCellRejectedParams{RequirementID: c.ReqID, ImpactID: c.ImpactID, VerificationID: id})
	}
	if err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, c.ReqID, actor.MemberID, "verification", in.Outcome,
		verificationActivity{Impact: c.ImpactKey, Signature: signature, Links: len(links), Attachments: len(atts)}, nil); err != nil {
		return err
	}
	return audited(ctx, tx, actor, "requirement.verify", TypeKey, c.ReqID, verificationAudit{Verification: id, Impact: c.ImpactID,
		Outcome: in.Outcome, Signature: signature, Attachments: attSHA, Evidence: evidenceID})
}

// authorizeVerify decide se chi agisce può verificare la cella: verificatore che non l'ha realizzata, oppure chi amministra l'organizzazione (con motivazione e traccia).
func (s *Service) authorizeVerify(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c *cellRow, in VerifyInput) error {
	verifier, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleVerifier})
	if err != nil {
		return err
	}
	impl, err := implementer(ctx, tx, c.ImpactID, actor.MemberID, c.ImplementedByID)
	if err != nil {
		return err
	}
	// Chi amministra l'organizzazione verifica d'ufficio, anche senza il ruolo o avendo realizzato, con
	// la motivazione nella nota (engine/by_admin.go); chi verifica lo sa.
	byAdmin := (!verifier || impl) && engine.ActsAsAdmin(actor)
	if !verifier && !byAdmin {
		return engine.ErrForbidden
	}
	if impl && !byAdmin {
		return errSoD
	}
	if st := c.status(s.today()); st != "to_verify" {
		return engine.InvalidParams("validation.requirements.cell_not_ready", "status", map[string]any{"status": strings.ToLower(StatusLabels[st])}, "si verifica una cella pronta per la verifica (ora è %s)", strings.ToLower(StatusLabels[st]))
	}
	if byAdmin {
		ids, names, err := engine.RoleHolders(ctx, tx, el.ID, []string{RoleVerifier})
		if err != nil {
			return err
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "requirement.verify", ElementID: el.ID,
			InPlaceOf: engine.InPlaceOfRole(names, "i verificatori del requisito"), Members: ids, Reason: in.Note, NeedReason: true,
			Extra: map[string]any{"impact": c.ImpactKey, "outcome": in.Outcome, "separation": impl}}); err != nil {
			return err
		}
	}
	return nil
}

// verifyEvidence controlla l'esito e la nota, e raccoglie le evidenze della verifica: link, allegati del requisito ed elemento collegato.
func (s *Service) verifyEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in VerifyInput) ([]string, []reqsql.RequirementAttachmentsRow, string, error) {
	switch in.Outcome {
	case "verified":
	case "rejected":
		if in.Note == "" {
			return nil, nil, "", engine.Required("note", "per una verifica non superata serve la motivazione")
		}
	default:
		return nil, nil, "", engine.InvalidValue("outcome", "esito non ammesso (verified, rejected)")
	}
	if len(in.Note) > 10000 {
		return nil, nil, "", engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	links, err := evidenceLinks(in.Links)
	if err != nil {
		return nil, nil, "", err
	}
	if len(links) > 20 || len(in.Attachments) > 20 {
		return nil, nil, "", engine.InvalidCode("validation.requirements.evidence_too_many", "evidence", "al massimo 20 link e 20 allegati per verifica")
	}
	q := reqsql.New(tx)
	var atts []reqsql.RequirementAttachmentsRow
	if len(in.Attachments) > 0 {
		var err error
		if atts, err = q.RequirementAttachments(ctx, reqsql.RequirementAttachmentsParams{ElementID: el.ID, Ids: in.Attachments}); err != nil {
			return nil, nil, "", err
		}
		if len(atts) != len(slices.Compact(slices.Sorted(slices.Values(in.Attachments)))) {
			return nil, nil, "", engine.InvalidCode("validation.requirements.attachments_not_of_requirement", "attachments", "gli allegati devono essere del requisito")
		}
	}
	var evidenceID string
	if strings.TrimSpace(in.Evidence) != "" {
		ev, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(in.Evidence))
		if err != nil {
			return nil, nil, "", engine.NotFound("evidence_element", "", "elemento dell'evidenza inesistente")
		}
		evidenceID = ev.ID
	}
	if in.Outcome == "verified" && in.Note == "" && len(links) == 0 && len(atts) == 0 && evidenceID == "" {
		return nil, nil, "", engine.Required("evidence", "serve almeno un'evidenza: una nota, un link, un allegato o un elemento")
	}
	return links, atts, evidenceID, nil
}

// evidenceLinks pulisce i link dell'evidenza e accetta solo indirizzi http o https.
func evidenceLinks(in []string) ([]string, error) {
	links := []string{}
	for _, l := range in {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		u, err := url.Parse(l)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(l) > 2000 {
			return nil, engine.InvalidValue("links", "link non valido: %s (serve http o https)", l)
		}
		links = append(links, l)
	}
	return links, nil
}

// errSoD: separazione dei compiti sulla verifica.
var errSoD = fmt.Errorf("%w: separazione dei compiti, chi realizza il requisito (o fa parte del team dell'impatto) non lo verifica", engine.ErrForbidden)
