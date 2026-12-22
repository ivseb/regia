package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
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
	q := testsql.New(tx)
	if err = q.InsertAcceptanceRecord(ctx, testsql.InsertAcceptanceRecordParams{RequestID: requestID, CycleID: cycleID, Review: record}); err != nil {
		return err
	}
	return q.SetAcceptanceSnapshot(ctx, testsql.SetAcceptanceSnapshotParams{CycleID: cycleID, Snapshot: b})
}

const reviewMatrixRows = 12

// AcceptanceReviewOf compone il riepilogo del ciclo la cui accettazione ha la richiesta indicata.
func (s *Service) AcceptanceReviewOf(ctx context.Context, tx pgx.Tx, requestID string) (*AcceptanceReview, error) {
	q := testsql.New(tx)
	cycleID, err := q.CycleOfAcceptanceRequest(ctx, requestID)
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
	if out.Note, err = q.AcceptanceNote(ctx, cycleID); err != nil {
		return nil, err
	}
	if out.Exit, err = s.CycleExit(ctx, tx, cycleID); err != nil {
		return nil, err
	}
	if err = fillReview(ctx, q, cycleID, out); err != nil {
		return nil, err
	}
	if out.Obligations, err = q.ReviewObligations(ctx, v.ID); err != nil {
		return nil, err
	}
	out.Conditions, err = conditionSnapshot(ctx, tx, v.ID)
	if err != nil {
		return nil, err
	}
	// La fotografia della richiesta, se c'è: si firma su quei dati, e si avvisa se nel frattempo sono cambiati.
	snap0, err := q.AcceptanceSnapshotOf(ctx, cycleID)
	if err != nil {
		return nil, err
	}
	snapRaw, snapAt := snap0.AcceptanceSnapshot, snap0.AcceptanceSnapshotAt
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

// fillReview aggiunge al riepilogo i casi con l'ultimo esito e i difetti aperti del ciclo.
func fillReview(ctx context.Context, q *testsql.Queries, cycleID string, out *AcceptanceReview) error {
	cases, err := q.ReviewCases(ctx, cycleID)
	if err != nil {
		return err
	}
	for _, c := range cases {
		out.Cases = append(out.Cases, ReviewCase{Key: c.Key, Title: c.Title, Status: c.Status, Defects: int(c.Defects),
			Revision: int(c.Revision), RunID: c.RunID, CaseState: c.CaseState, LibraryRevision: int(c.LibraryRevision)})
	}
	defects, err := q.ReviewDefects(ctx, cycleID)
	if err != nil {
		return err
	}
	for _, d := range defects {
		out.Defects = append(out.Defects, ReviewDefect{Key: d.Key, Summary: d.Summary, Severity: d.Severity})
	}
	return nil
}

func archivedReview(ctx context.Context, tx pgx.Tx, request string) (*AcceptanceReview, error) {
	var out AcceptanceReview
	rec, err := testsql.New(tx).ArchivedAcceptance(ctx, request)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	raw, created, status := rec.Review, rec.CreatedAt, rec.Status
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
