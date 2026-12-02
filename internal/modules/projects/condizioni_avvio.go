package projects

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/i18n"
)

// Condizioni di approvazione all'avvio dell'esecuzione (rifiniture dopo la quarta ondata; G12 della terza).
//
// Una richiesta approvata con condizioni (approval_conditions) può arrivare all'avvio con condizioni non
// ancora soddisfatte. «Avvia l'esecuzione», della richiesta o del progetto che ne nasce, allora chiede
// conferma, dice quali condizioni mancano e si fa solo scrivendo perché (engine.OnTransitionWarning): la
// motivazione resta nella storia del passaggio e nel registro. Le stesse condizioni compaiono nella
// Sintesi della richiesta e nella Panoramica del progetto (OpenConditions, GET …/open-conditions).
//
// L'avvio è il passaggio che il processo segna come tale (confirm: "start"); per il progetto vale anche
// il primo ingresso in una fase in corso dalla pianificazione, per i processi che non lo segnano.

func init() {
	i18n.Register(map[string]i18n.Msg{
		"projects.conditions_open.name": {It: "Condizioni dell'approvazione", En: "Approval conditions"},
		"projects.conditions_open": {
			OneIt: "Una condizione dell'approvazione non è ancora soddisfatta: {list}. Puoi avviare comunque, scrivendo perché.",
			It:    "{count} condizioni dell'approvazione non sono ancora soddisfatte: {list}. Puoi avviare comunque, scrivendo perché.",
			OneEn: "One approval condition is not met yet: {list}. You can start anyway by saying why.",
			En:    "{count} approval conditions are not met yet: {list}. You can start anyway by saying why.",
		},
		"projects.conditions_open.owner": {It: "responsabile {owner}", En: "owner {owner}"},
		"projects.conditions_open.due":   {It: "entro il {due}", En: "due {due}"},
	})
}

// OpenCondition è una condizione dell'approvazione non ancora soddisfatta.
type OpenCondition struct {
	ID      string  `json:"id"`
	Text    string  `json:"text"`
	Owner   *string `json:"owner"`
	Due     *string `json:"due"` // AAAA-MM-GG
	Late    bool    `json:"late"`
	Request Ref     `json:"request"`
}

// openConditionsOf legge le condizioni aperte delle richieste indicate, dalla più vecchia; le richieste
// riservate che chi guarda non vede restano fuori.
func openConditionsOf(ctx context.Context, tx pgx.Tx, requestIDs []string) ([]OpenCondition, error) {
	out := []OpenCondition{}
	if len(requestIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		select c.id::text, c.text, o.display_name, to_char(c.due_date, 'YYYY-MM-DD'), coalesce(c.due_date < current_date, false),
		       e.id::text, sp.key || '-' || e.number, e.title
		from approval_conditions c
		join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
		join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join members o on o.tenant_id = c.tenant_id and o.id = c.owner_id
		where c.status = 'open' and rq.status not in ('cancelled', 'withdrawn')
		  and e.id = any($1::uuid[]) and e.deleted_at is null
		  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		order by rq.requested_at, c.ordinal`, requestIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c OpenCondition
		if err := rows.Scan(&c.ID, &c.Text, &c.Owner, &c.Due, &c.Late, &c.Request.ID, &c.Request.Key, &c.Request.Title); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// requestsOf: le richieste di cui contano le condizioni (la richiesta stessa, o quelle del progetto).
func requestsOf(ctx context.Context, tx pgx.Tx, el *engine.Element) ([]string, error) {
	switch el.TypeKey {
	case RequestType:
		return []string{el.ID}, nil
	case TypeProject:
		rows, err := tx.Query(ctx, "select request_id::text from project_requests where project_id = $1 order by created_at", el.ID)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[string])
	}
	return nil, nil
}

// OpenConditions elenca le condizioni dell'approvazione non ancora soddisfatte di una richiesta o delle
// richieste di un progetto (vuoto per gli altri tipi), a chi vede l'elemento.
func (s *Service) OpenConditions(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]OpenCondition, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	ids, err := requestsOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	return openConditionsOf(ctx, tx, ids)
}

// isStart dice se il passaggio avvia l'esecuzione.
func isStart(el *engine.Element, step engine.TransitionStep) bool {
	if step.Confirm == engine.ConfirmStart {
		return true
	}
	return el.TypeKey == TypeProject && step.From.Category == "todo" && step.To.Category == "in_progress" && !step.To.OffPath
}

// conditionsWarning: all'avvio dell'esecuzione, le condizioni aperte chiedono conferma e motivazione.
func (s *Service) conditionsWarning(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
	if (el.TypeKey != RequestType && el.TypeKey != TypeProject) || !isStart(el, step) {
		return nil, nil
	}
	ids, err := requestsOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	open, err := openConditionsOf(ctx, tx, ids)
	if err != nil || len(open) == 0 {
		return nil, err
	}
	lang := i18n.Lang(ctx)
	parts := make([]string, 0, len(open))
	for _, c := range open {
		var extra []string
		if el.TypeKey == TypeProject {
			extra = append(extra, c.Request.Key)
		}
		if c.Owner != nil {
			extra = append(extra, i18n.T(lang, "projects.conditions_open.owner", i18n.P{"owner": *c.Owner}))
		}
		if c.Due != nil {
			extra = append(extra, i18n.T(lang, "projects.conditions_open.due", i18n.P{"due": dayOf(lang, *c.Due)}))
		}
		p := "«" + c.Text + "»"
		if len(extra) > 0 {
			p += " (" + strings.Join(extra, ", ") + ")"
		}
		parts = append(parts, p)
	}
	remedy := &engine.Remedy{Kind: "tab", Target: "approvazioni"}
	if el.TypeKey == TypeProject {
		remedy = &engine.Remedy{Kind: "link", Target: "/e/" + open[0].Request.Key}
	}
	return []engine.TransitionWarning{{
		Key:         "condizioni_approvazione",
		Name:        i18n.T(lang, "projects.conditions_open.name"),
		Message:     i18n.T(lang, "projects.conditions_open", i18n.P{"count": len(open), "list": strings.Join(parts, "; ")}),
		Remedy:      remedy,
		NeedsReason: true,
	}}, nil
}

// dayOf scrive un giorno AAAA-MM-GG nella lingua indicata.
func dayOf(lang, iso string) string {
	var y, m, d int
	if _, err := fmt.Sscanf(iso, "%d-%d-%d", &y, &m, &d); err != nil {
		return iso
	}
	if lang == i18n.En {
		return fmt.Sprintf("%d %s %d", d, [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}[(m+11)%12], y)
	}
	return fmt.Sprintf("%02d/%02d/%d", d, m, y)
}
