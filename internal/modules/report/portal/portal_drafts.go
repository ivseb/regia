package portal

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/modules/report/status"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Bozze del modulo guidato

func (s *Service) drafts(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Draft, error) {
	rows, err := portalsql.New(tx).PortalDrafts(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]Draft, len(rows))
	for i, r := range rows {
		if out[i], err = draftOf(r); err != nil {
			return nil, err
		}
	}
	return s.withDraftFiles(ctx, tx, out)
}

// withDraftFiles aggiunge a ogni bozza i suoi allegati.
func (s *Service) withDraftFiles(ctx context.Context, tx pgx.Tx, ds []Draft) ([]Draft, error) {
	ids := make([]string, len(ds))
	for i, d := range ds {
		ids[i] = d.ID
	}
	files, err := s.draftFiles(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for i := range ds {
		if ds[i].Files = files[ds[i].ID]; ds[i].Files == nil {
			ds[i].Files = []DraftFile{}
		}
	}
	return ds, nil
}

// DraftInput è la bozza di richiesta salvata dal wizard del portale: voce di catalogo, tipo, titolo, dati del
// modulo e passo raggiunto. I dati non possono superare i 64 KiB.
type DraftInput struct {
	Entry string `json:"entry"`
	Type  string `json:"type"`
	Title string `json:"title"`
	// Data: i dati del modulo, con i campi personalizzati della voce (chiavi non note al codice).
	Data map[string]any `json:"data"`
	Step int            `json:"step"`
}

const maxDraftBytes = 64 << 10

// prepareDraft controlla voce, tipo e dimensioni della bozza e ne dà i dati già in JSON; normalizza `in` sul posto.
func (s *Service) prepareDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, in *DraftInput) ([]byte, error) {
	entry, _, err := s.entryFor(ctx, tx, actor, in.Entry)
	if err != nil {
		return nil, err
	}
	if entry == nil || (in.Type != "" && in.Type != entry.Type) {
		return nil, engine.InvalidCode("validation.report.portal_type_unavailable", "type", "tipo di richiesta non disponibile nel portale")
	}
	in.Type = entry.Type
	if len(in.Title) > 500 {
		return nil, engine.TooLong("title", 500, "titolo troppo lungo (massimo 500 caratteri)")
	}
	if in.Step < 0 || in.Step > 20 {
		in.Step = 0
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	raw, _ := json.Marshal(in.Data)
	if len(raw) > maxDraftBytes {
		return nil, engine.InvalidCode("validation.report.portal_draft_too_big", "data", "bozza troppo grande")
	}
	return raw, nil
}

// storeDraft inserisce la bozza (senza id) o aggiorna quella del membro; restituisce l'id della bozza scritta.
func storeDraft(ctx context.Context, q *portalsql.Queries, actor engine.Actor, id string, in DraftInput, raw []byte) (string, error) {
	// Senza id nasce una bozza nuova, anche se la persona ne ha già una della stessa voce: il portale
	// chiede prima se riprenderla (migrazione 0200).
	if id == "" {
		n, err := q.CountDrafts(ctx, actor.MemberID)
		if err != nil {
			return "", err
		}
		if n >= 50 {
			return "", engine.InvalidCode("validation.report.portal_drafts_limit", "drafts", "hai già 50 bozze: inviane o eliminane qualcuna")
		}
		id = db.NewID()
		if err := q.InsertDraft(ctx, portalsql.InsertDraftParams{ID: id, MemberID: actor.MemberID, EntryKey: in.Entry, TypeKey: in.Type,
			Title: strings.TrimSpace(in.Title), Data: raw, Step: in.Step}); err != nil {
			return "", err
		}
		return id, nil
	}
	if !status.UuidOK(id) {
		return "", engine.ErrNotFound
	}
	n, err := q.UpdateDraft(ctx, portalsql.UpdateDraftParams{ID: id, MemberID: actor.MemberID, EntryKey: in.Entry, TypeKey: in.Type,
		Title: strings.TrimSpace(in.Title), Data: raw, Step: in.Step})
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", engine.ErrNotFound
	}
	return id, nil
}

// SaveDraft crea (id vuoto) o aggiorna una bozza del membro.
func (s *Service) SaveDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in DraftInput) (*Draft, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	if in.Entry == "" {
		in.Entry = in.Type
	}
	raw, err := s.prepareDraft(ctx, tx, actor, &in)
	if err != nil {
		return nil, err
	}
	q := portalsql.New(tx)
	if id, err = storeDraft(ctx, q, actor, id, in, raw); err != nil {
		return nil, err
	}
	row, err := q.DraftByID(ctx, id)
	if err != nil {
		return nil, err
	}
	d, err := draftOf(portalsql.PortalDraftsRow(row))
	if err != nil {
		return nil, err
	}
	withFiles, err := s.withDraftFiles(ctx, tx, []Draft{d})
	if err != nil {
		return nil, err
	}
	return &withFiles[0], nil
}

// DeleteDraft elimina una bozza del membro.
func (s *Service) DeleteDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if !canPortal(actor) {
		return engine.ErrForbidden
	}
	if !status.UuidOK(id) {
		return engine.ErrNotFound
	}
	n, err := portalsql.New(tx).DeleteDraft(ctx, portalsql.DeleteDraftParams{ID: id, MemberID: actor.MemberID})
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return nil
}

// requireFactsOnSend esige descrizione e unità richiedente se il processo in vigore le chiede all'invio.
func (s *Service) requireFactsOnSend(ctx context.Context, tx pgx.Tx, entry *Entry, d Draft, pt PortalType, desc string) error {
	need, err := s.Eng.FactsRequiredOnSend(ctx, tx, d.Type)
	if err != nil {
		return err
	}
	if need["description"] && strings.TrimSpace(desc) == "" {
		return engine.InvalidParams("validation.portal.field_required", "fields", map[string]any{"field": entryDescLabel(entry)}, "il campo «%s» è obbligatorio", entryDescLabel(entry))
	}
	if unit, _ := d.Data["requesting_unit_id"].(string); need["unit"] && slices.Contains(pt.Standard, "requesting_unit_id") && strings.TrimSpace(unit) == "" {
		return engine.InvalidParams("validation.portal.field_required", "fields", map[string]any{"field": "Unità richiedente"}, "il campo «%s» è obbligatorio", "Unità richiedente")
	}
	return nil
}

// createFromDraft crea l'elemento della bozza: una richiesta di demand con i dati standard, oppure l'elemento del suo tipo.
func (s *Service) createFromDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, dm *demand.Service, d Draft, pt PortalType, fields map[string]any, desc string) (*engine.Element, error) {
	var el *engine.Element
	var err error
	if d.Type == core.RequestType {
		if dm == nil {
			return nil, errors.New("modulo demand non disponibile")
		}
		// Campagna aperta: il gruppo della persona invitata precompila il campo, la richiesta entra nella campagna.
		if fields, err = demand.CampaignPrefill(ctx, tx, actor.MemberID, fields); err != nil {
			return nil, err
		}
		in := demand.NewRequest{Title: d.Title, Description: desc, Fields: fields}
		str := func(k string) *string {
			if !slices.Contains(pt.Standard, k) {
				return nil
			}
			if v, ok := d.Data[k].(string); ok && strings.TrimSpace(v) != "" {
				v = strings.TrimSpace(v)
				return &v
			}
			return nil
		}
		in.RequestingUnitID = str("requesting_unit_id")
		in.Driver = str("driver")
		in.RegulatoryDeadline = str("regulatory_deadline")
		in.DesiredDate = str("desired_date")
		if slices.Contains(pt.Standard, "is_mandatory") {
			if b, ok := d.Data["is_mandatory"].(bool); ok && b {
				in.IsMandatory = &b
			}
		}
		if el, err = dm.Create(ctx, tx, actor, in); err != nil {
			return nil, err
		}
		if err := demand.AttachToOpenCampaign(ctx, tx, el.ID); err != nil {
			return nil, err
		}
		return el, nil
	}
	space, err := portalsql.New(tx).SpaceForType(ctx, d.Type)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidParams("validation.report.portal_type_no_space", "type", map[string]any{"type": d.Type}, "nessuno spazio accoglie il tipo «%s»", d.Type)
	}
	if err != nil {
		return nil, err
	}
	return s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: space, TypeKey: d.Type, Title: d.Title, BodyText: desc, Fields: fields})
}

// sendFirstTransition invia la richiesta: il primo passaggio disponibile verso una fase non annullata.
func (s *Service) sendFirstTransition(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*engine.Element, error) {
	if el.StateCategory != "todo" {
		return el, nil
	}
	trs, err := s.Eng.Available(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	phases, _, err := s.Eng.Phases(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	cat := map[string]string{}
	for _, p := range phases {
		cat[p.Name] = p.Category
	}
	for _, t := range trs {
		if cat[t.To] == "cancelled" || t.CommentRequired {
			continue
		}
		if el, err = s.Eng.Transition(ctx, tx, actor, el.ID, t.To, "", engine.TransitionOpts{}); err != nil {
			return nil, err
		}
		break
	}
	return el, nil
}

// SubmitDraft trasforma la bozza in richiesta e la invia (primo passaggio disponibile
// verso una fase non annullata). Se un gate lo impedisce, nulla si salva e la bozza resta.
func (s *Service) SubmitDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, dm *demand.Service, id string) (*engine.Element, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	if !status.UuidOK(id) {
		return nil, engine.ErrNotFound
	}
	q := portalsql.New(tx)
	row, err := q.DraftToSubmit(ctx, portalsql.DraftToSubmitParams{ID: id, MemberID: actor.MemberID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d, err := draftOf(portalsql.PortalDraftsRow(row))
	if err != nil {
		return nil, err
	}
	entry, _, err := s.entryFor(ctx, tx, actor, d.Entry)
	if err != nil {
		return nil, err
	}
	if entry == nil || entry.Type != d.Type {
		return nil, engine.InvalidCode("validation.report.portal_type_gone", "type", "tipo di richiesta non più disponibile nel portale")
	}
	if strings.TrimSpace(d.Title) == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	desc, _ := d.Data["description"].(string)
	pt := entry.portalType()
	fields, err := s.checkEntryData(ctx, tx, entry, d)
	if err != nil {
		return nil, err
	}
	if err := s.requireFactsOnSend(ctx, tx, entry, d, pt, desc); err != nil {
		return nil, err
	}
	el, err := s.createFromDraft(ctx, tx, actor, dm, d, pt, fields, desc)
	if err != nil {
		return nil, err
	}
	if el, err = s.sendFirstTransition(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := attachDraftFiles(ctx, tx, actor, id, el.ID); err != nil {
		return nil, err
	}
	if err := q.DeleteSubmittedDraft(ctx, id); err != nil {
		return nil, err
	}
	if err := s.route(ctx, tx, actor, el, entry.Form.Routes); err != nil {
		return nil, err
	}
	if err := s.applySponsor(ctx, tx, actor, el, entry.Form.Sponsor, d.Data); err != nil {
		return nil, err
	}
	return el, audit.AppendPayload(ctx, tx, audit.Event{Action: "portal.submit", EntityType: d.Type, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, entryAudit{Entry: entry.Key})
}

// SimilarRequest è una richiesta già aperta che somiglia a quella che si sta scrivendo.
type SimilarRequest struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Phase string `json:"phase"`
	Mine  bool   `json:"mine"`
}

// SimilarFound è ciò che si dice a chi sta per scrivere una richiesta: quelle che può leggere e, se ce n'è una che non
// può leggere, soltanto che esiste.
type SimilarFound struct {
	Items  []SimilarRequest `json:"items"`
	Others bool             `json:"others"`
}

// Similar cerca, tra le richieste aperte che la persona può leggere, quelle con parole in comune con il titolo
// (almeno due, o l'unica se il titolo è di una parola): serve al riquadro «Richieste simili già aperte» mentre si
// scrive, per aggiungere un commento invece di duplicare. A chi non legge le richieste degli altri dice anche se ne
// esiste una, senza titolo né codice.
func (s *Service) Similar(ctx context.Context, tx pgx.Tx, actor engine.Actor, text string) (SimilarFound, error) {
	found := SimilarFound{Items: []SimilarRequest{}}
	if !canPortal(actor) {
		return found, engine.ErrForbidden
	}
	words := titleWords(text)
	if len(words) == 0 {
		return found, nil
	}
	q, canRead := portalsql.New(tx), actor.Has(rbac.ElementRead)
	rows, err := q.SimilarRequests(ctx, portalsql.SimilarRequestsParams{MemberID: actor.MemberID, CanRead: canRead,
		Words: words, Need: int32(min(2, len(words)))})
	if err != nil {
		return found, err
	}
	for _, r := range rows {
		found.Items = append(found.Items, SimilarRequest(r))
	}
	if canRead || len(words) < 2 {
		return found, nil
	}
	found.Others, err = q.UnreadableSimilarExists(ctx, portalsql.UnreadableSimilarExistsParams{MemberID: actor.MemberID,
		Words: wordStems(words), Need: int32(max(2, (len(words)+2)/3))})
	return found, err
}

// titleWords sono le parole del titolo che contano per il confronto: al più otto, di almeno quattro lettere.
func titleWords(text string) []string {
	seen := map[string]bool{}
	var words []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) >= 4 && !seen[w] {
			seen[w] = true
			words = append(words, w)
		}
	}
	return words[:min(8, len(words))]
}

// wordStems toglie l'ultima lettera alle parole lunghe, così singolare e plurale si riconoscono («sinistro», «sinistri»).
func wordStems(words []string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		if r := []rune(w); len(r) >= 6 {
			w = string(r[:len(r)-1])
		}
		out[i] = w
	}
	return out
}

// unitsFor: le unità richiedenti e quella della persona. La radice dell'albero (l'azienda intera) non è un'unità
// richiedente: si esclude se ha unità sotto.
func (s *Service) unitsFor(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]NamedField, string, error) {
	// Nell'elenco non entrano team e programmi né l'azienda intera (la radice, o una società quando ci sono reparti
	// veri): chi chiede indica l'unità che ha il bisogno.
	q := portalsql.New(tx)
	rows, err := q.RequestingUnits(ctx)
	if err != nil {
		return nil, "", err
	}
	units := namedFields(rows, func(r portalsql.RequestingUnitsRow) NamedField { return NamedField(r) })
	mine := ""
	if actor.MemberID != "" {
		mine, err = q.MemberUnit(ctx, actor.MemberID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, "", err
		}
		// Senza un'appartenenza, l'unità che dirige (se è una sola) è quella giusta.
		if mine == "" {
			led, err := q.LedUnits(ctx, actor.MemberID)
			if err != nil {
				return nil, "", err
			}
			if led.Units == 1 && slices.ContainsFunc(units, func(u NamedField) bool { return u.Key == led.FirstID }) {
				mine = led.FirstID
			}
		}
		// Altrimenti l'unità della sua ultima richiesta: chi chiede lo fa quasi sempre per la stessa.
		if mine == "" {
			last, err := q.LastRequestUnit(ctx, actor.MemberID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, "", err
			}
			if id := sqlval.Deref(last); slices.ContainsFunc(units, func(u NamedField) bool { return u.Key == id }) {
				mine = id
			}
		}
	}
	return units, mine, nil
}
