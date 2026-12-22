package vulns

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/sqlval"
)

// Il titolare corrente resta quello di findings. Se cambia nelle azioni di
// gruppo il mandato precedente rimane consultabile, ma va riconfermato.
type HandoffInput struct {
	Revision int    `json:"revision"`
	Previous string `json:"previous"`
	Owner    string `json:"owner"`
	Backup   string `json:"backup"`
	Ticket   string `json:"ticket"`
	Change   string `json:"change"`
	Next     string `json:"next"`
}

// Handoff è il passaggio di consegne di un rilievo, con i nomi del titolare e del sostituto, se sono
// ancora attivi e chi lo ha deciso e quando.
type Handoff struct {
	HandoffInput
	OwnerName    string    `json:"owner_name"`
	BackupName   string    `json:"backup_name"`
	OwnerActive  bool      `json:"owner_active"`
	BackupActive bool      `json:"backup_active"`
	At           time.Time `json:"at"`
	By           string    `json:"by"`
}

// Handoffs dà il passaggio di consegne di ciascun rilievo dell'elenco, indicizzato per id;
// i rilievi senza passaggio mancano dalla mappa.
func Handoffs(ctx context.Context, tx pgx.Tx, items []VulnItem) (map[string]Handoff, error) {
	ids := make([]string, 0, len(items))
	for _, v := range items {
		ids = append(ids, v.ID)
	}
	rows, err := vulnsql.New(tx).HandoffsOfFindings(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Handoff, len(rows))
	for _, r := range rows {
		out[r.FindingID] = Handoff{HandoffInput: HandoffInput{Revision: int(r.Revision), Owner: r.Owner, Backup: r.Backup, Ticket: r.Ticket, Change: r.ChangeRef, Next: r.NextAction},
			OwnerName: r.OwnerName, BackupName: r.BackupName, OwnerActive: r.OwnerActive, BackupActive: r.BackupActive, At: r.DecidedAt, By: r.DecidedBy}
	}
	return out, nil
}

// ValidExternalRef accetta un riferimento esterno (ticket, change) di testo libero senza
// a capo né tabulazioni, oppure un URL https senza credenziali, query o frammento.
func ValidExternalRef(ref string) bool {
	if len(ref) > 500 || strings.ContainsAny(ref, "\r\n\t") {
		return false
	}
	if !strings.Contains(ref, "://") {
		return true
	}
	u, err := url.Parse(ref)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

// SetHandoff registra un nuovo passaggio di consegne e assegna il rilievo al titolare, annotando
// «Incarico N». Titolare e sostituto devono essere diversi e attivi; revisione e assegnatario
// precedente devono coincidere con quelli attuali, altrimenti si ricarica la scheda. Scrive nel registro.
func (s *Service) SetHandoff(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in HandoffInput) error {
	if !CanAct(a) {
		return engine.ErrForbidden
	}
	in.Ticket, in.Change, in.Next = strings.TrimSpace(in.Ticket), strings.TrimSpace(in.Change), strings.TrimSpace(in.Next)
	if !ValidExternalRef(in.Ticket) || !ValidExternalRef(in.Change) || len(in.Next) < 5 || len(in.Next) > 500 {
		return engine.InvalidValue("next", "indica una prossima azione e riferimenti esterni senza parametri o credenziali")
	}
	q := vulnsql.New(tx)
	previous, err := q.OpenFindingAssignee(ctx, vulnsql.OpenFindingAssigneeParams{ID: id, OpenStages: vulnOpenStageList})
	if err == pgx.ErrNoRows {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	state, err := q.HandoffState(ctx, vulnsql.HandoffStateParams{FindingID: id, Owner: in.Owner, Backup: in.Backup})
	if err != nil {
		return err
	}
	rev := int(state.Revision)
	if state.ActiveMembers != 2 {
		return engine.InvalidValue("owner", "scegli un titolare e un sostituto diversi e attivi")
	}
	if rev != in.Revision || previous != in.Previous {
		return engine.InvalidValue("revision", "l'incarico è cambiato, ricarica la scheda prima di confermare")
	}
	err = q.InsertHandoff(ctx, vulnsql.InsertHandoffParams{FindingID: id, Revision: state.Revision + 1, OwnerID: in.Owner, BackupID: in.Backup,
		Ticket: in.Ticket, ChangeRef: in.Change, NextAction: in.Next, DecidedBy: sqlval.OptionalString(a.MemberID), DecidedAt: s.NowUTC()})
	if err != nil {
		return err
	}
	note := fmt.Sprintf("Incarico %d · %s", rev+1, in.Next)
	if _, err := s.assign(ctx, tx, a, []string{id}, BulkInput{Assignee: in.Owner}, note); err != nil {
		return err
	}
	return vulnAudit(ctx, tx, a, "devsecops.cve_handoff", "finding", id, struct {
		Revision int    `json:"revision"`
		Owner    string `json:"owner"`
		Backup   string `json:"backup"`
	}{rev + 1, in.Owner, in.Backup})
}
