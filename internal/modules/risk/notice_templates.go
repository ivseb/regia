package risk

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/db"
)

// Modelli delle notifiche normative oltre a DORA (dora_template.go): NIS2 (preallarme, notifica
// dell'incidente, relazione finale verso il CSIRT) e le notifiche volontarie (minacce informatiche
// significative secondo DORA, art. 19, par. 2; notifica volontaria NIS2, art. 30).
//
// Per NIS2 e per le notifiche volontarie non esiste qui un modulo ufficiale: la struttura per campi
// è nostra, ricavata dagli articoli citati, e i contenuti vanno verificati sul testo vigente e sulle
// indicazioni dell'autorità (in Italia CSIRT Italia presso l'ACN, D.lgs. 138/2024). Come per DORA la
// bozza si prepara dai dati dell'incidente e non si invia da Regia: si registra l'invio fatto fuori.
//
// Le notifiche obbligatorie nascono dalla classificazione (schemi «dora» e «nis2» attivi, cioè il
// regime dell'organizzazione); quelle volontarie le crea a mano chi gestisce l'incidente, senza
// scadenza, con le chiavi di schema VoluntaryDORA e VoluntaryNIS2.

// Chiavi di schema delle notifiche volontarie (regulatory_notifications.scheme_key).
const (
	VoluntaryDORA = "dora_volontaria"
	VoluntaryNIS2 = "nis2_volontaria"
	// VoluntaryStage è la tappa unica di una notifica volontaria.
	VoluntaryStage = "volontaria"
)

// NoticeTemplate è un modello di notifica: i campi, i nomi delle sezioni e i riferimenti.
type NoticeTemplate struct {
	Key       string            `json:"key"`
	Name      string            `json:"name"`
	Recipient string            `json:"recipient"`
	Voluntary bool              `json:"voluntary"`
	Sections  map[string]string `json:"sections"`
	Sources   []string          `json:"sources"`
	// Note: avvertenza mostrata con la bozza.
	Note   string      `json:"note"`
	Fields []DoraField `json:"-"`
}

// NIS2Fields è la struttura nostra della notifica NIS2 (art. 23, par. 4, della direttiva): la
// sezione 1 si ripete in ogni invio, poi preallarme (2), notifica dell'incidente (3), relazione
// finale (4). Da verificare sul testo vigente e sui moduli dell'autorità.
var NIS2Fields = []DoraField{
	{Num: "1.1", Section: 1, Name: "Tipo di invio", Hint: "preallarme, notifica dell'incidente, relazione intermedia, relazione finale o relazione sui progressi"},
	{Num: "1.2", Section: 1, Name: "Destinatario", Hint: "CSIRT nazionale o autorità competente (in Italia CSIRT Italia presso l'ACN): da verificare"},
	{Num: "1.3", Section: 1, Name: "Denominazione del soggetto", Hint: "ragione sociale di chi notifica (registro delle entità o anagrafica societaria)"},
	{Num: "1.4", Section: 1, Name: "Codice identificativo del soggetto", Hint: "identificativo della registrazione presso l'autorità nazionale, codice fiscale o LEI"},
	{Num: "1.5", Section: 1, Name: "Categoria del soggetto", Hint: "essenziale o importante, dalla registrazione presso l'autorità nazionale"},
	{Num: "1.6", Section: 1, Name: "Settore e sottosettore", Hint: "dagli allegati della direttiva e del recepimento nazionale"},
	{Num: "1.7", Section: 1, Name: "Referente: nome", Hint: "chi segue i rapporti con il CSIRT sull'incidente"},
	{Num: "1.8", Section: 1, Name: "Referente: email"},
	{Num: "1.9", Section: 1, Name: "Referente: telefono", Hint: "con il prefisso internazionale; Regia non lo conserva"},
	{Num: "1.10", Section: 1, Name: "Codice interno dell'incidente"},

	{Num: "2.1", Section: 2, Name: "Data e ora in cui si è venuti a conoscenza dell'incidente"},
	{Num: "2.2", Section: 2, Name: "Descrizione sintetica", Narrative: true},
	{Num: "2.3", Section: 2, Name: "Sospetto di atto illegittimo o malevolo", Hint: "sì o no, con gli elementi noti (art. 23, par. 4, lett. a)"},
	{Num: "2.4", Section: 2, Name: "Possibile impatto transfrontaliero", Hint: "sì o no, con gli Stati membri coinvolti"},
	{Num: "2.5", Section: 2, Name: "Servizi e sistemi colpiti", Hint: "applicazioni e asset impattati nell'incidente"},

	{Num: "3.1", Section: 3, Name: "Riferimento del preallarme", When: "se il preallarme è stato inviato", Hint: "protocollo registrato all'invio del preallarme"},
	{Num: "3.2", Section: 3, Name: "Valutazione iniziale: gravità", Hint: "criteri soddisfatti nella classificazione NIS2"},
	{Num: "3.3", Section: 3, Name: "Valutazione iniziale: impatto", Hint: "clienti, fermo del servizio, perdita di dati, impatto economico"},
	{Num: "3.4", Section: 3, Name: "Indicatori di compromissione", When: "se disponibili", Hint: "analisi della sicurezza IT (indirizzi, hash, domini)"},
	{Num: "3.5", Section: 3, Name: "Misure di mitigazione adottate", Narrative: true, Hint: "contenimento e azioni nella timeline"},
	{Num: "3.6", Section: 3, Name: "Stato dell'incidente", Hint: "in corso, contenuto o risolto"},
	{Num: "3.7", Section: 3, Name: "Altre notifiche inviate", When: "se ce ne sono", Hint: "per esempio a un'altra autorità o secondo DORA"},

	{Num: "4.1", Section: 4, Name: "Descrizione dettagliata, gravità e impatto", Narrative: true, Hint: "postmortem: sintesi"},
	{Num: "4.2", Section: 4, Name: "Tipo di minaccia o causa di fondo", Narrative: true, Hint: "postmortem: causa radice"},
	{Num: "4.3", Section: 4, Name: "Misure di attenuazione applicate e in corso", Hint: "azioni correttive dell'incidente"},
	{Num: "4.4", Section: 4, Name: "Impatto transfrontaliero", When: "se c'è stato"},
	{Num: "4.5", Section: 4, Name: "Data e ora della risoluzione"},
	{Num: "4.6", Section: 4, Name: "Lezioni apprese", Narrative: true, Hint: "postmortem: lezioni apprese"},
}

// DoraThreatFields è la struttura nostra della notifica volontaria di una minaccia informatica
// significativa (DORA, art. 19, par. 2). Da verificare sul modulo dell'autorità competente.
var DoraThreatFields = []DoraField{
	{Num: "1.1", Section: 1, Name: "Nome dell'entità che notifica", Hint: "entità che tiene il registro o anagrafica societaria"},
	{Num: "1.2", Section: 1, Name: "Codice LEI dell'entità", Hint: "20 caratteri (ISO 17442)"},
	{Num: "1.3", Section: 1, Name: "Tipo di entità finanziaria", Hint: "categoria dell'art. 2, par. 1, del Reg. (UE) 2022/2554"},
	{Num: "1.4", Section: 1, Name: "Autorità competente destinataria", Hint: "dal registro delle entità"},
	{Num: "1.5", Section: 1, Name: "Referente: nome"},
	{Num: "1.6", Section: 1, Name: "Referente: email"},
	{Num: "1.7", Section: 1, Name: "Referente: telefono", Hint: "con il prefisso internazionale; Regia non lo conserva"},

	{Num: "2.1", Section: 2, Name: "Codice interno"},
	{Num: "2.2", Section: 2, Name: "Data e ora di rilevazione della minaccia"},
	{Num: "2.3", Section: 2, Name: "Descrizione della minaccia", Narrative: true},
	{Num: "2.4", Section: 2, Name: "Sistemi, servizi e fornitori potenzialmente esposti", Hint: "applicazioni impattate e fornitore collegato"},
	{Num: "2.5", Section: 2, Name: "Impatto possibile se la minaccia si concretizzasse", Hint: "criteri di classificazione DORA che risulterebbero soddisfatti"},
	{Num: "2.6", Section: 2, Name: "Stato della minaccia", Hint: "attiva, contenuta o rientrata"},
	{Num: "2.7", Section: 2, Name: "Misure adottate o previste", Narrative: true, Hint: "contenimento e azioni nella timeline"},
	{Num: "2.8", Section: 2, Name: "Indicatori di compromissione", When: "se disponibili", Hint: "analisi della sicurezza IT"},
	{Num: "2.9", Section: 2, Name: "Informazioni utili ad altre entità finanziarie", Narrative: true, When: "se opportuno"},
}

// NIS2VoluntaryFields è la struttura nostra della notifica volontaria NIS2 (art. 30 della
// direttiva): incidenti non significativi, minacce informatiche e quasi incidenti, anche da parte
// di soggetti non tenuti. Da verificare sulle indicazioni del CSIRT.
var NIS2VoluntaryFields = []DoraField{
	{Num: "1.1", Section: 1, Name: "Destinatario", Hint: "CSIRT nazionale o autorità competente (in Italia CSIRT Italia presso l'ACN): da verificare"},
	{Num: "1.2", Section: 1, Name: "Denominazione del soggetto"},
	{Num: "1.3", Section: 1, Name: "Codice identificativo del soggetto", Hint: "identificativo della registrazione presso l'autorità nazionale, codice fiscale o LEI"},
	{Num: "1.4", Section: 1, Name: "Il soggetto rientra nella NIS2", Hint: "essenziale, importante o non soggetto"},
	{Num: "1.5", Section: 1, Name: "Referente: nome"},
	{Num: "1.6", Section: 1, Name: "Referente: email"},
	{Num: "1.7", Section: 1, Name: "Referente: telefono", Hint: "con il prefisso internazionale; Regia non lo conserva"},

	{Num: "2.1", Section: 2, Name: "Oggetto della notifica", Hint: "incidente, minaccia informatica o quasi incidente"},
	{Num: "2.2", Section: 2, Name: "Codice interno"},
	{Num: "2.3", Section: 2, Name: "Data e ora di rilevazione"},
	{Num: "2.4", Section: 2, Name: "Descrizione", Narrative: true},
	{Num: "2.5", Section: 2, Name: "Servizi e sistemi coinvolti"},
	{Num: "2.6", Section: 2, Name: "Impatto", When: "se c'è stato"},
	{Num: "2.7", Section: 2, Name: "Misure adottate", Narrative: true},
	{Num: "2.8", Section: 2, Name: "Indicatori di compromissione", When: "se disponibili"},
	{Num: "2.9", Section: 2, Name: "Possibile impatto transfrontaliero"},
}

var (
	doraTemplate = NoticeTemplate{Key: "dora", Name: "DORA · segnalazione di incidente grave", Recipient: "autorità competente",
		Sections: map[string]string{"1": "Informazioni generali", "2": "Notifica iniziale", "3": "Relazione intermedia", "4": "Relazione finale"},
		Sources:  DoraSources, Fields: DoraFields,
		Note: "Campi e numeri del modello dell'allegato I del Reg. di esecuzione (UE) 2025/302; nomi italiani e indicazioni nostri."}
	nis2Template = NoticeTemplate{Key: "nis2", Name: "NIS2 · notifica di incidente significativo", Recipient: "CSIRT",
		Sections: map[string]string{"1": "Informazioni generali", "2": "Preallarme (entro 24 ore)", "3": "Notifica dell'incidente (entro 72 ore)", "4": "Relazione finale (entro un mese)"},
		Sources: []string{
			"Dir. (UE) 2022/2555 (NIS2), art. 23 (obblighi di segnalazione): da verificare",
			"D.lgs. 4 settembre 2024, n. 138, recepimento italiano: da verificare",
		},
		Fields: NIS2Fields,
		Note:   "Struttura per campi nostra, non un modulo ufficiale: contenuti e termini da verificare sul testo vigente e sulle indicazioni del CSIRT."}
	doraThreatTemplate = NoticeTemplate{Key: VoluntaryDORA, Name: "DORA · notifica volontaria di minaccia informatica significativa", Recipient: "autorità competente", Voluntary: true,
		Sections: map[string]string{"1": "Informazioni generali", "2": "La minaccia"},
		Sources: []string{
			"Reg. (UE) 2022/2554 (DORA), art. 19, par. 2 (notifica volontaria delle minacce informatiche significative): da verificare",
			"Reg. delegato (UE) 2024/1772, criteri per le minacce significative: da verificare",
		},
		Fields: DoraThreatFields,
		Note:   "Notifica volontaria, senza scadenza. Struttura per campi nostra, non un modulo ufficiale: da verificare."}
	nis2VoluntaryTemplate = NoticeTemplate{Key: VoluntaryNIS2, Name: "NIS2 · notifica volontaria", Recipient: "CSIRT", Voluntary: true,
		Sections: map[string]string{"1": "Informazioni generali", "2": "Che cosa si notifica"},
		Sources: []string{
			"Dir. (UE) 2022/2555 (NIS2), art. 30 (notifica volontaria di incidenti, minacce informatiche e quasi incidenti): da verificare",
			"D.lgs. 4 settembre 2024, n. 138, recepimento italiano: da verificare",
		},
		Fields: NIS2VoluntaryFields,
		Note:   "Notifica volontaria, senza scadenza: non comporta obblighi in più per chi la invia (da verificare). Struttura per campi nostra, non un modulo ufficiale."}
)

// isNIS2 dice se lo schema della notifica obbligatoria segue NIS2.
func isNIS2(n *Notification, reference string) bool {
	if n.SchemeKey == VoluntaryNIS2 || n.SchemeKey == VoluntaryDORA {
		return false
	}
	return n.SchemeKey == "nis2" || strings.Contains(reference, "2022/2555")
}

// templateFor sceglie il modello della notifica; nil se lo schema non ne ha uno.
func templateFor(n *Notification, reference string) *NoticeTemplate {
	switch {
	case n.SchemeKey == VoluntaryDORA:
		return &doraThreatTemplate
	case n.SchemeKey == VoluntaryNIS2:
		return &nis2VoluntaryTemplate
	case IsDora(n, reference):
		return &doraTemplate
	case isNIS2(n, reference):
		return &nis2Template
	}
	return nil
}

// SourcesFor restituisce i riferimenti del modello della notifica (quelli DORA se non ne ha uno).
func SourcesFor(n *Notification) []string {
	if t := templateFor(n, ""); t != nil {
		return t.Sources
	}
	return DoraSources
}

// nis2Sections dice fin dove compilare il modello NIS2 secondo la tappa.
func nis2Sections(stageKey, stageName string, ordinal int) (int, string) {
	k := strings.ToLower(stageKey + " " + stageName)
	switch {
	case strings.Contains(k, "final"):
		return 4, "relazione finale"
	case strings.Contains(k, "progress"):
		return 4, "relazione sui progressi"
	case strings.Contains(k, "intermed"):
		return 3, "relazione intermedia"
	case strings.Contains(k, "preallarm") || strings.Contains(k, "early"):
		return 2, "preallarme"
	case strings.Contains(k, "notific"):
		return 3, "notifica dell'incidente"
	}
	n := min(max(ordinal+1, 2), 4)
	return n, []string{"", "", "preallarme", "notifica dell'incidente", "relazione finale"}[n]
}

// NoticePrefill è il modello di una notifica precompilato con i dati dell'incidente.
type NoticePrefill struct {
	Notification *Notification    `json:"notification"`
	Template     *NoticeTemplate  `json:"template"`
	Reference    string           `json:"reference"`
	Fields       []PrefilledField `json:"fields"`
	// Missing: quanti campi sono ancora da scrivere.
	Missing int `json:"missing"`
	// Markdown: la bozza da mettere nel contenuto della notifica.
	Markdown string `json:"markdown"`
}

// prefillValues raccoglie i valori dei campi: compilati (dai dati) e da verificare (dedotti).
type prefillValues struct {
	values, guesses map[string][2]string
}

func newPrefill() *prefillValues {
	return &prefillValues{values: map[string][2]string{}, guesses: map[string][2]string{}}
}

func (p *prefillValues) set(num, value, source string) {
	if strings.TrimSpace(value) != "" {
		p.values[num] = [2]string{strings.TrimSpace(value), source}
	}
}

func (p *prefillValues) guess(num, value, source string) {
	if strings.TrimSpace(value) != "" {
		p.guesses[num] = [2]string{strings.TrimSpace(value), source}
	}
}

func (p *prefillValues) fields(list []DoraField, upTo int) []PrefilledField {
	out := []PrefilledField{}
	for _, f := range list {
		if f.Section > upTo {
			continue
		}
		pf := PrefilledField{DoraField: f, Status: "mancante"}
		if v, ok := p.values[f.Num]; ok {
			pf.Value, pf.Source, pf.Status = v[0], v[1], "compilato"
		} else if v, ok := p.guesses[f.Num]; ok {
			pf.Value, pf.Source, pf.Status = v[0], v[1], "da_verificare"
		}
		out = append(out, pf)
	}
	return out
}

// ultimateParent risale le entità madri del registro fino alla capogruppo (nome e LEI).
func ultimateParent(holder *Entity, all []Entity) (string, string) {
	if holder == nil || holder.ParentLEI == nil {
		return "", ""
	}
	byLEI := map[string]*Entity{}
	for i := range all {
		byLEI[all[i].LEI] = &all[i]
	}
	name, lei := holder.ParentName, *holder.ParentLEI
	seen := map[string]bool{holder.LEI: true}
	for !seen[lei] {
		seen[lei] = true
		e := byLEI[lei]
		if e == nil {
			break
		}
		name = e.Name
		if e.ParentLEI == nil {
			break
		}
		name, lei = e.ParentName, *e.ParentLEI
	}
	return name, lei
}

// noticeContext sono i dati dell'organizzazione comuni ai modelli.
type noticeContext struct {
	tenantName, currency, leadEmail string
	holder                          *Entity
	entities                        []Entity
}

func (s *Service) loadNoticeContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, iv *IncidentView) (*noticeContext, error) {
	nc := &noticeContext{}
	if err := tx.QueryRow(ctx, `select name, base_currency from tenants where id = app_tenant()`).Scan(&nc.tenantName, &nc.currency); err != nil {
		return nil, err
	}
	if iv.LeadID != nil {
		if err := tx.QueryRow(ctx, `select coalesce(m.email, '') from members m where m.id = $1`, *iv.LeadID).Scan(&nc.leadEmail); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	var err error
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

func (nc *noticeContext) contact(p *prefillValues, iv *IncidentView, nameNum, emailNum string) {
	if iv.Lead != nil {
		p.guess(nameNum, *iv.Lead, "responsabile dell'incidente")
		p.guess(emailNum, nc.leadEmail, "email del responsabile dell'incidente")
	}
}

func appList(iv *IncidentView) string {
	var out []string
	for _, a := range iv.Impacted {
		out = append(out, a.Key+" "+a.Title)
	}
	return strings.Join(out, "; ")
}

// impactSummary riassume i criteri d'impatto registrati.
func impactSummary(iv *IncidentView, currency string) string {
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
			dl = append(dl, dataLoss[d])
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
func measures(iv *IncidentView) string {
	var out []string
	for _, e := range iv.Events {
		if (e.Kind == "contained" || e.Kind == "action" || e.Kind == "decision") && strings.TrimSpace(e.Text) != "" {
			out = append(out, e.At.UTC().Format("2006-01-02 15:04")+" UTC: "+strings.TrimSpace(e.Text))
		}
	}
	return strings.Join(out, "\n")
}

func status(iv *IncidentView) string {
	switch {
	case iv.ResolvedAt != nil:
		return "risolto il " + fmtUTC(iv.ResolvedAt)
	case iv.ContainedAt != nil:
		return "contenuto il " + fmtUTC(iv.ContainedAt) + ", non ancora risolto"
	}
	return "in corso"
}

func crossBorder(iv *IncidentView) (string, bool) {
	if iv.MemberStates == nil {
		return "", false
	}
	if *iv.MemberStates >= 2 {
		return fmt.Sprintf("sì: %d Stati membri (da indicare)", *iv.MemberStates), true
	}
	return "no: un solo Stato membro", true
}

func otherSubmitted(iv *IncidentView, n *Notification) string {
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

func incidentSummary(iv *IncidentView) string {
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
	var result *SchemeResult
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
		case VoluntaryDORA:
			if err := s.prefillDoraThreat(ctx, tx, p, iv, nc); err != nil {
				return nil, err
			}
		case VoluntaryNIS2:
			if err := s.prefillNIS2Voluntary(ctx, tx, p, iv, nc); err != nil {
				return nil, err
			}
		}
		out.Fields = p.fields(tpl.Fields, upTo)
	}
	nf := make([]NoticeField, 0, len(out.Fields))
	for _, f := range out.Fields {
		if f.Status == "mancante" {
			out.Missing++
		}
		nf = append(nf, NoticeField{Num: f.Num, Name: f.Name, Value: f.Value, Status: f.Status, Source: f.Source, Hint: f.Hint})
	}
	out.Markdown = NoticeMarkdown(n, nf, 0, "", s.now())
	return out, nil
}

func (s *Service) prefillNIS2(p *prefillValues, n *Notification, iv *IncidentView, nc *noticeContext, res *SchemeResult, submission string) {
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

func (s *Service) prefillDoraThreat(ctx context.Context, tx pgx.Tx, p *prefillValues, iv *IncidentView, nc *noticeContext) error {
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
	c, err := s.evaluate(ctx, tx, iv.Element)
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

func (s *Service) prefillNIS2Voluntary(ctx context.Context, tx pgx.Tx, p *prefillValues, iv *IncidentView, nc *noticeContext) error {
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
	return slices.ContainsFunc(scs, func(sc Scheme) bool { return sc.Key == regime || strings.Contains(sc.Reference, ref) }), nil
}

// NoticeMarkdown scrive la bozza come documento Markdown secondo il modello della notifica.
func NoticeMarkdown(n *Notification, fields []NoticeField, version int, source string, at time.Time) string {
	tpl := templateFor(n, "")
	if tpl == nil {
		tpl = &doraTemplate
	}
	return noticeMarkdown(tpl, n, fields, version, source, at)
}

func noticeMarkdown(tpl *NoticeTemplate, n *Notification, fields []NoticeField, version int, source string, at time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s · %s\n\n", n.SchemeName, n.StageName)
	fmt.Fprintf(&b, "Incidente: %s · %s\n\n", n.IncidentKey, n.Incident)
	if version > 0 {
		who := "salvata a mano"
		if source == DraftByAssistant {
			who = "preparata con l'assistente e rivista dalla persona"
		}
		fmt.Fprintf(&b, "Bozza versione %d del %s, %s. Non inviata da Regia.\n\n", version, at.UTC().Format("2006-01-02 15:04 UTC"), who)
	} else {
		b.WriteString("Bozza non ancora salvata. Non inviata da Regia.\n\n")
	}
	if tpl.Key != "dora" {
		b.WriteString("Destinatario: " + tpl.Recipient + ". " + tpl.Note + "\n\n")
	}
	b.WriteString("Riferimenti: " + strings.Join(tpl.Sources, "; ") + ".\n")
	section := ""
	var missing []NoticeField
	for _, f := range fields {
		if sec, _, _ := strings.Cut(f.Num, "."); sec != section {
			section = sec
			fmt.Fprintf(&b, "\n## %s\n", tpl.Sections[sec])
		}
		fmt.Fprintf(&b, "\n**%s %s**", f.Num, f.Name)
		switch {
		case f.Status == "mancante" || strings.TrimSpace(f.Value) == "":
			b.WriteString(" · *mancante*")
			if f.Hint != "" {
				b.WriteString(" (da: " + f.Hint + ")")
			}
			b.WriteString("\n")
			missing = append(missing, f)
		case f.Status == "da_verificare":
			fmt.Fprintf(&b, " · *da verificare*\n\n%s\n", f.Value)
		default:
			fmt.Fprintf(&b, "\n\n%s\n", f.Value)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(&b, "\n## Campi mancanti (%d)\n\n", len(missing))
		for _, f := range missing {
			line := "- " + f.Num + " " + f.Name
			if f.Hint != "" {
				line += ": " + f.Hint
			}
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Notifiche volontarie

// VoluntaryOption è una notifica volontaria proposta per l'incidente.
type VoluntaryOption struct {
	Key       string `json:"key"`
	Regime    string `json:"regime"`
	Name      string `json:"name"`
	Reference string `json:"reference"`
	Available bool   `json:"available"`
	// Reason: perché non è proposta (mandatory = l'incidente va già notificato per obbligo;
	// regime_inactive = il regime non è attivo nell'organizzazione; exists = già creata).
	Reason string `json:"reason,omitempty"`
	// NotificationID: la notifica volontaria già creata.
	NotificationID string `json:"notification_id,omitempty"`
}

var voluntaryTemplates = []*NoticeTemplate{&doraThreatTemplate, &nis2VoluntaryTemplate}

// VoluntaryOptions dice quali notifiche volontarie si possono preparare per l'incidente:
//   - DORA (minaccia informatica significativa, art. 19, par. 2): se il regime DORA è attivo
//     (l'organizzazione è un'entità finanziaria) e l'incidente non è grave secondo DORA;
//   - NIS2 (art. 30): se l'incidente non è significativo secondo NIS2; vale anche per chi non è
//     soggetto alla direttiva, quindi non serve lo schema attivo.
func (s *Service) VoluntaryOptions(ctx context.Context, tx pgx.Tx, iv *IncidentView) ([]VoluntaryOption, error) {
	out := []VoluntaryOption{}
	for _, t := range voluntaryTemplates {
		regime := strings.TrimSuffix(t.Key, "_volontaria")
		o := VoluntaryOption{Key: t.Key, Regime: regime, Name: t.Name, Reference: t.Sources[0], Available: true}
		for _, n := range iv.Notifications {
			if n.SchemeKey == t.Key {
				o.NotificationID, o.Available, o.Reason = n.ID, false, "exists"
			}
		}
		for _, r := range iv.Classification {
			ref := map[string]string{"dora": "2022/2554", "nis2": "2022/2555"}[regime]
			if r.Positive && (r.Key == regime || strings.Contains(r.Reference, ref)) && o.Reason == "" {
				o.Available, o.Reason = false, "mandatory"
			}
		}
		if regime == "dora" && o.Reason == "" {
			active, err := s.regimeActive(ctx, tx, "dora")
			if err != nil {
				return nil, err
			}
			if !active {
				o.Available, o.Reason = false, "regime_inactive"
			}
		}
		out = append(out, o)
	}
	return out, nil
}

// CreateVoluntary crea la notifica volontaria dell'incidente (incident.manage): senza scadenza,
// con la tappa unica «Notifica volontaria». key: dora_volontaria o nis2_volontaria.
func (s *Service) CreateVoluntary(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, key string) (*Notification, error) {
	if err := requireIncident(actor); err != nil {
		return nil, err
	}
	iv, err := s.IncidentView(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	opts, err := s.VoluntaryOptions(ctx, tx, iv)
	if err != nil {
		return nil, err
	}
	var opt *VoluntaryOption
	for i := range opts {
		if opts[i].Key == key {
			opt = &opts[i]
		}
	}
	switch {
	case opt == nil:
		return nil, engine.InvalidValue("kind", "notifica volontaria non ammessa (dora_volontaria, nis2_volontaria)")
	case opt.Reason == "exists":
		return nil, engine.Duplicate("kind", "la notifica volontaria di questo incidente c'è già")
	case opt.Reason == "mandatory":
		return nil, engine.InvalidCode("validation.risk.voluntary_mandatory", "kind", "l'incidente va già notificato per obbligo secondo questo regime")
	case opt.Reason == "regime_inactive":
		return nil, engine.InvalidCode("validation.risk.voluntary_regime_inactive", "kind", "il regime DORA non è attivo in questa organizzazione")
	}
	tpl := templateFor(&Notification{SchemeKey: key}, "")
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into regulatory_notifications (tenant_id, id, incident_element_id, scheme_key, scheme_name, stage_key, stage_name,
		ordinal, payload) values (app_tenant(), $1, $2, $3, $4, $5, 'Notifica volontaria', 1, $6)`,
		id, iv.Element.ID, key, tpl.Name, VoluntaryStage, map[string]any{"hint": tpl.Note, "reference": opt.Reference, "voluntary": true}); err != nil {
		return nil, err
	}
	if err := addEvent(ctx, tx, actor, iv.Element.ID, s.now(), "notification", tpl.Name+": da preparare (volontaria, senza scadenza)", true); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "regulatory_notification.voluntary", "regulatory_notification", id, map[string]any{"incident": iv.Element.ID, "kind": key}); err != nil {
		return nil, err
	}
	return s.notification(ctx, tx, id, false)
}
