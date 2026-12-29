package portal

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/modules/report/status"
	"regia/internal/platform/audit"
)

// PortalEditInput è la richiesta modificata dal modulo del portale.
type PortalEditInput struct {
	Title string `json:"title"`
	// Data: i dati del modulo, con i campi personalizzati della voce (chiavi non note al codice).
	Data    map[string]any `json:"data"`
	Version int            `json:"version"`
}

// UpdatePortalRequest salva le modifiche del richiedente alla sua richiesta in bozza:
// Gli stessi controlli dell'invio dal portale (campi del modulo, obbligatori visibili), poi titolo,
// descrizione, campi, dati della domanda e sponsor. Inviarla resta un passaggio a parte.
func (s *Service) UpdatePortalRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in PortalEditInput) (*engine.Element, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	entry, wasSent, err := s.editableEntry(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if err := s.writePortalEdit(ctx, tx, actor, el, entry, in); err != nil {
		return nil, err
	}
	// Corretta dopo l'invio: chi la segue lo sa subito, senza dover rileggere tutta la richiesta.
	if wasSent {
		_, members, groups, err := deciders(ctx, tx, el.ID)
		if err != nil {
			return nil, err
		}
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: members, Groups: groups},
			eventNotice{Event: "request_corrected"}); err != nil {
			return nil, err
		}
	}
	return s.Eng.Get(ctx, tx, actor, el.ID)
}

// editableEntry verifica che la richiesta sia di chi la modifica e ancora modificabile, e dà la voce di catalogo del suo tipo.
func (s *Service) editableEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*Entry, bool, error) {
	mine, err := portalsql.New(tx).IsRequester(ctx, portalsql.IsRequesterParams{ElementID: el.ID, MemberID: actor.MemberID})
	if err != nil {
		return nil, false, err
	}
	if !mine {
		return nil, false, engine.ErrNotFound
	}
	canEdit, wasSent, err := s.canEditFromPortal(ctx, tx, actor, el)
	if err != nil {
		return nil, false, err
	}
	if !canEdit {
		return nil, false, engine.InvalidCode("validation.portal.edit_not_draft", "state", "la richiesta si modifica dal portale solo finché non è presa in carico")
	}
	entry, err := s.entryForType(ctx, tx, actor, el.TypeKey)
	if err != nil {
		return nil, false, err
	}
	if entry == nil {
		return nil, false, engine.InvalidCode("validation.report.portal_type_gone", "type", "tipo di richiesta non più disponibile nel portale")
	}
	return entry, wasSent, nil
}

// writePortalEdit controlla i dati come all'invio e li scrive su richiesta, dati della domanda e sponsor, poi registra la modifica.
func (s *Service) writePortalEdit(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, entry *Entry, in PortalEditInput) error {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	if raw, _ := json.Marshal(in.Data); len(raw) > maxDraftBytes {
		return engine.InvalidCode("validation.report.portal_draft_too_big", "data", "richiesta troppo grande")
	}
	d := Draft{Entry: entry.Key, Type: entry.Type, Title: title, Data: in.Data}
	fields, err := s.checkEntryData(ctx, tx, entry, d)
	if err != nil {
		return err
	}
	// I campi del modulo svuotati (o nascosti dalla condizione) si tolgono anche dalla richiesta.
	pt := entry.portalType()
	for _, k := range pt.Fields {
		if _, ok := fields[k]; !ok {
			if v, had := el.Fields[k]; had && v != nil {
				fields[k] = nil
			}
		}
	}
	desc, _ := in.Data["description"].(string)
	version := in.Version
	if version == 0 {
		version = el.Version
	}
	if _, err := s.Eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: version, Title: &title, BodyText: &desc, Fields: fields}); err != nil {
		return err
	}
	if el.TypeKey == core.RequestType && len(pt.Standard) > 0 {
		if err := writePortalDemand(ctx, tx, el.ID, pt.Standard, in.Data); err != nil {
			return err
		}
	}
	if err := s.applySponsor(ctx, tx, actor, el, entry.Form.Sponsor, in.Data); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "portal.edit", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, entryAudit{Entry: entry.Key})
}

// writePortalDemand aggiorna i dati della domanda che il modulo chiede: quelli vuoti si svuotano.
func writePortalDemand(ctx context.Context, tx pgx.Tx, elementID string, keys []string, data map[string]any) error {
	str := func(k string) *string {
		if v, ok := data[k].(string); ok && strings.TrimSpace(v) != "" {
			v = strings.TrimSpace(v)
			return &v
		}
		return nil
	}
	day := func(k string) (*time.Time, error) {
		v := str(k)
		if v == nil {
			return nil, nil
		}
		t, err := time.Parse(time.DateOnly, *v)
		if err != nil {
			return nil, engine.InvalidCode("validation.date_invalid", k, "data non valida")
		}
		return &t, nil
	}
	unit := str("requesting_unit_id")
	if unit != nil && !status.UuidOK(*unit) {
		return engine.NotFound("requesting_unit_id", "", "unità richiedente inesistente")
	}
	driver := str("driver")
	drivers, err := demand.ListDrivers(ctx, tx)
	if err != nil {
		return err
	}
	if driver != nil && !drivers.Has(*driver) {
		return engine.InvalidValue("driver", "motivazione inesistente")
	}
	mandatory, _ := data["is_mandatory"].(bool)
	deadline, err := day("regulatory_deadline")
	if err != nil {
		return err
	}
	desired, err := day("desired_date")
	if err != nil {
		return err
	}
	if !mandatory {
		deadline = nil
	}
	has := func(k string) bool { return slices.Contains(keys, k) }
	err = portalsql.New(tx).UpdatePortalDemand(ctx, portalsql.UpdatePortalDemandParams{ElementID: elementID,
		SetUnit: has("requesting_unit_id"), Unit: unit, SetDriver: has("driver"), Driver: driver, SetMandatory: has("is_mandatory"), Mandatory: mandatory,
		SetDeadline: has("regulatory_deadline") || has("is_mandatory"), Deadline: deadline, SetDesired: has("desired_date"), Desired: desired})
	if err != nil && strings.Contains(err.Error(), "requesting_unit") {
		return engine.NotFound("requesting_unit_id", "", "unità richiedente inesistente")
	}
	return err
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if len(r) > 1 && r[1] >= 'A' && r[1] <= 'Z' { // sigle (DORA…)
		return s
	}
	return strings.ToLower(string(r[0])) + string(r[1:])
}

func (s *Service) standardValues(ctx context.Context, tx pgx.Tx, elementID string, keys []string, out *[]LabelValue) error {
	dv, err := portalsql.New(tx).DemandShownValues(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	unit, driver, mandatory, deadline, desired := dv.Name, dv.Driver, dv.IsMandatory, dv.RegulatoryDeadline, dv.DesiredDate
	drivers, err := demand.ListDrivers(ctx, tx)
	if err != nil {
		return err
	}
	for _, f := range StandardFields {
		if !slices.Contains(keys, f.Key) {
			continue
		}
		v := ""
		switch f.Key {
		case "requesting_unit_id":
			if unit != nil {
				v = *unit
			}
		case "driver":
			if driver != nil {
				v = drivers.Label(*driver)
			}
		case "is_mandatory":
			if mandatory {
				v = "Sì"
			}
		case "regulatory_deadline":
			if deadline != nil {
				v = status.It(*deadline)
			}
		case "desired_date":
			if desired != nil {
				v = status.It(*desired)
			}
		}
		if v != "" {
			*out = append(*out, LabelValue{Label: f.Label, Value: v})
		}
	}
	return nil
}

// fieldText rende leggibile il valore di un campo personalizzato.
func fieldText(f engine.FieldView) string {
	label := func(v any) string {
		s, _ := v.(string)
		for _, o := range f.Options {
			if o.ID == s || o.Name == s {
				return o.Name
			}
		}
		if l, ok := f.Labels[s]; ok {
			return l.Label
		}
		switch x := v.(type) {
		case bool:
			if x {
				return "Sì"
			}
			return "No"
		case float64:
			b, _ := json.Marshal(x)
			return string(b)
		case string:
			if t, err := time.Parse(time.DateOnly, x); err == nil {
				return status.It(t)
			}
			return x
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	if list, ok := f.Value.([]any); ok {
		parts := make([]string, 0, len(list))
		for _, v := range list {
			parts = append(parts, label(v))
		}
		return strings.Join(parts, ", ")
	}
	return label(f.Value)
}
