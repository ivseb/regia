package risks

import (
	"context"
	"encoding/csv"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Registro dei rischi

// PhaseOpen nel filtro del registro vale per tutti i rischi non chiusi né annullati.
const PhaseOpen = "open"

// RiskFilter filtra il registro.
type RiskFilter struct {
	Q         string
	Phase     string // nome della fase oppure PhaseOpen
	Band      string // chiave della fascia del residuo (o dell'inerente se il residuo manca)
	Treatment string
	Category  string
	Over      bool
	Owner     string
	Target    string // chiave o id di un'applicazione, asset o fornitore collegato
	// Linked: i rischi collegati a una scheda che l'attore legge (sintesi della richiesta, scheda
	// dell'applicazione): tutti, perché chi chiama ne mostra solo chiave, titolo, fase e livello. Non viene
	// mai dalla rotta dell'elenco.
	Linked bool
}

// RiskItem è una riga del registro.
type RiskItem struct {
	MatrixID      string   `json:"matrix_id"`
	ID            string   `json:"id"`
	Key           string   `json:"key"`
	Title         string   `json:"title"`
	Phase         string   `json:"phase"`
	PhaseCategory string   `json:"phase_category"`
	Category      string   `json:"category"`
	Inherent      *Score   `json:"inherent"`
	Residual      *Score   `json:"residual"`
	Treatment     string   `json:"treatment"`
	TreatmentName string   `json:"treatment_name"`
	TreatmentDue  *string  `json:"treatment_due"`
	ReviewDue     *string  `json:"review_due"`
	Acceptance    string   `json:"acceptance"`
	AcceptanceNm  string   `json:"acceptance_name"`
	Owner         *string  `json:"owner"`
	Targets       []string `json:"targets"`
	Controls      int      `json:"controls"`
	Overdue       bool     `json:"overdue"`
}

// RiskRegister è il registro dei rischi filtrato, con le fasi per il filtro.
type RiskRegister struct {
	Items      []RiskItem     `json:"items"`
	Phases     []string       `json:"phases"`
	Categories []string       `json:"categories"`
	Matrix     *config.Matrix `json:"matrix"`
	// Bands: le fasce fra cui filtrare, di tutte le matrici usate dai rischi del registro.
	Bands     []config.Band `json:"bands"`
	CanCreate bool          `json:"can_create"`
	// Partial: l'attore non legge il registro (risk.read): vede solo i rischi in cui è coinvolto.
	Partial bool `json:"partial"`
}

// Risks restituisce il registro dei rischi (risk.read); chi non lo legge trova solo i rischi in cui è coinvolto.
func (s *Service) Risks(ctx context.Context, tx pgx.Tx, actor engine.Actor, f RiskFilter) (*RiskRegister, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	rows, err := risksql.New(tx).RiskRegister(ctx, risksql.RiskRegisterParams{AllVisible: f.Linked || core.SeesAll(actor, core.RiskType), Member: core.OptionalTrim(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	list := make([]*riskRow, len(rows))
	for i, row := range rows {
		r := riskRow(row)
		list[i] = &r
	}
	matrices := map[string]*config.Matrix{}
	ms, err := s.Matrices(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		matrices[m.ID] = m
	}
	ex, err := registerExtras(ctx, tx, list)
	if err != nil {
		return nil, err
	}
	reg := &RiskRegister{Items: []RiskItem{}, Phases: []string{}, Categories: []string{}, CanCreate: actor.Has(core.PermAdmin), Partial: !core.SeesAll(actor, core.RiskType)}
	if len(ms) > 0 {
		reg.Matrix = ms[0]
	}
	seenPhase, seenCat, used := map[string]bool{}, map[string]bool{}, map[string]bool{}
	q := strings.ToLower(strings.TrimSpace(f.Q))
	today := s.Today()
	for _, r := range list {
		m := matrices[r.MatrixID]
		if m == nil {
			continue
		}
		used[m.ID] = true
		seenPhase[r.Phase] = true
		if !seenCat[r.Category] && r.Category != "" {
			seenCat[r.Category] = true
			reg.Categories = append(reg.Categories, r.Category)
		}
		e := ex[r.ID]
		it, open := registerItem(r, m, e, today)
		if riskFiltered(f, q, r, it, e, open) {
			continue
		}
		reg.Items = append(reg.Items, it)
	}
	reg.Bands = usedBands(ms, used)
	reg.Phases, err = phasesInOrder(ctx, tx, seenPhase)
	return reg, err
}

// phasesInOrder mette le fasi dei rischi che l'attore vede nell'ordine del processo.
func phasesInOrder(ctx context.Context, tx pgx.Tx, seen map[string]bool) ([]string, error) {
	names, err := risksql.New(tx).RiskPhaseOrder(ctx)
	if err != nil {
		return nil, err
	}
	return append([]string{}, slices.DeleteFunc(names, func(n string) bool { return !seen[n] })...), nil
}

// usedBands unisce le fasce delle matrici usate, nell'ordine in cui le matrici sono elencate; senza rischi valgono quelle
// della prima. Il filtro confronta la chiave: la stessa chiave in due matrici è una voce sola, con i nomi che ha nell'una e nell'altra.
func usedBands(ms []*config.Matrix, used map[string]bool) []config.Band {
	out := []config.Band{}
	for i, m := range ms {
		if !used[m.ID] && (len(used) > 0 || i > 0) {
			continue
		}
		for _, b := range m.Bands {
			at := slices.IndexFunc(out, func(x config.Band) bool { return x.Key == b.Key })
			if at < 0 {
				out = append(out, b)
			} else if !slices.Contains(strings.Split(out[at].Name, " / "), b.Name) {
				out[at].Name += " / " + b.Name
			}
		}
	}
	return out
}

// registerItem compone la riga del registro di un rischio e dice se è ancora aperto.
func registerItem(r *riskRow, m *config.Matrix, e *registerExtra, today time.Time) (RiskItem, bool) {
	it := RiskItem{MatrixID: r.MatrixID, ID: r.ID, Key: r.Key, Title: r.Title, Phase: r.Phase, PhaseCategory: r.PhaseCat, Category: r.Category,
		Inherent: scoreOf(m, r.IL, r.II), Residual: scoreOf(m, r.RL, r.RI), TreatmentDue: core.DateStr(r.TreatmentDue), ReviewDue: core.DateStr(r.ReviewDue),
		Acceptance: r.Acceptance, AcceptanceNm: AcceptanceNames[r.Acceptance], Owner: e.owner, Targets: e.targets, Controls: e.controls}
	if r.Treatment != nil {
		it.Treatment, it.TreatmentName = *r.Treatment, Treatments[*r.Treatment]
	}
	open := r.PhaseCat != "done" && r.PhaseCat != "cancelled"
	it.Overdue = open && ((r.TreatmentDue != nil && r.TreatmentDue.Before(today) && r.PhaseCat == "in_progress" && strings.EqualFold(r.Phase, "In trattamento")) ||
		(r.ReviewDue != nil && r.ReviewDue.Before(today)))
	return it, open
}

// riskFiltered applica i filtri del registro: true se la riga va esclusa.
func riskFiltered(f RiskFilter, q string, r *riskRow, it RiskItem, e *registerExtra, open bool) bool {
	return riskFilteredByState(f, r, it, open) || riskFilteredByLink(f, q, r, e)
}

// riskFilteredByState applica i filtri su fase, fascia, trattamento, categoria e soglia.
func riskFilteredByState(f RiskFilter, r *riskRow, it RiskItem, open bool) bool {
	current, _ := it.CurrentScore()
	switch {
	case f.Phase == PhaseOpen && !open:
		return true
	case f.Phase != "" && f.Phase != PhaseOpen && !strings.EqualFold(f.Phase, r.Phase):
		return true
	case f.Band != "" && (current == nil || current.Band != f.Band):
		return true
	case f.Treatment != "" && (r.Treatment == nil || (*r.Treatment != f.Treatment && Treatments[*r.Treatment] != f.Treatment)):
		return true
	case f.Category != "" && !strings.EqualFold(f.Category, r.Category):
		return true
	case f.Over && (current == nil || !current.Over || !open):
		return true
	}
	return false
}

// riskFilteredByLink applica i filtri su titolare, collegamenti e testo libero.
func riskFilteredByLink(f RiskFilter, q string, r *riskRow, e *registerExtra) bool {
	switch {
	case f.Owner != "" && (e.ownerID == nil || *e.ownerID != f.Owner):
		return true
	case f.Target != "" && !containsFold(e.targetID, f.Target):
		return true
	case q != "" && !strings.Contains(strings.ToLower(r.Title+" "+r.Key+" "+r.Category+" "+strings.Join(e.targets, " ")), q):
		return true
	}
	return false
}

// registerExtra raccoglie per ogni rischio i collegamenti, i controlli e il titolare mostrati nel registro.
type registerExtra struct {
	targets  []string
	targetID []string
	controls int
	owner    *string
	ownerID  *string
}

// registerExtras legge collegamenti, controlli e titolari di tutti i rischi con tre query.
func registerExtras(ctx context.Context, tx pgx.Tx, list []*riskRow) (map[string]*registerExtra, error) {
	q := risksql.New(tx)
	ex := make(map[string]*registerExtra, len(list))
	for _, r := range list {
		ex[r.ID] = &registerExtra{targets: []string{}}
	}
	targets, err := q.RiskTargets(ctx, core.RelRiskOf)
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		if e := ex[t.RiskID]; e != nil {
			e.targets = append(e.targets, t.Title)
			e.targetID = append(e.targetID, t.ID, t.Key)
		}
	}
	controls, err := q.ControlCounts(ctx, core.RelMitigates)
	if err != nil {
		return nil, err
	}
	for _, c := range controls {
		if e := ex[c.RiskID]; e != nil {
			e.controls = int(c.Count)
		}
	}
	owners, err := q.RiskOwners(ctx, core.RoleRiskOwner)
	if err != nil {
		return nil, err
	}
	for _, o := range owners {
		if e := ex[o.RiskID]; e != nil && e.owner == nil {
			e.owner, e.ownerID = o.Name, o.MemberID
		}
	}
	return ex, nil
}

func containsFold(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, strings.TrimSpace(v)) {
			return true
		}
	}
	return false
}

// WriteRisksCSV scrive il registro in CSV (separatore punto e virgola, come gli altri export).
func (reg *RiskRegister) WriteCSV(w io.Writer) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{"Chiave", "Titolo", "Fase", "Categoria", "Probabilità inerente", "Impatto inerente", "Punteggio inerente", "Livello inerente",
		"Probabilità residua", "Impatto residuo", "Punteggio residuo", "Livello residuo", "Oltre la soglia", "Trattamento", "Scadenza trattamento",
		"Revisione", "Accettazione", "Titolare", "Collegato a", "Controlli", "Base della soglia"})
	num := func(sc *Score, f func(*Score) string) string {
		if sc == nil {
			return ""
		}
		return f(sc)
	}
	for _, it := range reg.Items {
		over := "no"
		score, basis := it.CurrentScore()
		if score == nil {
			over = ""
		} else if score.Over {
			over = "sì"
		}
		_ = cw.Write([]string{it.Key, it.Title, it.Phase, it.Category,
			num(it.Inherent, func(s *Score) string { return strconv.Itoa(s.Likelihood) }), num(it.Inherent, func(s *Score) string { return strconv.Itoa(s.Impact) }),
			num(it.Inherent, func(s *Score) string { return strconv.Itoa(s.Score) }), num(it.Inherent, func(s *Score) string { return s.BandName }),
			num(it.Residual, func(s *Score) string { return strconv.Itoa(s.Likelihood) }), num(it.Residual, func(s *Score) string { return strconv.Itoa(s.Impact) }),
			num(it.Residual, func(s *Score) string { return strconv.Itoa(s.Score) }), num(it.Residual, func(s *Score) string { return s.BandName }),
			over, it.TreatmentName, sqlval.Deref(it.TreatmentDue), sqlval.Deref(it.ReviewDue), it.AcceptanceNm, sqlval.Deref(it.Owner), strings.Join(it.Targets, ", "), strconv.Itoa(it.Controls), basis})
	}
	cw.Flush()
	return cw.Error()
}
