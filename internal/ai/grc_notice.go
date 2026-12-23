package ai

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/masking"
	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/modules/risk"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// GRCNoticeInput chiede la bozza della notifica.
type GRCNoticeInput struct {
	Notification string `json:"notification"`
}

// GRCNoticeField è un campo della bozza.
type GRCNoticeField struct {
	risk.PrefilledField
	// ByAssistant: il valore l'ha scritto l'assistente (da verificare).
	ByAssistant bool `json:"by_assistant,omitempty"`
}

// GRCNoticeResult è la bozza da rivedere.
type GRCNoticeResult struct {
	Notification *risk.Notification  `json:"notification"`
	Fields       []GRCNoticeField    `json:"fields"`
	Markdown     string              `json:"markdown"`
	Missing      int                 `json:"missing"`
	Written      int                 `json:"written"`
	Unverified   int                 `json:"unverified,omitempty"`
	Sources      []string            `json:"sources"`
	Versions     []risk.DraftVersion `json:"versions"`
	Status       Status              `json:"status"`
}

const grcNoticeTask = GRCNoticeMarker + ` di un incidente ICT grave secondo DORA (Reg. di esecuzione (UE) 2025/302, allegato I). Regia ha già compilato i campi che si ricavano dai dati (fra <data source="campi già compilati">). Tu scrivi solo i campi elencati fra <data source="campi da scrivere">, usando esclusivamente ciò che risulta dall'incidente (fra <data source="incident">): descrizione, timeline, applicazioni impattate, causa, postmortem.
- Un campo per cui i dati non bastano non si scrive: lascialo fuori (resterà «mancante» e la persona lo completerà).
- Testo fattuale, in frasi brevi, senza aggettivi; date e ore come nei dati.
- Per i campi a scelta del regolamento usa le voci del modello (per esempio per 2.7: IT Security, staff, internal audit, external audit, clients, financial counterparts, third-party provider, attacker, monitoring systems, authority/agency/law enforcement body, other).

Rispondi solo con un oggetto JSON, senza altro testo:
{"fields":[{"num":"2.4","value":"…"}]}`

// contactFields non vanno mai al modello (dati di contatto delle persone).
var contactFields = []string{"1.7", "1.8", "1.9", "1.10", "1.11", "1.12"}

func noticeFields(pre *risk.DoraPrefill) []GRCNoticeField {
	out := make([]GRCNoticeField, 0, len(pre.Fields))
	for _, f := range pre.Fields {
		out = append(out, GRCNoticeField{PrefilledField: f})
	}
	return out
}

// GRCNotice prepara la bozza della notifica DORA di un incidente (funzione «grc», incident.manage).
func (s *Service) GRCNotice(ctx context.Context, tenantID string, actor engine.Actor, lang string, in GRCNoticeInput) (*GRCNoticeResult, error) {
	if err := s.grcReady(actor); err != nil {
		return nil, err
	}
	if s.o.GRC.Risk == nil {
		return nil, ErrForbidden
	}
	var (
		target *Target
		masker *masking.Masker
		pre    *risk.DoraPrefill
		wctx   string
		out    = &GRCNoticeResult{Sources: risk.DoraSources}
	)
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		if target, masker, err = s.cardTarget(ctx, tx, FeatureGRC); err != nil {
			return err
		}
		if pre, err = s.o.GRC.Risk.PrefillDora(ctx, tx, actor, strings.TrimSpace(in.Notification)); err != nil {
			return grcErr(err)
		}
		if _, out.Versions, err = s.o.GRC.Risk.DraftVersions(ctx, tx, actor, pre.Notification.ID); err != nil {
			return err
		}
		wctx, err = wikiContext(ctx, tx, actor.MemberID, pre.Incident.Element.Title, []string{pre.Incident.Key})
		return err
	})
	if err != nil {
		return nil, err
	}
	out.Notification = pre.Notification
	out.Fields = noticeFields(pre)
	iv := pre.Incident
	incident := noticeIncidentText(iv)
	done, todo, writable := noticeFieldLists(out.Fields)
	if len(writable) > 0 {
		user := tools.Data("incident", masker.Mask(incident)) + "\n\n" + tools.Data("campi già compilati", masker.Mask(done)) + "\n\n" +
			tools.Data("campi da scrivere", todo)
		if wctx != "" {
			user += "\n\n" + masker.Mask(wctx)
		}
		resp, err := s.Call(ctx, target, Request{System: fmt.Sprintf(grcSystem, langName(lang)) + "\n\n" + grcNoticeTask,
			Messages: []Message{{Role: RoleUser, Text: user}}, MaxTokens: 4000}, CallMeta{TenantID: tenantID, Actor: actor, ElementIDs: []string{iv.Element.ID}})
		if err != nil {
			return nil, err
		}
		var parsed grcNoticeParsed
		if resp.Stop != StopRefusal && parseJSONObject(masker.Unmask(resp.Message.Text), &parsed) == nil {
			applyNoticeWrites(out, parsed, writable)
		}
	}
	nf := make([]risk.NoticeField, 0, len(out.Fields))
	for _, f := range out.Fields {
		if f.Status == "mancante" {
			out.Missing++
		}
		nf = append(nf, risk.NoticeField{Num: f.Num, Name: f.Name, Value: f.Value, Status: f.Status, Source: f.Source, Hint: f.Hint})
	}
	out.Markdown = risk.DoraMarkdown(pre.Notification, nf, 0, risk.DraftByAssistant, s.o.Now())
	err = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out.Status, err = s.StatusFor(ctx, tx)
		return err
	})
	return out, err
}

// noticeIncidentText è il contesto dell'incidente per il modello: niente dati di contatto.
func noticeIncidentText(iv *risk.IncidentView) string {
	var b strings.Builder
	fmt.Fprintf(&b, "chiave: %s\ntitolo: %s\nfase: %s\nrilevato: %s\n", iv.Key, iv.Element.Title, iv.Element.State, iv.DetectedAt.UTC().Format(time.RFC3339))
	if iv.ClassifiedAt != nil {
		fmt.Fprintf(&b, "classificato: %s\n", iv.ClassifiedAt.UTC().Format(time.RFC3339))
	}
	if iv.ContainedAt != nil {
		fmt.Fprintf(&b, "contenuto: %s\n", iv.ContainedAt.UTC().Format(time.RFC3339))
	}
	if iv.ResolvedAt != nil {
		fmt.Fprintf(&b, "risolto: %s\n", iv.ResolvedAt.UTC().Format(time.RFC3339))
	}
	if iv.CauseName != "" {
		fmt.Fprintf(&b, "causa: %s\n", iv.CauseName)
	}
	if iv.CauseProvider != nil {
		fmt.Fprintf(&b, "fornitore ICT all'origine: %s %s\n", iv.CauseProvider.Key, iv.CauseProvider.Title)
	}
	if body := strings.TrimSpace(iv.Element.BodyText); body != "" {
		fmt.Fprintf(&b, "descrizione:\n%s\n", clip.Runes(body, 5000))
	}
	b.WriteString("applicazioni e asset impattati:\n")
	for _, a := range iv.Impacted {
		crit := ""
		if a.Critical {
			crit = " (supporta una funzione critica)"
		}
		fmt.Fprintf(&b, "- %s · %s · %s%s\n", a.Key, clip.Runes(a.Title, 200), a.TypeName, crit)
	}
	if len(iv.Impacted) == 0 {
		b.WriteString("- nessuno registrato\n")
	}
	b.WriteString("timeline (dal più vecchio):\n")
	evs := slices.Clone(iv.Events)
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].At.Before(evs[j].At) })
	for i, e := range evs {
		if i >= 60 {
			break
		}
		fmt.Fprintf(&b, "- %s · %s · %s\n", e.At.UTC().Format("2006-01-02 15:04"), e.Kind, clip.Runes(strings.ReplaceAll(strings.TrimSpace(e.Text), "\n", " "), 400))
	}
	if iv.Postmortem != nil {
		fmt.Fprintf(&b, "postmortem:\nsintesi: %s\ncausa radice: %s\nlezioni: %s\n", clip.Runes(iv.Postmortem.Summary, 2000),
			clip.Runes(iv.Postmortem.RootCause, 2000), clip.Runes(iv.Postmortem.Lessons, 2000))
	}
	return b.String()
}

// noticeFieldLists separa i campi già compilati da quelli narrativi che il modello può scrivere.
func noticeFieldLists(fields []GRCNoticeField) (done, todo string, writable map[string]bool) {
	var d, t strings.Builder
	writable = map[string]bool{}
	for _, f := range fields {
		if slices.Contains(contactFields, f.Num) {
			continue
		}
		if f.Status == "compilato" {
			fmt.Fprintf(&d, "- %s · %s: %s\n", f.Num, f.Name, clip.Runes(strings.ReplaceAll(f.Value, "\n", " "), 300))
		} else if f.Narrative {
			writable[f.Num] = true
			when := ""
			if f.When != "" {
				when = " (solo " + f.When + ")"
			}
			fmt.Fprintf(&t, "- %s · %s / %s%s\n", f.Num, f.Name, f.NameEN, when)
		}
	}
	return d.String(), t.String(), writable
}

// grcNoticeParsed è la risposta JSON del modello alla bozza della notifica.
type grcNoticeParsed struct {
	Fields []struct {
		Num   string `json:"num"`
		Value any    `json:"value"`
	} `json:"fields"`
}

// applyNoticeWrites mette nei campi i testi del modello, ma solo per i campi che poteva scrivere.
func applyNoticeWrites(out *GRCNoticeResult, parsed grcNoticeParsed, writable map[string]bool) {
	for _, pf := range parsed.Fields {
		num := strings.TrimSpace(pf.Num)
		val := strings.TrimSpace(fmt.Sprint(pf.Value))
		if pf.Value == nil {
			val = ""
		}
		if !writable[num] || val == "" {
			out.Unverified++
			continue
		}
		for i := range out.Fields {
			if out.Fields[i].Num == num {
				out.Fields[i].Value = clip.Runes(val, 5000)
				out.Fields[i].Status = "da_verificare"
				out.Fields[i].Source = "scritto dall'assistente dai dati dell'incidente"
				out.Fields[i].ByAssistant = true
				out.Written++
			}
		}
		delete(writable, num)
	}
}

// GRCNoticeSave è la bozza rivista dalla persona, da salvare nell'incidente.
type GRCNoticeSave struct {
	Notification string             `json:"notification"`
	Fields       []risk.NoticeField `json:"fields"`
}

// GRCNoticeSaved è l'esito del salvataggio.
type GRCNoticeSaved struct {
	Notification *risk.Notification `json:"notification"`
	Version      *risk.DraftVersion `json:"version"`
}

// GRCSaveNotice salva la bozza rivista come contenuto della notifica e come versione con i campi
// (incident.manage). La notifica resta da inviare fuori da Regia: l'invio si registra a parte.
func (s *Service) GRCSaveNotice(ctx context.Context, tenantID string, actor engine.Actor, in GRCNoticeSave) (*GRCNoticeSaved, error) {
	if err := s.grcReady(actor); err != nil {
		return nil, err
	}
	if s.o.GRC.Risk == nil {
		return nil, ErrForbidden
	}
	if len(in.Fields) == 0 {
		return nil, invalid("fields", "ai.draft_empty", "la bozza è vuota")
	}
	out := &GRCNoticeSaved{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{Member: actor.MemberID}, func(tx pgx.Tx) error {
		rk := s.o.GRC.Risk
		n, err := rk.NotificationOf(ctx, tx, actor, strings.TrimSpace(in.Notification))
		if err != nil {
			return err
		}
		// Solo i campi del modello, con nome e indicazione di Regia (il valore è della persona).
		known := map[string]risk.DoraField{}
		for _, f := range risk.DoraFields {
			known[f.Num] = f
		}
		var fields []risk.NoticeField
		for _, f := range in.Fields {
			d, ok := known[strings.TrimSpace(f.Num)]
			if !ok {
				continue
			}
			f.Num, f.Name, f.Hint = d.Num, d.Name, d.Hint
			if strings.TrimSpace(f.Value) == "" {
				f.Status = "mancante"
			} else if f.Status != "compilato" {
				f.Status = "da_verificare"
			}
			fields = append(fields, f)
		}
		_, vs, err := rk.DraftVersions(ctx, tx, actor, n.ID)
		if err != nil {
			return err
		}
		next := 1
		if len(vs) > 0 {
			next = vs[0].Version + 1
		}
		content := risk.DoraMarkdown(n, fields, next, risk.DraftByAssistant, s.o.Now())
		out.Notification, out.Version, err = rk.SaveDraftVersion(ctx, tx, actor, n.ID, risk.DraftVersionInput{Content: content, Fields: fields, Source: risk.DraftByAssistant})
		return err
	})
	if err != nil {
		return nil, err
	}
	s.record(ctx, tenantID, callRecord{MemberID: actor.MemberID, Feature: FeatureGRC, Kind: "regia", Model: "proposal:notification_draft",
		Outcome: "accepted_by_user", ElementIDs: []string{out.Notification.IncidentID}})
	return out, nil
}
