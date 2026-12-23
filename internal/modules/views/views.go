package views

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/views/internal/viewssql"
)

const (
	// ScopePrivate: la vista è personale, la vede solo chi l'ha creata.
	ScopePrivate = "private"
	// ScopeGroup: la vista è condivisa con un gruppo; chi la crea deve farne parte, salvo chi amministra.
	ScopeGroup = "group"
	// ScopeTenant: la vista è condivisa con tutta l'organizzazione; la può condividere così solo chi
	// amministra.
	ScopeTenant = "tenant"

	// KindReport: la vista è un grafico; Settings ne tiene fonte, misura, raggruppamento e forma.
	KindReport = "report"

	maxSettings = 16 << 10
	maxQuery    = 4000
)

var pageRE = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)

// Viewer è chi guarda: serve a decidere cosa vede e cosa può cambiare.
type Viewer struct {
	MemberID string
	// Admin: amministratore del tenant (può condividere con tutti e cambiare ogni vista condivisa).
	Admin bool
}

// View è una vista salvata di una lista: la query, il modo di mostrarla (Kind e Settings) e la condivisione.
// CanEdit dice se chi legge può cambiarla; Favorite, DefaultMe e DefaultTenant la collocano tra i preferiti e
// le predefinite della pagina.
type View struct {
	ID        string          `json:"id"`
	Page      string          `json:"page"`
	Name      string          `json:"name"`
	Kind      string          `json:"kind"`
	Query     string          `json:"query"`
	Settings  json.RawMessage `json:"settings"`
	Scope     string          `json:"scope"`
	GroupID   *string         `json:"group_id"`
	GroupName *string         `json:"group_name"`
	OwnerID   *string         `json:"owner_id"`
	OwnerName *string         `json:"owner_name"`
	Mine      bool            `json:"mine"`
	CanEdit   bool            `json:"can_edit"`
	Favorite  bool            `json:"favorite"`
	// DefaultMe e DefaultTenant: la vista è la predefinita della pagina per me o per il tenant.
	DefaultMe     bool      `json:"default_me"`
	DefaultTenant bool      `json:"default_tenant"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Input è una nuova vista da creare. Scope vuoto vale ScopePrivate, Kind vuoto vale «table»; GroupID serve
// solo con ScopeGroup.
type Input struct {
	Page     string          `json:"page"`
	Name     string          `json:"name"`
	Kind     string          `json:"kind"`
	Query    string          `json:"query"`
	Settings json.RawMessage `json:"settings"`
	Scope    string          `json:"scope"`
	GroupID  *string         `json:"group_id"`
}

// Patch: i campi assenti restano come sono.
type Patch struct {
	Name     *string         `json:"name"`
	Kind     *string         `json:"kind"`
	Query    *string         `json:"query"`
	Settings json.RawMessage `json:"settings"`
	Scope    *string         `json:"scope"`
	GroupID  *string         `json:"group_id"`
}

// Le viste visibili a chi guarda (con i suoi preferiti e le predefinite): negli elenchi le viste private
// degli altri non si vedono mai; aprendo una vista per id chi amministra vede anche quella di un gruppo di
// cui non fa parte, e la cambia d'ufficio.
func viewOf(r viewssql.GetViewRow, who Viewer) View {
	v := View{ID: r.ID, Page: r.Page, Name: r.Name, Kind: r.Kind, Query: r.Query, Settings: r.Settings, Scope: r.Scope,
		GroupID: r.GroupID, GroupName: r.GroupName, OwnerID: r.OwnerID, OwnerName: r.OwnerName, Mine: r.Mine, Favorite: r.Favorite,
		DefaultMe: r.DefaultMe, DefaultTenant: r.DefaultTenant, UpdatedAt: r.UpdatedAt}
	// Le viste private degli altri non si vedono mai; un amministratore cambia quelle condivise.
	v.CanEdit = v.Mine || (who.Admin && v.Scope != ScopePrivate)
	return v
}

// List: le viste di una pagina (vuota = tutte) visibili a chi guarda.
func List(ctx context.Context, tx pgx.Tx, who Viewer, page string) ([]View, error) {
	rows, err := viewssql.New(tx).ListViews(ctx, viewssql.ListViewsParams{MemberID: who.MemberID, Page: page})
	if err != nil {
		return nil, err
	}
	out := make([]View, len(rows))
	for i, r := range rows {
		out[i] = viewOf(viewssql.GetViewRow(r), who)
	}
	return out, nil
}

// Get una vista visibile a chi guarda.
func Get(ctx context.Context, tx pgx.Tx, who Viewer, id string) (*View, error) {
	rows, err := viewssql.New(tx).GetView(ctx, viewssql.GetViewParams{MemberID: who.MemberID, ID: id, Admin: who.Admin})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, engine.ErrNotFound
	}
	v := viewOf(rows[0], who)
	return &v, nil
}

// validate controlla i campi comuni; restituisce le impostazioni normalizzate (oggetto JSON).
func validate(name, kind, query string, settings json.RawMessage) (json.RawMessage, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return nil, engine.TooLong("name", 80, "il nome è obbligatorio (al massimo 80 caratteri)")
	}
	switch kind {
	case "list", "table", "board", KindReport:
	default:
		return nil, engine.InvalidValue("kind", "modalità non ammessa: lista, tabella, board o grafico")
	}
	if len(query) > maxQuery || !utf8.ValidString(query) {
		return nil, engine.InvalidValue("query", "query troppo lunga o non valida")
	}
	if len(settings) == 0 || string(settings) == "null" {
		return json.RawMessage(`{}`), nil
	}
	if len(settings) > maxSettings {
		return nil, engine.InvalidCode("validation.views.settings_too_big", "settings", "impostazioni troppo grandi")
	}
	// Le impostazioni sono contenuto libero della lista: qui si controlla soltanto che siano un oggetto.
	var obj map[string]any
	if err := json.Unmarshal(settings, &obj); err != nil || obj == nil {
		return nil, engine.InvalidCode("validation.views.settings_not_object", "settings", "le impostazioni devono essere un oggetto JSON")
	}
	return settings, nil
}

// checkScope verifica la condivisione richiesta: con tutto il tenant solo un
// amministratore; con un gruppo solo uno dei suoi membri (o un amministratore).
func checkScope(ctx context.Context, tx pgx.Tx, who Viewer, scope string, groupID *string) error {
	switch scope {
	case ScopePrivate, ScopeTenant:
		if groupID != nil {
			return engine.InvalidCode("validation.views.group_only_with_group", "group_id", "il gruppo si indica solo condividendo con un gruppo")
		}
		if scope == ScopeTenant && !who.Admin {
			return engine.InvalidCode("validation.views.share_all_admin", "scope", "solo un amministratore può condividere una vista con tutta l'organizzazione")
		}
	case ScopeGroup:
		if groupID == nil || *groupID == "" {
			return engine.Required("group_id", "scegli il gruppo con cui condividere")
		}
		ok, err := viewssql.New(tx).GroupShareAllowed(ctx, viewssql.GroupShareAllowedParams{GroupID: *groupID, MemberID: who.MemberID, Admin: who.Admin})
		if err != nil {
			return engine.InvalidValue("group_id", "gruppo non valido")
		}
		if !ok {
			return engine.InvalidCode("validation.views.group_not_member", "group_id", "puoi condividere solo con un gruppo di cui fai parte")
		}
	default:
		return engine.InvalidValue("scope", "condivisione non ammessa: personale, gruppo o tutti")
	}
	return nil
}

// Create salva una nuova vista della pagina indicata (minuscole, cifre, trattino e underscore, fino a 40
// caratteri). Controlla nome, tipo, query e impostazioni, che la condivisione richiesta sia permessa a chi
// crea e che non abbia già 200 viste. Restituisce la vista riletta.
func Create(ctx context.Context, tx pgx.Tx, who Viewer, in Input) (*View, error) {
	if !pageRE.MatchString(in.Page) {
		return nil, engine.InvalidValue("page", "pagina non valida")
	}
	if in.Scope == "" {
		in.Scope = ScopePrivate
	}
	if in.Kind == "" {
		in.Kind = "table"
	}
	settings, err := validate(in.Name, in.Kind, in.Query, in.Settings)
	if err != nil {
		return nil, err
	}
	if err := checkScope(ctx, tx, who, in.Scope, in.GroupID); err != nil {
		return nil, err
	}
	n, err := viewssql.New(tx).CountOwnedViews(ctx, who.MemberID)
	if err != nil {
		return nil, err
	}
	if n >= 200 {
		return nil, engine.InvalidCode("validation.views.views_limit", "name", "hai già 200 viste: eliminane qualcuna")
	}
	id, err := viewssql.New(tx).InsertView(ctx, viewssql.InsertViewParams{Name: strings.TrimSpace(in.Name), Kind: in.Kind, Query: in.Query,
		Settings: settings, MemberID: who.MemberID, Shared: in.Scope != ScopePrivate, Scope: in.Scope, GroupID: in.GroupID, Page: in.Page})
	if err != nil {
		return nil, err
	}
	return Get(ctx, tx, who, id)
}

// editable carica una vista che chi guarda può cambiare.
func editable(ctx context.Context, tx pgx.Tx, who Viewer, id string) (*View, error) {
	v, err := Get(ctx, tx, who, id)
	if err != nil {
		return nil, err
	}
	if !v.CanEdit {
		return nil, engine.ErrForbidden
	}
	return v, nil
}

// Update modifica una vista che chi agisce può cambiare (la propria, o una condivisa se amministra); i campi
// assenti nel patch restano com'erano. La condivisione si ricontrolla solo se cambia. Una vista tornata
// personale perde le predefinite e i preferiti degli altri.
func Update(ctx context.Context, tx pgx.Tx, who Viewer, id string, p Patch) (*View, error) {
	v, err := editable(ctx, tx, who, id)
	if err != nil {
		return nil, err
	}
	name, kind, query, settings, scope, group := v.Name, v.Kind, v.Query, v.Settings, v.Scope, v.GroupID
	if p.Name != nil {
		name = *p.Name
	}
	if p.Kind != nil {
		kind = *p.Kind
	}
	if p.Query != nil {
		query = *p.Query
	}
	if len(p.Settings) > 0 {
		settings = p.Settings
	}
	changedScope := false
	if p.Scope != nil {
		scope, group = *p.Scope, p.GroupID
		if scope != ScopeGroup {
			group = nil
		}
		changedScope = scope != v.Scope || (group == nil) != (v.GroupID == nil) || (group != nil && *group != *v.GroupID)
	}
	if settings, err = validate(name, kind, query, settings); err != nil {
		return nil, err
	}
	// La condivisione si ricontrolla solo se cambia: un amministratore che rinomina una vista
	// di gruppo non deve esserne membro.
	if changedScope {
		if err := checkScope(ctx, tx, who, scope, group); err != nil {
			return nil, err
		}
	}
	q := viewssql.New(tx)
	if err := q.UpdateView(ctx, viewssql.UpdateViewParams{ID: id, Name: strings.TrimSpace(name), Kind: kind, Query: query, Settings: settings,
		Scope: scope, GroupID: group}); err != nil {
		return nil, err
	}
	// Una vista tornata personale non resta predefinita né preferita di altri.
	if scope == ScopePrivate {
		if err := q.DeleteOthersDefaults(ctx, viewssql.DeleteOthersDefaultsParams{ViewID: id, OwnerID: v.OwnerID}); err != nil {
			return nil, err
		}
		if err := q.DeleteOthersFavorites(ctx, viewssql.DeleteOthersFavoritesParams{ViewID: id, OwnerID: v.OwnerID}); err != nil {
			return nil, err
		}
	}
	return Get(ctx, tx, who, id)
}

// Delete elimina una vista che chi agisce può cambiare; ErrForbidden se la vede ma non può modificarla.
func Delete(ctx context.Context, tx pgx.Tx, who Viewer, id string) error {
	if _, err := editable(ctx, tx, who, id); err != nil {
		return err
	}
	return viewssql.New(tx).DeleteView(ctx, id)
}

// Duplicate crea una copia personale di una vista visibile.
func Duplicate(ctx context.Context, tx pgx.Tx, who Viewer, id, name string) (*View, error) {
	v, err := Get(ctx, tx, who, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		name = v.Name + " (copia)"
	}
	return Create(ctx, tx, who, Input{Page: v.Page, Name: name, Kind: v.Kind, Query: v.Query, Settings: v.Settings, Scope: ScopePrivate})
}

// SetFavorite mette o toglie la vista dai preferiti di chi agisce, che deve poterla vedere.
func SetFavorite(ctx context.Context, tx pgx.Tx, who Viewer, id string, on bool) error {
	if _, err := Get(ctx, tx, who, id); err != nil {
		return err
	}
	q := viewssql.New(tx)
	if !on {
		return q.DeleteFavorite(ctx, viewssql.DeleteFavoriteParams{ViewID: id, MemberID: who.MemberID})
	}
	return q.AddFavorite(ctx, viewssql.AddFavoriteParams{ViewID: id, MemberID: who.MemberID})
}

// SetDefault imposta (o toglie, con viewID vuoto) la vista predefinita di una pagina, per chi
// guarda o per tutto il tenant (solo amministratore; la vista dev'essere condivisa con tutti).
func SetDefault(ctx context.Context, tx pgx.Tx, who Viewer, page, viewID string, forTenant bool) error {
	if !pageRE.MatchString(page) {
		return engine.InvalidValue("page", "pagina non valida")
	}
	owner := &who.MemberID
	if forTenant {
		if !who.Admin {
			return engine.InvalidCode("validation.views.default_admin_only", "for", "solo un amministratore sceglie la vista predefinita dell'organizzazione")
		}
		owner = nil
	}
	q := viewssql.New(tx)
	if err := q.DeleteDefault(ctx, viewssql.DeleteDefaultParams{Page: page, MemberID: owner}); err != nil {
		return err
	}
	if viewID == "" {
		return nil
	}
	v, err := Get(ctx, tx, who, viewID)
	if err != nil {
		return err
	}
	if v.Page != page {
		return engine.InvalidCode("validation.views.view_other_page", "view_id", "la vista è di un'altra pagina")
	}
	if forTenant && v.Scope != ScopeTenant {
		return engine.InvalidCode("validation.views.default_must_be_shared", "view_id", "la vista predefinita dell'organizzazione dev'essere condivisa con tutti")
	}
	return q.InsertDefault(ctx, viewssql.InsertDefaultParams{Page: page, MemberID: owner, ViewID: viewID})
}

// Favorite è un preferito del menu: la query serve per contare i risultati.
type Favorite struct {
	ID    string `json:"id"`
	Page  string `json:"page"`
	Name  string `json:"name"`
	Query string `json:"query"`
	// Count: risultati (al massimo CountCap); More = ce ne sono altri. Nil se la query non è valida.
	Count *int `json:"count"`
	More  bool `json:"more"`
}

// CountCap è il tetto del contatore di un preferito: il conteggio si ferma qui e More dice che ce ne sono
// altri.
const CountCap = 99

// Favorites: i preferiti di chi guarda, nell'ordine scelto, con il contatore.
func Favorites(ctx context.Context, tx pgx.Tx, eng *engine.Service, actor engine.Actor, who Viewer) ([]Favorite, error) {
	rows, err := viewssql.New(tx).FavoriteViews(ctx, who.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]Favorite, len(rows))
	for i, r := range rows {
		out[i] = Favorite{ID: r.ID, Page: r.Page, Name: r.Name, Query: r.Query}
	}
	for i := range out {
		// Il contatore non deve far fallire il menu: una query diventata non valida dà "—".
		page, err := eng.Search(ctx, tx, actor, out[i].Query, CountCap+1, "")
		var qe *engine.QueryError
		var ve *engine.ValidationError
		if errors.As(err, &qe) || errors.As(err, &ve) {
			continue
		}
		if err != nil {
			return nil, err
		}
		n := len(page.Items)
		if n > CountCap {
			n, out[i].More = CountCap, true
		}
		out[i].Count = &n
	}
	return out, nil
}

// Group è un gruppo con cui si può condividere una vista.
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ShareGroups: i gruppi di cui chi guarda fa parte (tutti, per un amministratore).
func ShareGroups(ctx context.Context, tx pgx.Tx, who Viewer) ([]Group, error) {
	rows, err := viewssql.New(tx).ShareGroups(ctx, viewssql.ShareGroupsParams{MemberID: who.MemberID, Admin: who.Admin})
	if err != nil {
		return nil, err
	}
	out := make([]Group, len(rows))
	for i, r := range rows {
		out[i] = Group(r)
	}
	return out, nil
}
