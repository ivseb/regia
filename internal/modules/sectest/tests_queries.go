package sectest

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/sectest/internal/sectestsql"
	"regia/internal/platform/sqlval"
)

func (s *Service) setRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, elID, role, member string) error {
	member = strings.TrimSpace(member)
	if member == "" {
		return sectestsql.New(tx).RemoveRoleAssignments(ctx, sectestsql.RemoveRoleAssignmentsParams{ElementID: elID, Role: role})
	}
	return engine.SetStakeholder(ctx, tx, actor, elID, role, member, "", true)
}

// concludedAt legge la data di conclusione (AAAA-MM-GG, a mezzogiorno di Roma); vuota la toglie.
func (s *Service) concludedAt(v string) (*time.Time, error) {
	d, err := parseDay("concluded_at", v)
	if err != nil || d == nil {
		return nil, err
	}
	t := time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, rome()).UTC()
	return &t, nil
}

func checkURL(u string) error {
	if len(u) > 2000 || !(strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) {
		return engine.InvalidValue("report_url", "il collegamento deve cominciare con http:// o https://")
	}
	return nil
}

// actionStage porta lo stadio del test in linea con la fase del processo. Entrando in «preparing» nasce la
// lista di controllo; in «concluded» si fissa la data di conclusione.
func (s *Service) actionStage(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != TypeKey {
		return "l'azione vale solo sui test di sicurezza", nil
	}
	q := sectestsql.New(tx)
	if _, err := q.StageForUpdate(ctx, el.ID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.ErrNoEffect
		}
		return "", err
	}
	if a.Ref == StageConcluded {
		if err := q.ConcludeTest(ctx, sectestsql.ConcludeTestParams{TestID: el.ID, Stage: a.Ref}); err != nil {
			return "", err
		}
	} else if err := q.SetTestStage(ctx, sectestsql.SetTestStageParams{TestID: el.ID, Stage: a.Ref}); err != nil {
		return "", err
	}
	if a.Ref == StagePreparing {
		if err := s.buildChecklist(ctx, tx, el.ID); err != nil {
			return "", err
		}
	}
	return "", engine.ErrNoEffect
}

func (s *Service) guardOutcome(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	outcome, err := sectestsql.New(tx).TestOutcome(ctx, el.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if outcome == nil {
		return engine.InvalidCode("validation.sectest.outcome_required", "outcome", "registra l'esito del test prima di concluderlo")
	}
	return nil
}

func (s *Service) guardChecklist(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	open, err := sectestsql.New(tx).CountOpenChecklist(ctx, el.ID)
	if err != nil {
		return err
	}
	if open > 0 {
		// I parametri di traduzione dell'errore sono dati liberi del motore: restano una mappa.
		return engine.InvalidParams("validation.sectest.checklist_open", "checklist", map[string]any{"count": open},
			"restano %d voci della lista di controllo da chiudere", open)
	}
	return nil
}

// briefOf converte la riga dell'elenco e legge le applicazioni e il progetto citati.
func (s *Service) briefOf(ctx context.Context, tx pgx.Tx, r sectestsql.TestBriefsRow) (Brief, error) {
	b := Brief{ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State, StateCategory: r.StateCategory, Kind: r.Kind, Stage: r.Stage, ExternalRef: r.ExternalRef,
		Provider: r.Provider, Outcome: r.Outcome, OpenFindings: int(r.OpenFindings), Late: int(r.ChecklistLate)}
	b.WindowFrom, b.WindowTo = day(r.WindowFrom), day(r.WindowTo)
	b.Checklist = [2]int{int(r.ChecklistDone), int(r.ChecklistTotal)}
	if r.ConcludedAt != nil {
		d := r.ConcludedAt.In(rome()).Format(time.DateOnly)
		b.ConcludedAt = &d
	}
	b.Applications = []Ref{}
	for _, id := range r.ApplicationIds {
		ref, err := refOf(ctx, tx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // riservata, e chi legge non è nel suo elenco: il nome non si dice
		}
		if err != nil {
			return b, err
		}
		b.Applications = append(b.Applications, ref)
	}
	if r.ProjectElementID != nil {
		ref, err := refOf(ctx, tx, *r.ProjectElementID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return b, err
		}
		if err == nil {
			b.Project = &ref
		}
	}
	return b, nil
}

func (s *Service) briefs(ctx context.Context, tx pgx.Tx, f sectestsql.TestBriefsParams) ([]Brief, error) {
	f.Today = s.today()
	list, err := sectestsql.New(tx).TestBriefs(ctx, f)
	if err != nil {
		return nil, err
	}
	out := make([]Brief, 0, len(list))
	for _, r := range list {
		b, err := s.briefOf(ctx, tx, r)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func refOf(ctx context.Context, tx pgx.Tx, id string) (Ref, error) {
	r, err := sectestsql.New(tx).ApplicationRef(ctx, id)
	return Ref{ID: r.ID, Key: r.Ref, Code: r.Code, Title: r.Title}, err
}

// ListFilter filtra l'elenco dei test.
type ListFilter struct {
	Application string
	Kind        string
	Stage       string
	Project     string
}

// List elenca i test, i più recenti per primi.
func (s *Service) List(ctx context.Context, tx pgx.Tx, actor engine.Actor, f ListFilter) ([]Brief, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	filter := sectestsql.TestBriefsParams{Kind: sqlval.OptionalString(f.Kind), Stage: sqlval.OptionalString(f.Stage)}
	if f.Application != "" {
		a, err := resolveApp(ctx, tx, f.Application)
		if err != nil {
			return nil, err
		}
		filter.ApplicationID = &a.id
	}
	if f.Project != "" {
		p, err := s.eng.Get(ctx, tx, actor, f.Project)
		if err != nil {
			return nil, err
		}
		filter.ProjectID = &p.ID
	}
	return s.briefs(ctx, tx, filter)
}

// View è il dettaglio del test.
func (s *Service) View(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	list, err := s.briefs(ctx, tx, sectestsql.TestBriefsParams{TestID: &el.ID})
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.NotFound("ref", "", "test %q senza dati", ref)
	}
	v := &View{Brief: list[0], Versions: map[string]string{}, Owners: []Person{}, Testers: []Person{}, Findings: []FindingBrief{}, Facts: map[string]int{}}
	if err := s.viewDetails(ctx, tx, el.ID, v); err != nil {
		return nil, err
	}
	owner, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleOwner})
	if err != nil {
		return nil, err
	}
	locked := v.Stage == StageCancelled
	v.Can = Can{Edit: canManage(actor) && !locked, Findings: canSecure(actor) && !locked, Verify: (owner || canSecure(actor)) && v.Stage == StageConcluded,
		Configure: canConfigure(actor)}
	return v, nil
}

// viewDetails completa il dettaglio con perimetro, persone, lista di controllo, rilievi e numeri.
func (s *Service) viewDetails(ctx context.Context, tx pgx.Tx, testID string, v *View) error {
	q := sectestsql.New(tx)
	x, err := q.TestExtras(ctx, testID)
	if err != nil {
		return err
	}
	v.Scope, v.CostBand, v.ReportURL = x.Scope, x.CostBand, x.ReportUrl
	if x.CreatedBy != nil {
		v.CreatedByID = *x.CreatedBy
	}
	var byID map[string]string
	_ = json.Unmarshal(x.Versions, &byID)
	for _, a := range v.Applications {
		if ver := byID[a.ID]; ver != "" {
			key := a.Code
			if key == "" {
				key = a.Key
			}
			v.Versions[key] = ver
		}
	}
	for role, dst := range map[string]*[]Person{RoleOwner: &v.Owners, RoleTest: &v.Testers} {
		rows, err := q.TestRoleHolders(ctx, sectestsql.TestRoleHoldersParams{TestID: testID, Role: role})
		if err != nil {
			return err
		}
		*dst = make([]Person, 0, len(rows))
		for _, r := range rows {
			*dst = append(*dst, Person(r))
		}
	}
	if v.Items, err = s.checklist(ctx, tx, testID); err != nil {
		return err
	}
	if v.Findings, err = s.findingsOf(ctx, tx, testID); err != nil {
		return err
	}
	if v.Facts, err = s.counts(ctx, tx, testID); err != nil {
		return err
	}
	verified, err := q.CountVerifiedRequirements(ctx, sectestsql.CountVerifiedRequirementsParams{TestID: testID, Collector: Collector})
	v.Verified = int(verified)
	return err
}

func (s *Service) findingsOf(ctx context.Context, tx pgx.Tx, testID string) ([]FindingBrief, error) {
	rows, err := sectestsql.New(tx).FindingsOfTest(ctx, testID)
	if err != nil {
		return nil, err
	}
	out := make([]FindingBrief, 0, len(rows))
	for _, r := range rows {
		out = append(out, FindingBrief(r))
	}
	return out, nil
}

// counts sono i numeri del test che i fatti e il gate leggono.
func (s *Service) counts(ctx context.Context, tx pgx.Tx, testID string) (map[string]int, error) {
	c, err := sectestsql.New(tx).TestCounts(ctx, sectestsql.TestCountsParams{TestID: testID, Today: s.today()})
	return map[string]int{"open_checklists": int(c.OpenChecklists), "late_checklists": int(c.LateChecklists), "open_findings": int(c.OpenFindings),
		"open_critical_findings": int(c.OpenCriticalFindings), "open_high_findings": int(c.OpenHighFindings)}, err
}
