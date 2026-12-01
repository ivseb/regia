package ai

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Resa delle proposte (ondata 0 della catena richiesta → test): per ogni funzione, quante
// proposte sono nate negli ultimi giorni, quante la persona ha accettato (e quante dopo averle
// cambiate), scartato o lasciato in attesa, quante non sono riuscite e quanto sono costate.
//
// Fonti:
//   - ai_proposals (assistente, client MCP e bozze della scheda; feature vuota = «assistente»):
//     la tabella non sa se la persona ha cambiato la proposta, quindi «modificate» resta vuoto;
//   - questionnaire_ai_proposals (questionari), test_case_ai_proposals (casi di test dalla story),
//     impact_ai_proposals (impatti proposti dalla richiesta; «modificata» = tipo di intervento cambiato)
//     e story_ai_proposals (story dall'epic; «modificata» = titolo, descrizione, criteri o punti cambiati):
//     accettate, modificate e accettate, scartate; le proposte superate da una nuova richiesta non
//     contano;
//   - le proposte di casi di test, impatti e story scritte da un client MCP (origin = 'mcp', ondata
//     E) stanno in una riga a parte della stessa funzione, con Origin «mcp»: costo e chiamate zero
//     (il modello è del client);
//   - test_regression_proposals (regressione per rischio): solo le proposte ordinate dall'AI
//     (ai = true); un caso proposto non si modifica, quindi «modificate» resta vuoto;
//   - le funzioni che non conservano le proposte (classificazione e GRC) si leggono dalle decisioni
//     nel registro delle chiamate (righe «regia» con il modello «proposta:…»): si conoscono solo
//     quelle decise, quindi «in attesa» resta vuoto;
//   - il costo viene da ai_calls per funzione, nello stesso periodo.

// YieldDays sono i periodi ammessi, in giorni.
var YieldDays = []int{30, 90, 365}

// decisionOnlyFeatures non conservano le proposte: le decisioni stanno solo nel registro.
var decisionOnlyFeatures = []string{FeatureTriage, FeatureGRC}

// proposingFeatures sono le funzioni che fanno proposte da decidere.
var proposingFeatures = []string{"assistente", FeatureDrafts, FeatureTriage, FeatureGRC, FeatureQuestionnaire, FeatureTestCases, FeatureRegression, FeatureImpacts, FeatureStories}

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
	if err := tx.QueryRow(ctx, `select now() - make_interval(days => $1)`, days).Scan(&out.Since); err != nil {
		return nil, err
	}
	rows := map[string]*YieldRow{}
	get := func(f, origin string) *YieldRow {
		if origin == OriginRegia {
			origin = ""
		}
		k := f + "\x00" + origin
		r, ok := rows[k]
		if !ok {
			r = &YieldRow{Feature: f, Origin: origin, Proposes: slices.Contains(proposingFeatures, f)}
			rows[k] = r
		}
		return r
	}
	// Proposte conservate, per fonte. Ogni query dà funzione, create, accettate, modificate (-1 =
	// non noto), scartate, in attesa (-1 = non noto), non riuscite.
	sources := []string{
		`select coalesce(nullif(feature, ''), 'assistente'), count(*), count(*) filter (where status = 'applied'), -1::int8,
			count(*) filter (where status = 'rejected'), count(*) filter (where status = 'pending'), count(*) filter (where status = 'failed'), ''
		from ai_proposals where created_at >= $1 group by 1`,
		`select '` + FeatureQuestionnaire + `', count(*), count(*) filter (where status in ('accepted','edited')), count(*) filter (where status = 'edited'),
			count(*) filter (where status = 'discarded'), count(*) filter (where status = 'proposed'), 0::int8, ''
		from questionnaire_ai_proposals where created_at >= $1 and status <> 'superseded' having count(*) > 0`,
		`select '` + FeatureTestCases + `', count(*), count(*) filter (where status in ('accepted','edited')), count(*) filter (where status = 'edited'),
			count(*) filter (where status = 'discarded'), count(*) filter (where status = 'proposed'), count(*) filter (where status = 'failed'), origin
		from test_case_ai_proposals where created_at >= $1 and status <> 'superseded' group by origin`,
		`select '` + FeatureImpacts + `', count(*), count(*) filter (where status in ('accepted','edited')), count(*) filter (where status = 'edited'),
			count(*) filter (where status = 'discarded'), count(*) filter (where status = 'proposed'), count(*) filter (where status = 'failed'), origin
		from impact_ai_proposals where created_at >= $1 and status <> 'superseded' group by origin`,
		`select '` + FeatureStories + `', count(*), count(*) filter (where status in ('accepted','edited')), count(*) filter (where status = 'edited'),
			count(*) filter (where status = 'discarded'), count(*) filter (where status = 'proposed'), count(*) filter (where status = 'failed'), origin
		from story_ai_proposals where created_at >= $1 and status <> 'superseded' group by origin`,
		`select '` + FeatureRegression + `', count(*), count(*) filter (where status = 'accepted'), -1::int8,
			count(*) filter (where status = 'discarded'), count(*) filter (where status = 'proposed'), count(*) filter (where status = 'failed'), ''
		from test_regression_proposals where created_at >= $1 and ai and status <> 'superseded' having count(*) > 0`,
		`select feature, count(*), count(*) filter (where outcome = 'accepted_by_user'), -1::int8,
			count(*) filter (where outcome = 'rejected_by_user'), -1::int8, count(*) filter (where outcome = 'error'), ''
		from ai_calls where created_at >= $1 and provider = 'regia' and model like 'proposta:%' and feature = any($2) group by 1`,
	}
	for i, q := range sources {
		args := []any{out.Since}
		if i == len(sources)-1 {
			args = append(args, decisionOnlyFeatures)
		}
		rs, err := tx.Query(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		for rs.Next() {
			var f, origin string
			var created, accepted, edited, discarded, pending, failed int64
			if err := rs.Scan(&f, &created, &accepted, &edited, &discarded, &pending, &failed, &origin); err != nil {
				rs.Close()
				return nil, err
			}
			r := get(f, origin)
			r.Proposes = true
			r.Created += created
			r.Accepted += accepted
			r.Discarded += discarded
			r.Failed += failed
			if edited >= 0 {
				r.Edited = i64(edited + n64(r.Edited))
			}
			if pending >= 0 {
				r.Pending = i64(pending + n64(r.Pending))
			}
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return nil, err
		}
	}
	// Costo per funzione: le chiamate al modello (le decisioni costano zero e non contano).
	rs, err := tx.Query(ctx, `select feature, count(*) filter (where provider <> 'regia'), coalesce(sum(cost_usd), 0)::float8
		from ai_calls where created_at >= $1 group by 1`, out.Since)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var f string
		var calls int64
		var cost float64
		if err := rs.Scan(&f, &calls, &cost); err != nil {
			rs.Close()
			return nil, err
		}
		if calls == 0 && cost == 0 && rows[f+"\x00"] == nil {
			continue
		}
		r := get(f, "")
		r.Calls, r.CostUSD = calls, cost
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	// Le funzioni che propongono compaiono anche senza dati, nell'ordine di Features.
	for _, f := range proposingFeatures {
		get(f, "")
	}
	order := func(k string) int {
		for i, f := range Features {
			if f.Key == k {
				return i
			}
		}
		return len(Features)
	}
	t := &out.Total
	t.Feature, t.Proposes = "", true
	var tEdited, tPending int64
	for _, r := range rows {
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
	slices.SortFunc(out.Features, func(a, b YieldRow) int {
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
