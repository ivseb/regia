package portal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/modules/report/status"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Configurazione del catalogo

// CatalogConfig è ciò che serve alla pagina di configurazione del catalogo: le voci e le scelte possibili
// (tipi, campi standard, ruoli, team, gruppi, priorità). Stored dice se il catalogo è già salvato.
type CatalogConfig struct {
	Entries    []Entry         `json:"entries"`
	Stored     bool            `json:"stored"`
	Types      []AvailableType `json:"types"`
	Standard   []NamedField    `json:"standard_fields"`
	Roles      []NamedField    `json:"roles"`
	Teams      []NamedField    `json:"teams"`
	Groups     []NamedField    `json:"groups"`
	Priorities []string        `json:"priorities"`
	// CanEdit: l'attore configura tutto il catalogo (nuove voci, ordine); le singole voci hanno il loro can_edit.
	CanEdit bool `json:"can_edit"`
}

// CatalogConfig dà il catalogo del portale per la configurazione. Serve un permesso di configurazione
// dell'area portale; le voci modificabili dall'attore portano CanEdit.
func (s *Service) CatalogConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*CatalogConfig, error) {
	scope, err := engine.RequireAnyConfigure(ctx, tx, actor, engine.AreaPortal)
	if err != nil {
		return nil, err
	}
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, err
	}
	_, stored, err := s.storedEntries(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].CanEdit = scope.Can(engine.AreaPortal, engine.KindPortalEntry, entries[i].Key)
	}
	whole := scope.Can(engine.AreaPortal, "", "")
	out := &CatalogConfig{CanEdit: whole, Entries: entries, Stored: stored, Types: []AvailableType{}, Standard: []NamedField{}, Priorities: []string{"low", "medium", "high"}}
	q := portalsql.New(tx)
	types, err := q.CatalogTypes(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		fields, err := s.typeFieldKeys(ctx, tx, t.Key)
		if err != nil {
			return nil, err
		}
		out.Types = append(out.Types, AvailableType{Key: t.Key, Name: t.Name, Fields: fields})
	}
	for _, f := range StandardFields {
		out.Standard = append(out.Standard, NamedField{Key: f.Key, Name: f.Label})
	}
	roles, err := q.CatalogRoles(ctx)
	if err != nil {
		return nil, err
	}
	out.Roles = namedFields(roles, func(r portalsql.CatalogRolesRow) NamedField { return NamedField(r) })
	teams, err := q.CatalogTeams(ctx)
	if err != nil {
		return nil, err
	}
	out.Teams = namedFields(teams, func(r portalsql.CatalogTeamsRow) NamedField { return NamedField(r) })
	groups, err := q.CatalogGroups(ctx)
	if err != nil {
		return nil, err
	}
	out.Groups = namedFields(groups, func(r portalsql.CatalogGroupsRow) NamedField { return NamedField(r) })
	return out, nil
}

// namedFields converte le righe di un elenco chiave-nome; un elenco vuoto resta [] e non null.
func namedFields[T any](rows []T, conv func(T) NamedField) []NamedField {
	out := make([]NamedField, len(rows))
	for i, r := range rows {
		out[i] = conv(r)
	}
	return out
}

// ensureStored salva il catalogo di sempre alla prima modifica, così le voci non spariscono.
func (s *Service) ensureStored(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	_, stored, err := s.storedEntries(ctx, tx)
	if err != nil || stored {
		return err
	}
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return err
	}
	q := portalsql.New(tx)
	for i, e := range entries {
		form, _ := json.Marshal(e.Form)
		// Il conflitto si ignora: con due prime modifiche insieme la seconda trova le voci già scritte.
		if err := q.EnsureEntry(ctx, portalsql.EnsureEntryParams{ID: db.NewID(), Key: e.Key, Label: e.Label, Description: e.Description, Icon: e.Icon,
			TypeKey: e.Type, Position: i, Form: form, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
	}
	return nil
}

// EntryInput è una nuova voce del catalogo del portale: Key la identifica e Type è il tipo di richiesta che
// crea.
type EntryInput struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Icon        string `json:"icon"`
	Type        string `json:"type"`
}

func slug(s string) string {
	repl := strings.NewReplacer("à", "a", "è", "e", "é", "e", "ì", "i", "ò", "o", "ù", "u")
	var b strings.Builder
	dash := true
	for _, r := range repl.Replace(strings.ToLower(s)) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		case !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" || !unicode.IsLetter(rune(out[0])) {
		out = "voce-" + out
	}
	out = strings.Trim(out, "-")
	if len(out) > 40 {
		out = strings.Trim(out[:40], "-")
	}
	return out
}

func cleanMeta(label, description, category, icon string) (string, string, string, string, error) {
	label, description, category, icon = strings.TrimSpace(label), strings.TrimSpace(description), strings.TrimSpace(category), strings.TrimSpace(icon)
	if label == "" || len(label) > 80 || len(description) > 400 || len(category) > 60 || len(icon) > 30 {
		return "", "", "", "", engine.InvalidCode("validation.portal.entry_text_limits", "label", "voce: nome da 1 a 80 caratteri, descrizione fino a 400, categoria fino a 60")
	}
	if icon == "" {
		icon = "doc"
	}
	return label, description, category, icon, nil
}

// CreateEntry aggiunge una voce al catalogo, con il modulo di sempre per il suo tipo.
func (s *Service) CreateEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, in EntryInput) (*Entry, error) {
	if err := requirePortal(ctx, tx, actor); err != nil {
		return nil, err
	}
	label, desc, cat, icon, err := cleanMeta(in.Label, in.Description, in.Category, in.Icon)
	if err != nil {
		return nil, err
	}
	q := portalsql.New(tx)
	if _, err := q.ActiveTypeName(ctx, in.Type); errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("type", "", "tipo «%s» inesistente", in.Type)
	} else if err != nil {
		return nil, err
	}
	if err := s.ensureStored(ctx, tx, actor); err != nil {
		return nil, err
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		key = slug(label)
	}
	base := key
	for n := 2; ; n++ {
		taken, err := q.EntryKeyTaken(ctx, key)
		if err != nil {
			return nil, err
		}
		if !taken {
			break
		}
		if in.Key != "" {
			return nil, engine.InvalidParams("validation.portal.entry_key_taken", "key", map[string]any{"key": key}, "la voce «%s» esiste già", key)
		}
		key = fmt.Sprintf("%s-%d", base, n)
	}
	fields, err := s.typeFieldKeys(ctx, tx, in.Type)
	if err != nil {
		return nil, err
	}
	pt := PortalType{Type: in.Type, Fields: []string{}, Standard: []string{}}
	for _, f := range fields {
		pt.Fields = append(pt.Fields, f.Key)
	}
	if in.Type == core.RequestType {
		for _, f := range StandardFields {
			pt.Standard = append(pt.Standard, f.Key)
		}
	}
	form, _ := json.Marshal(defaultForm(pt))
	if err := q.CreateEntry(ctx, portalsql.CreateEntryParams{ID: db.NewID(), Key: key, Label: label, Description: desc, Category: cat, Icon: icon,
		TypeKey: in.Type, Form: form, MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := q.EnablePortalForType(ctx, in.Type); err != nil {
		return nil, err
	}
	if err := s.auditEntry(ctx, tx, actor, "portal.entry.create", key); err != nil {
		return nil, err
	}
	return s.oneEntry(ctx, tx, key)
}

func (s *Service) auditEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, key string) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "portal_entry", ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, entryAudit{Entry: key})
}

func (s *Service) oneEntry(ctx context.Context, tx pgx.Tx, key string) (*Entry, error) {
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		if entries[i].Key == key {
			return &entries[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// EntryPatch: nome, descrizione, categoria, icona, attivazione e gruppo valgono subito; il modulo va in bozza.
type EntryPatch struct {
	Label       *string    `json:"label"`
	Description *string    `json:"description"`
	Category    *string    `json:"category"`
	Icon        *string    `json:"icon"`
	Active      *bool      `json:"active"`
	GroupID     *string    `json:"group_id"`
	Form        *EntryForm `json:"form"`
}

// UpdateEntry modifica una voce del catalogo: i campi presenti nel patch cambiano nome, descrizione,
// categoria, icona, stato o gruppo; un nuovo modulo (Form) va in bozza e resta invisibile al richiedente
// finché non si chiama PublishEntry. Controlla che l'attore possa gestire quella voce e scrive l'audit.
func (s *Service) UpdateEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, in EntryPatch) (*Entry, error) {
	if err := requirePortalEntry(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	if err := s.ensureStored(ctx, tx, actor); err != nil {
		return nil, err
	}
	cur, err := s.oneEntry(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	str := func(p *string, def string) string {
		if p != nil {
			return *p
		}
		return def
	}
	label, desc, cat, icon, err := cleanMeta(str(in.Label, cur.Label), str(in.Description, cur.Description), str(in.Category, cur.Category), str(in.Icon, cur.Icon))
	if err != nil {
		return nil, err
	}
	active := cur.Active
	if in.Active != nil {
		active = *in.Active
	}
	group := cur.GroupID
	if in.GroupID != nil {
		group = strings.TrimSpace(*in.GroupID)
		if group != "" {
			if !status.UuidOK(group) {
				return nil, engine.InvalidCode("validation.portal.group_unknown", "group_id", "il gruppo scelto non esiste")
			}
			ok, err := portalsql.New(tx).GroupExists(ctx, group)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.InvalidCode("validation.portal.group_unknown", "group_id", "il gruppo scelto non esiste")
			}
		}
	}
	var draft []byte
	if in.Form != nil {
		f, err := s.cleanForm(ctx, tx, cur.Type, *in.Form)
		if err != nil {
			return nil, err
		}
		draft, _ = json.Marshal(f)
	}
	if err := portalsql.New(tx).UpdateEntry(ctx, portalsql.UpdateEntryParams{Key: key, Label: label, Description: desc, Category: cat, Icon: icon, Active: active,
		GroupID: group, Draft: draft, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := s.auditEntry(ctx, tx, actor, "portal.entry.update", key); err != nil {
		return nil, err
	}
	return s.oneEntry(ctx, tx, key)
}

// PublishEntry rende pubblico il modulo in bozza.
func (s *Service) PublishEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Entry, error) {
	if err := requirePortalEntry(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	q := portalsql.New(tx)
	n, err := q.PublishEntry(ctx, portalsql.PublishEntryParams{Key: key, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		if _, err := s.oneEntry(ctx, tx, key); err != nil {
			return nil, err
		}
		return nil, engine.InvalidCode("validation.portal.nothing_to_publish", "form", "non ci sono modifiche da pubblicare")
	}
	if err := q.EnablePortalForEntryType(ctx, key); err != nil {
		return nil, err
	}
	if err := s.auditEntry(ctx, tx, actor, "portal.entry.publish", key); err != nil {
		return nil, err
	}
	return s.oneEntry(ctx, tx, key)
}

// DiscardEntryDraft scarta le modifiche non pubblicate.
func (s *Service) DiscardEntryDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Entry, error) {
	if err := requirePortalEntry(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	if err := portalsql.New(tx).DiscardEntryDraft(ctx, key); err != nil {
		return nil, err
	}
	if err := s.auditEntry(ctx, tx, actor, "portal.entry.discard", key); err != nil {
		return nil, err
	}
	return s.oneEntry(ctx, tx, key)
}

// ReorderEntries: l'ordine delle carte nel catalogo.
func (s *Service) ReorderEntries(ctx context.Context, tx pgx.Tx, actor engine.Actor, keys []string) error {
	if err := requirePortal(ctx, tx, actor); err != nil {
		return err
	}
	if err := s.ensureStored(ctx, tx, actor); err != nil {
		return err
	}
	if err := portalsql.New(tx).ReorderEntries(ctx, keys); err != nil {
		return err
	}
	return s.auditEntry(ctx, tx, actor, "portal.entry.reorder", "")
}

// EntryPreview: la voce come la vedrebbe il richiedente con il modulo in modifica, e le unità per il campo «unità».
type EntryPreview struct {
	Entry  EntryView    `json:"entry"`
	Units  []NamedField `json:"units"`
	MyUnit string       `json:"my_unit"`
}

// PreviewEntry mostra la voce come la vedrebbe il richiedente con il modulo in modifica (form), senza salvarlo
// né pubblicarlo. Controlla che l'attore possa gestire la voce.
func (s *Service) PreviewEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, form EntryForm) (*EntryPreview, error) {
	if err := requirePortalEntry(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	cur, err := s.oneEntry(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	f, err := s.cleanForm(ctx, tx, cur.Type, form)
	if err != nil {
		return nil, err
	}
	v, err := s.entryView(ctx, tx, *cur, f)
	if err != nil {
		return nil, err
	}
	units, mine, err := s.unitsFor(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	return &EntryPreview{Entry: *v, Units: units, MyUnit: mine}, nil
}
