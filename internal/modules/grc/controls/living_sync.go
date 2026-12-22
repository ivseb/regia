package controls

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/coverage"
	"regia/internal/modules/grc/evidence"
	"regia/internal/modules/grc/internal/grcsql"
)

// SyncResult riassume una sincronizzazione delle evidenze dal grafo.
type SyncResult struct {
	Controls int `json:"controls"`
	Created  int `json:"created"`
}

// SyncLiving registra le evidenze automatiche dei controlli con una regola attiva: l'ultimo
// rilascio approvato, l'ultimo gate superato e l'ultimo SBOM di ogni applicazione del
// perimetro, e, se la proposta è «efficace», la verifica della regola. Ripetere la chiamata
// non duplica; un'evidenza scaduta si rinnova se esiste un dato più recente (grc.admin).
// Se only non è vuoto limita la sincronizzazione a quel controllo.
func (s *Service) SyncLiving(ctx context.Context, tx pgx.Tx, actor engine.Actor, only string) (*SyncResult, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	var onlyID *string
	if only != "" {
		id, err := s.ControlRef(ctx, tx, only)
		if err != nil {
			return nil, err
		}
		onlyID = &id
	}
	jobs, err := grcsql.New(tx).SyncJobs(ctx, onlyID)
	if err != nil {
		return nil, err
	}
	res := &SyncResult{}
	if len(jobs) == 0 {
		return res, nil
	}
	m, err := s.LoadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, jb := range jobs {
		c := m.Ctrls[jb.ControlID]
		if c == nil {
			continue
		}
		res.Controls++
		apps, _, err := s.controlApps(ctx, tx, m, c)
		if err != nil {
			return nil, err
		}
		if len(apps) > syncAppLimit {
			apps = apps[:syncAppLimit]
		}
		days := core.ValidityDays(c.Frequency, m.Settings)
		for _, src := range jb.Sources {
			n, err := s.syncSource(ctx, tx, actor, m, c, src, apps, days)
			if err != nil {
				return nil, err
			}
			res.Created += n
		}
	}
	return res, nil
}

func (s *Service) syncSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *coverage.Model, c *coverage.CtrlModel, src string, apps []appRef, days int) (int, error) {
	created := 0
	record := func(in evidence.AutoEvidence, at time.Time) error {
		if at.AddDate(0, 0, days).Before(m.Now) {
			return nil // più vecchio della validità: nascerebbe già scaduto
		}
		in.Collector = "graph." + src
		in.Controls = []string{c.Key}
		in.OccurredAt = &at
		in.ValidUntil = at.AddDate(0, 0, days).Format(time.DateOnly)
		r, err := s.RecordAutomatic(ctx, tx, actor, in)
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return nil
		}
		if err != nil {
			return err
		}
		if r.Created {
			created++
		}
		return nil
	}
	switch src {
	case "release", "gate", "sbom":
		for _, a := range apps {
			id, label, link, at, err := latestSource(ctx, grcsql.New(tx), src, a.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return created, err
			}
			title := map[string]string{"release": "Rilascio approvato: ", "gate": "Gate di rilascio superato: ", "sbom": "SBOM ricevuto: "}[src] + strings.TrimSpace(label)
			if err := record(evidence.AutoEvidence{ExternalRef: fmt.Sprintf("live:%s:%s:%s", src, id, c.Key), Title: title,
				Summary: "Dato letto dal grafo di Regia.", URL: link, Application: a.Key}, at); err != nil {
				return created, err
			}
		}
	case "rule":
		p, err := s.proposalFor(ctx, tx, engine.Actor{Permissions: []string{"*"}}, m, c)
		if err != nil {
			return created, err
		}
		if p.State != "effective" {
			return created, nil
		}
		for _, ev := range c.Evidence {
			if ev.Collector == "graph.rule" && ev.Valid(m.Now) {
				return created, nil // ancora valida: si rinnova alla scadenza
			}
		}
		parts := []string{}
		for _, f := range p.Facts {
			if f.Value != nil {
				parts = append(parts, fmt.Sprintf("%s = %g", f.Key, *f.Value))
			}
		}
		at := m.Now.UTC().Truncate(time.Hour)
		name := p.Rule.Name
		if name == "" {
			name = c.Key
		}
		err = record(evidence.AutoEvidence{ExternalRef: fmt.Sprintf("live:rule:%s:%s", c.Key, at.Format("2006-01-02")), Title: "Verifica automatica: " + name,
			Summary: "Regola di efficacia soddisfatta. " + strings.Join(parts, "; ")}, at)
		if err != nil {
			return created, err
		}
	}
	return created, nil
}

// latestSource legge dal grafo l'ultimo dato dell'applicazione per la sorgente indicata:
// identificativo, etichetta, indirizzo e data.
func latestSource(ctx context.Context, q *grcsql.Queries, src, appID string) (id, label, link string, at time.Time, err error) {
	switch src {
	case "release":
		row, e := q.LatestApprovedRelease(ctx, &appID)
		if e != nil {
			return "", "", "", at, e
		}
		if row.ApprovedAt != nil {
			at = *row.ApprovedAt
		}
		return row.ID, row.Label, row.Link, at, nil
	case "gate":
		row, e := q.LatestPassedGate(ctx, appID)
		return row.ID, row.Label, "", row.CreatedAt, e
	}
	row, e := q.LatestSbom(ctx, &appID)
	return row.ID, row.Label, "", row.ReceivedAt, e
}
