package requirements

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/sqlval"
)

// bulkVerify firma in una volta la verifica di tutte le celle pronte di cui la persona è verificatrice, con la stessa
// nota (l'evidenza) e lo stesso collegamento. Ogni cella ha la sua verifica firmata, come quella singola (Verify). Non
// passano le celle che ha realizzato lei o il suo team, e quelle il cui criterio chiede una prova precisa: lì una nota
// non basta. In anteprima conta soltanto.
func (s *Service) bulkVerify(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BulkActionInput, run *bulkRun, el *engine.Element, sel []cellRow) error {
	links, err := evidenceLinks([]string{in.Link})
	if err != nil {
		return err
	}
	if in.Note == "" && !in.DryRun {
		return engine.Required("note", "scrivi che cosa hai controllato: la nota resta come evidenza")
	}
	rows, byAdmin, err := s.verifiableRows(ctx, tx, actor, run, sel)
	if err != nil {
		return err
	}
	if !in.DryRun {
		if rows, err = lockReady(ctx, tx, run, rows); err != nil {
			return err
		}
	}
	for _, r := range rows {
		run.res.Done = append(run.res.Done, run.line(r, "", ""))
		run.byAdmin = run.byAdmin || byAdmin[r.ReqID+r.ImpactID]
	}
	if in.DryRun || len(rows) == 0 {
		return nil
	}
	if run.byAdmin {
		if err := recordBulkVerifyByAdmin(ctx, tx, actor, in, el, rows, byAdmin); err != nil {
			return err
		}
	}
	touched := []string{}
	for i := range rows {
		if err := s.signVerification(ctx, tx, actor, &rows[i], VerifyInput{Outcome: "verified", Note: in.Note}, links, nil, ""); err != nil {
			return err
		}
		if !slices.Contains(touched, rows[i].ReqID) {
			touched = append(touched, rows[i].ReqID)
		}
	}
	for _, id := range touched {
		if err := s.syncPhase(ctx, tx, actor, id); err != nil {
			return err
		}
	}
	return notifyBulkVerified(ctx, tx, actor, el, rows, touched)
}

// proofNeeded dice perché una cella non si verifica con una nota: il suo criterio chiede una prova precisa.
func proofNeeded(method string) string {
	switch method {
	case "pentest", "audit":
		return SkipNeedsTest
	case "evidence":
		return SkipNeedsCheck
	}
	return ""
}

// verifiableRows tiene le celle pronte che la persona può verificare e mette le altre tra quelle lasciate fuori, con gli
// stessi controlli di authorizeVerify. byAdmin segna le celle (requisito e impatto) che verifica d'ufficio.
func (s *Service) verifiableRows(ctx context.Context, tx pgx.Tx, actor engine.Actor, run *bulkRun, sel []cellRow) (rows []cellRow, byAdmin map[string]bool, err error) {
	ready, ids := []cellRow{}, []string{}
	for _, r := range sel {
		if r.hasCell() && r.status(s.today()) == "to_verify" {
			ready, ids = append(ready, r), append(ids, r.ReqID)
		}
	}
	mine, err := engine.HasRoleAmong(ctx, tx, ids, actor.MemberID, []string{RoleVerifier})
	if err != nil {
		return nil, nil, err
	}
	teams := map[string]bool{}
	byAdmin = map[string]bool{}
	for _, r := range ready {
		team, seen := teams[r.ImpactID]
		if !seen {
			if team, err = implementer(ctx, tx, r.ImpactID, actor.MemberID, nil); err != nil {
				return nil, nil, err
			}
			teams[r.ImpactID] = team
		}
		verifier := slices.Contains(mine, r.ReqID)
		impl := team || (r.ImplementedByID != nil && *r.ImplementedByID == actor.MemberID)
		admin := (!verifier || impl) && engine.ActsAsAdmin(actor)
		switch {
		case run.excl[strings.ToUpper(r.ReqKey)]:
			run.skip(r, SkipExcluded)
		case proofNeeded(r.Method) != "":
			run.skip(r, proofNeeded(r.Method))
		case !verifier && !admin:
			run.skip(r, SkipNotVerifier)
		case impl && !admin:
			run.skip(r, SkipSoD)
		default:
			rows = append(rows, r)
			byAdmin[r.ReqID+r.ImpactID] = admin
		}
	}
	return rows, byAdmin, nil
}

// lockReady blocca le celle e tiene quelle ancora pronte: nel frattempo qualcuno può averle verificate o riaperte.
func lockReady(ctx context.Context, tx pgx.Tx, run *bulkRun, rows []cellRow) ([]cellRow, error) {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.CellID
	}
	still, err := reqsql.New(tx).LockReadyCells(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := []cellRow{}
	for _, r := range rows {
		if !slices.Contains(still, r.CellID) {
			run.skip(r, SkipNotAllowed)
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// recordBulkVerifyByAdmin: una traccia sola per tutte le celle verificate d'ufficio, con un avviso a chi doveva farlo.
func recordBulkVerifyByAdmin(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BulkActionInput, el *engine.Element, rows []cellRow, byAdmin map[string]bool) error {
	var members, names []string
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.ReqID] || !byAdmin[r.ReqID+r.ImpactID] {
			continue
		}
		seen[r.ReqID] = true
		ids, who, err := engine.RoleHolders(ctx, tx, r.ReqID, []string{RoleVerifier})
		if err != nil {
			return err
		}
		for i, id := range ids {
			if !slices.Contains(members, id) {
				members, names = append(members, id), append(names, who[i])
			}
		}
	}
	return engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "requirement.verify_bulk", ElementID: el.ID,
		InPlaceOf: engine.InPlaceOfRole(names, "i verificatori dei requisiti"), Members: members, Reason: in.Note, NeedReason: true})
}

// notifyBulkVerified avvisa una volta sola ogni persona che realizza i requisiti verificati, invece di una per cella.
func notifyBulkVerified(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, rows []cellRow, requirementIDs []string) error {
	var members []string
	for _, r := range rows {
		members = append(members, sqlval.Deref(r.ImplementedByID))
	}
	return notifyBulk(ctx, tx, actor, el, RoleOwner, requirementIDs, members, bulkNotice{Event: "bulk_verified", Count: len(requirementIDs)})
}

// notifyBulk avvisa, con un avviso solo su el, chi ha il ruolo su almeno uno dei requisiti e le persone in più.
func notifyBulk(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, role string, requirementIDs, members []string, what bulkNotice) error {
	var groups []string
	for _, id := range requirementIDs {
		hs, err := holdersOf(ctx, tx, []string{role}, id)
		if err != nil {
			return err
		}
		for _, h := range hs {
			members, groups = append(append(members, h.member), h.people...), append(groups, h.group)
		}
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRequirement, ElementID: el.ID, ActorID: actor.MemberID,
		Members: members, Groups: groups}, what)
	return err
}
