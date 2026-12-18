package access

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Close chiude la campagna: le voci non decise si mantengono o si revocano secondo la regola
// della campagna, poi si registra l'evidenza automatica della conformità. Una campagna chiusa
// non cambia più; le revoche già decise seguono il loro corso (Apply, Resolve, import).
func (s *Service) Close(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*Campaign, error) {
	if !canManage(a) {
		return nil, engine.ErrForbidden
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status != "open" {
		return nil, invalid("access.not_open", "status", "si chiudono solo le campagne aperte")
	}
	rows, err := tx.Query(ctx, `select id::text from access_review_items where campaign_id = $1 and decision = 'pending'`, c.ID)
	if err != nil {
		return nil, err
	}
	pending, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	auto := map[string]int{}
	if len(pending) > 0 {
		if _, err := tx.Exec(ctx, `update access_review_items set decision = $2, auto_decided = true, decided_by = $3, decided_at = now()
			where id = any($1::uuid[])`, pending, c.Undecided, sqlval.Nullable(a.MemberID)); err != nil {
			return nil, err
		}
		if c.Undecided == "revoke" {
			for start := 0; start < len(pending); start += 5000 {
				end := min(start+5000, len(pending))
				items, err := lockItems(ctx, tx, c.ID, pending[start:end])
				if err != nil {
					return nil, err
				}
				for _, it := range items {
					o, err := s.applyRevoke(ctx, tx, a, c, it)
					if err != nil {
						return nil, err
					}
					auto[o]++
				}
			}
		}
	}
	if _, err := tx.Exec(ctx, `update access_campaigns set status = 'closed', closed_by = $2, closed_at = now() where id = $1`, c.ID, sqlval.Nullable(a.MemberID)); err != nil {
		return nil, err
	}
	if err := s.recordEvidence(ctx, tx, a, c); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, a, "access.campaign.close", c.ID, map[string]any{"auto_decided": len(pending), "undecided": c.Undecided, "outcomes": auto}); err != nil {
		return nil, err
	}
	return s.load(ctx, tx, a, c.ID, false)
}

// summary conta le voci di una campagna (o di una sua applicazione).
type summary struct {
	Total, Keep, Revoke, Auto, AutoKeep, AutoRevoke, Applied, IdP, App, ToApply, Failed, Reviewers int
}

func countItems(ctx context.Context, tx pgx.Tx, campaignID string, appID *string) (summary, error) {
	var m summary
	err := tx.QueryRow(ctx, `select count(*), count(*) filter (where decision = 'keep' and not auto_decided), count(*) filter (where decision = 'revoke' and not auto_decided),
		count(*) filter (where auto_decided), count(*) filter (where auto_decided and decision = 'keep'), count(*) filter (where auto_decided and decision = 'revoke'),
		count(*) filter (where outcome in ('applied', 'gone', 'idp_done', 'app_verified', 'manual_done')),
		count(*) filter (where outcome = 'idp_todo'), count(*) filter (where outcome = 'app_requested'),
		count(*) filter (where outcome = 'to_apply'), count(*) filter (where outcome = 'failed'),
		count(distinct coalesce(decided_by, reviewer_id))
		from access_review_items where campaign_id = $1 and ($2::uuid is null or application_id = $2::uuid)`, campaignID, appID).
		Scan(&m.Total, &m.Keep, &m.Revoke, &m.Auto, &m.AutoKeep, &m.AutoRevoke, &m.Applied, &m.IdP, &m.App, &m.ToApply, &m.Failed, &m.Reviewers)
	return m, err
}

// recordEvidence registra l'evidenza della campagna (una per applicazione nelle campagne sulle
// applicazioni). In un punto di salvataggio: senza conformità configurata la chiusura va avanti
// e la nota dice perché manca l'evidenza.
func (s *Service) recordEvidence(ctx context.Context, tx pgx.Tx, a engine.Actor, c *Campaign) error {
	lang := i18n.Lang(ctx)
	if s.grc == nil {
		return setEvidence(ctx, tx, c.ID, nil, i18n.T(lang, "access.evidence.no_grc"))
	}
	type target struct {
		appID       *string
		key, ref, t string
	}
	targets := []target{{ref: "access-campaign:" + c.ID, t: c.Title}}
	if c.Kind == KindApps {
		targets = targets[:0]
		for _, id := range c.Scope.Applications {
			app, err := resolveApp(ctx, tx, id)
			if err != nil {
				var ve *engine.ValidationError
				if errors.As(err, &ve) {
					continue // applicazione cancellata dopo il lancio
				}
				return err
			}
			appID := app.ID
			targets = append(targets, target{appID: &appID, key: app.Key, ref: "access-campaign:" + c.ID + ":" + app.ID, t: c.Title + " · " + app.Title})
		}
	}
	now := s.Now().UTC()
	valid := now.AddDate(0, 0, c.EvidenceValidDays).Format(time.DateOnly)
	url := ""
	if s.baseURL != "" {
		url = fmt.Sprintf("%s/configurazione/revisioni-accessi/%d", s.baseURL, c.Number)
	}
	refs := []EvidenceRef{}
	note := ""
	sys := engine.Actor{AccountID: a.AccountID, MemberID: a.MemberID, IP: a.IP, Permissions: []string{"*"}}
	for _, tg := range targets {
		m, err := countItems(ctx, tx, c.ID, tg.appID)
		if err != nil {
			return err
		}
		summaryText := i18n.T(lang, "access.evidence.summary", i18n.P{"title": c.Title, "number": c.Number,
			"launched": dateOf(c.LaunchedAt), "closed": now.Format(time.DateOnly), "total": m.Total, "keep": m.Keep, "revoke": m.Revoke,
			"auto": m.Auto, "auto_keep": m.AutoKeep, "auto_revoke": m.AutoRevoke, "applied": m.Applied, "idp": m.IdP, "app": m.App, "to_apply": m.ToApply, "failed": m.Failed, "reviewers": m.Reviewers})
		in := grc.AutoEvidence{Collector: Collector, ExternalRef: tg.ref, Title: tg.t, Summary: summaryText, URL: url,
			Application: tg.key, Controls: c.Scope.Controls, OccurredAt: &now, ValidUntil: valid}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		res, err := s.grc.RecordAutomatic(ctx, sp, sys, in)
		if err != nil {
			_ = sp.Rollback(ctx)
			var ve *engine.ValidationError
			if !errors.As(err, &ve) && !errors.Is(err, engine.ErrNotFound) {
				return err
			}
			note = i18n.T(lang, "access.evidence.failed", i18n.P{"reason": err.Error()})
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return err
		}
		refs = append(refs, EvidenceRef{Key: res.Key, Application: tg.key})
	}
	return setEvidence(ctx, tx, c.ID, refs, note)
}

func dateOf(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.DateOnly)
}

func setEvidence(ctx context.Context, tx pgx.Tx, id string, refs []EvidenceRef, note string) error {
	if refs == nil {
		refs = []EvidenceRef{}
	}
	_, err := tx.Exec(ctx, `update access_campaigns set evidence = $2, evidence_note = $3 where id = $1`, id, refs, note)
	return err
}

// ExportCSV è lo storico della campagna per l'auditor: una riga per voce, con decisione ed esito.
func (s *Service) ExportCSV(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) ([]byte, string, error) {
	c, err := s.load(ctx, tx, a, ref, false)
	if err != nil {
		return nil, "", err
	}
	items, err := s.Items(ctx, tx, a, c.ID, ItemFilter{})
	if err != nil {
		return nil, "", err
	}
	lang := i18n.Lang(ctx)
	h := func(k string) string { return i18n.T(lang, "access.csv."+k) }
	var buf bytes.Buffer
	buf.WriteString("\ufeff") // Excel riconosce l'UTF-8
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	_ = w.Write([]string{h("campaign"), h("kind"), h("subject"), h("email"), h("target"), h("reviewer"), h("decision"), h("decided_by"),
		h("decided_at"), h("auto"), h("note"), h("outcome"), h("outcome_code"), h("outcome_note"), h("outcome_by"), h("outcome_at")})
	for _, it := range items {
		email, _ := it.Snapshot["email"].(string)
		_ = w.Write([]string{fmt.Sprintf("%d", c.Number), i18n.T(lang, "access.kind."+it.Kind), csvSafe(it.Subject), csvSafe(email), csvSafe(it.Target),
			name(it.Reviewer), decisionText(lang, it.Decision, it.AutoDecided), name(it.DecidedBy), stamp(it.DecidedAt), yes(lang, it.AutoDecided),
			csvSafe(it.Note), i18n.T(lang, "access.outcome."+it.Outcome), it.OutcomeCode, csvSafe(it.OutcomeNote), name(it.OutcomeBy), stamp(it.OutcomeAt)})
	}
	w.Flush()
	return buf.Bytes(), fmt.Sprintf("revisione-accessi-%d.csv", c.Number), w.Error()
}

// csvSafe evita che un foglio di calcolo interpreti una cella come formula.
func csvSafe(s string) string {
	if s != "" && (s[0] == '=' || s[0] == '+' || s[0] == '-' || s[0] == '@') {
		return "'" + s
	}
	return s
}

func name(p *Person) string {
	if p == nil {
		return ""
	}
	return csvSafe(p.Name)
}

func stamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04")
}

func yes(lang string, b bool) string {
	if b {
		return i18n.T(lang, "access.csv.yes")
	}
	return ""
}

// decisionText è la decisione per l'esportazione: quella presa alla chiusura senza che nessuno decidesse
// si distingue dalla conferma o dalla revoca di una persona.
func decisionText(lang, decision string, auto bool) string {
	if auto && (decision == "keep" || decision == "revoke") {
		return i18n.T(lang, "access.decision.auto_"+decision)
	}
	return i18n.T(lang, "access.decision."+decision)
}
