package vulns

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Ciclo di vita delle vulnerabilità. Gli stadi:
//
//	open         aperta: nessuno se ne è ancora occupato
//	taken        presa in carico da una persona
//	in_progress  in correzione
//	exception    eccezione approvata (accettazione del rischio, con scadenza)
//	resolved     risolta dalla persona; si chiude da sola quando sparisce dai report
//	closed       chiusa automaticamente: non compare più nei report della versione in produzione
//	false_positive
//	not_affected non ci riguarda: lo dice una dichiarazione di triage (vulnvex.go), finché vale
//
// «status» dei finding dice se la vulnerabilità c'è ancora nei report (open/fixed) o se una
// persona ha deciso (accepted, false_positive); la chiusura e la riapertura automatiche
// seguono quel campo.

// StageNames sono i nomi degli stadi per l'interfaccia e le notifiche.
var StageNames = map[string]string{
	"open": "aperta", "taken": "presa in carico", "in_progress": "in correzione", "exception": "eccezione",
	"resolved": "risolta", "closed": "chiusa automaticamente", "false_positive": "falso positivo", "not_affected": "non ci riguarda",
}

// CanAct: chi lavora sulle vulnerabilità (prendere in carico, assegnare, chiedere un'eccezione,
// chiudere, riaprire). Chi modifica gli elementi e chi fa sicurezza (devsecops.vuln).
func CanAct(a engine.Actor) bool { return a.Has("element.write") || CanSecure(a) }

// CanSecure: chi decide da sicurezza (apre e chiude le campagne, salva ricette e politica di
// Renovate). Chiude anche le critiche e segna i falsi positivi su qualsiasi applicazione; gli
// altri lo fanno solo sulle applicazioni del team che guidano (reservedFor). Configurare
// DevSecOps non basta: gli architetti lo fanno per delega di configurazione e non devono
// chiudere le critiche.
func CanSecure(a engine.Actor) bool { return a.Has(rbac.DevsecopsVuln) || a.Has(rbac.TenantAdmin) }

// reservedFor sono, tra le vulnerabilità indicate, quelle che l'attore non può chiudere con
// l'azione: senza il permesso di sicurezza «risolta» non vale sulle critiche e «falso positivo»
// su nessuna, tranne per il referente del team owner dell'applicazione.
func reservedFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string, action string) ([]string, error) {
	if CanSecure(actor) || (action != "resolve" && action != "false_positive") {
		return nil, nil
	}
	return vulnsql.New(tx).FindingsReservedFor(ctx, vulnsql.FindingsReservedForParams{Ids: ids, Action: action, ManagerID: sqlval.OptionalString(actor.MemberID)})
}

// SyncVulnLifecycle allinea stadi, scadenze e team dei finding di un servizio dopo che i
// report ne hanno cambiato la presenza. Si chiama alla fine di refreshFindings.
func (s *Service) SyncVulnLifecycle(ctx context.Context, tx pgx.Tx, serviceID string) error {
	now := s.NowUTC()
	// Spariti dai report della versione seguita (trackedVersion): chiusi da soli.
	q := vulnsql.New(tx)
	if err := q.CloseFindingsGoneFromReports(ctx, vulnsql.CloseFindingsGoneFromReportsParams{ServiceID: serviceID, At: now}); err != nil {
		return err
	}
	// Ricomparsi dopo la chiusura automatica: di nuovo aperti, con l'escalation da capo.
	if err := q.ReopenFindingsBackInReports(ctx, vulnsql.ReopenFindingsBackInReportsParams{ServiceID: serviceID, At: now}); err != nil {
		return err
	}
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return err
	}
	// Prima delle dichiarazioni: per un problema usato in attacchi può servire una seconda persona.
	if _, err := s.MarkExploited(ctx, tx, pol, serviceID); err != nil {
		return err
	}
	// I finding nuovi (o ricomparsi) seguono le dichiarazioni di triage già scritte.
	if _, _, err := s.ApplyStatements(ctx, tx); err != nil {
		return err
	}
	if _, err = s.RecomputeDue(ctx, tx, pol, serviceID); err != nil {
		return err
	}
	// Il controllo appena arrivato può confermare una correzione chiesta, o smentirla.
	_, err = s.Upstream.ConfirmActions(ctx, tx, serviceID)
	return err
}

// ---------------------------------------------------------------------------
// Azioni sulle vulnerabilità (anche in blocco)

// BulkInput è un'azione su una o più vulnerabilità.
type BulkInput struct {
	IDs    []string `json:"ids"`
	Action string   `json:"action"` // take, assign, start, resolve, reopen, false_positive
	// Team e Assignee valgono per «assign»: Team "auto" torna al team dell'applicazione.
	Team     string `json:"team"`
	Assignee string `json:"assignee"`
	Note     string `json:"note"`
}

// BulkResult dice quante vulnerabilità sono cambiate e quante no, con il motivo.
type BulkResult struct {
	Changed int      `json:"changed"`
	Skipped int      `json:"skipped"`
	Notes   []string `json:"notes"`
	// Reserved: quante, tra le saltate, chiude solo chi fa sicurezza o il referente del team
	// owner dell'applicazione (critiche per «risolta», tutte per «falso positivo»).
	Reserved int `json:"reserved"`
	// Waiting: quante, tra le saltate, restano aperte finché una seconda persona non conferma il falso positivo.
	Waiting int `json:"waiting"`
}

const maxBulk = 1000

// BulkAction applica l'azione alle vulnerabilità indicate; quelle in uno stadio che non la
// ammette si saltano e si contano a parte.
func (s *Service) BulkAction(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BulkInput) (*BulkResult, error) {
	if !CanAct(actor) {
		return nil, engine.ErrForbidden
	}
	ids := dedupe(in.IDs)
	if len(ids) == 0 {
		return nil, engine.Required("ids", "scegli almeno una vulnerabilità")
	}
	if len(ids) > maxBulk {
		return nil, engine.InvalidParams("validation.devsecops.vuln_bulk_limit", "ids", map[string]any{"max": maxBulk}, "al massimo %d vulnerabilità per volta", maxBulk)
	}
	note := core.Clip(in.Note, 2000)
	res := &BulkResult{Notes: []string{}}
	total, err := vulnsql.New(tx).CountFindings(ctx, ids)
	if err != nil {
		return nil, err
	}
	if int(total) != len(ids) {
		return nil, engine.ErrNotFound
	}
	reserved, err := reservedFor(ctx, tx, actor, ids, in.Action)
	if err != nil {
		return nil, err
	}
	all := ids
	if len(reserved) > 0 {
		ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(reserved, id) })
		res.Reserved = len(reserved)
	}
	locked, err := s.notWritable(ctx, tx, actor, ids, in.Action)
	if err != nil {
		return nil, err
	}
	if len(locked) > 0 {
		ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(locked, id) })
		res.Notes = append(res.Notes, i18n.Tc(ctx, "devsecops.vuln.take_no_write", i18n.P{"count": len(locked)}))
	}
	ids, waiting, err := s.holdForSecondPerson(ctx, tx, actor, ids, in.Action, note)
	if err != nil {
		return nil, err
	}
	if waiting > 0 {
		res.Waiting = waiting
		res.Notes = append(res.Notes, i18n.Tc(ctx, "devsecops.vuln.second_person", i18n.P{"count": waiting}))
	}
	n, err := s.runBulk(ctx, tx, actor, ids, in, note)
	if err != nil {
		return nil, err
	}
	res.Changed, res.Skipped = n, len(all)-n
	if wrong := len(ids) - n; wrong > 0 {
		res.Notes = append(res.Notes, fmt.Sprintf("%d non cambiate: non erano in uno stadio che ammette «%s»", wrong, bulkName[in.Action]))
	}
	if in.Action == "reopen" || in.Action == "assign" {
		// Il tempo ricomincia a scorrere o il team è cambiato: scadenze e team si ricalcolano.
		pol, err := LoadVulnPolicy(ctx, tx)
		if err != nil {
			return nil, err
		}
		if _, err := s.RecomputeDue(ctx, tx, pol, ""); err != nil {
			return nil, err
		}
	}
	payload := vulnBulkAudit{Count: res.Changed, Skipped: res.Skipped, Reserved: res.Reserved}
	if in.Action == "reopen" {
		payload.Note = &note
	}
	// Le azioni composte («devsecops.vuln_take», «_false_positive»…) hanno l'etichetta del registro e
	// sono elencate in azioniDinamiche (internal/platform/audit/labels_test.go).
	return res, vulnAudit(ctx, tx, actor, "devsecops.vuln_"+in.Action, "finding", "", payload)
}

// notWritable sono, tra le vulnerabilità indicate, quelle che l'attore non può prendere in carico
// perché non scrive sulla loro applicazione. Chi fa sicurezza o amministra, e chi agisce senza
// essere la persona della richiesta (il portale dei fornitori ha il suo perimetro), non ha
// questo limite; un rilievo senza applicazione resta a chi scrive sull'organizzazione.
func (s *Service) notWritable(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string, action string) ([]string, error) {
	if action != "take" || CanSecure(actor) || !actor.Person {
		return nil, nil
	}
	rows, err := vulnsql.New(tx).FindingApplications(ctx, ids)
	if err != nil {
		return nil, err
	}
	verdict := map[string]bool{}
	var out []string
	for _, r := range rows {
		app := sqlval.Deref(r.ApplicationID)
		ok, seen := verdict[app]
		if !seen {
			if app == "" {
				ok = actor.Has("element.write")
			} else if ok, err = s.canWriteApp(ctx, tx, actor, app); err != nil {
				return nil, err
			}
			verdict[app] = ok
		}
		if !ok {
			out = append(out, r.ID)
		}
	}
	return out, nil
}

// canWriteApp dice se l'attore può scrivere sull'applicazione, con la regola della modifica
// manuale (spazio, unità, incarichi). Che l'applicazione sia chiusa o in approvazione non conta
// qui: non cambia chi può scriverci. Un'applicazione che non esiste o non si legge vale «no».
func (s *Service) canWriteApp(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID string) (bool, error) {
	el, err := s.Eng.Get(ctx, tx, actor, appID)
	if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = s.Eng.ManualEditAccess(ctx, tx, actor, el)
	var ve *engine.ValidationError
	if err == nil || errors.As(err, &ve) {
		return true, nil
	}
	return false, nilIfForbidden(err)
}

func nilIfForbidden(err error) error {
	if errors.Is(err, engine.ErrForbidden) {
		return nil
	}
	return err
}

// runBulk esegue l'azione sulle vulnerabilità non riservate e dice quante sono cambiate.
func (s *Service) runBulk(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string, in BulkInput, note string) (int, error) {
	openish := []string{"open", "taken", "in_progress"}
	var n int
	var err error
	switch in.Action {
	case "take":
		n, err = s.transition(ctx, tx, actor, ids, []string{"open"}, "take", "taken", note,
			"taken_at = $4, assignee_id = coalesce(f.assignee_id, $5::uuid)", true)
	case "start":
		n, err = s.transition(ctx, tx, actor, ids, []string{"open", "taken"}, "start", "in_progress", note,
			"taken_at = coalesce(f.taken_at, $4), assignee_id = coalesce(f.assignee_id, $5::uuid)", true)
	case "resolve":
		n, err = s.transition(ctx, tx, actor, ids, openish, "resolve", "resolved", note,
			"closed_at = $4, closed_reason = 'manual'", true)
	case "false_positive":
		if note == "" {
			return 0, engine.Required("note", "spiega perché è un falso positivo")
		}
		n, err = s.transition(ctx, tx, actor, ids, append(slices.Clone(openish), "resolved"), "false_positive", "false_positive", note,
			"status = 'false_positive', closed_at = $4, closed_reason = 'false_positive'", true)
	case "reopen":
		if note == "" {
			return 0, engine.Required("note", "spiega perché la riapri")
		}
		n, err = s.transition(ctx, tx, actor, ids, []string{"resolved", "false_positive"}, "reopen", "open", note,
			"status = case when f.status = 'false_positive' then 'open' else f.status end, closed_at = null, closed_reason = null, notice_level = 0", true)
	case "assign":
		n, err = s.assign(ctx, tx, actor, ids, in, note)
	default:
		return 0, engine.InvalidValue("action", "azione non valida")
	}
	return n, err
}

var bulkName = map[string]string{"take": "prendi in carico", "start": "in correzione", "resolve": "risolta", "false_positive": "falso positivo",
	"reopen": "riapri", "assign": "assegna"}

func dedupe(in []string) []string {
	out := make([]string, 0, len(in))
	for _, id := range in {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// transition resta con SQL testuale: la clausola SET cambia da un'azione all'altra e arriva come frammento di chi la chiama.
// transition porta le vulnerabilità negli stadi `from` allo stadio `to` e ne scrive il
// registro. set è il resto della clausola SET con i parametri $4 (istante) e $5 (membro).
// Quelle con una richiesta di eccezione in corso si lasciano stare.
func (s *Service) transition(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids, from []string, kind, to, note, set string, skipPending bool) (int, error) {
	pending := ""
	if skipPending {
		pending = " and exception_id is null"
	}
	tag, err := tx.Exec(ctx, `
		with old as (select id, stage from findings where id = any($1::uuid[]) and stage = any($2::text[])`+pending+` for update),
		upd as (update findings f set stage = $3, `+set+` from old where f.id = old.id returning f.id, old.stage as from_stage)
		insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
		select app_tenant(), id, $4, $5::uuid, $6, from_stage, $3, $7 from upd`,
		ids, from, to, s.NowUTC(), sqlval.NullableTrim(actor.MemberID), kind, note)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// assign cambia team e persona: un team scelto a mano non segue più l'applicazione.
func (s *Service) assign(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string, in BulkInput, note string) (int, error) {
	q := vulnsql.New(tx)
	team, assignee := strings.TrimSpace(in.Team), strings.TrimSpace(in.Assignee)
	if team == "" && assignee == "" {
		return 0, engine.Required("team", "scegli un team o una persona")
	}
	if team != "" && team != "auto" {
		ok, err := q.ActiveTeamExists(ctx, team)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, engine.InvalidCode("validation.team_not_found", "team", "team inesistente")
		}
	}
	if assignee != "" {
		ok, err := q.ApproverMemberExists(ctx, assignee)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, engine.InvalidCode("validation.member_not_found", "assignee", "persona inesistente")
		}
	}
	assigned, err := q.AssignFindings(ctx, vulnsql.AssignFindingsParams{Ids: ids, Team: team, Assignee: assignee, At: s.NowUTC(),
		ActorID: sqlval.OptionalString(actor.MemberID), Note: note})
	if err != nil {
		return 0, err
	}
	return int(assigned), nil
}
