package incidents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------------
// Classificazione

// CriterionResult è l'esito di un criterio.
type CriterionResult struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Met     bool   `json:"met"`
	Primary bool   `json:"primary,omitempty"`
}

// SchemeResult è l'esito di uno schema su un incidente.
type SchemeResult struct {
	Key       string            `json:"key"`
	Name      string            `json:"name"`
	Outcome   string            `json:"outcome"`
	Positive  bool              `json:"positive"`
	Criteria  []CriterionResult `json:"criteria"`
	Reference string            `json:"reference,omitempty"`
	At        time.Time         `json:"at"`
}

func evalScheme(sc config.Scheme, base engine.Facts) SchemeResult {
	f := engine.Facts{}
	for k, v := range base {
		f[k] = v
	}
	res := SchemeResult{Key: sc.Key, Name: sc.Name, Reference: sc.Reference, Criteria: []CriterionResult{}}
	met, prim, sec := 0, 0, 0
	for _, c := range sc.Criteria {
		cond, err := engine.ParseCondition(c.Condition)
		ok := err == nil && cond.Eval(base)
		f.Set("criterion."+c.Key, ok)
		res.Criteria = append(res.Criteria, CriterionResult{Key: c.Key, Name: c.Name, Met: ok, Primary: c.Primary})
		if ok {
			met++
			if c.Primary {
				prim++
			} else {
				sec++
			}
		}
	}
	f.Set("criteria_met", met)
	f.Set("primary_criteria", prim)
	f.Set("secondary_criteria", sec)
	when, err := engine.ParseCondition(sc.When)
	res.Positive = err == nil && when.Eval(f)
	res.Outcome = "non " + sc.OutcomeName
	if res.Positive {
		res.Outcome = sc.OutcomeName
	}
	return res
}

// Classification è l'esito della classificazione: uno per schema attivo.
type Classification struct {
	Results []SchemeResult `json:"results"`
	Major   bool           `json:"major"`
	// Created: notifiche generate da questa classificazione.
	Created int `json:"created"`
}

// Classify applica gli schemi all'incidente. Con dryRun restituisce l'esito senza salvarlo
// (anteprima); altrimenti salva, segna la classificazione nella timeline e genera le
// notifiche degli schemi con esito positivo (incident.manage).
func (s *Service) Classify(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, dryRun bool) (*Classification, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.IncidentType)
	if err != nil {
		return nil, err
	}
	if dryRun {
		return s.Evaluate(ctx, tx, el)
	}
	return s.classify(ctx, tx, actor, el.ID, false)
}

// Evaluate applica gli schemi dell'organizzazione all'incidente e dà l'esito della classificazione.
func (s *Service) Evaluate(ctx context.Context, tx pgx.Tx, el *engine.Element) (*Classification, error) {
	facts, err := s.Eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	schemes, err := s.Schemes(ctx, tx, true)
	if err != nil {
		return nil, err
	}
	out := &Classification{Results: []SchemeResult{}}
	now := s.NowUTC()
	for _, sc := range schemes {
		res := evalScheme(sc, facts)
		res.At = now
		out.Results = append(out.Results, res)
		out.Major = out.Major || res.Positive
	}
	return out, nil
}

// classificationChanged dice se l'esito è cambiato rispetto alla classificazione precedente.
func classificationChanged(prev *incidentRow, c *Classification, again bool) bool {
	changed := !again || prev.Major != c.Major
	for _, r := range c.Results {
		if p, ok := prev.Classification[r.Key]; !ok || p.Positive != r.Positive {
			changed = true
		}
	}
	return changed
}

// classifySchemes crea le notifiche degli schemi positivi, libera quelle degli altri e restituisce il riepilogo per schema.
func (s *Service) classifySchemes(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, prev *incidentRow, c *Classification, stored map[string]SchemeResult) ([]string, error) {
	schemes, err := s.Schemes(ctx, tx, true)
	if err != nil {
		return nil, err
	}
	var summary []string
	for _, sc := range schemes {
		res := stored[sc.Key]
		summary = append(summary, sc.Name+": "+res.Outcome)
		if res.Positive {
			n, err := s.ensureNotifications(ctx, tx, actor, prev, sc)
			if err != nil {
				return nil, err
			}
			c.Created += n
			if n > 0 {
				if err := s.NotifyIncident(ctx, tx, actor, id, classifiedNotice{Event: "incident_classified", Scheme: sc.Name, Outcome: sc.OutcomeName}); err != nil {
					return nil, err
				}
			}
		} else if err := incidentsql.New(tx).ReleaseNotRequired(ctx, incidentsql.ReleaseNotRequiredParams{IncidentID: id, SchemeKey: &sc.Key}); err != nil {
			return nil, err
		}
	}
	return summary, nil
}

// classify salva la classificazione e allinea le notifiche. again = riclassificazione dopo
// una modifica (nella timeline solo se l'esito cambia).
func (s *Service) classify(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, again bool) (*Classification, error) {
	el, err := s.Eng.Get(ctx, tx, core.Reader(actor.MemberID), id)
	if err != nil {
		return nil, err
	}
	prev, err := loadIncident(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	c, err := s.Evaluate(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	stored := map[string]SchemeResult{}
	for _, r := range c.Results {
		stored[r.Key] = r
	}
	raw, _ := json.Marshal(stored)
	now := s.NowUTC()
	if err := incidentsql.New(tx).SaveClassification(ctx, incidentsql.SaveClassificationParams{ID: id, Classification: raw, Major: c.Major, At: &now}); err != nil {
		return nil, err
	}
	if prev.ClassifiedAt == nil {
		prev.ClassifiedAt = &now
	}
	changed := classificationChanged(prev, c, again)
	summary, err := s.classifySchemes(ctx, tx, actor, id, prev, c, stored)
	if err != nil {
		return nil, err
	}
	if changed {
		if err := AddEvent(ctx, tx, actor, id, now, "classified", strings.Join(summary, " · "), true); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "incident", "classified", classifiedActivity{Major: c.Major, Summary: strings.Join(summary, " · ")}, nil); err != nil {
			return nil, err
		}
	}
	if err := AuditedPayload(ctx, tx, actor, "incident.classify", core.IncidentType, id, classifyAudit{Major: c.Major, Notifications: c.Created}); err != nil {
		return nil, err
	}
	return c, nil
}

// ensureNotifications crea le notifiche dello schema che mancano (o riattiva quelle chiuse
// da una riclassificazione) e ne calcola le scadenze. Restituisce quante sono nuove.
func (s *Service) ensureNotifications(ctx context.Context, tx pgx.Tx, actor engine.Actor, inc *incidentRow, sc config.Scheme) (int, error) {
	created := 0
	for i, st := range sc.Stages {
		rule, _ := json.Marshal(st)
		payload, _ := json.Marshal(NoticePayload{Hint: st.Hint, Reference: sc.Reference})
		inserted, err := incidentsql.New(tx).EnsureNotification(ctx, incidentsql.EnsureNotificationParams{ID: db.NewID(), IncidentID: inc.ID,
			SchemeKey: &sc.Key, SchemeName: &sc.Name, StageKey: &st.Key, StageName: &st.Name, Ordinal: i + 1, DueRule: rule, Payload: payload})
		if err != nil {
			return 0, err
		}
		if inserted {
			created++
		}
	}
	if created > 0 {
		if err := AddEvent(ctx, tx, actor, inc.ID, s.NowUTC(), "notification", fmt.Sprintf("%s: %d notifiche da preparare", sc.Name, created), true); err != nil {
			return 0, err
		}
	}
	return created, s.RecomputeDue(ctx, tx, inc.ID)
}

// RecomputeDue ricalcola le scadenze delle notifiche non inviate di un incidente: ogni
// termine parte dalla rilevazione, dalla classificazione o dall'invio di una tappa
// precedente; vale il primo. Se manca il punto di partenza (tappa precedente non inviata)
// la scadenza resta vuota.
func (s *Service) RecomputeDue(ctx context.Context, tx pgx.Tx, incidentID string) error {
	inc, err := loadIncident(ctx, tx, incidentID, false)
	if err != nil {
		return err
	}
	list, err := notificationsOf(ctx, tx, incidentID)
	if err != nil {
		return err
	}
	submitted := map[string]time.Time{}
	for _, n := range list {
		if n.SubmittedAt != nil {
			submitted[n.SchemeKey+"/"+n.StageKey] = *n.SubmittedAt
		}
	}
	for _, n := range list {
		if n.Status == "submitted" || n.Status == "not_required" || n.rule == nil {
			continue
		}
		var due *time.Time
		for _, d := range n.rule.Due {
			var from *time.Time
			switch {
			case d.From == "detected":
				from = &inc.DetectedAt
			case d.From == "classified":
				from = inc.ClassifiedAt
			case strings.HasPrefix(d.From, "stage:"):
				if t, ok := submitted[n.SchemeKey+"/"+strings.TrimPrefix(d.From, "stage:")]; ok {
					from = &t
				}
			}
			if from == nil {
				continue
			}
			t := from.Add(d.Duration())
			if due == nil || t.Before(*due) {
				due = &t
			}
		}
		if err := incidentsql.New(tx).SetNotificationDueAt(ctx, incidentsql.SetNotificationDueAtParams{ID: n.ID, DueAt: due}); err != nil {
			return err
		}
	}
	return nil
}
