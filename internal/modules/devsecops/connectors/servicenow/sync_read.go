package servicenow

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/servicenow/internal/servicenowsql"
	"regia/internal/modules/devsecops/connectors/servicenow/snapi"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// MaxPerRun è il numero massimo di record per tabella e servizio in una sincronizzazione:
// oltre, il cursore si ferma all'ultimo letto e si riprende alla successiva.
const MaxPerRun = 2000

var incidentFields = []string{"sys_id", "number", "priority", "state", "opened_at", "resolved_at", "closed_at",
	"short_description", "cmdb_ci", "business_service", "sys_updated_on", "sys_created_on"}

var changeFields = []string{"sys_id", "number", "state", "approval", "type", "start_date", "end_date", "work_start", "work_end",
	"short_description", "cmdb_ci", "business_service", "sys_updated_on"}

// serviceFilter è la condizione «del servizio»: il campo Servizio o il CI dell'incidente.
func serviceFilter(sysID string) string {
	return "business_service=" + sysID + "^ORcmdb_ci=" + sysID
}

// owner sceglie il servizio associato a cui appartiene un record: quello del campo
// Servizio se è associato, altrimenti quello del CI, altrimenti quello che l'ha letto.
func (in *syncInput) owner(rec map[string]string, fallback *svcRow) *svcRow {
	if o := in.bySysID[rec["business_service"]]; o != nil {
		return o
	}
	if o := in.bySysID[rec["cmdb_ci"]]; o != nil {
		return o
	}
	return fallback
}

func appOf(r *svcRow) *string {
	if r == nil || r.Application == nil {
		return nil
	}
	return &r.Application.ID
}

func idOf(r *svcRow) *string {
	if r == nil {
		return nil
	}
	return &r.ID
}

func (s *Service) syncIncidents(ctx context.Context, tenantID string, cl *snapi.Client, in *syncInput, svc *svcRow, full bool) (int, int, error) {
	from := s.since(svc.cur.Incidents, full, in.it.Config.LookbackDays)
	q := "priorityIN" + joinInts(in.it.Config.Priorities) + "^" + serviceFilter(svc.SysID) + "^sys_updated_on>=" + from + "^ORDERBYsys_updated_on"
	var recs []map[string]string
	err := cl.Table(ctx, snapi.Query{Table: "incident", Query: q, Fields: incidentFields, Limit: MaxPerRun}, func(r map[string]string) (bool, error) {
		recs = append(recs, r)
		return false, nil
	})
	if err != nil {
		return 0, 0, err
	}
	n, created := 0, 0
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cursor := svc.cur.Incidents
		for _, r := range recs {
			sysID, number := strings.TrimSpace(r["sys_id"]), strings.ToUpper(strings.TrimSpace(r["number"]))
			prio, _ := strconv.Atoi(strings.TrimSpace(r["priority"]))
			updated := snapi.ParseTime(r["sys_updated_on"])
			if sysID == "" || number == "" || prio < 1 || prio > 5 || updated == nil {
				continue
			}
			opened := snapi.ParseTime(r["opened_at"])
			if opened == nil {
				opened = snapi.ParseTime(r["sys_created_on"])
			}
			if opened == nil {
				opened = updated
			}
			resolved, closed := snapi.ParseTime(r["resolved_at"]), snapi.ParseTime(r["closed_at"])
			if resolved == nil && closed != nil {
				resolved = closed // chiuso senza la data di risoluzione
			}
			o := in.owner(r, svc)
			// La priorità è già limitata fra 1 e 5 dal controllo sopra.
			inserted, err := servicenowsql.New(tx).UpsertIncident(ctx, servicenowsql.UpsertIncidentParams{ID: db.NewID(), IntegrationID: in.it.ID,
				SysID: clip.Runes(sysID, 64), Number: clip.Runes(number, 40), Priority: int16(prio), State: clip.Runes(r["state"], 20),
				OpenedAt: *opened, ResolvedAt: resolved, ClosedAt: closed, ShortDescription: clip.Runes(strings.TrimSpace(r["short_description"]), 300),
				CiSysID: clip.Runes(r["cmdb_ci"], 64), ServiceSysID: clip.Runes(r["business_service"], 64), Url: cl.RecordURL("incident", sysID),
				RepositoryID: idOf(o), ApplicationElementID: appOf(o), SysUpdatedOn: *updated})
			if err != nil {
				return err
			}
			n++
			if inserted {
				created++
			}
			if c := snapi.FormatTime(*updated); c > cursor {
				cursor = c
			}
		}
		return servicenowsql.New(tx).SaveIncidentsCursor(ctx, servicenowsql.SaveIncidentsCursorParams{ID: svc.ID, Cursor: cursorOr(cursor, from)})
	})
	return n, created, err
}

// cursorOr: senza record letti il cursore resta all'inizio della finestra, così una
// sincronizzazione completa non si ripete all'infinito.
func cursorOr(cursor, from string) string {
	if cursor == "" {
		return from
	}
	return cursor
}

func (s *Service) syncChanges(ctx context.Context, tenantID string, cl *snapi.Client, in *syncInput, svc *svcRow, full bool) (int, int, error) {
	from := s.since(svc.cur.Changes, full, in.it.Config.LookbackDays)
	q := serviceFilter(svc.SysID) + "^sys_updated_on>=" + from + "^ORDERBYsys_updated_on"
	var recs []map[string]string
	err := cl.Table(ctx, snapi.Query{Table: "change_request", Query: q, Fields: changeFields, Limit: MaxPerRun}, func(r map[string]string) (bool, error) {
		recs = append(recs, r)
		return false, nil
	})
	if err != nil {
		return 0, 0, err
	}
	n, created := 0, 0
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cursor := svc.cur.Changes
		for _, r := range recs {
			ok, inserted, err := s.upsertChange(ctx, tx, cl, in, r, in.owner(r, svc))
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			n++
			if inserted {
				created++
			}
			if u := snapi.ParseTime(r["sys_updated_on"]); u != nil {
				if c := snapi.FormatTime(*u); c > cursor {
					cursor = c
				}
			}
		}
		return servicenowsql.New(tx).SaveChangesCursor(ctx, servicenowsql.SaveChangesCursorParams{ID: svc.ID, Cursor: cursorOr(cursor, from)})
	})
	return n, created, err
}

func (s *Service) upsertChange(ctx context.Context, tx pgx.Tx, cl *snapi.Client, in *syncInput, r map[string]string, o *svcRow) (bool, bool, error) {
	sysID, number := strings.TrimSpace(r["sys_id"]), strings.ToUpper(strings.TrimSpace(r["number"]))
	updated := snapi.ParseTime(r["sys_updated_on"])
	if sysID == "" || number == "" || updated == nil {
		return false, false, nil
	}
	inserted, err := servicenowsql.New(tx).UpsertChange(ctx, servicenowsql.UpsertChangeParams{ID: db.NewID(), IntegrationID: in.it.ID,
		SysID: clip.Runes(sysID, 64), Number: clip.Runes(number, 40), State: clip.Runes(r["state"], 20),
		Approval: clip.Runes(strings.ToLower(strings.TrimSpace(r["approval"])), 40), Type: clip.Runes(r["type"], 40),
		PlannedStart: snapi.ParseTime(r["start_date"]), PlannedEnd: snapi.ParseTime(r["end_date"]),
		ActualStart: snapi.ParseTime(r["work_start"]), ActualEnd: snapi.ParseTime(r["work_end"]),
		ShortDescription: clip.Runes(strings.TrimSpace(r["short_description"]), 300), CiSysID: clip.Runes(r["cmdb_ci"], 64),
		ServiceSysID: clip.Runes(r["business_service"], 64), Url: cl.RecordURL("change_request", sysID),
		RepositoryID: idOf(o), ApplicationElementID: appOf(o), SysUpdatedOn: *updated})
	return err == nil, inserted, err
}

// MaxKnownChanges è il numero massimo di change di Regia controllate per numero a ogni
// sincronizzazione (le più recenti, non ancora chiuse in ServiceNow).
const MaxKnownChanges = 300

// syncKnownChanges legge per numero le change che Regia conosce già (dai rilasci o dalle
// richieste) e che non sono ancora chiuse: il gate le trova anche se il servizio della
// change non è tra quelli associati.
func (s *Service) syncKnownChanges(ctx context.Context, tenantID string, cl *snapi.Client, in *syncInput) (int, error) {
	var numbers []string
	if err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		numbers, err = servicenowsql.New(tx).KnownChangeNumbers(ctx, servicenowsql.KnownChangeNumbersParams{IntegrationID: in.it.ID, RowLimit: MaxKnownChanges})
		return err
	}); err != nil {
		return 0, err
	}
	n := 0
	for chunk := range slices.Chunk(numbers, 50) {
		var recs []map[string]string
		err := cl.Table(ctx, snapi.Query{Table: "change_request", Query: "numberIN" + strings.Join(chunk, ","), Fields: changeFields, Limit: len(chunk)},
			func(r map[string]string) (bool, error) {
				recs = append(recs, r)
				return false, nil
			})
		if err != nil {
			return n, err
		}
		if err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			for _, r := range recs {
				ok, _, err := s.upsertChange(ctx, tx, cl, in, r, in.owner(r, nil))
				if err != nil {
					return err
				}
				if ok {
					n++
				}
			}
			return nil
		}); err != nil {
			return n, err
		}
	}
	return n, nil
}
