// Package programs coordina i programmi senza duplicare i team e gli incarichi.
package programs

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/programs/internal/programsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
	"strings"
	"time"
	"unicode/utf8"
)

// Assignment è un incarico sul programma: va a una sola tra persona, gruppo o team, con un compito (delivery,
// coordinate, business, read, test) e una scadenza facoltativa.
type Assignment struct {
	Member string `json:"member"`
	Group  string `json:"group"`
	Team   string `json:"team"`
	Duty   string `json:"duty"`
	Until  string `json:"until"`
}

// Application collega un'applicazione al programma, con il team che la segue e, se serve, una persona che
// pianifica diversa dal responsabile; senza team vale quello di triage del programma.
type Application struct {
	Planner string `json:"planner"`
	ID      string `json:"id"`
	Team    string `json:"team"`
}

// Program è la configurazione di un programma, un'unità dell'organigramma con scadenza. Mode è open, summary o
// restricted; Revision serve a rifiutare il salvataggio se nel frattempo è cambiato; Triage è il team che
// riceve le anomalie senza un team proprio.
type Program struct {
	Triage       string        `json:"triage"`
	ID           string        `json:"id"`
	Revision     int           `json:"revision"`
	Name         string        `json:"name"`
	Mode         string        `json:"mode"`
	Owner        string        `json:"owner"`
	Unit         string        `json:"unit"`
	Descendants  bool          `json:"descendants"`
	Archived     bool          `json:"archived"`
	Until        string        `json:"until"`
	Assignments  []Assignment  `json:"assignments"`
	Applications []Application `json:"applications"`
	Spaces       []string      `json:"spaces"`
	Reason       string        `json:"reason"`
}

func invalid(ctx context.Context) error {
	return engine.InvalidCode("validation.programs.invalid", "program", "%s", i18n.Tc(ctx, "programs.invalid"))
}
func validDate(d string) bool { _, err := time.Parse(time.DateOnly, d); return d == "" || err == nil }
func (a Program) valid() bool {
	if strings.TrimSpace(a.Name) == "" || utf8.RuneCountInString(a.Name) > 120 || !engine.IsUUID(a.Owner) || !validDate(a.Until) || (a.Unit != "" && !engine.IsUUID(a.Unit)) {
		return false
	}
	if a.Mode != "open" && a.Mode != "summary" && a.Mode != "restricted" {
		return false
	}
	return (a.Triage == "" || engine.IsUUID(a.Triage)) && validAssignments(a.Assignments) && validApplications(a.Applications, a.Triage, a.Owner)
}
func validAssignments(entries []Assignment) bool {
	for _, v := range entries {
		n := 0
		for _, id := range []string{v.Member, v.Group, v.Team} {
			if id != "" {
				if !engine.IsUUID(id) {
					return false
				}
				n++
			}
		}
		if n != 1 || !validDate(v.Until) {
			return false
		}
		switch v.Duty {
		case "delivery", "coordinate", "business", "read", "test":
		default:
			return false
		}
	}
	return true
}
func validApplications(apps []Application, triage, owner string) bool {
	seen := map[string]bool{}
	for _, v := range apps {
		if v.Planner != "" && (!engine.IsUUID(v.Planner) || v.Planner == owner) {
			return false
		}
		if !engine.IsUUID(v.ID) || !(engine.IsUUID(v.Team) || v.Team == "" && triage != "") || seen[v.ID] {
			return false
		}
		seen[v.ID] = true
	}
	return true
}
func record(ctx context.Context, tx pgx.Tx, a engine.Actor, action, kind, id, reason string) error {
	if reason == "" {
		reason = engine.ByAdminReasonOf(ctx)
	}
	if engine.ActsAsAdmin(a) && strings.TrimSpace(reason) == "" {
		return engine.ErrByAdminReason("")
	}
	ev := audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Action: action, EntityType: kind, EntityID: id}
	return audit.AppendPayload(ctx, tx, ev, reasonPayload{Reason: strings.TrimSpace(reason)})
}

func store(ctx context.Context, tx pgx.Tx, a Program) (string, error) {
	if !a.valid() {
		return "", invalid(ctx)
	}
	q := programsql.New(tx)
	rev, err := sqlval.Int32(a.Revision)
	if err != nil {
		return "", invalid(ctx)
	}
	id, err := q.UpsertProgramUnit(ctx, programsql.UpsertProgramUnitParams{ID: sqlval.OptionalString(a.ID), Name: strings.TrimSpace(a.Name), Mode: a.Mode,
		Owner: a.Owner, Parent: sqlval.OptionalString(a.Unit), Until: sqlval.OptionalString(a.Until), Archived: a.Archived,
		Revision: rev, Triage: sqlval.OptionalString(a.Triage)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.ErrConflict
	}
	if err != nil {
		return "", invalid(ctx)
	}
	if err := saveAssignments(ctx, tx, id, a); err != nil {
		return "", err
	}
	if err = q.ClearProgramApplications(ctx, id); err != nil {
		return "", err
	}
	for _, v := range a.Applications {
		n, err := q.InsertProgramApplication(ctx, programsql.InsertProgramApplicationParams{Program: id, Application: v.ID,
			Team: sqlval.OptionalString(v.Team), Triage: sqlval.OptionalString(a.Triage), Planner: sqlval.OptionalString(v.Planner)})
		if err != nil || n != 1 {
			return "", invalid(ctx)
		}
	}
	if a.Spaces != nil {
		if err := saveSpaces(ctx, tx, id, a.Spaces); err != nil {
			return "", err
		}
	}
	return id, nil
}

// saveAssignments riscrive gli incarichi del programma: la lettura di sistema per l'unità
// collegata (con le sotto-unità, se scelto) e un incarico per ogni compito assegnato.
func saveAssignments(ctx context.Context, tx pgx.Tx, id string, a Program) error {
	q := programsql.New(tx)
	if err := q.ClearProgramAssignments(ctx, id); err != nil {
		return err
	}
	if a.Unit != "" {
		if err := q.InsertProgramRead(ctx, programsql.InsertProgramReadParams{Program: id, Unit: a.Unit, Descendants: a.Descendants}); err != nil {
			return invalid(ctx)
		}
	}
	for _, v := range a.Assignments {
		n, err := q.InsertProgramAssignment(ctx, programsql.InsertProgramAssignmentParams{Program: id, MemberID: sqlval.OptionalString(v.Member),
			GroupID: sqlval.OptionalString(v.Group), Team: sqlval.OptionalString(v.Team), Duty: v.Duty, Until: sqlval.OptionalString(v.Until)})
		if err != nil || n != 1 {
			return invalid(ctx)
		}
	}
	return nil
}

func saveSpaces(ctx context.Context, tx pgx.Tx, id string, spaces []string) error {
	for _, sid := range spaces {
		if !engine.IsUUID(sid) {
			return invalid(ctx)
		}
	}
	q := programsql.New(tx)
	if err := q.ClearProgramSpaces(ctx, id); err != nil {
		return err
	}
	n, err := q.InsertProgramSpaces(ctx, programsql.InsertProgramSpacesParams{Program: id, Spaces: spaces})
	if err != nil {
		return err
	}
	if int(n) != len(spaces) {
		return invalid(ctx)
	}
	return nil
}

// L'anteprima esegue le stesse regole della pubblicazione in un punto di ripristino.
func Save(ctx context.Context, tx pgx.Tx, actor engine.Actor, a Program, preview bool) (json.RawMessage, error) {
	if !actor.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	if a.ID != "" && !engine.IsUUID(a.ID) {
		return nil, invalid(ctx)
	}
	sub, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sub.Rollback(ctx) }()
	before, err := audience(ctx, sub, a.ID)
	if err != nil {
		return nil, err
	}
	id, err := store(ctx, sub, a)
	if err != nil {
		return nil, err
	}
	after, err := audience(ctx, sub, id)
	if err != nil {
		return nil, err
	}
	if !preview {
		// Azione e tipo restano quelli già scritti nel registro, che non si riscrive (catena di hash).
		if err = record(ctx, sub, actor, "area.publish", "work_area", id, a.Reason); err != nil {
			return nil, err
		}
		if err = sub.Commit(ctx); err != nil {
			return nil, err
		}
	}
	return json.Marshal(saveResult{After: after, Before: before, ID: id})
}
func audience(ctx context.Context, tx pgx.Tx, id string) (json.RawMessage, error) {
	data, err := programsql.New(tx).ProgramAudience(ctx, id)
	return data, err
}
