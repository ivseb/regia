package importer

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/importer/internal/importsql"
	"regia/internal/modules/work"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Mappatura proposta: quello che si può dedurre da nomi ed email, sui dati del tenant.
// L'utente la corregge nella procedura guidata.

// suggestSpace propone lo spazio: quello con la chiave del progetto, se è di un team; altrimenti uno nuovo.
func suggestSpace(ctx context.Context, q *importsql.Queries, a *Analysis, m *Mapping) error {
	key := a.KeyPrefix
	team := key
	if key == "" {
		key, team = "IMP", "Importati"
	}
	_, err := q.GetTeamSpaceByKey(ctx, key)
	switch {
	case err == nil:
		m.Space = SpaceTarget{Mode: "existing", Key: key}
	case errors.Is(err, pgx.ErrNoRows):
		used, err := q.SpaceKeyUsed(ctx, key)
		if err != nil {
			return err
		}
		if used {
			key = work.ProposeKey(team) + "I"
		}
		m.Space = SpaceTarget{Mode: "new", Key: key, TeamName: team, KeepNumbers: a.KeyPrefix != "" && !used}
	default:
		return err
	}
	return nil
}

// suggestTypesAndStates propone i tipi di destinazione e la fase di ogni stato per tipo.
func suggestTypesAndStates(ctx context.Context, tx pgx.Tx, a *Analysis, m *Mapping) error {
	types := map[string]*engine.TypeInfo{}
	for _, t := range WorkTypes {
		ti, err := engine.LoadType(ctx, tx, t)
		if err != nil {
			return err
		}
		types[t] = ti
	}
	for _, t := range a.Types {
		m.Types[t.Name] = defaultType(t.Name)
	}
	for _, st := range a.States {
		for _, src := range st.Types {
			t := m.Types[src]
			if t == "" {
				continue
			}
			if m.States[t] == nil {
				m.States[t] = map[string]string{}
			}
			if _, done := m.States[t][st.Name]; !done {
				m.States[t][st.Name] = defaultPhase(&typeTarget{info: types[t]}, st.Name, st.Category)
			}
		}
	}
	return nil
}

// suggestUsers propone le persone: per email, poi per nome, poi per nome utente uguale alla parte locale dell'email.
func suggestUsers(ctx context.Context, q *importsql.Queries, a *Analysis, m *Mapping) error {
	members, err := q.ListMappableMembers(ctx)
	if err != nil {
		return err
	}
	for _, u := range a.Users {
		t := UserTarget{Mode: "placeholder"}
		for _, mm := range members {
			local, _, _ := strings.Cut(mm.Email, "@")
			if (u.Email != "" && strings.EqualFold(mm.Email, u.Email)) || strings.EqualFold(mm.Email, u.Ref) {
				t = UserTarget{Mode: "member", MemberID: mm.ID}
				break
			}
			if t.Mode != "member" && (strings.EqualFold(mm.DisplayName, u.Name) || (local != "" && strings.EqualFold(local, u.Ref))) {
				t = UserTarget{Mode: "member", MemberID: mm.ID}
			}
		}
		m.Users[u.Ref] = t
	}
	return nil
}

// fieldTypeCompatible dice se un campo esistente può accogliere i valori del tipo letto dall'origine.
func fieldTypeCompatible(dt, want string) bool {
	switch dt {
	case "money", "group", "element", "version", "state":
		return false
	}
	return dt == want || dt == "string" || dt == "text" || (dt == "decimal" && want == "integer") || (dt == "enum" && want == "string")
}

// findFieldMatch cerca tra i campi attivi quello che corrisponde per nome, chiave o alias (i punti hanno un posto già pronto).
func findFieldMatch(defs []importsql.ListActiveFieldDefsRow, fi FieldInfo) *importsql.ListActiveFieldDefsRow {
	low := strings.ToLower(fi.Name)
	var match *importsql.ListActiveFieldDefsRow
	for i := range defs {
		d := &defs[i]
		if strings.EqualFold(d.Name, fi.Name) || strings.EqualFold(d.Key, fi.Name) || containsFold(d.Aliases, low) {
			match = d
			break
		}
	}
	if match == nil && (low == "story points" || low == "story point estimate" || low == "punti") {
		for i := range defs {
			if defs[i].Key == "punti" {
				match = &defs[i]
			}
		}
	}
	return match
}

// suggestFields propone un campo esistente compatibile o uno nuovo con chiave libera.
func suggestFields(a *Analysis, m *Mapping, defs []importsql.ListActiveFieldDefsRow) {
	taken := map[string]bool{}
	for _, d := range defs {
		taken[d.Key] = true
	}
	prefix := map[string]string{"jira": "jira_", "youtrack": "yt_"}[a.System]
	if prefix == "" {
		prefix = "csv_"
	}
	for _, fi := range a.Fields {
		match := findFieldMatch(defs, fi)
		if match != nil && fieldTypeCompatible(match.DataType, fi.DataType) {
			m.Fields[fi.Name] = FieldTarget{Mode: "existing", Key: match.Key}
			continue
		}
		k := prefix + slug(fi.Name)
		for i := 2; taken[k]; i++ {
			k = prefix + slug(fi.Name) + "_" + itoa(i)
		}
		taken[k] = true
		multi := fi.Multi && (fi.DataType == "enum" || fi.DataType == "string" || fi.DataType == "url")
		m.Fields[fi.Name] = FieldTarget{Mode: "new", Key: k, Name: fi.Name, DataType: fi.DataType, Multi: multi}
	}
}

// suggestPriority sceglie il campo priorità e abbina i valori letti alle sue opzioni.
func suggestPriority(ctx context.Context, tx pgx.Tx, a *Analysis, m *Mapping, defs []importsql.ListActiveFieldDefsRow) error {
	for _, d := range defs {
		if d.Key == "priorita" && d.DataType == "enum" {
			m.Priority.Field = d.Key
		}
	}
	if m.Priority.Field == "" && len(a.Priorities) > 0 {
		for _, d := range defs {
			if d.DataType == "enum" && (strings.EqualFold(d.Name, "priorità") || strings.EqualFold(d.Name, "priority") || containsFold(d.Aliases, "priority")) {
				m.Priority.Field = d.Key
			}
		}
	}
	if m.Priority.Field == "" {
		return nil
	}
	opts, err := optionNames(ctx, tx, m.Priority.Field)
	if err != nil {
		return err
	}
	m.Priority.Values = map[string]string{}
	for _, pr := range a.Priorities {
		m.Priority.Values[pr.Name] = defaultPriority(&fieldMeta{optionNames: opts}, pr.Name)
	}
	return nil
}

// suggestLabels propone dove mettere le etichette: un campo esistente adatto, altrimenti uno nuovo.
func suggestLabels(a *Analysis, m *Mapping, defs []importsql.ListActiveFieldDefsRow) {
	m.Labels = FieldTarget{Mode: "ignore"}
	if a.LabelsTotal == 0 {
		return
	}
	m.Labels = FieldTarget{Mode: "new", Key: "etichette", Name: "Etichette", DataType: "enum", Multi: true}
	for _, d := range defs {
		if d.Key == "etichette" || strings.EqualFold(d.Name, "etichette") || strings.EqualFold(d.Name, "labels") {
			if d.DataType == "enum" || d.DataType == "string" {
				m.Labels = FieldTarget{Mode: "existing", Key: d.Key}
			} else {
				m.Labels.Key = "etichette_import"
			}
		}
	}
	if m.Labels.Mode == "new" && a.LabelsTotal > 500 {
		m.Labels.DataType = "string"
	}
}

// suggestSprints propone lo stato delle sprint: chiuse se non hanno elementi aperti; l'ultima con elementi aperti è attiva.
func suggestSprints(a *Analysis, m *Mapping) {
	lastOpen := ""
	for _, sp := range a.Sprints {
		if sp.State == "" && sp.Open > 0 {
			lastOpen = sp.Name
		}
	}
	for _, sp := range a.Sprints {
		t := SprintTarget{State: map[string]string{"future": "planned", "active": "active", "closed": "closed"}[strings.ToLower(sp.State)]}
		if t.State == "" {
			switch {
			case sp.Open == 0:
				t.State = "closed"
			case sp.Name == lastOpen:
				t.State = "active"
			default:
				t.State = "planned"
			}
		}
		t.Start, t.End = isoDay(sp.Start, m), isoDay(sp.End, m)
		m.Sprints[sp.Name] = t
	}
}

// suggest propone una mappatura deducendola da nomi ed email dell'origine e dai dati del tenant.
func suggest(ctx context.Context, tx pgx.Tx, a *Analysis) (*Mapping, error) {
	m := &Mapping{Columns: a.Columns, DateFormat: a.DateFormat, Types: map[string]string{}, States: map[string]map[string]string{},
		Users: map[string]UserTarget{}, Fields: map[string]FieldTarget{}, Sprints: map[string]SprintTarget{}, Links: map[string]string{},
		Include: Include{Comments: true, Worklogs: true, Attachments: a.Format == "api", Links: true, Sprints: true}}
	q := importsql.New(tx)
	tz, err := q.GetTenantTimezone(ctx)
	if err != nil {
		return nil, err
	}
	m.Timezone = tz
	if err := suggestSpace(ctx, q, a, m); err != nil {
		return nil, err
	}
	if err := suggestTypesAndStates(ctx, tx, a, m); err != nil {
		return nil, err
	}
	if err := suggestUsers(ctx, q, a, m); err != nil {
		return nil, err
	}
	defs, err := q.ListActiveFieldDefs(ctx)
	if err != nil {
		return nil, err
	}
	suggestFields(a, m, defs)
	if err := suggestPriority(ctx, tx, a, m, defs); err != nil {
		return nil, err
	}
	suggestLabels(a, m, defs)
	suggestSprints(a, m)
	for _, l := range a.LinkTypes {
		m.Links[l.Name] = defaultRelation(l.Name)
	}
	return m, nil
}

func isoDay(v string, m *Mapping) string {
	if v == "" {
		return ""
	}
	t, err := parseDate(v, m.DateFormat, m.location())
	if err != nil {
		return ""
	}
	return dayOnly(t, m.location()).Format(time.DateOnly)
}

func optionNames(ctx context.Context, tx pgx.Tx, fieldKey string) (map[string]string, error) {
	names, err := importsql.New(tx).ListFieldOptionNames(ctx, fieldKey)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, n := range names {
		out[strings.ToLower(n)] = n
	}
	return out, nil
}

// slug: chiave di un campo dal nome (minuscole ASCII, cifre e _).
func slug(name string) string {
	var b strings.Builder
	under := false
	for _, r := range strings.ToLower(name) {
		if base, ok := accents[r]; ok {
			r = base
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			under = false
		} else if !under && b.Len() > 0 && (unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)) {
			b.WriteByte('_')
			under = true
		}
	}
	s := strings.Trim(b.String(), "_")
	if s == "" {
		s = "campo"
	}
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "_")
	}
	return s
}

var accents = map[rune]rune{'à': 'a', 'á': 'a', 'â': 'a', 'ä': 'a', 'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e', 'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i',
	'ò': 'o', 'ó': 'o', 'ô': 'o', 'ö': 'o', 'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u', 'ç': 'c', 'ñ': 'n', 'σ': 's'}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// ---------------------------------------------------------------------
// Catalogo per la procedura guidata

type CatalogSpace struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Team string `json:"team"`
}

type CatalogType struct {
	Key    string         `json:"key"`
	Name   string         `json:"name"`
	Phases []engine.State `json:"phases"`
}

type CatalogMember struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email,omitempty"`
	Status string `json:"status"`
}

type CatalogField struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	DataType string   `json:"data_type"`
	Multi    bool     `json:"multi"`
	Options  []string `json:"options,omitempty"`
}

type CatalogRelation struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type Catalog struct {
	Spaces      []CatalogSpace    `json:"spaces"`
	Types       []CatalogType     `json:"types"`
	Members     []CatalogMember   `json:"members"`
	Fields      []CatalogField    `json:"fields"`
	Relations   []CatalogRelation `json:"relations"`
	DateFormats []DateFormat      `json:"date_formats"`
	Roles       map[string]string `json:"roles"`
	DataTypes   []string          `json:"data_types"`
	Profiles    []Profile         `json:"profiles"`
	Sources     []CatalogSource   `json:"sources"`
}

// CatalogSource è un'origine che la procedura guidata sa leggere.
type CatalogSource struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// catalogLists legge dal database persone, campi e tipi di relazione del catalogo.
func catalogLists(ctx context.Context, q *importsql.Queries, c *Catalog) error {
	members, err := q.ListCatalogMembers(ctx)
	if err != nil {
		return err
	}
	c.Members = make([]CatalogMember, len(members))
	for i, r := range members {
		c.Members[i] = CatalogMember(r)
	}
	fields, err := q.ListCatalogFields(ctx)
	if err != nil {
		return err
	}
	c.Fields = make([]CatalogField, len(fields))
	for i, r := range fields {
		c.Fields[i] = CatalogField(r)
	}
	relations, err := q.ListCatalogRelations(ctx, []string{work.RelPlannedIn, "composed_of", "origin"})
	if err != nil {
		return err
	}
	c.Relations = make([]CatalogRelation, len(relations))
	for i, r := range relations {
		c.Relations[i] = CatalogRelation(r)
	}
	return nil
}

// GetCatalog restituisce i dati del tenant che servono alla mappatura.
func (s *Service) GetCatalog(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Catalog, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	c := &Catalog{DateFormats: DateFormats, Roles: RoleNames, DataTypes: creatable,
		Sources: []CatalogSource{
			{Key: SourceJiraCSV, Name: "Jira, file CSV"}, {Key: SourceYouTrackCSV, Name: "YouTrack, file CSV"},
			{Key: SourceCSV, Name: "CSV generico"}, {Key: SourceJiraAPI, Name: "Jira, API REST"}, {Key: SourceYouTrackAPI, Name: "YouTrack, API REST"}}}
	q := importsql.New(tx)
	spaces, err := q.ListCatalogSpaces(ctx)
	if err != nil {
		return nil, err
	}
	c.Spaces = make([]CatalogSpace, len(spaces))
	for i, r := range spaces {
		c.Spaces[i] = CatalogSpace(r)
	}
	for _, t := range WorkTypes {
		ti, err := engine.LoadType(ctx, tx, t)
		if err != nil {
			return nil, err
		}
		c.Types = append(c.Types, CatalogType{Key: ti.Key, Name: ti.Name, Phases: ti.States})
	}
	if err := catalogLists(ctx, q, c); err != nil {
		return nil, err
	}
	for _, r := range builtinRelations {
		found := false
		for _, x := range c.Relations {
			found = found || x.Key == r.key
		}
		if !found {
			c.Relations = append(c.Relations, CatalogRelation{Key: r.key, Name: r.out})
		}
	}
	if c.Profiles, err = s.Profiles(ctx, tx, actor); err != nil {
		return nil, err
	}
	return c, nil
}

// ---------------------------------------------------------------------
// Profili di mappatura (import_profiles, target work_items)

type Profile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Source    string    `json:"source"`
	Mapping   Mapping   `json:"mapping"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Service) Profiles(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Profile, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	rows, err := importsql.New(tx).ListImportProfiles(ctx, Target)
	if err != nil {
		return nil, err
	}
	out := make([]Profile, len(rows))
	for i, r := range rows {
		out[i] = Profile{ID: r.ID, Name: r.Name, Source: r.Source, UpdatedAt: r.UpdatedAt}
		if err := json.Unmarshal(r.Mapping, &out[i].Mapping); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ProfileInput salva la mappatura di un'esecuzione (o una indicata) come profilo.
type ProfileInput struct {
	Name    string   `json:"name"`
	RunID   string   `json:"run_id"`
	Mapping *Mapping `json:"mapping"`
}

func (s *Service) SaveProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ProfileInput) (*Profile, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 120 {
		return nil, engine.TooLong("name", 120, "serve un nome (al massimo 120 caratteri)")
	}
	m := in.Mapping
	source := ""
	if in.RunID != "" {
		r, err := s.run(ctx, tx, in.RunID)
		if err != nil {
			return nil, err
		}
		if m == nil {
			m = r.Mapping
		}
		source = r.Source
	}
	if m == nil {
		return nil, engine.Required("mapping", "manca la mappatura")
	}
	// Nel profilo non vanno le date degli sprint di questo export.
	clean := *m
	clean.Sprints = nil
	opts := jsonb(map[string]string{"source": source})
	if id == "" {
		id = db.NewID()
		if err := importsql.New(tx).InsertImportProfile(ctx, importsql.InsertImportProfileParams{ID: id, Name: name, Target: Target,
			Mapping: jsonb(clean), Options: opts, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			if strings.Contains(err.Error(), "import_profiles_name_uq") {
				return nil, engine.Duplicate("name", "esiste già un profilo con questo nome")
			}
			return nil, err
		}
	} else {
		n, err := importsql.New(tx).UpdateImportProfile(ctx, importsql.UpdateImportProfileParams{ID: id, Name: name, Mapping: jsonb(clean), Options: opts, Target: Target})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, engine.ErrNotFound
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "import.profile", EntityType: "import_profile", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	list, err := s.Profiles(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

func (s *Service) DeleteProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	n, err := importsql.New(tx).DeleteImportProfile(ctx, importsql.DeleteImportProfileParams{ID: id, Target: Target})
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return nil
}

// ApplyProfile applica un profilo all'esecuzione: le voci del profilo prendono il posto di
// quelle proposte, il resto (persone nuove, stati nuovi) resta come proposto.
func (s *Service) ApplyProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID, profileID string) (*MappingResult, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	r, err := s.run(ctx, tx, runID)
	if err != nil {
		return nil, err
	}
	if r.Analysis == nil {
		return nil, engine.InvalidCode("validation.importer.analysis_not_ready", "status", "l'analisi non è ancora pronta")
	}
	list, err := s.Profiles(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var prof *Profile
	for i := range list {
		if list[i].ID == profileID {
			prof = &list[i]
		}
	}
	if prof == nil {
		return nil, engine.ErrNotFound
	}
	base, err := suggest(ctx, tx, r.Analysis)
	if err != nil {
		return nil, err
	}
	overlayProfile(base, prof.Mapping, len(r.Analysis.Header))
	if err := importsql.New(tx).SetRunProfile(ctx, importsql.SetRunProfileParams{ID: r.ID, ProfileID: prof.ID}); err != nil {
		return nil, err
	}
	return s.SaveMapping(ctx, tx, actor, r.ID, *base)
}

// overlayProfile sovrappone le voci del profilo alla mappatura proposta, solo dove esiste già una voce da sostituire.
func overlayProfile(base *Mapping, pm Mapping, headerLen int) {
	if len(pm.Columns) == headerLen && len(pm.Columns) > 0 {
		base.Columns = pm.Columns
	}
	if pm.DateFormat != "" {
		base.DateFormat = pm.DateFormat
	}
	if pm.Timezone != "" {
		base.Timezone = pm.Timezone
	}
	if pm.Space.Mode != "" {
		base.Space = pm.Space
	}
	for k, v := range pm.Types {
		if _, ok := base.Types[k]; ok {
			base.Types[k] = v
		}
	}
	for t, states := range pm.States {
		if base.States[t] == nil {
			base.States[t] = map[string]string{}
		}
		for k, v := range states {
			base.States[t][k] = v
		}
	}
	for k, v := range pm.Users {
		if _, ok := base.Users[k]; ok {
			base.Users[k] = v
		}
	}
	for k, v := range pm.Fields {
		if _, ok := base.Fields[k]; ok {
			base.Fields[k] = v
		}
	}
	if pm.Priority.Field != "" {
		base.Priority.Field = pm.Priority.Field
		for k, v := range pm.Priority.Values {
			base.Priority.Values[k] = v
		}
	}
	if pm.Labels.Mode != "" {
		base.Labels = pm.Labels
	}
	for k, v := range pm.Links {
		base.Links[k] = v
	}
	base.Include = pm.Include
}
