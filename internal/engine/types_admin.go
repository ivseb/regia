package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Tipi di elemento configurabili per tenant: nome, plurale, descrizione, icona, colore, portale,
// nomi per lingua, tipi nuovi da un modello e archiviazione. Serve tenant.admin. Rinominare
// cambia solo i testi: chiave, dati, processi e campi restano com'erano.

var typeKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
var typeIconRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
var langRe = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)

// CreatableModules sono i moduli per cui si può creare un tipo da interfaccia: gli altri
// richiedono una tabella di estensione di dominio.
var CreatableModules = []string{"work", "knowledge", "strategy", "core"}

func requireTypesAdmin(a Actor) error {
	if a.Has("tenant.admin") {
		return nil
	}
	return ErrForbidden
}

// TypeLabel è il nome di un tipo in una lingua.
type TypeLabel struct {
	Name   string `json:"name"`
	Plural string `json:"plural"`
}

// TypeConfig è un tipo come lo vede la pagina di configurazione.
type TypeConfig struct {
	Key           string               `json:"key"`
	Name          string               `json:"name"`
	PluralName    string               `json:"plural_name"`
	Description   string               `json:"description"`
	Module        string               `json:"module"`
	Icon          string               `json:"icon"`
	Color         string               `json:"color"`
	IsSystem      bool                 `json:"is_system"`
	PortalEnabled bool                 `json:"portal_enabled"`
	Labels        map[string]TypeLabel `json:"labels"`
	Archived      bool                 `json:"archived"`
	ArchivedAt    *time.Time           `json:"archived_at"`
	Elements      int                  `json:"elements"`
	Fields        int                  `json:"fields"`
	ProcessKey    string               `json:"process_key"`
	ProcessName   string               `json:"process_name"`
	UpdatedAt     time.Time            `json:"updated_at"`
}

// typeConfigOf traduce una riga di tipo: i nomi per lingua sono un JSON salvato nella colonna labels.
func typeConfigOf(r fieldsql.TypeConfigByKeyRow) *TypeConfig {
	c := &TypeConfig{Key: r.Key, Name: r.Name, PluralName: r.PluralName, Description: r.Description, Module: r.Module,
		Icon: r.Icon, Color: r.Color, IsSystem: r.IsSystem, PortalEnabled: r.PortalEnabled, ArchivedAt: r.ArchivedAt,
		Archived: r.ArchivedAt != nil, Elements: int(r.Elements), Fields: int(r.Fields), ProcessKey: r.ProcessKey,
		ProcessName: r.ProcessName, UpdatedAt: r.UpdatedAt, Labels: map[string]TypeLabel{}}
	if len(r.Labels) > 0 {
		_ = json.Unmarshal(r.Labels, &c.Labels)
	}
	return c
}

// ListTypeConfigs elenca i tipi del tenant (anche archiviati) con i contatori.
func (s *Service) ListTypeConfigs(ctx context.Context, tx pgx.Tx, actor Actor) ([]TypeConfig, error) {
	if err := requireTypesAdmin(actor); err != nil {
		return nil, err
	}
	rows, err := fieldsql.New(tx).ListTypeConfigs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TypeConfig, len(rows))
	for i, r := range rows {
		out[i] = *typeConfigOf(fieldsql.TypeConfigByKeyRow(r))
	}
	return out, nil
}

// GetTypeConfig restituisce un tipo per chiave.
func (s *Service) GetTypeConfig(ctx context.Context, tx pgx.Tx, actor Actor, key string) (*TypeConfig, error) {
	if err := requireTypesAdmin(actor); err != nil {
		return nil, err
	}
	return getTypeConfig(ctx, tx, key)
}

func getTypeConfig(ctx context.Context, tx pgx.Tx, key string) (*TypeConfig, error) {
	row, err := fieldsql.New(tx).TypeConfigByKey(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound("tipo", "type", "tipo di elemento inesistente")
	}
	if err != nil {
		return nil, err
	}
	return typeConfigOf(row), nil
}

// TypeName è la forma leggera per i menu: la leggono tutti i membri.
type TypeName struct {
	Key           string               `json:"key"`
	Name          string               `json:"name"`
	PluralName    string               `json:"plural_name"`
	Module        string               `json:"module"`
	Icon          string               `json:"icon"`
	Color         string               `json:"color"`
	PortalEnabled bool                 `json:"portal_enabled"`
	IsSystem      bool                 `json:"is_system"`
	Archived      bool                 `json:"archived"`
	Labels        map[string]TypeLabel `json:"labels"`
}

// TypeNames elenca nomi, plurali, icone e colori dei tipi (senza permessi di amministrazione).
// Con lang valorizzato (es. "en") il nome è quello della lingua, se c'è; altrimenti resta name.
func TypeNames(ctx context.Context, tx pgx.Tx, lang string) ([]TypeName, error) {
	rows, err := fieldsql.New(tx).ListTypeNames(ctx)
	if err != nil {
		return nil, err
	}
	out := []TypeName{}
	for _, r := range rows {
		n := TypeName{Key: r.Key, Name: r.Name, PluralName: r.PluralName, Module: r.Module, Icon: r.Icon, Color: r.Color,
			PortalEnabled: r.PortalEnabled, IsSystem: r.IsSystem, Archived: r.Archived, Labels: map[string]TypeLabel{}}
		_ = json.Unmarshal(r.Labels, &n.Labels)
		if l, ok := n.Labels[lang]; ok && lang != "" {
			if l.Name != "" {
				n.Name = l.Name
			}
			if l.Plural != "" {
				n.PluralName = l.Plural
			}
		}
		if n.PluralName == "" {
			n.PluralName = n.Name
		}
		out = append(out, n)
	}
	return out, nil
}

// TypeUpdate: solo i campi valorizzati cambiano.
type TypeUpdate struct {
	Name          *string               `json:"name"`
	PluralName    *string               `json:"plural_name"`
	Description   *string               `json:"description"`
	Icon          *string               `json:"icon"`
	Color         *string               `json:"color"`
	PortalEnabled *bool                 `json:"portal_enabled"`
	Labels        *map[string]TypeLabel `json:"labels"`
	Archived      *bool                 `json:"archived"`
}

func AuditType(ctx context.Context, tx pgx.Tx, actor Actor, action, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "element_type", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// UpdateType modifica i testi e l'aspetto di un tipo. Chiave e modulo non cambiano mai; un tipo
// di sistema si archivia solo se non ha elementi.
func (s *Service) UpdateType(ctx context.Context, tx pgx.Tx, actor Actor, key string, in TypeUpdate) (*TypeConfig, error) {
	if err := requireTypesAdmin(actor); err != nil {
		return nil, err
	}
	q := fieldsql.New(tx)
	row, err := q.LockElementType(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	changed, err := applyTypeTexts(ctx, q, row.ID, in)
	if err != nil {
		return nil, err
	}
	if in.Labels != nil {
		if err := applyTypeLabels(ctx, q, row.ID, *in.Labels); err != nil {
			return nil, err
		}
		changed = append(changed, "labels")
	}
	if in.Archived != nil {
		if err := applyTypeArchive(ctx, q, row.ID, row.IsSystem, *in.Archived); err != nil {
			return nil, err
		}
		changed = append(changed, "archived")
	}
	if len(changed) > 0 {
		if err := AuditType(ctx, tx, actor, "type.update", row.ID, typeUpdateAudit{Type: key, Changed: changed}); err != nil {
			return nil, err
		}
	}
	return getTypeConfig(ctx, tx, key)
}

// applyTypeTexts scrive nome, plurale, descrizione, icona, colore e portale dei soli valori presenti
// e dice quali campi sono cambiati.
func applyTypeTexts(ctx context.Context, q *fieldsql.Queries, id string, in TypeUpdate) ([]string, error) {
	changed := []string{}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len([]rune(n)) > 80 {
			return nil, TooLong("name", 80, "il nome è obbligatorio (massimo 80 caratteri)")
		}
		if err := q.SetTypeName(ctx, fieldsql.SetTypeNameParams{ID: id, Name: n}); err != nil {
			return nil, err
		}
		changed = append(changed, "name")
	}
	if in.PluralName != nil {
		p := strings.TrimSpace(*in.PluralName)
		if len([]rune(p)) > 80 {
			return nil, TooLong("plural_name", 80, "massimo 80 caratteri")
		}
		if err := q.SetTypePluralName(ctx, fieldsql.SetTypePluralNameParams{ID: id, PluralName: sqlval.OptionalString(p)}); err != nil {
			return nil, err
		}
		changed = append(changed, "plural_name")
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if len([]rune(d)) > 500 {
			return nil, TooLong("description", 500, "massimo 500 caratteri")
		}
		if err := q.SetTypeDescription(ctx, fieldsql.SetTypeDescriptionParams{ID: id, Description: d}); err != nil {
			return nil, err
		}
		changed = append(changed, "description")
	}
	more, err := applyTypeLook(ctx, q, id, in)
	return append(changed, more...), err
}

// applyTypeLook scrive icona, colore e portale.
func applyTypeLook(ctx context.Context, q *fieldsql.Queries, id string, in TypeUpdate) ([]string, error) {
	changed := []string{}
	if in.Icon != nil {
		if *in.Icon != "" && !typeIconRe.MatchString(*in.Icon) {
			return nil, InvalidValue("icon", "icona non valida")
		}
		if err := q.SetTypeIcon(ctx, fieldsql.SetTypeIconParams{ID: id, Icon: sqlval.OptionalString(*in.Icon)}); err != nil {
			return nil, err
		}
		changed = append(changed, "icon")
	}
	if in.Color != nil {
		if !ValidColor(*in.Color) {
			return nil, InvalidValue("color", "colore non ammesso: scegli uno della palette")
		}
		if err := q.SetTypeColor(ctx, fieldsql.SetTypeColorParams{ID: id, Color: sqlval.OptionalString(*in.Color)}); err != nil {
			return nil, err
		}
		changed = append(changed, "color")
	}
	if in.PortalEnabled != nil {
		if err := q.SetTypePortalEnabled(ctx, fieldsql.SetTypePortalEnabledParams{ID: id, PortalEnabled: *in.PortalEnabled}); err != nil {
			return nil, err
		}
		changed = append(changed, "portal_enabled")
	}
	return changed, nil
}

func applyTypeLabels(ctx context.Context, q *fieldsql.Queries, id string, labels map[string]TypeLabel) error {
	clean := map[string]TypeLabel{}
	for lang, l := range labels {
		if !langRe.MatchString(lang) {
			return InvalidValue("labels", "lingua %q non valida (per esempio «en»)", lang)
		}
		l.Name, l.Plural = strings.TrimSpace(l.Name), strings.TrimSpace(l.Plural)
		if len([]rune(l.Name)) > 80 || len([]rune(l.Plural)) > 80 {
			return TooLong("labels", 80, "massimo 80 caratteri")
		}
		if l.Name != "" || l.Plural != "" {
			clean[lang] = l
		}
	}
	raw, _ := json.Marshal(clean)
	return q.SetTypeLabels(ctx, fieldsql.SetTypeLabelsParams{ID: id, Labels: raw})
}

// applyTypeArchive archivia il tipo o lo ripristina. Un tipo di sistema si archivia solo se non ha
// elementi; uno creato dall'azienda sempre. Si può sempre ripristinare.
func applyTypeArchive(ctx context.Context, q *fieldsql.Queries, id string, system, archive bool) error {
	if !archive {
		return q.RestoreType(ctx, id)
	}
	n, err := q.CountTypeElements(ctx, id)
	if err != nil {
		return err
	}
	if system && n > 0 {
		return InvalidParams("validation.type.archive_in_use", "archived", map[string]any{"count": n},
			"il tipo ha %d elementi: non si archivia finché ce ne sono", n)
	}
	return q.ArchiveType(ctx, id)
}

// typeUpdateAudit è ciò che il registro conserva di una modifica a un tipo.
type typeUpdateAudit struct {
	Type    string   `json:"type"`
	Changed []string `json:"changed"`
}

// TypeCreate è un tipo nuovo. From: chiave del tipo da cui copiare fasi, campi e spazi.
type TypeCreate struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	PluralName  string `json:"plural_name"`
	Description string `json:"description"`
	Module      string `json:"module"`
	Icon        string `json:"icon"`
	Color       string `json:"color"`
	From        string `json:"from"`
}

// resolveNewType controlla i dati del tipo da creare e legge il tipo di partenza, se indicato;
// completa il modulo di in (quello del tipo di partenza oppure work).
func resolveNewType(ctx context.Context, tx pgx.Tx, in *TypeCreate) (*TypeInfo, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 80 {
		return nil, TooLong("name", 80, "il nome è obbligatorio (massimo 80 caratteri)")
	}
	if !typeKeyRe.MatchString(in.Key) {
		return nil, InvalidValue("key", "chiave non valida (minuscole, cifre e _, inizia con una lettera)")
	}
	if in.Icon != "" && !typeIconRe.MatchString(in.Icon) {
		return nil, InvalidValue("icon", "icona non valida")
	}
	if !ValidColor(in.Color) {
		return nil, InvalidValue("color", "colore non ammesso: scegli uno della palette")
	}
	var src *TypeInfo
	var srcModule string
	if in.From != "" {
		var err error
		if src, err = LoadType(ctx, tx, in.From); err != nil {
			return nil, NotFound("from", "", "il tipo di partenza %q non esiste", in.From)
		}
		srcModule = src.Module
	}
	if in.Module == "" {
		in.Module = srcModule
	}
	if in.Module == "" {
		in.Module = "work"
	}
	if !slices.Contains(CreatableModules, in.Module) {
		return nil, Invalid("module", "da qui si creano tipi dei moduli work, knowledge, strategy e core: gli altri richiedono una tabella propria")
	}
	return src, nil
}

// allowWorkType ammette il tipo del lavoro negli spazi dei team e lo porta sulle board già pubblicate
// con un elenco esplicito di tipi (quelle senza elenco usano i tipi correnti).
func allowWorkType(ctx context.Context, q *fieldsql.Queries, id, key string) error {
	if err := q.AllowTypeInTeamSpaces(ctx, id); err != nil {
		return err
	}
	if err := q.AddTypeToBoardViews(ctx, key); err != nil {
		return err
	}
	return q.AddTypeToBoardDrafts(ctx, key)
}

// copyTypeFrom copia campi, spazi e fasi dal tipo di partenza.
func (s *Service) copyTypeFrom(ctx context.Context, tx pgx.Tx, actor Actor, q *fieldsql.Queries, id string, in TypeCreate, src *TypeInfo) error {
	if err := q.CopyTypeFields(ctx, fieldsql.CopyTypeFieldsParams{TypeID: id, SourceID: src.ID}); err != nil {
		return err
	}
	if err := q.CopyTypeSpaces(ctx, fieldsql.CopyTypeSpacesParams{TypeID: id, SourceID: src.ID}); err != nil {
		return err
	}
	return s.copyPhases(ctx, tx, actor, in.Key, in.Name, src)
}

// CreateType crea un tipo non di sistema. Con From copia dal modello le fasi (come processo
// semplice, passaggi liberi tra le fasi), i campi associati e gli spazi in cui si può creare.
func (s *Service) CreateType(ctx context.Context, tx pgx.Tx, actor Actor, in TypeCreate) (*TypeConfig, error) {
	if err := requireTypesAdmin(actor); err != nil {
		return nil, err
	}
	src, err := resolveNewType(ctx, tx, &in)
	if err != nil {
		return nil, err
	}
	q := fieldsql.New(tx)
	exists, err := q.ElementTypeKeyExists(ctx, in.Key)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, Duplicate("key", "esiste già un tipo con chiave %q", in.Key)
	}
	id := db.NewID()
	if err := q.InsertElementType(ctx, fieldsql.InsertElementTypeParams{ID: id, Key: in.Key, Name: in.Name,
		PluralName: sqlval.OptionalString(strings.TrimSpace(in.PluralName)), Description: strings.TrimSpace(in.Description),
		Module: in.Module, Icon: sqlval.OptionalString(in.Icon), Color: sqlval.OptionalString(in.Color)}); err != nil {
		return nil, err
	}
	copied := typeCreateAudit{Type: in.Key, Module: in.Module}
	if in.Module == "work" {
		if err := allowWorkType(ctx, q, id, in.Key); err != nil {
			return nil, err
		}
	}
	if src != nil {
		copied.From = src.Key
		if err := s.copyTypeFrom(ctx, tx, actor, q, id, in, src); err != nil {
			return nil, err
		}
	}
	if err := AuditType(ctx, tx, actor, "type.create", id, copied); err != nil {
		return nil, err
	}
	return getTypeConfig(ctx, tx, in.Key)
}

// typeCreateAudit è ciò che il registro conserva della creazione di un tipo (From solo se copiato da un modello).
type typeCreateAudit struct {
	Type   string `json:"type"`
	Module string `json:"module"`
	From   string `json:"from,omitempty"`
}

// copyPhases crea e pubblica per il tipo nuovo un processo semplice con le fasi del modello:
// si parte dalla prima e da ogni fase si può passare a qualunque altra. L'azienda lo rifinisce
// poi nell'editor dei processi.
func (s *Service) copyPhases(ctx context.Context, tx pgx.Tx, actor Actor, key, name string, src *TypeInfo) error {
	if len(src.States) == 0 {
		return nil
	}
	w := &Workflow{Transitions: []Transition{}}
	for _, st := range src.States {
		w.Phases = append(w.Phases, Phase{Name: st.Name, Category: st.Category, Color: st.Color, OffPath: st.OffPath, Labels: st.Labels})
	}
	w.Initial = w.Phases[0].Name
	for _, p := range w.Phases {
		w.Transitions = append(w.Transitions, Transition{From: []string{"*"}, To: p.Name, Label: "Passa a " + p.Name})
	}
	pkey := key + "_processo"
	for i := 2; i < 20; i++ {
		taken, err := fieldsql.New(tx).ProcessKeyTaken(ctx, pkey)
		if err != nil {
			return err
		}
		if !taken {
			break
		}
		pkey = fmt.Sprintf("%s_processo_%d", key, i)
	}
	// Il processo è un effetto della creazione del tipo: si scrive con i permessi del motore,
	// l'autore resta la persona che ha chiesto la creazione (che è amministratore del tenant).
	eng := actor
	eng.Permissions = append(slices.Clone(actor.Permissions), PermProcessAdmin)
	pname := "Processo di " + name
	if _, err := s.CreateProcess(ctx, tx, eng, ProcessInput{Key: pkey, Name: &pname, TypeKey: key}, w); err != nil {
		return err
	}
	if _, _, err := s.Publish(ctx, tx, eng, pkey, "Creato con il tipo"); err != nil {
		return err
	}
	return nil
}
