package plan

import (
	"context"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/modules/work"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// ProgressEntry è una riga dello storico dell'avanzamento dichiarato.
type ProgressEntry struct {
	ID      string  `json:"id"`
	Date    string  `json:"date"`
	Percent float64 `json:"percent"`
	Note    string  `json:"note"`
	Member  *string `json:"member"`
	At      string  `json:"created_at"`
}

// ProgressInput dichiara l'avanzamento di un'attività o di un work package senza epic.
type ProgressInput struct {
	Percent float64 `json:"percent"`
	Note    string  `json:"note"`
	Date    string  `json:"date"` // AAAA-MM-GG; vuota = oggi
}

// RecordProgress registra l'avanzamento dichiarato (storicizzato) di una voce. Sull'attività
// aggiorna anche la percentuale corrente. Il work package agile con epic prende l'avanzamento
// dagli epic: lì la dichiarazione non serve.
func (s *Service) RecordProgress(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string, in ProgressInput) (*ItemView, error) {
	el, projectID, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanUpdateItem(ctx, tx, actor, projectID, el); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	if el.TypeKey == core.TypeMilestone {
		return nil, engine.InvalidCode("validation.projects.progress_milestone", "percent", "la milestone si raggiunge, non avanza: usa il passaggio «Segna come raggiunta»")
	}
	if math.IsNaN(in.Percent) || in.Percent < 0 || in.Percent > 100 {
		return nil, engine.InvalidCode("validation.projects.percent", "percent", "la percentuale va da 0 a 100")
	}
	if len(in.Note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	day := Today()
	if in.Date != "" {
		d, err := calendar.Parse(in.Date)
		if err != nil {
			return nil, engine.DateInvalid("date", "data non valida, formato AAAA-MM-GG")
		}
		day = d
	}
	pct := math.Round(in.Percent*100) / 100
	q := itemssql.New(tx)
	if err := q.RecordProgress(ctx, itemssql.RecordProgressParams{
		ElementID: el.ID, RecordedOn: day, Percent: pct, Note: strings.TrimSpace(in.Note), MemberID: sqlval.OptionalString(actor.MemberID),
	}); err != nil {
		return nil, err
	}
	if el.TypeKey == core.TypeActivity {
		if err := q.ActivityPercent(ctx, itemssql.ActivityPercentParams{ElementID: el.ID, Percent: pct}); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "progress", "percent", core.ProgressActivity{Percent: pct, Note: in.Note}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.progress", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.ProgressRecorded{Percent: pct}); err != nil {
		return nil, err
	}
	return s.ItemView(ctx, tx, actor, el.ID)
}

// ProgressHistory è l'andamento dichiarato della voce, dal più recente.
func (s *Service) ProgressHistory(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string) ([]ProgressEntry, error) {
	el, _, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	rows, err := itemssql.New(tx).ProgressHistory(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out := make([]ProgressEntry, len(rows))
	for i, r := range rows {
		out[i] = ProgressEntry{ID: r.ID, Date: r.RecordedOn, Percent: r.Percent, Note: r.Note, Member: r.DisplayName, At: r.CreatedAt}
	}
	return out, nil
}

// modeChangeAllowed: il modo di consegna di un work package non si cambia quando il lavoro del modo
// attuale esiste già: un'epic sulla board (agile) o delle attività (a cascata) resterebbero senza
// padrone. Ammesso se il modo non cambia o se non c'è ancora nulla da perdere.
func modeChangeAllowed(ctx context.Context, tx pgx.Tx, wpID, next string) error {
	cur, err := itemssql.New(tx).DeliveryMode(ctx, wpID)
	if err != nil {
		return err
	}
	if cur == next {
		return nil
	}
	switch cur {
	case core.ModeAgile:
		epics, err := work.EpicsOfWorkPackages(ctx, tx, []string{wpID})
		if err != nil {
			return err
		}
		if len(epics[wpID]) > 0 {
			return engine.InvalidCode("validation.projects.mode_locked_epic", "delivery_mode", "il work package ha già un'epic sulla board: il modo di consegna non si cambia")
		}
	case core.ModeWaterfall:
		n, err := itemssql.New(tx).CountActivities(ctx, wpID)
		if err != nil {
			return err
		}
		if n > 0 {
			return engine.InvalidCode("validation.projects.mode_locked_activities", "delivery_mode", "il work package ha già delle attività: il modo di consegna non si cambia")
		}
	}
	return nil
}
