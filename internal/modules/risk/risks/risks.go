package risks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/sqlval"
)

// Trattamenti: chiave interna e nome italiano.
var Treatments = map[string]string{"mitigate": "mitigare", "accept": "accettare", "transfer": "trasferire", "avoid": "evitare"}

func normTreatment(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", true
	}
	for en, it := range Treatments {
		if s == en || s == it {
			return en, true
		}
	}
	return "", false
}

// AcceptanceNames sono gli stati dell'accettazione con il nome mostrato.
var AcceptanceNames = map[string]string{"none": "nessuna", "pending": "in approvazione", "accepted": "accettato", "rejected": "non approvata", "expired": "scaduta"}

// Score è una valutazione su una matrice: probabilità, impatto, punteggio e fascia.
type Score struct {
	Likelihood     int    `json:"likelihood"`
	LikelihoodName string `json:"likelihood_name"`
	Impact         int    `json:"impact"`
	ImpactName     string `json:"impact_name"`
	Score          int    `json:"score"`
	Band           string `json:"band"`
	BandName       string `json:"band_name"`
	Tone           string `json:"tone"`
	Over           bool   `json:"over_appetite"`
}

func scoreOf(m *config.Matrix, l, i *int16) *Score {
	if l == nil || i == nil || *l < 1 || *i < 1 || int(*l) > len(m.Likelihood) || int(*i) > len(m.Impact) {
		return nil
	}
	sc := &Score{Likelihood: int(*l), Impact: int(*i), Score: int(*l) * int(*i)}
	sc.LikelihoodName, sc.ImpactName = m.Likelihood[*l-1].Name, m.Impact[*i-1].Name
	if b := m.Band(sc.Score); b != nil {
		sc.Band, sc.BandName, sc.Tone = b.Key, b.Name, b.Tone
	}
	sc.Over = m.Over(sc.Score)
	return sc
}

// riskRow è la riga di ext_risk con i dati dell'elemento.
type riskRow struct {
	ID, Key, Title, Body          string
	Phase, PhaseCat               string
	MatrixID                      string
	IL, II, RL, RI                *int16
	Treatment                     *string
	Category, Plan                string
	TreatmentDue, ReviewDue       *time.Time
	Acceptance                    string
	ApprovalID                    *string
	AcceptedAt                    *time.Time
	AcceptedUntil                 *time.Time
	AssessedAt                    *time.Time
	ReviewNotice, TreatmentNotice *time.Time
	CreatedAt, UpdatedAt          time.Time
}

func loadRisk(ctx context.Context, tx pgx.Tx, id string, lock bool) (*riskRow, error) {
	q := risksql.New(tx)
	var (
		row risksql.RiskByElementRow
		err error
	)
	if lock {
		var locked risksql.RiskByElementForUpdateRow
		locked, err = q.RiskByElementForUpdate(ctx, id)
		row = risksql.RiskByElementRow(locked)
	} else {
		row, err = q.RiskByElement(ctx, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r := riskRow(row)
	return &r, nil
}

// RiskInput crea o modifica un rischio. Nella modifica solo i campi valorizzati cambiano.
type RiskInput struct {
	// UnitID: l'unità che ne risponde. Si legge solo alla creazione; poi si cambia dalla condivisione della scheda.
	UnitID             string   `json:"unit_id"`
	Title              *string  `json:"title"`
	Description        *string  `json:"description"`
	Category           *string  `json:"category"`
	Matrix             *string  `json:"matrix"`
	InherentLikelihood *int     `json:"inherent_likelihood"`
	InherentImpact     *int     `json:"inherent_impact"`
	ResidualLikelihood *int     `json:"residual_likelihood"`
	ResidualImpact     *int     `json:"residual_impact"`
	Treatment          *string  `json:"treatment"`
	TreatmentPlan      *string  `json:"treatment_plan"`
	TreatmentDue       *string  `json:"treatment_due"`
	ReviewDue          *string  `json:"review_due"`
	OwnerID            *string  `json:"owner_id"`
	Targets            []string `json:"targets"` // solo alla creazione: applicazioni, asset o fornitori (chiavi o id)
}

// canEditRisk: risk.admin, oppure il titolare del rischio sui dati del trattamento.
func canEditRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (bool, error) {
	if actor.Has(core.PermAdmin) {
		return true, nil
	}
	return engine.HasRole(ctx, tx, id, actor.MemberID, []string{core.RoleRiskOwner})
}

func pair(field string, m *config.Matrix, l, i *int) (*int16, *int16, error) {
	if l == nil && i == nil {
		return nil, nil, nil
	}
	if l == nil || i == nil {
		return nil, nil, engine.Required(field, "servono sia la probabilità sia l'impatto")
	}
	if *l == 0 && *i == 0 {
		return nil, nil, nil // azzera la valutazione
	}
	if *l < 1 || *l > len(m.Likelihood) || *i < 1 || *i > len(m.Impact) {
		return nil, nil, engine.InvalidParams("validation.risk.matrix_levels", field, map[string]any{"likelihood": len(m.Likelihood), "impact": len(m.Impact)}, "probabilità da 1 a %d e impatto da 1 a %d", len(m.Likelihood), len(m.Impact))
	}
	a, b := int16(*l), int16(*i)
	return &a, &b, nil
}

// setsManagerFields dice se l'input compila campi riservati al risk manager (titolare, residuo, trattamento).
func setsManagerFields(in RiskInput) bool {
	return sqlval.Deref(in.OwnerID) != "" || in.ResidualLikelihood != nil || in.ResidualImpact != nil || in.Treatment != nil ||
		in.TreatmentPlan != nil || in.TreatmentDue != nil || in.ReviewDue != nil
}

// CreateRisk crea un rischio nel registro, con la valutazione inerente se c'è.
//
// Il risk manager (risk.admin) compila tutto. Chi crea elementi (element.write) lo segnala,
// come un incidente: titolo, descrizione, categoria, matrice,
// valutazione inerente e le applicazioni, gli asset o i fornitori esposti. Titolare, residuo
// e trattamento li decide poi il risk manager.
func (s *Service) CreateRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RiskInput) (*RiskView, error) {
	admin := actor.Has(core.PermAdmin)
	if !incidents.CanReportRisk(actor) {
		return nil, engine.ErrForbidden
	}
	if !admin && setsManagerFields(in) {
		return nil, engine.InvalidCode("validation.risk.report_fields", "owner_id",
			"chi segnala un rischio indica titolo, descrizione, categoria, valutazione inerente e cosa è esposto: titolare, residuo e trattamento li decide il risk manager")
	}
	if ok, err := core.TypeExists(ctx, tx, core.RiskType); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidCode("validation.risk.not_configured", "type", "i rischi non sono configurati in questo tenant")
	}
	if in.Title == nil {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	m, err := config.MatrixFor(ctx, tx, sqlval.Deref(in.Matrix))
	if err != nil {
		return nil, err
	}
	desc := sqlval.Deref(in.Description)
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: core.RiskSpace, TypeKey: core.RiskType, Title: *in.Title, BodyText: desc,
		UnitID: in.UnitID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := risksql.New(tx).InsertRisk(ctx, risksql.InsertRiskParams{ElementID: el.ID, MatrixID: m.ID}); err != nil {
		return nil, err
	}
	in.Title, in.Description, in.Matrix = nil, nil, nil
	if err := s.writeRisk(ctx, tx, actor, el.ID, m, in, true); err != nil {
		return nil, err
	}
	if err := core.SetOwner(ctx, tx, actor, el.ID, core.RoleRiskOwner, sqlval.Deref(in.OwnerID)); err != nil {
		return nil, err
	}
	for _, t := range in.Targets {
		if err := s.linkRisk(ctx, tx, actor, el.ID, t, !admin); err != nil {
			return nil, err
		}
	}
	if _, err := s.Eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := core.AuditedValue(ctx, tx, actor, "risk.create", core.RiskType, el.ID, core.RiskCreated{Matrix: m.Key, Reported: !admin}); err != nil {
		return nil, err
	}
	return s.RiskView(ctx, tx, actor, el.ID)
}

// scoresToWrite applica le valutazioni indicate sopra quelle correnti e rifiuta un residuo oltre l'inerente.
func scoresToWrite(m *config.Matrix, cur *riskRow, in RiskInput, changes *core.RiskChanges) (il, ii, rl, ri *int16, err error) {
	il, ii, rl, ri = cur.IL, cur.II, cur.RL, cur.RI
	if in.InherentLikelihood != nil || in.InherentImpact != nil {
		if il, ii, err = pair("inherent", m, in.InherentLikelihood, in.InherentImpact); err != nil {
			return nil, nil, nil, nil, err
		}
		changes.Inherent = true
	}
	if in.ResidualLikelihood != nil || in.ResidualImpact != nil {
		if rl, ri, err = pair("residual", m, in.ResidualLikelihood, in.ResidualImpact); err != nil {
			return nil, nil, nil, nil, err
		}
		changes.Residual = true
	}
	// Il residuo non supera l'inerente: la valutazione si fa dopo i controlli, non prima.
	if il != nil && rl != nil && int(*rl)*int(*ri) > int(*il)*int(*ii) {
		return nil, nil, nil, nil, engine.InvalidCode("validation.risk.residual_over_inherent", "residual", "il rischio residuo non può superare quello inerente")
	}
	return il, ii, rl, ri, nil
}

// treatmentToWrite ricava il trattamento da scrivere, validando quello indicato.
func treatmentToWrite(cur *riskRow, in RiskInput, changes *core.RiskChanges) (*string, error) {
	treatment := cur.Treatment
	if in.Treatment != nil {
		t, ok := normTreatment(*in.Treatment)
		if !ok {
			return nil, engine.InvalidValue("treatment", "trattamento non ammesso (mitigare, accettare, trasferire, evitare)")
		}
		if t == "" {
			treatment = nil
		} else {
			treatment = &t
		}
		changes.Treatment = &t
	}
	return treatment, nil
}

// textsToWrite ricava categoria e piano di trattamento da scrivere, con i limiti di lunghezza.
func textsToWrite(cur *riskRow, in RiskInput, changes *core.RiskChanges) (string, string, error) {
	category, plan := cur.Category, cur.Plan
	if in.Category != nil {
		category = strings.TrimSpace(*in.Category)
		if len(category) > 120 {
			return "", "", engine.TooLong("category", 120, "categoria troppo lunga (massimo 120 caratteri)")
		}
		changes.Category = true
	}
	if in.TreatmentPlan != nil {
		plan = strings.TrimSpace(*in.TreatmentPlan)
		if len(plan) > 10000 {
			return "", "", engine.InvalidCode("validation.risk.plan_too_long", "treatment_plan", "piano troppo lungo")
		}
		changes.TreatmentPlan = true
	}
	return category, plan, nil
}

// duesToWrite ricava le scadenze di trattamento e di revisione da scrivere.
func duesToWrite(cur *riskRow, in RiskInput, changes *core.RiskChanges) (tdue, rdue *time.Time, err error) {
	tdue, rdue = cur.TreatmentDue, cur.ReviewDue
	if in.TreatmentDue != nil {
		if tdue, err = core.ParseDate("treatment_due", *in.TreatmentDue); err != nil {
			return nil, nil, err
		}
		changes.TreatmentDue = true
	}
	if in.ReviewDue != nil {
		if rdue, err = core.ParseDate("review_due", *in.ReviewDue); err != nil {
			return nil, nil, err
		}
		changes.ReviewDue = true
	}
	return tdue, rdue, nil
}

// writeRisk applica la valutazione e il trattamento (già autorizzati).
func (s *Service) writeRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, m *config.Matrix, in RiskInput, created bool) error {
	cur, err := loadRisk(ctx, tx, id, true)
	if err != nil {
		return err
	}
	var changes core.RiskChanges
	il, ii, rl, ri, err := scoresToWrite(m, cur, in, &changes)
	if err != nil {
		return err
	}
	treatment, err := treatmentToWrite(cur, in, &changes)
	if err != nil {
		return err
	}
	category, plan, err := textsToWrite(cur, in, &changes)
	if err != nil {
		return err
	}
	tdue, rdue, err := duesToWrite(cur, in, &changes)
	if err != nil {
		return err
	}
	if err := risksql.New(tx).UpdateRiskAssessment(ctx, risksql.UpdateRiskAssessmentParams{ElementID: id,
		InherentLikelihood: il, InherentImpact: ii, ResidualLikelihood: rl, ResidualImpact: ri,
		InherentScore: core.ScoreProduct(il, ii), ResidualScore: core.ScoreProduct(rl, ri), Treatment: treatment,
		Category: category, TreatmentPlan: plan, TreatmentDue: tdue, ReviewDue: rdue,
		Assessed: changes.Inherent || changes.Residual, TreatmentDueChanged: changes.TreatmentDue, ReviewDueChanged: changes.ReviewDue}); err != nil {
		return err
	}
	if changes.None() || created {
		return nil
	}
	payload := core.RiskAssessment{}
	if sc := scoreOf(m, il, ii); sc != nil && changes.Inherent {
		v := fmt.Sprintf("%d × %d = %d (%s)", sc.Likelihood, sc.Impact, sc.Score, sc.BandName)
		payload.Inherent = &v
	}
	if sc := scoreOf(m, rl, ri); sc != nil && changes.Residual {
		v := fmt.Sprintf("%d × %d = %d (%s)", sc.Likelihood, sc.Impact, sc.Score, sc.BandName)
		payload.Residual = &v
	}
	if changes.Treatment != nil {
		v := Treatments[*changes.Treatment]
		payload.Treatment = &v
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "risk", "assessment", payload, nil); err != nil {
		return err
	}
	return core.AuditedValue(ctx, tx, actor, "risk.update", core.RiskType, id, core.RiskUpdated{Changed: changes.Fields()})
}

// touchesAdminFields dice se l'input cambia campi che solo risk.admin può modificare.
func touchesAdminFields(in RiskInput) bool {
	return in.Title != nil || in.Description != nil || in.Category != nil || in.Matrix != nil || in.OwnerID != nil ||
		in.InherentImpact != nil || in.InherentLikelihood != nil
}

// switchRiskMatrix passa il rischio alla matrice indicata (azzerando la valutazione) e restituisce quella in uso.
func switchRiskMatrix(ctx context.Context, tx pgx.Tx, id string, m *config.Matrix, in RiskInput) (*config.Matrix, error) {
	if in.Matrix != nil {
		nm, err := config.MatrixFor(ctx, tx, *in.Matrix)
		if err != nil {
			return nil, err
		}
		if nm.ID != m.ID {
			// Cambiando matrice la valutazione va rifatta sui nuovi livelli.
			if err := risksql.New(tx).ResetRiskMatrix(ctx, risksql.ResetRiskMatrixParams{ElementID: id, MatrixID: nm.ID}); err != nil {
				return nil, err
			}
			m = nm
		}
	}
	return m, nil
}

// UpdateRisk modifica valutazione, trattamento, titolare e testi del rischio. Il titolare può
// aggiornare trattamento, piano, scadenze e residuo; il resto vuole risk.admin.
func (s *Service) UpdateRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in RiskInput) (*RiskView, error) {
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.RiskType)
	if err != nil {
		return nil, err
	}
	ok, err := canEditRisk(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	admin := actor.Has(core.PermAdmin)
	if !admin && touchesAdminFields(in) {
		return nil, engine.ErrForbidden
	}
	cur, err := loadRisk(ctx, tx, el.ID, true)
	if err != nil {
		return nil, err
	}
	if cur.Acceptance == "pending" && (in.ResidualImpact != nil || in.ResidualLikelihood != nil || in.Treatment != nil) {
		return nil, engine.InvalidCode("validation.risk.acceptance_pending", "acceptance", "l'accettazione è in approvazione: il residuo e il trattamento non si cambiano ora")
	}
	m, err := config.MatrixByID(ctx, tx, cur.MatrixID)
	if err != nil {
		return nil, err
	}
	if m, err = switchRiskMatrix(ctx, tx, el.ID, m, in); err != nil {
		return nil, err
	}
	if in.Title != nil || in.Description != nil {
		if _, err := s.Eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Title: in.Title, BodyText: in.Description}); err != nil {
			return nil, err
		}
	}
	if err := s.writeRisk(ctx, tx, actor, el.ID, m, in, false); err != nil {
		return nil, err
	}
	if in.OwnerID != nil {
		if err := core.ChangeOwner(ctx, tx, actor, el.ID, core.RoleRiskOwner, *in.OwnerID); err != nil {
			return nil, err
		}
	}
	return s.RiskView(ctx, tx, actor, el.ID)
}

// ---------------------------------------------------------------------------
// Heatmap

// Cell è una cella della heatmap con i rischi che vi cadono.
type Cell struct {
	Likelihood int      `json:"likelihood"`
	Impact     int      `json:"impact"`
	Score      int      `json:"score"`
	Band       string   `json:"band"`
	Tone       string   `json:"tone"`
	Count      int      `json:"count"`
	Keys       []string `json:"keys"`
}

// Heatmap è la matrice con i conteggi del rischio inerente e residuo dei rischi aperti.
type Heatmap struct {
	Matrix   *config.Matrix `json:"matrix"`
	Inherent []Cell         `json:"inherent"`
	Residual []Cell         `json:"residual"`
}

// HeatmapOf calcola la heatmap della matrice predefinita sui rischi aperti.
func (s *Service) HeatmapOf(ctx context.Context, tx pgx.Tx, m *config.Matrix) (*Heatmap, error) {
	h := &Heatmap{Matrix: m}
	cells := func() []Cell {
		out := make([]Cell, 0, m.MaxScore())
		for l := 1; l <= len(m.Likelihood); l++ {
			for i := 1; i <= len(m.Impact); i++ {
				c := Cell{Likelihood: l, Impact: i, Score: l * i, Keys: []string{}}
				if b := m.Band(c.Score); b != nil {
					c.Band, c.Tone = b.Key, b.Tone
				}
				out = append(out, c)
			}
		}
		return out
	}
	h.Inherent, h.Residual = cells(), cells()
	rows, err := risksql.New(tx).HeatmapRisks(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	var key string
	add := func(list []Cell, l, i *int16) {
		if l == nil || i == nil {
			return
		}
		idx := (int(*l)-1)*len(m.Impact) + int(*i) - 1
		if idx >= 0 && idx < len(list) {
			list[idx].Count++
			if len(list[idx].Keys) < 20 {
				list[idx].Keys = append(list[idx].Keys, key)
			}
		}
	}
	for _, r := range rows {
		key = r.Key
		add(h.Inherent, r.IL, r.II)
		add(h.Residual, r.RL, r.RI)
	}
	return h, nil
}

// PhaseFor trova la fase del processo dell'elemento in cui una regola esegue l'azione
// indicata con quel riferimento (le fasi restano configurabili).
func (s *Service) PhaseFor(ctx context.Context, tx pgx.Tx, el *engine.Element, kind, ref string) (string, error) {
	if el.ProcessVersionID == nil {
		return "", nil
	}
	raw, err := risksql.New(tx).ProcessDefinition(ctx, *el.ProcessVersionID)
	if err != nil {
		return "", err
	}
	w, err := engine.DecodeDefinition(raw)
	if err != nil {
		return "", err
	}
	for _, r := range w.Rules {
		ph, ok := strings.CutPrefix(r.On, "enter:")
		if !ok || r.When != "" {
			continue
		}
		for _, a := range r.Actions {
			if a.Kind == kind && a.Ref == ref {
				return ph, nil
			}
		}
	}
	return "", nil
}

// CurrentScore usa l'inerente solo finché non è disponibile il residuo.
// La matrice dei residui continua a mostrare esclusivamente misure effettive.
func (it RiskItem) CurrentScore() (*Score, string) {
	if it.Residual != nil {
		return it.Residual, "residuo"
	}
	if it.Inherent != nil {
		return it.Inherent, "inerente"
	}
	return nil, "da valutare"
}
