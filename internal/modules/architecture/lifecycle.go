package architecture

// Ciclo di vita e razionalizzazione: valutazione TIME
// delle applicazioni, tecnologie con fine supporto e fine vita, vista delle applicazioni
// da razionalizzare, profilo architetturale di un elemento.

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

var timeNames = map[string]string{"tolerate": "tollerare", "invest": "investire", "migrate": "migrare", "eliminate": "eliminare"}

func normTime(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for en, it := range timeNames {
		if s == en || s == it || (len(s) == 1 && s[0] == en[0]) {
			return en, true
		}
	}
	return "", s == ""
}

// TimeInput è la valutazione TIME di un'applicazione (tollerare, investire, migrare, eliminare) con la motivazione; valutazione vuota = nessuna.
type TimeInput struct {
	Rating string `json:"time_rating"` // "" = nessuna valutazione
	Note   string `json:"note"`
}

// SetTime registra la valutazione TIME di un'applicazione con la motivazione.
func (s *Service) SetTime(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in TimeInput) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	r, ok := normTime(in.Rating)
	if !ok {
		return engine.InvalidValue("time_rating", "valore non ammesso (tollerare, investire, migrare, eliminare)")
	}
	if len(in.Note) > 2000 {
		return engine.TooLong("note", 2000, "motivazione troppo lunga (massimo 2000 caratteri)")
	}
	n, err := resolveNode(ctx, tx, ref, []string{AppType})
	if err != nil || n == nil {
		return firstErr(err, engine.ErrNotFound)
	}
	q := archsql.New(tx)
	old, err := q.ApplicationTimeRating(ctx, n.ID)
	if err != nil {
		return err
	}
	if err := q.SetApplicationTime(ctx, archsql.SetApplicationTimeParams{ElementID: n.ID, Rating: r, Note: strings.TrimSpace(in.Note)}); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, n.ID, actor.MemberID, "field", "time_rating", sqlval.NullableTrim(r), old); err != nil {
		return err
	}
	return s.auditEA(ctx, tx, actor, "application.time", AppType, n.ID, struct {
		Rating string `json:"time_rating"`
	}{r})
}

// ---------------------------------------------------------------------------
// Tecnologie

// Technology è una tecnologia del catalogo con le date di fine supporto e fine vita e il numero di applicazioni che la usano.
// DaysLeft sono i giorni alla prima scadenza, negativi se già passata.
type Technology struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	Vendor       string `json:"vendor"`
	Category     string `json:"category"`
	EndOfSupport *Day   `json:"end_of_support"`
	EndOfLife    *Day   `json:"end_of_life"`
	Notes        string `json:"notes"`
	Apps         int    `json:"applications"`
	// DaysLeft: giorni alla prima scadenza tra fine supporto e fine vita (negativi = passata).
	DaysLeft *int `json:"days_left"`
}

func today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Day è una data senza ora: in JSON "AAAA-MM-GG".
type Day struct{ time.Time }

// MarshalJSON scrive la data come stringa AAAA-MM-GG.
func (d Day) MarshalJSON() ([]byte, error) { return []byte(`"` + d.Format(time.DateOnly) + `"`), nil }

// Scan legge una colonna data del database; un valore che non è una data è un errore.
func (d *Day) Scan(src any) error {
	t, ok := src.(time.Time)
	if !ok {
		return fmt.Errorf("data non valida: %T", src)
	}
	d.Time = t
	return nil
}

func daysLeft(dates ...*Day) *int {
	var best *int
	for _, d := range dates {
		if d == nil {
			continue
		}
		n := int(d.Sub(today()).Hours() / 24)
		if best == nil || n < *best {
			best = &n
		}
	}
	return best
}

// Technologies elenca le tecnologie con i giorni alla scadenza; serve il permesso di lettura del catalogo.
func (s *Service) Technologies(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Technology, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	rows, err := archsql.New(tx).ListTechnologies(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Technology, len(rows))
	for i, r := range rows {
		t := Technology{ID: r.ID, Name: r.Name, Version: r.Version, Vendor: r.Vendor, Category: r.Category,
			EndOfSupport: dayOf(r.EndOfSupport), EndOfLife: dayOf(r.EndOfLife), Notes: r.Notes, Apps: int(r.Applications)}
		t.DaysLeft = daysLeft(t.EndOfSupport, t.EndOfLife)
		out[i] = t
	}
	return out, nil
}

// TechnologyInput è la creazione o la modifica di una tecnologia: un campo nil resta invariato; le date sono AAAA-MM-GG e la stringa vuota le toglie.
type TechnologyInput struct {
	Name         *string `json:"name"`
	Version      *string `json:"version"`
	Vendor       *string `json:"vendor"`
	Category     *string `json:"category"`
	EndOfSupport *string `json:"end_of_support"` // AAAA-MM-GG, "" = nessuna
	EndOfLife    *string `json:"end_of_life"`
	Notes        *string `json:"notes"`
}

func parseDate(field string, p *string) (*time.Time, bool, error) {
	if p == nil {
		return nil, false, nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil, true, nil
	}
	d, err := time.Parse(time.DateOnly, v)
	if err != nil {
		if d, err = time.Parse("02/01/2006", v); err != nil {
			return nil, false, engine.DateInvalid(field, "data %q non valida (AAAA-MM-GG)", v)
		}
	}
	return &d, true, nil
}

func (in *TechnologyInput) clean() error {
	for name, p := range map[string]*string{"name": in.Name, "version": in.Version, "vendor": in.Vendor, "category": in.Category} {
		if p != nil {
			*p = strings.TrimSpace(*p)
			max := 120
			if name == "version" || name == "category" {
				max = 60
			}
			if len(*p) > max {
				return engine.TooLong(name, max, "massimo %d caratteri", max)
			}
		}
	}
	if in.Name != nil && *in.Name == "" {
		return engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	return nil
}

// SaveTechnology crea (id vuoto) o modifica una tecnologia; serve PermWrite. ErrNotFound se l'id non esiste.
func (s *Service) SaveTechnology(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in TechnologyInput) (*Technology, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	eos, setEOS, err := parseDate("end_of_support", in.EndOfSupport)
	if err != nil {
		return nil, err
	}
	eol, setEOL, err := parseDate("end_of_life", in.EndOfLife)
	if err != nil {
		return nil, err
	}
	if id == "" {
		if in.Name == nil {
			return nil, engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
		}
		id = db.NewID()
		err = archsql.New(tx).InsertTechnology(ctx, archsql.InsertTechnologyParams{ID: id, Name: *in.Name, Version: in.Version, Vendor: in.Vendor,
			Category: in.Category, EndOfSupport: eos, EndOfLife: eol, Notes: in.Notes})
	} else {
		if !uuidRe.MatchString(id) {
			return nil, engine.ErrNotFound
		}
		var updated int64
		updated, err = archsql.New(tx).UpdateTechnology(ctx, archsql.UpdateTechnologyParams{ID: id, Name: in.Name, Version: in.Version, Vendor: in.Vendor,
			Category: in.Category, SetEndOfSupport: setEOS, EndOfSupport: eos, SetEndOfLife: setEOL, EndOfLife: eol, Notes: in.Notes})
		if err == nil && updated == 0 {
			return nil, engine.ErrNotFound
		}
	}
	if err != nil {
		if strings.Contains(err.Error(), "technologies_name_uq") {
			return nil, engine.Duplicate("name", "esiste già questa tecnologia in questa versione")
		}
		return nil, err
	}
	if err := s.auditEA(ctx, tx, actor, "technology.save", "technology", id, nil); err != nil {
		return nil, err
	}
	list, err := s.Technologies(ctx, tx, engine.Actor{Permissions: []string{"element.read"}})
	if err != nil {
		return nil, err
	}
	for _, t := range list {
		if t.ID == id {
			return &t, nil
		}
	}
	return nil, engine.ErrNotFound
}

// technologyDeletedAudit è il nome, con la versione, della tecnologia tolta.
type technologyDeletedAudit struct {
	Name string `json:"name"`
}

// DeleteTechnology elimina una tecnologia; serve PermWrite, ErrNotFound se non esiste.
func (s *Service) DeleteTechnology(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	if !uuidRe.MatchString(id) {
		return engine.ErrNotFound
	}
	name, err := archsql.New(tx).DeleteTechnology(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.auditEA(ctx, tx, actor, "technology.delete", "technology", id, technologyDeletedAudit{Name: name})
}

// SetTechnologies sostituisce le tecnologie usate da un'applicazione.
func (s *Service) SetTechnologies(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, ids []string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	n, err := resolveNode(ctx, tx, ref, []string{AppType})
	if err != nil || n == nil {
		return firstErr(err, engine.ErrNotFound)
	}
	for _, id := range ids {
		if !uuidRe.MatchString(id) {
			return engine.NotFound("technology_ids", "", "tecnologia %q inesistente", id)
		}
	}
	q := archsql.New(tx)
	if err := q.ReleaseApplicationTechnologies(ctx, archsql.ReleaseApplicationTechnologiesParams{ApplicationID: n.ID, Ids: ids}); err != nil {
		return err
	}
	if err := q.AttachApplicationTechnologies(ctx, archsql.AttachApplicationTechnologiesParams{ApplicationID: n.ID, Ids: ids}); err != nil {
		return err
	}
	count, err := q.CountTechnologies(ctx, ids)
	if err != nil {
		return err
	}
	if int(count) != len(uniq(ids)) {
		return engine.InvalidCode("validation.architecture.technologies_missing", "technology_ids", "una o più tecnologie inesistenti")
	}
	if err := engine.AddActivity(ctx, tx, n.ID, actor.MemberID, "field", "technologies", struct {
		Technologies []string `json:"technologies"`
	}{ids}, nil); err != nil {
		return err
	}
	return s.auditEA(ctx, tx, actor, "application.technologies", AppType, n.ID, struct {
		Count int `json:"count"`
	}{len(ids)})
}

func uniq(ss []string) []string {
	m := map[string]bool{}
	out := []string{}
	for _, s := range ss {
		if !m[s] {
			m[s] = true
			out = append(out, s)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Razionalizzazione

// RatApp è un'applicazione nel quadro della razionalizzazione; Dependents conta le applicazioni che ne dipendono, a tutti i livelli.
type RatApp struct {
	ID          string  `json:"id"`
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Code        *string `json:"code"`
	Team        *string `json:"team"`
	Criticality *string `json:"criticality"`
	DORA        bool    `json:"dora"`
	Time        *string `json:"time"`
	TimeNote    string  `json:"time_note"`
	State       string  `json:"state"`
	Dependents  int     `json:"dependents"`
}

// Duplicate è una capability sostenuta da più applicazioni, almeno la soglia DuplicateMin delle impostazioni: candidata alla razionalizzazione.
type Duplicate struct {
	CapabilityID   string   `json:"capability_id"`
	CapabilityKey  string   `json:"capability_key"`
	CapabilityName string   `json:"capability_name"`
	Path           []string `json:"path"`
	Apps           []RatApp `json:"applications"`
}

// EndOfSupport è una tecnologia vicina alla fine del supporto (entro il preavviso delle impostazioni) con l'applicazione che la usa.
type EndOfSupport struct {
	App          RatApp `json:"application"`
	TechnologyID string `json:"technology_id"`
	Technology   string `json:"technology"`
	EndOfSupport *Day   `json:"end_of_support"`
	EndOfLife    *Day   `json:"end_of_life"`
	DaysLeft     int    `json:"days_left"`
}

// Rationalization è il quadro per decidere su quali applicazioni intervenire: conteggi per valutazione TIME, doppioni, fine supporto,
// applicazioni orfane (in esercizio e senza capability) e dismissioni con dipendenti ancora attivi.
type Rationalization struct {
	Settings     Settings       `json:"settings"`
	TimeCounts   map[string]int `json:"time_counts"` // tolerate, invest, migrate, eliminate, none
	Apps         []RatApp       `json:"applications"`
	Duplicates   []Duplicate    `json:"duplicates"`
	EndOfSupport []EndOfSupport `json:"end_of_support"`
	// Orphans: applicazioni in esercizio che non supportano alcuna capability.
	Orphans []RatApp `json:"orphans"`
	// RetiringWithDependents: da migrare o eliminare, ma qualcuno ne dipende ancora.
	RetiringWithDependents []RatApp `json:"retiring_with_dependents"`
}

// Rationalization costruisce il quadro dalle sole applicazioni non dismesse; serve il permesso di lettura del catalogo.
func (s *Service) Rationalization(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Rationalization, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	st, err := settings(ctx, tx)
	if err != nil {
		return nil, err
	}
	g, err := loadGraph(ctx, tx, nil)
	if err != nil {
		return nil, err
	}
	dependents, _ := dependencyMaps(g)
	nodes := nodeIndex(g)
	appDeps := func(id string) int {
		return len(reachable(dependents, id, func(n *Node) bool { return n.Type == AppType }, nodes))
	}
	out := &Rationalization{Settings: st, TimeCounts: map[string]int{"tolerate": 0, "invest": 0, "migrate": 0, "eliminate": 0, "none": 0},
		Apps: []RatApp{}, Duplicates: []Duplicate{}, EndOfSupport: []EndOfSupport{}, Orphans: []RatApp{}, RetiringWithDependents: []RatApp{}}
	q := archsql.New(tx)
	rows, err := q.RationalizationApplications(ctx)
	if err != nil {
		return nil, err
	}
	byID := out.addApplications(rows, appDeps)
	caps, err := capabilities(ctx, tx, "")
	if err != nil {
		return nil, err
	}
	out.addDuplicates(caps, byID, st.DuplicateMin)
	ends, err := q.TechnologiesNearEndOfSupport(ctx, int32(st.EOLWarningDays))
	if err != nil {
		return nil, err
	}
	out.addEndOfSupport(ends, byID)
	sort.SliceStable(out.EndOfSupport, func(i, j int) bool { return out.EndOfSupport[i].DaysLeft < out.EndOfSupport[j].DaysLeft })
	return out, nil
}

// addApplications riempie l'elenco delle applicazioni in esercizio, i conteggi TIME, gli orfani e le
// dismissioni con dipendenti; restituisce le applicazioni per id.
func (out *Rationalization) addApplications(rows []archsql.RationalizationApplicationsRow, appDeps func(string) int) map[string]RatApp {
	byID := map[string]RatApp{}
	for _, r := range rows {
		if r.Retired {
			continue
		}
		a := RatApp{ID: r.ID, Key: r.Ref, Name: r.Title, Code: r.Code, Team: r.Team, Criticality: r.Criticality, DORA: r.SupportsCriticalFunction,
			Time: r.TimeRating, TimeNote: r.TimeNote, State: r.State, Dependents: appDeps(r.ID)}
		byID[a.ID] = a
		out.Apps = append(out.Apps, a)
		if a.Time == nil {
			out.TimeCounts["none"]++
		} else {
			out.TimeCounts[*a.Time]++
			if (*a.Time == "migrate" || *a.Time == "eliminate") && a.Dependents > 0 {
				out.RetiringWithDependents = append(out.RetiringWithDependents, a)
			}
		}
		if !r.HasCapability {
			out.Orphans = append(out.Orphans, a)
		}
	}
	return byID
}

// addDuplicates elenca le capability coperte da almeno duplicateMin applicazioni.
func (out *Rationalization) addDuplicates(caps []Capability, byID map[string]RatApp, duplicateMin int) {
	for _, c := range caps {
		var apps []RatApp
		for _, ca := range c.Apps {
			if ra, ok := byID[ca.ID]; ok {
				apps = append(apps, ra)
			}
		}
		if len(apps) >= duplicateMin {
			out.Duplicates = append(out.Duplicates, Duplicate{CapabilityID: c.ID, CapabilityKey: c.Key, CapabilityName: c.Name, Path: c.Path, Apps: apps})
		}
	}
}

// addEndOfSupport elenca le tecnologie vicine a fine supporto delle applicazioni in esercizio.
func (out *Rationalization) addEndOfSupport(ends []archsql.TechnologiesNearEndOfSupportRow, byID map[string]RatApp) {
	for _, r := range ends {
		ra, ok := byID[r.ApplicationID]
		if !ok {
			continue
		}
		e := EndOfSupport{App: ra, TechnologyID: r.ID, Technology: r.Technology, EndOfSupport: dayOf(r.EndOfSupport), EndOfLife: dayOf(r.EndOfLife)}
		if d := daysLeft(e.EndOfSupport, e.EndOfLife); d != nil {
			e.DaysLeft = *d
		}
		out.EndOfSupport = append(out.EndOfSupport, e)
	}
}

func nodeIndex(g *Graph) map[string]*Node {
	byID := make(map[string]*Node, len(g.Nodes))
	for i := range g.Nodes {
		byID[g.Nodes[i].ID] = &g.Nodes[i]
	}
	return byID
}

// reachable restituisce i nodi raggiungibili da id (escluso id) che soddisfano keep.
func reachable(adj map[string][]depEdge, id string, keep func(*Node) bool, byID map[string]*Node) []string {
	seen := map[string]bool{id: true}
	queue := []string{id}
	var out []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range adj[cur] {
			if seen[e.to] {
				continue
			}
			seen[e.to] = true
			queue = append(queue, e.to)
			if n, ok := byID[e.to]; ok && keep(n) {
				out = append(out, e.to)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Profilo di un elemento del grafo (dettaglio dell'elemento)
