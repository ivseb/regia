package ai

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
)

// Resa delle proposte (catena richiesta → test): per ogni funzione, quante
// proposte sono nate negli ultimi giorni, quante la persona ha accettato (e quante dopo averle
// cambiate), scartato o lasciato in attesa, quante non sono riuscite e quanto sono costate.
//
// Fonti:
//   - ai_proposals (assistente, client MCP e bozze della scheda; feature vuota = «assistant»):
//     la tabella non sa se la persona ha cambiato la proposta, quindi «modificate» resta vuoto;
//   - questionnaire_ai_proposals (questionari), test_case_ai_proposals (casi di test dalla story),
//     impact_ai_proposals (impatti proposti dalla richiesta; «modificata» = tipo di intervento cambiato)
//     e story_ai_proposals (story dall'epic; «modificata» = titolo, descrizione, criteri o punti cambiati):
//     accettate, modificate e accettate, scartate; le proposte superate da una nuova richiesta non
//     contano;
//   - le proposte di casi di test, impatti e story scritte da un client MCP (origin = 'mcp') stanno in una riga a parte della stessa funzione, con Origin «mcp»: costo e chiamate zero
//     (il modello è del client);
//   - test_regression_proposals (regressione per rischio): solo le proposte ordinate dall'AI
//     (ai = true); un caso proposto non si modifica, quindi «modificate» resta vuoto;
//   - le funzioni che non conservano le proposte (classificazione e GRC) si leggono dalle decisioni
//     nel registro delle chiamate (righe «regia» con il modello «proposal:…»): si conoscono solo
//     quelle decise, quindi «in attesa» resta vuoto;
//   - il costo viene da ai_calls per funzione, nello stesso periodo.

// YieldDays sono i periodi ammessi, in giorni.
var YieldDays = []int{30, 90, 365}

// decisionOnlyFeatures non conservano le proposte: le decisioni stanno solo nel registro.
var decisionOnlyFeatures = []string{FeatureTriage, FeatureGRC}

// proposingFeatures sono le funzioni che fanno proposte da decidere.
var proposingFeatures = []string{FeatureAssistant, FeatureDrafts, FeatureTriage, FeatureGRC, FeatureQuestionnaire, FeatureTestCases, FeatureRegression, FeatureImpacts, FeatureStories}

// YieldRow è la resa di una funzione. I puntatori nulli dicono «dato non disponibile».
type YieldRow struct {
	Feature string `json:"feature"`
	// Origin: vuoto = le proposte del modello di Regia; «mcp» = quelle scritte da un client MCP.
	Origin    string `json:"origin,omitempty"`
	Proposes  bool   `json:"proposes"`
	Created   int64  `json:"created"`
	Accepted  int64  `json:"accepted"`
	Edited    *int64 `json:"edited"`
	Discarded int64  `json:"discarded"`
	Pending   *int64 `json:"pending"`
	Failed    int64  `json:"failed"`
	// AcceptanceRate: accettate (comprese le modificate) su quelle decise (accettate + scartate).
	AcceptanceRate *float64 `json:"acceptance_rate"`
	Calls          int64    `json:"calls"`
	CostUSD        float64  `json:"cost_usd"`
	// CostPerAccepted: costo della funzione nel periodo diviso le proposte accettate.
	CostPerAccepted *float64 `json:"cost_per_accepted"`
}

// Yield è la resa delle proposte di un periodo.
type Yield struct {
	Days     int        `json:"days"`
	Since    time.Time  `json:"since"`
	Features []YieldRow `json:"features"`
	Total    YieldRow   `json:"total"`
}

func i64(n int64) *int64 { return &n }

// Yield calcola la resa degli ultimi days giorni (30, 90 o 365; 0 = 30).
func (s *Service) Yield(ctx context.Context, tx pgx.Tx, days int) (*Yield, error) {
	if days == 0 {
		days = 30
	}
	if !slices.Contains(YieldDays, days) {
		return nil, invalid("days", "ai.yield_days_invalid", "periodo non valido: 30, 90 o 365 giorni")
	}
	out := &Yield{Days: days, Features: []YieldRow{}}
	q := aisql.New(tx)
	since, err := q.YieldSince(ctx, int32(days))
	if err != nil {
		return nil, err
	}
	out.Since = since
	yb := &yieldBuilder{rows: map[string]*YieldRow{}}
	// Proposte conservate, per fonte. Ogni query dà funzione, create, accettate, modificate (-1 =
	// non noto), scartate, in attesa (-1 = non noto), non riuscite.
	sources, err := yieldSources(ctx, q, out.Since)
	if err != nil {
		return nil, err
	}
	yb.addSources(sources)
	// Costo per funzione: le chiamate al modello (le decisioni costano zero e non contano).
	costs, err := q.YieldCosts(ctx, out.Since)
	if err != nil {
		return nil, err
	}
	yb.addCosts(costs)
	// Le funzioni che propongono compaiono anche senza dati, nell'ordine di Features.
	for _, f := range proposingFeatures {
		yb.get(f, "")
	}
	yb.totals(out)
	sortYieldRows(out.Features)
	return out, nil
}

// yieldBuilder accumula le righe del rendimento per funzione e origine.
type yieldBuilder struct {
	rows map[string]*YieldRow
}

// get dà la riga della funzione e dell'origine (le proposte di Regia hanno origine vuota), creandola se manca.
func (b *yieldBuilder) get(f, origin string) *YieldRow {
	if origin == OriginRegia {
		origin = ""
	}
	k := f + "\x00" + origin
	r, ok := b.rows[k]
	if !ok {
		r = &YieldRow{Feature: f, Origin: origin, Proposes: slices.Contains(proposingFeatures, f)}
		b.rows[k] = r
	}
	return r
}

// addSources somma le proposte conservate; modificate e in attesa restano ignote se nessuna fonte le conosce.
func (b *yieldBuilder) addSources(sources [][]aisql.YieldAssistantRow) {
	for _, list := range sources {
		for _, r := range list {
			a := b.get(r.Feature, r.Origin)
			a.Proposes = true
			a.Created += r.Created
			a.Accepted += r.Accepted
			a.Discarded += r.Discarded
			a.Failed += r.Failed
			if r.Edited >= 0 {
				a.Edited = i64(r.Edited + n64(a.Edited))
			}
			if r.Pending >= 0 {
				a.Pending = i64(r.Pending + n64(a.Pending))
			}
		}
	}
}

// addCosts assegna chiamate e costo alla riga di Regia di ogni funzione, saltando quelle senza niente.
func (b *yieldBuilder) addCosts(costs []aisql.YieldCostsRow) {
	for _, c := range costs {
		if c.Calls == 0 && c.CostUsd == 0 && b.rows[c.Feature+"\x00"] == nil {
			continue
		}
		r := b.get(c.Feature, "")
		r.Calls, r.CostUSD = c.Calls, c.CostUsd
	}
}

// totals chiude le righe, le porta in out.Features e calcola il totale.
func (b *yieldBuilder) totals(out *Yield) {
	t := &out.Total
	t.Feature, t.Proposes = "", true
	var tEdited, tPending int64
	for _, r := range b.rows {
		finish(r)
		out.Features = append(out.Features, *r)
		t.Created += r.Created
		t.Accepted += r.Accepted
		t.Discarded += r.Discarded
		t.Failed += r.Failed
		t.Calls += r.Calls
		t.CostUSD += r.CostUSD
		tEdited += n64(r.Edited)
		tPending += n64(r.Pending)
	}
	t.Edited, t.Pending = i64(tEdited), i64(tPending)
	finish(t)
}

// sortYieldRows ordina: prima le funzioni che propongono, poi come in Features, poi per origine.
func sortYieldRows(rows []YieldRow) {
	order := func(k string) int {
		for i, f := range Features {
			if f.Key == k {
				return i
			}
		}
		return len(Features)
	}
	slices.SortFunc(rows, func(a, b YieldRow) int {
		if a.Proposes != b.Proposes {
			if a.Proposes {
				return -1
			}
			return 1
		}
		if oa, ob := order(a.Feature), order(b.Feature); oa != ob {
			return oa - ob
		}
		if a.Feature != b.Feature {
			if a.Feature < b.Feature {
				return -1
			}
			return 1
		}
		// Nella stessa funzione prima le proposte di Regia, poi quelle del client MCP.
		if a.Origin < b.Origin {
			return -1
		}
		return 1
	})
}

// yieldSources legge le proposte conservate, una query per fonte. Hanno tutte le stesse colonne:
// le righe generate si convertono nel tipo della prima.
func yieldSources(ctx context.Context, q *aisql.Queries, since time.Time) ([][]aisql.YieldAssistantRow, error) {
	var out [][]aisql.YieldAssistantRow
	add := func(list []aisql.YieldAssistantRow, err error) error {
		out = append(out, list)
		return err
	}
	if err := add(q.YieldAssistant(ctx, since)); err != nil {
		return nil, err
	}
	qs, err := q.YieldQuestionnaires(ctx, aisql.YieldQuestionnairesParams{Feature: FeatureQuestionnaire, Since: since})
	if err != nil {
		return nil, err
	}
	out = append(out, convertAll(qs, func(r aisql.YieldQuestionnairesRow) aisql.YieldAssistantRow { return aisql.YieldAssistantRow(r) }))
	tc, err := q.YieldTestCases(ctx, aisql.YieldTestCasesParams{Feature: FeatureTestCases, Since: since})
	if err != nil {
		return nil, err
	}
	out = append(out, convertAll(tc, func(r aisql.YieldTestCasesRow) aisql.YieldAssistantRow { return aisql.YieldAssistantRow(r) }))
	im, err := q.YieldImpacts(ctx, aisql.YieldImpactsParams{Feature: FeatureImpacts, Since: since})
	if err != nil {
		return nil, err
	}
	out = append(out, convertAll(im, func(r aisql.YieldImpactsRow) aisql.YieldAssistantRow { return aisql.YieldAssistantRow(r) }))
	st, err := q.YieldStories(ctx, aisql.YieldStoriesParams{Feature: FeatureStories, Since: since})
	if err != nil {
		return nil, err
	}
	out = append(out, convertAll(st, func(r aisql.YieldStoriesRow) aisql.YieldAssistantRow { return aisql.YieldAssistantRow(r) }))
	rg, err := q.YieldRegression(ctx, aisql.YieldRegressionParams{Feature: FeatureRegression, Since: since})
	if err != nil {
		return nil, err
	}
	out = append(out, convertAll(rg, func(r aisql.YieldRegressionRow) aisql.YieldAssistantRow { return aisql.YieldAssistantRow(r) }))
	dc, err := q.YieldDecisions(ctx, aisql.YieldDecisionsParams{Since: since, Features: decisionOnlyFeatures})
	if err != nil {
		return nil, err
	}
	out = append(out, convertAll(dc, func(r aisql.YieldDecisionsRow) aisql.YieldAssistantRow { return aisql.YieldAssistantRow(r) }))
	return out, nil
}

func n64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// finish calcola tasso di accettazione e costo per proposta accettata.
func finish(r *YieldRow) {
	if decided := r.Accepted + r.Discarded; decided > 0 {
		v := float64(r.Accepted) / float64(decided)
		r.AcceptanceRate = &v
	}
	if r.Accepted > 0 {
		v := r.CostUSD / float64(r.Accepted)
		r.CostPerAccepted = &v
	}
}
