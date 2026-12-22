package notices

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/providers"
)

// noticeContext sono i dati dell'organizzazione comuni ai modelli.
type noticeContext struct {
	tenantName, currency, leadEmail string
	holder                          *providers.Entity
	entities                        []providers.Entity
}

func (s *Service) loadNoticeContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, iv *incidents.IncidentView) (*noticeContext, error) {
	nc := &noticeContext{}
	var err error
	if nc.tenantName, nc.currency, err = incidents.TenantProfile(ctx, tx); err != nil {
		return nil, err
	}
	if nc.leadEmail, err = incidents.LeadEmailOf(ctx, tx, iv.LeadID); err != nil {
		return nil, err
	}
	if nc.entities, err = s.Entities(ctx, tx, actor); err != nil {
		return nil, err
	}
	for i := range nc.entities {
		if nc.entities[i].RegisterHolder {
			nc.holder = &nc.entities[i]
		}
	}
	return nc, nil
}

// subject compila nome e codice di chi notifica: l'entità che tiene il registro, altrimenti il
// nome dell'organizzazione in Regia.
func (nc *noticeContext) subject(p *prefillValues, nameNum, leiNum string) {
	if nc.holder != nil {
		p.guess(nameNum, nc.holder.Name, "entità che tiene il registro delle informazioni")
		if leiNum != "" {
			p.guess(leiNum, nc.holder.LEI, "LEI dell'entità che tiene il registro delle informazioni")
		}
		return
	}
	p.guess(nameNum, nc.tenantName, "nome dell'organizzazione in Regia")
}

func (nc *noticeContext) contact(p *prefillValues, iv *incidents.IncidentView, nameNum, emailNum string) {
	if iv.Lead != nil {
		p.guess(nameNum, *iv.Lead, "responsabile dell'incidente")
		p.guess(emailNum, nc.leadEmail, "email del responsabile dell'incidente")
	}
}

func appList(iv *incidents.IncidentView) string {
	var out []string
	for _, a := range iv.Impacted {
		out = append(out, a.Key+" "+a.Title)
	}
	return strings.Join(out, "; ")
}

// impactSummary riassume i criteri d'impatto registrati.
func impactSummary(iv *incidents.IncidentView, currency string) string {
	var out []string
	if iv.ClientsAffected != nil {
		x := fmt.Sprintf("clienti coinvolti: %d", *iv.ClientsAffected)
		if iv.ClientsPct != nil {
			x += strings.Replace(fmt.Sprintf(" (%.1f%%)", *iv.ClientsPct), ".", ",", 1)
		}
		out = append(out, x)
	}
	if iv.DowntimeMinutes != nil {
		out = append(out, fmt.Sprintf("fermo del servizio: %d minuti", *iv.DowntimeMinutes))
	}
	if len(iv.DataLoss) > 0 {
		var dl []string
		for _, d := range iv.DataLoss {
			dl = append(dl, incidents.DataLoss[d])
		}
		out = append(out, "perdita di dati: "+strings.Join(dl, ", "))
	}
	if iv.EconomicCents != nil {
		out = append(out, strings.Replace(fmt.Sprintf("impatto economico: %.2f %s", float64(*iv.EconomicCents)/100, currency), ".", ",", 1))
	}
	if iv.Reputational {
		out = append(out, "impatto reputazionale")
	}
	return strings.Join(out, "; ")
}

// measures raccoglie contenimento e azioni dalla timeline.
func measures(iv *incidents.IncidentView) string {
	var out []string
	for _, e := range iv.Events {
		if (e.Kind == "contained" || e.Kind == "action" || e.Kind == "decision") && strings.TrimSpace(e.Text) != "" {
			out = append(out, e.At.UTC().Format("2006-01-02 15:04")+" UTC: "+strings.TrimSpace(e.Text))
		}
	}
	return strings.Join(out, "\n")
}

func status(iv *incidents.IncidentView) string {
	switch {
	case iv.ResolvedAt != nil:
		return "risolto il " + fmtUTC(iv.ResolvedAt)
	case iv.ContainedAt != nil:
		return "contenuto il " + fmtUTC(iv.ContainedAt) + ", non ancora risolto"
	}
	return "in corso"
}

func crossBorder(iv *incidents.IncidentView) (string, bool) {
	if iv.MemberStates == nil {
		return "", false
	}
	if *iv.MemberStates >= 2 {
		return fmt.Sprintf("sì: %d Stati membri (da indicare)", *iv.MemberStates), true
	}
	return "no: un solo Stato membro", true
}

func otherSubmitted(iv *incidents.IncidentView, n *incidents.Notification) string {
	var out []string
	for _, o := range iv.Notifications {
		if o.SchemeKey != n.SchemeKey && o.Status == "submitted" {
			at := ""
			if o.SubmittedAt != nil {
				at = " il " + o.SubmittedAt.UTC().Format("2006-01-02")
			}
			out = append(out, o.SchemeName+" · "+o.StageName+at)
		}
	}
	return strings.Join(out, "; ")
}

func incidentSummary(iv *incidents.IncidentView) string {
	body := strings.TrimSpace(iv.Element.BodyText)
	if body == "" {
		return iv.Element.Title
	}
	return iv.Element.Title + ". " + body
}

// PrefillNotice prepara il modello della notifica con i dati dell'incidente (incident.manage):
// DORA (il modello ufficiale, PrefillDora), NIS2 e le notifiche volontarie (struttura nostra).
// Non chiama l'assistente: i campi descrittivi si scrivono a mano o con l'assistente DORA.
func (s *Service) PrefillNotice(ctx context.Context, tx pgx.Tx, actor engine.Actor, notificationID string) (*NoticePrefill, error) {
	n, err := s.NotificationOf(ctx, tx, actor, notificationID)
	if err != nil {
		return nil, err
	}
	iv, err := s.IncidentView(ctx, tx, actor, n.IncidentID)
	if err != nil {
		return nil, err
	}
	var reference string
	var result *incidents.SchemeResult
	for i := range iv.Classification {
		if iv.Classification[i].Key == n.SchemeKey {
			reference, result = iv.Classification[i].Reference, &iv.Classification[i]
		}
	}
	tpl := templateFor(n, reference)
	if tpl == nil {
		return nil, engine.InvalidCode("validation.risk.notification_no_template", "notification", "questo schema non ha un modello di notifica (DORA, NIS2 o notifiche volontarie)")
	}
	out := &NoticePrefill{Notification: n, Template: tpl, Reference: reference}
	if tpl.Key == "dora" {
		pre, err := s.PrefillDora(ctx, tx, actor, notificationID)
		if err != nil {
			return nil, err
		}
		out.Fields = pre.Fields
	} else {
		nc, err := s.loadNoticeContext(ctx, tx, actor, iv)
		if err != nil {
			return nil, err
		}
		p := newPrefill()
		upTo := 2
		switch tpl.Key {
		case "nis2":
			var submission string
			upTo, submission = nis2Sections(n.StageKey, n.StageName, n.Ordinal)
			s.prefillNIS2(p, n, iv, nc, result, submission)
		case incidents.VoluntaryDORA:
			if err := s.prefillDoraThreat(ctx, tx, p, iv, nc); err != nil {
				return nil, err
			}
		case incidents.VoluntaryNIS2:
			if err := s.prefillNIS2Voluntary(ctx, tx, p, iv, nc); err != nil {
				return nil, err
			}
		}
		out.Fields = p.fields(tpl.Fields, upTo)
	}
	nf := make([]incidents.NoticeField, 0, len(out.Fields))
	for _, f := range out.Fields {
		if f.Status == "mancante" {
			out.Missing++
		}
		nf = append(nf, incidents.NoticeField{Num: f.Num, Name: f.Name, Value: f.Value, Status: f.Status, Source: f.Source, Hint: f.Hint})
	}
	out.Markdown = NoticeMarkdown(n, nf, 0, "", s.NowUTC())
	return out, nil
}

func (s *Service) prefillNIS2(p *prefillValues, n *incidents.Notification, iv *incidents.IncidentView, nc *noticeContext, res *incidents.SchemeResult, submission string) {
	p.set("1.1", submission, "tappa della notifica: "+n.StageName)
	p.guess("1.2", "CSIRT Italia (Agenzia per la cybersicurezza nazionale)", "destinatario previsto in Italia: da verificare")
	nc.subject(p, "1.3", "1.4")
	nc.contact(p, iv, "1.7", "1.8")
	p.set("1.10", iv.Key, "chiave dell'incidente in Regia")
	p.set("2.1", iv.DetectedAt.UTC().Format("2006-01-02T15:04:05Z"), "rilevazione registrata nell'incidente")
	p.guess("2.2", incidentSummary(iv), "titolo e descrizione dell'incidente")
	if iv.Cause != nil {
		if *iv.Cause == "cyber" {
			p.guess("2.3", "sì: causa registrata «attacco informatico»", "causa dell'incidente")
		} else {
			p.guess("2.3", "nessun elemento finora (causa registrata: "+iv.CauseName+")", "causa dell'incidente")
		}
	}
	if v, ok := crossBorder(iv); ok {
		p.guess("2.4", v, "criteri d'impatto: Stati membri")
	}
	p.set("2.5", appList(iv), "applicazioni e asset impattati")
	for _, o := range iv.Notifications {
		if o.SchemeKey == n.SchemeKey && o.Ordinal < n.Ordinal && o.Reference != nil && *o.Reference != "" {
			p.guess("3.1", *o.Reference, "riferimento registrato all'invio di «"+o.StageName+"»")
		}
	}
	if res != nil {
		var crit []string
		for _, c := range res.Criteria {
			if c.Met {
				crit = append(crit, c.Name)
			}
		}
		if len(crit) > 0 {
			p.set("3.2", res.Outcome+": "+strings.Join(crit, "; "), "classificazione «"+res.Name+"»")
		}
	}
	p.set("3.3", impactSummary(iv, nc.currency), "criteri d'impatto dell'incidente")
	p.guess("3.5", measures(iv), "contenimento, decisioni e azioni nella timeline")
	p.set("3.6", status(iv), "date registrate nell'incidente")
	p.set("3.7", otherSubmitted(iv, n), "altre notifiche dell'incidente registrate come inviate")
	if iv.Postmortem != nil {
		p.set("4.1", iv.Postmortem.Summary, "postmortem: sintesi")
		p.set("4.2", iv.Postmortem.RootCause, "postmortem: causa radice")
		p.set("4.6", iv.Postmortem.Lessons, "postmortem: lezioni apprese")
	}
	if iv.Cause != nil {
		p.guess("4.2", iv.CauseName, "causa registrata nell'incidente")
	}
	var acts []string
	for _, a := range iv.Actions {
		x := a.Key + " " + a.Title
		if a.StateCat == "done" {
			x += " (completata)"
		}
		acts = append(acts, x)
	}
	p.set("4.3", strings.Join(acts, "; "), "azioni correttive dell'incidente")
	if v, ok := crossBorder(iv); ok {
		p.guess("4.4", v, "criteri d'impatto: Stati membri")
	}
	p.set("4.5", fmtUTC(iv.ResolvedAt), "risoluzione registrata nell'incidente")
}

func (s *Service) prefillDoraThreat(ctx context.Context, tx pgx.Tx, p *prefillValues, iv *incidents.IncidentView, nc *noticeContext) error {
	nc.subject(p, "1.1", "1.2")
	if nc.holder != nil {
		p.guess("1.3", nc.holder.EntityType, "tipo dell'entità che tiene il registro")
		p.guess("1.4", nc.holder.CompetentAuthority, "autorità competente dell'entità che tiene il registro")
	}
	nc.contact(p, iv, "1.5", "1.6")
	p.set("2.1", iv.Key, "chiave dell'incidente in Regia")
	p.set("2.2", iv.DetectedAt.UTC().Format("2006-01-02T15:04:05Z"), "rilevazione registrata nell'incidente")
	p.guess("2.3", incidentSummary(iv), "titolo e descrizione dell'incidente")
	exposed := appList(iv)
	if iv.CauseProvider != nil {
		exposed = strings.TrimPrefix(exposed+"; fornitore "+iv.CauseProvider.Title+" ("+iv.CauseProvider.Key+")", "; ")
	}
	p.guess("2.4", exposed, "applicazioni impattate e fornitore collegato")
	// Criteri DORA che la minaccia soddisferebbe, dalla classificazione (anche solo in anteprima).
	c, err := s.Evaluate(ctx, tx, iv.Element)
	if err != nil {
		return err
	}
	for _, r := range c.Results {
		if r.Key != "dora" && !strings.Contains(r.Reference, "2022/2554") {
			continue
		}
		var crit []string
		for _, cr := range r.Criteria {
			if cr.Met {
				crit = append(crit, cr.Name)
			}
		}
		if len(crit) > 0 {
			p.guess("2.5", "criteri che risulterebbero soddisfatti: "+strings.Join(crit, "; "), "classificazione «"+r.Name+"» sui dati attuali")
		}
	}
	switch {
	case iv.ResolvedAt != nil:
		p.guess("2.6", "rientrata ("+fmtUTC(iv.ResolvedAt)+")", "risoluzione registrata nell'incidente")
	case iv.ContainedAt != nil:
		p.guess("2.6", "contenuta ("+fmtUTC(iv.ContainedAt)+")", "contenimento registrato nell'incidente")
	default:
		p.guess("2.6", "attiva", "nessun contenimento registrato")
	}
	p.guess("2.7", measures(iv), "contenimento, decisioni e azioni nella timeline")
	return nil
}

func (s *Service) prefillNIS2Voluntary(ctx context.Context, tx pgx.Tx, p *prefillValues, iv *incidents.IncidentView, nc *noticeContext) error {
	p.guess("1.1", "CSIRT Italia (Agenzia per la cybersicurezza nazionale)", "destinatario previsto in Italia: da verificare")
	nc.subject(p, "1.2", "1.3")
	active, err := s.regimeActive(ctx, tx, "nis2")
	if err != nil {
		return err
	}
	if active {
		p.guess("1.4", "soggetto NIS2 (categoria da indicare)", "schema NIS2 attivo nella configurazione")
	} else {
		p.guess("1.4", "non soggetto", "schema NIS2 non attivo nella configurazione")
	}
	nc.contact(p, iv, "1.5", "1.6")
	impact := impactSummary(iv, nc.currency)
	if impact != "" {
		p.guess("2.1", "incidente (non significativo)", "criteri d'impatto registrati")
	} else {
		p.guess("2.1", "minaccia informatica o quasi incidente", "nessun impatto registrato")
	}
	p.set("2.2", iv.Key, "chiave dell'incidente in Regia")
	p.set("2.3", iv.DetectedAt.UTC().Format("2006-01-02T15:04:05Z"), "rilevazione registrata nell'incidente")
	p.guess("2.4", incidentSummary(iv), "titolo e descrizione dell'incidente")
	p.set("2.5", appList(iv), "applicazioni e asset impattati")
	p.set("2.6", impact, "criteri d'impatto dell'incidente")
	p.guess("2.7", measures(iv), "contenimento, decisioni e azioni nella timeline")
	if v, ok := crossBorder(iv); ok {
		p.guess("2.9", v, "criteri d'impatto: Stati membri")
	}
	return nil
}

// regimeActive dice se un regime (dora o nis2) è attivo: c'è uno schema attivo con quella chiave
// o con il riferimento al regolamento o alla direttiva.
func (s *Service) regimeActive(ctx context.Context, tx pgx.Tx, regime string) (bool, error) {
	scs, err := s.Schemes(ctx, tx, true)
	if err != nil {
		return false, err
	}
	ref := map[string]string{"dora": "2022/2554", "nis2": "2022/2555"}[regime]
	return slices.ContainsFunc(scs, func(sc config.Scheme) bool { return sc.Key == regime || strings.Contains(sc.Reference, ref) }), nil
}
