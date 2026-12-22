package portal

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/platform/sqlval"
)

// portalPhaseNames: le fasi che chi chiede legge con un nome da persona. Sono le stesse etichette del portale
// (`portale.fase.*` nel frontend, usePortalPhase): il «prossimo passo» deve chiamare le fasi come la lista dei passi.
var portalPhaseNames = map[string]string{
	"Triage":           "Prima lettura",
	"Prioritizzazione": "In graduatoria",
}

func portalPhaseName(name string) string {
	if n, ok := portalPhaseNames[name]; ok {
		return n
	}
	return name
}

// internalField: un campo del processo che il richiedente non compila (il canale o un campo richiesto solo da una fase
// successiva, come il modulo del portale già nasconde).
func internalField(f engine.FieldView) bool {
	return portalChannel(f) != nil || (!f.Required && f.RequiredFrom != "")
}

// lastOutcome: l'ultimo passaggio di fase di una richiesta conclusa, anche senza motivo e anche se l'ha fatto chi guarda.
func lastOutcome(ctx context.Context, tx pgx.Tx, el *engine.Element) (*Outcome, error) {
	r, err := portalsql.New(tx).LastOutcome(ctx, portalsql.LastOutcomeParams{ElementID: el.ID, State: el.State})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.ToState != el.State {
		return nil, nil
	}
	return &Outcome{From: r.FromState, At: r.CreatedAt, By: r.By, Comment: strings.TrimSpace(r.Comment)}, nil
}

// deliveredOf: che cosa ha prodotto una richiesta conclusa: il progetto che la realizza, l'ultimo rilascio in produzione
// dei change che la citano e la sua data.
func deliveredOf(ctx context.Context, tx pgx.Tx, requestID string) (*Delivered, error) {
	var d Delivered
	q := portalsql.New(tx)
	pj, err := q.DeliveredProject(ctx, requestID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	case pj.Key != "":
		d.Project = &KeyTitle{Key: pj.Key, Title: pj.Title}
	}
	rel, err := q.DeliveredRelease(ctx, requestID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		d.Release, d.ReleasedAt = rel.Version, &rel.ReleasedAt
	}
	if d.Project == nil && d.Release == "" {
		return nil, nil
	}
	return &d, nil
}

var requestKeyRe = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-\d+\b`)

// continuesIn: un'altra richiesta della persona che riprende questa («riproposta come DEM-19»): la chiave citata nel
// motivo della chiusura, oppure in un commento che dice che è ripresa altrove, se è una richiesta che vede nel portale.
func continuesIn(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, o *Outcome) (*KeyTitle, error) {
	var keys []string
	if o != nil {
		keys = requestKeyRe.FindAllString(o.Comment, 5)
	}
	q := portalsql.New(tx)
	texts, err := q.ContinuationComments(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, t := range texts {
		keys = append(keys, requestKeyRe.FindAllString(t, 5)...)
	}
	for _, k := range keys {
		if k == el.Key {
			continue
		}
		t, err := q.ContinuationTarget(ctx, portalsql.ContinuationTargetParams{Ref: k, MemberID: actor.MemberID})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return &KeyTitle{Key: sqlval.Deref(t.Ref), Title: t.Title}, nil
	}
	return nil, nil
}

// phaseEntries: quando la richiesta è entrata per l'ultima volta in ogni fase, dalla storia dei passaggi.
func phaseEntries(ctx context.Context, tx pgx.Tx, elementID string) (map[string]time.Time, error) {
	rows, err := portalsql.New(tx).PhaseEntries(ctx, elementID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]time.Time, len(rows))
	for _, r := range rows {
		out[sqlval.Deref(r.Name)] = r.EnteredAt
	}
	return out, nil
}

// groupContacts: alcune persone attive del gruppo, con l'indirizzo, da cui farsi rispondere. Chi amministra
// l'organizzazione non è una persona a cui rivolgersi per una richiesta: compare solo se nel gruppo non c'è nessun altro.
func groupContacts(ctx context.Context, tx pgx.Tx, groupID string, limit int) ([]Contact, error) {
	q := portalsql.New(tx)
	rows, err := q.GroupContacts(ctx, portalsql.GroupContactsParams{GroupID: groupID, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]Contact, len(rows))
	for i, r := range rows {
		out[i] = Contact(r)
	}
	if len(out) == 0 {
		// Solo amministratori nel gruppo: meglio loro di nessuno.
		fallback, err := q.GroupContactsAny(ctx, portalsql.GroupContactsAnyParams{GroupID: groupID, MaxRows: int32(limit)})
		if err != nil {
			return nil, err
		}
		for _, r := range fallback {
			out = append(out, Contact(r))
		}
	}
	return out, nil
}

// requestDocs: i documenti del progetto collegato alla richiesta (project_requests) che la persona scrive (autrice
// indicata dal piano documentale) o approva (revisore della pagina): «Cosa ti chiederemo». Solo l'elenco: la
// scrittura è nell'editor dei documenti del portale (modulo pianodoc).
func requestDocs(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) ([]DocAsk, error) {
	out := []DocAsk{}
	if !engine.IsUUID(actor.MemberID) {
		return out, nil
	}
	rows, err := portalsql.New(tx).RequestDocs(ctx, portalsql.RequestDocsParams{MemberID: actor.MemberID, RequestID: requestID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		d := DocAsk(r)
		if !d.Author {
			d.PageKey = "" // la pagina si apre dal portale solo a chi la scrive
		}
		out = append(out, d)
	}
	return out, nil
}

// defaultAskTexts: che cosa serve dal richiedente nel passo che viene, quando nessun documento lo dice.
var defaultAskTexts = map[string]string{
	"Triage":           "Per ora niente: se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
	"Valutazione":      "Per ora niente: se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
	"Stima di massima": "Per ora niente: se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
	"Prioritizzazione": "Niente da fare da parte tua: se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
	"Approvazione":     "Niente da fare da parte tua, salvo che tu sia lo sponsor: in quel caso ti arriva la decisione da prendere.",
	"Pianificazione":   "Per ora niente: se serve un tuo documento o una tua firma ti scriviamo qui e ti arriva una notifica; il resto lo organizziamo noi.",
	"In esecuzione":    "Per ora niente: se serve un tuo documento o una tua firma ti scriviamo qui e ti arriva una notifica; il resto lo fanno i team.",
}

// askTextsWithDocs: gli stessi passi quando la sezione «Cosa ti chiederemo» c'è davvero (ci sono documenti da scrivere
// o da approvare): solo allora si rimanda a lei.
var askTextsWithDocs = map[string]string{
	"Pianificazione": "Se serve un tuo documento o una tua firma, lo trovi sotto «Cosa ti chiederemo»; il resto lo organizziamo noi.",
	"In esecuzione":  "Se serve un tuo documento o una tua firma, lo trovi sotto «Cosa ti chiederemo»; il resto lo fanno i team.",
}

// NextAsk dice che cosa serve da chi guarda: prima i documenti del piano che gli toccano (con la fase), poi il
// testo della fase che viene. Una richiesta conclusa non chiede niente.
func NextAsk(ps *PortalSettings, main []string, cur int, desc map[string]string, asks []DocAsk, category string, draft, readOnly bool) string {
	if category == "done" || category == "cancelled" {
		return ""
	}
	var open []string
	for _, a := range asks {
		if a.Status == "accepted" {
			continue
		}
		verb := "approvare"
		if a.Author {
			verb = "scrivere"
		}
		line := verb + " «" + a.Name + "»"
		if a.Phase != "" {
			line += " nella fase «" + a.Phase + "»"
		}
		open = append(open, line)
	}
	if len(open) > 0 {
		shown := open
		if len(shown) > 2 {
			shown = shown[:2]
		}
		text := "Ti chiederemo di " + strings.Join(shown, " e di ")
		if len(open) > len(shown) {
			text += " e altro: l'elenco è sotto «Cosa ti chiederemo»"
		}
		return text + "."
	}
	// Una bozza: serve che chi l'ha aperta la completi e la invii; chi la legge soltanto non ha niente da fare.
	if draft {
		if readOnly {
			return "Niente da fare da parte tua: la completa e la invia chi l'ha aperta."
		}
		return "Completala e inviala."
	}
	if cur >= 0 && cur+1 < len(main) {
		if len(asks) > 0 {
			if t := askTextsWithDocs[main[cur+1]]; t != "" {
				return t
			}
		}
		if t := defaultAskTexts[main[cur+1]]; t != "" {
			return t
		}
	}
	return "Per ora non devi fare niente: se servono chiarimenti ti scriviamo qui e ti arriva una notifica."
}

// lastReturn legge l'ultimo passaggio di fase dalla storia: se ha un commento e non l'ha fatto chi guarda,
// il portale lo mostra («Perché è tornata da te», la motivazione della respinta).
func lastReturn(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*ReturnNote, error) {
	r, err := portalsql.New(tx).LastStateChange(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n := ReturnNote{Comment: strings.TrimSpace(r.Comment), From: r.FromState, To: r.ToState, By: r.By, At: r.CreatedAt}
	if n.Comment == "" || n.To != el.State || (r.ActorID != "" && r.ActorID == actor.MemberID) {
		return nil, nil
	}
	n.Kind = "outcome"
	if el.StateCategory == "todo" && n.From != "" {
		n.Kind = "back"
	}
	return &n, nil
}

// entryForType: la voce del catalogo con cui si modifica una richiesta di quel tipo (la prima che la persona usa).
func (s *Service) entryForType(ctx context.Context, tx pgx.Tx, actor engine.Actor, typeKey string) (*Entry, error) {
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		e := &entries[i]
		if e.Type != typeKey || !e.Active {
			continue
		}
		if e.GroupID != "" {
			ok, err := s.inGroup(ctx, tx, actor, e.GroupID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		return e, nil
	}
	return nil, nil
}

// canEditFromPortal: la richiesta non è ancora stata presa in carico: è nella bozza (prima fase del percorso) o
// inviata (seconda fase, ancora «da fare») e chi guarda l'ha aperta (o scrive gli elementi). Inviata si corregge con
// lo stesso modulo («Correggi»): chi la segue riceve l'avviso. Dalla presa in carico in poi si segnala una correzione.
// sent dice che la richiesta è già stata inviata.
func (s *Service) canEditFromPortal(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (ok, sent bool, err error) {
	if el.StateCategory != "todo" {
		return false, false, nil
	}
	if !engine.WritesOn(actor, el.UnitID, el.SharedWrite) && (el.ReporterID == nil || *el.ReporterID != actor.MemberID) {
		return false, false, nil
	}
	phases, _, err := s.Eng.Phases(ctx, tx, el)
	if err != nil {
		return false, false, err
	}
	n := 0
	for _, p := range phases {
		if p.OffPath {
			continue
		}
		if p.Name == el.State {
			if n == 1 {
				// Inviata: la correzione dal modulo vale se l'organizzazione non blocca il richiedente dopo la bozza
				// (blocco di fase «richiedente»); altrimenti resta «Segnala una correzione».
				var ve *engine.ValidationError
				if err := s.Eng.CheckRequesterLock(ctx, tx, actor, el); errors.As(err, &ve) {
					return false, false, nil
				} else if err != nil {
					return false, false, err
				}
			}
			return n <= 1, n == 1, nil
		}
		n++
	}
	return false, false, nil
}

// portalEdit prepara la richiesta in bozza per il modulo del portale: titolo, descrizione, dati della
// domanda, campi del modulo e sponsor, negli stessi formati della bozza del wizard.
func (s *Service) portalEdit(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*PortalEdit, error) {
	ok, sent, err := s.canEditFromPortal(ctx, tx, actor, el)
	if err != nil || !ok {
		return nil, err
	}
	entry, err := s.entryForType(ctx, tx, actor, el.TypeKey)
	if err != nil || entry == nil {
		return nil, err
	}
	pt := entry.portalType()
	data := map[string]any{"description": el.BodyText}
	q := portalsql.New(tx)
	if el.TypeKey == core.RequestType {
		dd, err := q.DemandEditData(ctx, el.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		unit, driver, mandatory, deadline, desired := dd.RequestingUnitID, dd.Driver, dd.IsMandatory, dd.RegulatoryDeadline, dd.DesiredDate
		set := func(k string, v any) {
			if slices.Contains(pt.Standard, k) {
				data[k] = v
			}
		}
		if unit != nil {
			set("requesting_unit_id", *unit)
		}
		if driver != nil {
			set("driver", *driver)
		}
		set("is_mandatory", mandatory)
		if deadline != nil {
			set("regulatory_deadline", deadline.Format(time.DateOnly))
		}
		if desired != nil {
			set("desired_date", desired.Format(time.DateOnly))
		}
	}
	fields := map[string]any{}
	for _, k := range pt.Fields {
		if v, ok := el.Fields[k]; ok && v != nil {
			fields[k] = v
		}
	}
	data["fields"] = fields
	out := &PortalEdit{Entry: entry.Key, Title: el.Title, Data: data, Version: el.Version, Sent: sent}
	if entry.Form.Sponsor.Mode == "requester" {
		sp, err := q.RequestSponsor(ctx, el.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if sp.ID != "" {
			data["sponsor_id"], out.SponsorName = sp.ID, sp.DisplayName
		}
	}
	return out, nil
}
