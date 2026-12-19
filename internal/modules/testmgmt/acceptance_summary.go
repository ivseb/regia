package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Il riepilogo di ciò che si firma: chi deve decidere l'accettazione la legge dal passo, senza il permesso di
// lettura degli elementi (la referente di business ha di solito il solo ruolo «Richiedente»). Chi chiama ha già
// verificato, con approval.StepRequest, che l'attore possa vedere la richiesta.

// ReviewCase è un caso del ciclo con il suo ultimo esito.
type ReviewCase struct {
	CaseState       string `json:"case_state,omitempty"`
	LibraryRevision int    `json:"library_revision,omitempty"`
	Revision        int    `json:"revision,omitempty"`
	RunID           string `json:"run_id,omitempty"`
	Key             string `json:"key"`
	Title           string `json:"title"`
	Status          string `json:"status"`
	Defects         int    `json:"defects"`
}

// ReviewDefect è un difetto aperto del ciclo.
type ReviewDefect struct {
	Key      string `json:"key"`
	Summary  string `json:"summary"`
	Severity string `json:"severity"`
}

// AcceptanceReview è il riepilogo del ciclo da firmare.
type AcceptanceReview struct {
	Cycle       CycleBrief      `json:"cycle"`
	Project     Ref             `json:"project"`
	Exit        *ExitResult     `json:"exit"`
	Cases       []ReviewCase    `json:"cases"`
	Obligations json.RawMessage `json:"obligations,omitempty"`
	Conditions  json.RawMessage `json:"conditions,omitempty"`
	Defects     []ReviewDefect  `json:"defects"`
	// Matrix: la matrice ridotta (le prime righe, con i non coperti in cima) e i totali.
	Matrix struct {
		Rows    []TraceRow `json:"rows"`
		Kinds   []string   `json:"kinds"`
		Total   int        `json:"total"`
		Shown   int        `json:"shown"`
		Missing int        `json:"uncovered"`
	} `json:"matrix"`
	Status string `json:"status"` // stato dell'accettazione: requested, signed, rejected, none
	Note   string `json:"note"`
	// SnapshotAt: quando sono stati fotografati casi, difetti e criteri mostrati (alla richiesta della firma);
	// nil se il ciclo non ha una fotografia (richieste di prima). Changed: da allora i dati veri sono cambiati.
	SnapshotAt *time.Time `json:"snapshot_at,omitempty"`
	Changed    bool       `json:"changed,omitempty"`
}

// acceptanceSnapshot: ciò che si fotografa alla richiesta della firma.
type acceptanceSnapshot struct {
	Exit        *ExitResult     `json:"exit"`
	Cases       []ReviewCase    `json:"cases"`
	Obligations json.RawMessage `json:"obligations,omitempty"`
	Conditions  json.RawMessage `json:"conditions,omitempty"`
	Defects     []ReviewDefect  `json:"defects"`
}

// SnapshotAcceptance fotografa il riepilogo del ciclo al momento della richiesta di firma.
func (s *Service) SnapshotAcceptance(ctx context.Context, tx pgx.Tx, cycleID, requestID string) error {
	rv, err := s.AcceptanceReviewOf(ctx, tx, requestID)
	if err != nil {
		return err
	}
	b, err := json.Marshal(acceptanceSnapshot{Exit: rv.Exit, Cases: rv.Cases, Obligations: rv.Obligations, Conditions: rv.Conditions, Defects: rv.Defects})
	if err != nil {
		return err
	}
	rv.Matrix.Rows = []TraceRow{}
	record, err := json.Marshal(rv)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `insert into acceptance_records(tenant_id,request_id,cycle_id,review)
 values(app_tenant(),$1,$2,$3) on conflict do nothing`, requestID, cycleID, record); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update test_sets set acceptance_snapshot = $2, acceptance_snapshot_at = now() where id::text = $1`, cycleID, b)
	return err
}

const reviewMatrixRows = 12

// AcceptanceReviewOf compone il riepilogo del ciclo la cui accettazione ha la richiesta indicata.
func (s *Service) AcceptanceReviewOf(ctx context.Context, tx pgx.Tx, requestID string) (*AcceptanceReview, error) {
	var cycleID string
	err := tx.QueryRow(ctx, `select id::text from test_sets where acceptance_request_id::text = $1`, requestID).Scan(&cycleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return archivedReview(ctx, tx, requestID)
	}
	if err != nil {
		return nil, err
	}
	v, err := s.cycleRow(ctx, tx, cycleID)
	if err != nil {
		return nil, err
	}
	out := &AcceptanceReview{Cycle: v.CycleBrief, Cases: []ReviewCase{}, Defects: []ReviewDefect{}, Status: v.AcceptanceStatus}
	if v.Project != nil {
		out.Project = *v.Project
	}
	if err := tx.QueryRow(ctx, `select acceptance_note from test_sets where id::text = $1`, cycleID).Scan(&out.Note); err != nil {
		return nil, err
	}
	if out.Exit, err = s.CycleExit(ctx, tx, cycleID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select coalesce(c.ref, i.test_key), coalesce(c.title, i.test_name) || case when i.variant='' then '' else ' · '||i.variant end, i.status,
			(select count(*) from test_defects d where d.open and $1::uuid = any(d.test_set_ids) and d.element_id is not null
			   and exists (select 1 from test_run_steps rs join test_runs r on r.tenant_id = rs.tenant_id and r.id = rs.run_id where r.item_id = i.id and rs.bug_id = d.element_id))
			, coalesce(last_run.case_version,0), coalesce(last_run.id::text,''), coalesce(cs.name,''), coalesce(x.steps_version,0)
		from test_set_items i
        left join lateral (select case_version,id from test_runs r where r.tenant_id=i.tenant_id and r.item_id=i.id and r.completed_at is not null order by r.completed_at desc,r.id desc limit 1) last_run on true
		left join elements c on c.tenant_id = i.tenant_id and c.id = i.test_case_id
		left join options cs on cs.tenant_id = c.tenant_id and cs.id = c.state_id
		left join ext_test_case x on x.tenant_id = c.tenant_id and x.element_id = c.id
		where i.test_set_id = $1 order by i.position, i.test_key,i.variant`, cycleID)
	if err != nil {
		return nil, err
	}
	var c ReviewCase
	if _, err := pgx.ForEachRow(rows, []any{&c.Key, &c.Title, &c.Status, &c.Defects, &c.Revision, &c.RunID, &c.CaseState, &c.LibraryRevision}, func() error {
		out.Cases = append(out.Cases, c)
		return nil
	}); err != nil {
		return nil, err
	}
	drows, err := tx.Query(ctx, `select coalesce(e.ref, d.external_id), d.summary, d.severity from test_defects d
		left join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
		where d.open and $1::uuid = any(d.test_set_ids) order by `+severityOrder+`, d.first_seen_at,d.id`, cycleID)
	if err != nil {
		return nil, err
	}
	var d ReviewDefect
	if _, err := pgx.ForEachRow(drows, []any{&d.Key, &d.Summary, &d.Severity}, func() error {
		out.Defects = append(out.Defects, d)
		return nil
	}); err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `select coalesce(json_agg(row),'[]') from (
 select w.name,t.mandatory,coalesce(s.acceptance_status,'missing') as status,m.display_name as signer
 from acceptance_targets t join org_units w on w.id=t.program_id join members m on m.id=t.signer_id
 left join test_sets s on s.id=t.cycle_id where t.anchor_id in(select anchor_id from acceptance_targets where cycle_id=$1)
 order by w.name) row`, v.ID).Scan(&out.Obligations)
	if err != nil {
		return nil, err
	}
	out.Conditions, err = conditionSnapshot(ctx, tx, v.ID)
	if err != nil {
		return nil, err
	}
	// La fotografia della richiesta, se c'è: si firma su quei dati, e si avvisa se nel frattempo sono cambiati.
	var snapRaw []byte
	var snapAt *time.Time
	if err := tx.QueryRow(ctx, `select acceptance_snapshot, acceptance_snapshot_at from test_sets where id::text = $1`, cycleID).Scan(&snapRaw, &snapAt); err != nil {
		return nil, err
	}
	if len(snapRaw) > 0 && snapAt != nil {
		var snap acceptanceSnapshot
		if err := json.Unmarshal(snapRaw, &snap); err == nil {
			out.Changed = !slices.Equal(snap.Cases, out.Cases) || !slices.Equal(snap.Defects, out.Defects)
			out.Obligations = snap.Obligations
			out.Conditions = snap.Conditions
			out.Exit, out.Cases, out.Defects, out.SnapshotAt = snap.Exit, snap.Cases, snap.Defects, snapAt
			if out.Cases == nil {
				out.Cases = []ReviewCase{}
			}
			if out.Defects == nil {
				out.Defects = []ReviewDefect{}
			}
		}
	}
	out.Matrix.Rows = []TraceRow{}
	if v.Project != nil {
		m, err := s.buildMatrix(ctx, tx, *v.Project, TraceFilter{}, nil)
		if err != nil {
			return nil, err
		}
		out.Matrix.Kinds, out.Matrix.Total, out.Matrix.Missing = m.Kinds, m.Summary.Total, m.Summary.Uncovered
		out.Matrix.Rows = m.Rows[:min(len(m.Rows), reviewMatrixRows)]
		out.Matrix.Shown = len(out.Matrix.Rows)
	}
	return out, nil
}

func archivedReview(ctx context.Context, tx pgx.Tx, request string) (*AcceptanceReview, error) {
	var out AcceptanceReview
	var raw []byte
	var created time.Time
	var status string
	err := tx.QueryRow(ctx, `select a.review,a.created_at,r.status from acceptance_records a join approval_requests r on r.id=a.request_id
 where a.request_id::text=$1`, request).Scan(&raw, &created, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	out.SnapshotAt = &created
	out.Changed = true
	switch status {
	case "approved", "approved_with_conditions":
		out.Status = AcceptSigned
	case "rejected":
		out.Status = AcceptRejected
	default:
		out.Status = AcceptNone
	}
	out.Cycle.AcceptanceStatus = out.Status
	return &out, nil
}
