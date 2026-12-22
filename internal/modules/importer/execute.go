package importer

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/importer/internal/importsql"
	"regia/internal/modules/work"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Scrittura del piano: prepare crea ciò che manca (spazio, campi, opzioni, membro
// «importato», tipi di relazione, sprint), poi gli elementi a lotti (COPY in una tabella
// temporanea e un solo INSERT … SELECT per lotto), quindi relazioni, commenti, ore e
// allegati. Ogni lotto è una transazione: il server resta libero e l'avanzamento si vede.

// Report è l'esito di un'anteprima o di un'esecuzione.
type Report struct {
	DryRun      bool           `json:"dry_run"`
	Created     int            `json:"created"`
	Updated     int            `json:"updated"`
	Skipped     int            `json:"skipped"` // tipi non importati
	Errors      int            `json:"errors"`
	Warnings    int            `json:"warnings"`
	ByType      map[string]int `json:"by_type"`
	Comments    int            `json:"comments"`
	Worklogs    int            `json:"worklogs"`
	Relations   int            `json:"relations"`
	Hierarchy   int            `json:"hierarchy"` // elementi con un genitore
	Sprints     int            `json:"sprints"`
	Attachments int            `json:"attachments"`
	AttLinks    int            `json:"attachment_links"`
	Fields      []string       `json:"fields_created"`
	Options     int            `json:"options_created"`
	Space       string         `json:"space"`
	SpaceNew    bool           `json:"space_new"`
	Placeholder string         `json:"placeholder,omitempty"`
	Messages    []string       `json:"messages"`
	// Trial: la prova sul database (primo lotto scritto e annullato) è andata bene.
	Trial      string          `json:"trial,omitempty"`
	DurationMS int64           `json:"duration_ms"`
	Rollback   *RollbackReport `json:"rollback,omitempty"`
}

func (p *plan) report() *Report {
	errs, warns := p.errorCount()
	r := &Report{Created: p.created, Updated: p.updated, Skipped: p.skipped, Errors: errs, Warnings: warns, ByType: p.counts,
		Space: p.space.key, SpaceNew: p.space.isNew, AttLinks: p.attLinks, Messages: append([]string{}, p.warnings...), Fields: []string{}}
	for _, pi := range p.issues {
		r.Comments += len(pi.comments)
		r.Worklogs += len(pi.worklogs)
		r.Attachments += len(pi.atts)
		if pi.parentID != nil {
			r.Hierarchy++
		}
		if pi.sprint >= 0 {
			r.Relations++
		}
	}
	r.Relations += len(p.links)
	r.Sprints = len(p.sprints)
	for _, f := range p.fields {
		if f.isNew && f.used() {
			r.Fields = append(r.Fields, f.name)
		}
		r.Options += len(f.newOptions)
	}
	if p.needHolder {
		r.Placeholder = p.holderName
	}
	return r
}

// used: il campo nuovo serve davvero (almeno un valore, o è il campo origine).
func (f *fieldMeta) used() bool { return f.key == originFieldKey || f.hasValues }

// recorder raccoglie gli oggetti creati (import_created).
type recorder struct {
	kinds []string
	ids   []string
}

func (r *recorder) add(kind, id string) { r.kinds, r.ids = append(r.kinds, kind), append(r.ids, id) }

func (r *recorder) flush(ctx context.Context, tx pgx.Tx, runID string) error {
	if len(r.ids) == 0 {
		return nil
	}
	err := importsql.New(tx).SaveImportCreated(ctx, importsql.SaveImportCreatedParams{RunID: runID, Kinds: r.kinds, TargetIds: r.ids})
	r.kinds, r.ids = nil, nil
	return err
}

func importMode(ctx context.Context, tx pgx.Tx) error {
	return importsql.New(tx).EnableImportMode(ctx)
}

// prepare crea gli oggetti che il piano richiede e risolve i valori dei campi.
func (p *plan) prepare(ctx context.Context, tx pgx.Tx, eng *engine.Service, runID string, rec *recorder) error {
	if err := importMode(ctx, tx); err != nil {
		return err
	}
	adm := admin(p.actor)
	q := importsql.New(tx)
	if err := p.createRelationTypes(ctx, q, rec); err != nil {
		return err
	}
	if err := p.createSpace(ctx, tx, adm, rec); err != nil {
		return err
	}
	if err := p.raiseNextNumber(ctx, tx, q); err != nil {
		return err
	}
	if err := p.createHolder(ctx, q, rec); err != nil {
		return err
	}
	// Valori dei campi con i nomi delle opzioni: i campi nuovi nascono con le loro opzioni.
	for _, pi := range p.issues {
		for k := range pi.raw {
			if f := p.fields[k]; f != nil {
				f.hasValues = true
			}
		}
	}
	types := map[string]bool{}
	for _, pi := range p.issues {
		types[pi.typ] = true
	}
	if err := p.createNewFields(ctx, tx, eng, adm, types, rec); err != nil {
		return err
	}
	// Opzioni nuove nei campi esistenti.
	for _, f := range p.fields {
		if f.isNew || len(f.newOptions) == 0 || f.optionSetID == nil {
			continue
		}
		if err := p.addOptions(ctx, q, rec, f); err != nil {
			return err
		}
	}
	if err := p.associateFields(ctx, tx, eng, adm, types); err != nil {
		return err
	}
	for t := range types {
		defs, err := engine.TypeFieldDefs(ctx, tx, p.types[t].info.ID)
		if err != nil {
			return err
		}
		p.types[t].defs = defs
	}
	p.resolveValues()
	if err := p.writeSprints(ctx, tx, runID); err != nil {
		return err
	}
	return rec.flush(ctx, tx, runID)
}

// createRelationTypes crea, se mancano, i tipi di relazione dell'import (blocca, collegato a, duplica).
func (p *plan) createRelationTypes(ctx context.Context, q *importsql.Queries, rec *recorder) error {
	for _, r := range builtinRelations {
		if _, ok := p.relTypes[r.key]; ok {
			continue
		}
		id := db.NewID()
		n, err := q.InsertRelationType(ctx, importsql.InsertRelationTypeParams{ID: id, Key: r.key, OutwardName: r.out, InwardName: r.in, Directed: r.directed})
		if err != nil {
			return err
		}
		if n == 1 {
			p.relTypes[r.key] = id
			rec.add("relation_type", id)
		} else if existing, err := q.GetRelationTypeID(ctx, r.key); err == nil {
			p.relTypes[r.key] = existing
		}
	}
	return nil
}

// createSpace crea, per uno spazio nuovo, un team con il suo spazio di delivery, con la chiave scelta.
func (p *plan) createSpace(ctx context.Context, tx pgx.Tx, adm engine.Actor, rec *recorder) error {
	if p.space.isNew {
		teamID, err := (&architecture.Service{}).CreateTeam(ctx, tx, adm, architecture.TeamInput{Name: p.space.team})
		if err != nil {
			return err
		}
		rec.add("team", teamID)
		spaceID, err := work.EnsureTeamSpace(ctx, tx, adm, work.SpaceInput{TeamID: teamID, Key: p.space.key, Name: p.space.team})
		if err != nil {
			return err
		}
		p.space.id = spaceID
		rec.add("space", spaceID)
	}
	return nil
}

// raiseNextNumber fa partire i numeri nuovi dopo quelli d'origine, se si conservano.
func (p *plan) raiseNextNumber(ctx context.Context, tx pgx.Tx, q *importsql.Queries) error {
	if p.keepNumbers {
		// I numeri nuovi vengono dopo quelli d'origine.
		var max int64
		for _, pi := range p.issues {
			if pi.number > max {
				max = pi.number
			}
		}
		if err := audit.LockChain(ctx, tx); err != nil {
			return err
		}
		if err := q.RaiseSpaceNextNumber(ctx, importsql.RaiseSpaceNextNumberParams{ID: p.space.id, NextNumber: max + 1}); err != nil {
			return err
		}
	}
	return nil
}

// createHolder crea il membro «importato», per le persone senza corrispondenza e come autore di commenti e ore.
func (p *plan) createHolder(ctx context.Context, q *importsql.Queries, rec *recorder) error {
	if p.needHolder && p.holderID == "" {
		id := db.NewID()
		if err := q.InsertServiceMember(ctx, importsql.InsertServiceMemberParams{ID: id, DisplayName: p.holderName}); err != nil {
			return err
		}
		p.holderID = id
		rec.add("member", id)
	}
	return nil
}

// createNewFields crea i campi nuovi usati dal piano, con le loro opzioni.
func (p *plan) createNewFields(ctx context.Context, tx pgx.Tx, eng *engine.Service, adm engine.Actor, types map[string]bool, rec *recorder) error {
	for _, f := range p.fields {
		if !f.isNew || !f.used() {
			continue
		}
		if f.dataType == "enum" && len(f.newOptions) > 500 {
			// Troppe opzioni per un campo a scelta (il limite dell'editor dei campi): testo multiplo.
			p.warnings = append(p.warnings, fmt.Sprintf("«%s» ha %d valori diversi: diventa un campo di testo invece che a scelta", f.name, len(f.newOptions)))
			f.dataType, f.newOptions = "string", nil
		}
		in := engine.FieldInput{Key: &f.key, Name: &f.name, DataType: f.dataType}
		multi := f.multi
		in.Multi = &multi
		help := "Creato dall'import da " + strings.TrimPrefix(p.holderName, "Importato da ") + "."
		in.Help = &help
		for _, o := range f.newOptions {
			in.Options = append(in.Options, engine.OptionInput{Name: o})
		}
		fc, err := eng.CreateField(ctx, tx, adm, in)
		if err != nil {
			return fmt.Errorf("campo «%s»: %w", f.name, err)
		}
		f.id, f.optionSetID, f.newOptions = fc.ID, fc.OptionSetID, nil
		for _, o := range fc.Options {
			f.options[strings.ToLower(o.Name)] = o.ID
			f.optionNames[strings.ToLower(o.Name)] = o.Name
		}
		rec.add("field", f.id)
	}
	return nil
}

// associateFields associa ai tipi importati i campi usati.
func (p *plan) associateFields(ctx context.Context, tx pgx.Tx, eng *engine.Service, adm engine.Actor, types map[string]bool) error {
	for _, f := range p.fields {
		if !f.used() || f.id == "" {
			continue
		}
		for t := range types {
			if f.types[t] {
				continue
			}
			if _, err := eng.AssociateField(ctx, tx, adm, f.key, t, engine.AssocInput{Section: "Importazione"}); err != nil {
				return fmt.Errorf("campo «%s» sul tipo %s: %w", f.name, t, err)
			}
			f.types[t] = true
		}
	}
	return nil
}

// addOptions aggiunge a un campo esistente le opzioni nuove, fino al limite di 500.
func (p *plan) addOptions(ctx context.Context, q *importsql.Queries, rec *recorder, f *fieldMeta) error {
	usage, err := q.GetOptionSetUsage(ctx, *f.optionSetID)
	if err != nil {
		return err
	}
	count, ord := int(usage.Count), usage.NextOrdinal
	for _, name := range f.newOptions {
		if count >= 500 {
			p.warnings = append(p.warnings, fmt.Sprintf("«%s» ha già 500 opzioni: «%s» e i valori successivi non si importano", f.name, name))
			break
		}
		id := db.NewID()
		n, err := q.InsertOption(ctx, importsql.InsertOptionParams{ID: id, OptionSetID: *f.optionSetID, Name: name, Ordinal: ord})
		if err != nil {
			return err
		}
		if n == 0 {
			// Esiste archiviata: si usa quella.
			if id, err = q.GetOptionIDByName(ctx, importsql.GetOptionIDByNameParams{OptionSetID: *f.optionSetID, Name: name}); err != nil {
				return err
			}
		} else {
			rec.add("option", id)
			count++
			ord++
		}
		f.options[strings.ToLower(name)] = id
	}
	f.newOptions = nil
	return nil
}

// resolveValues: nomi delle opzioni → id, e forma salvata in elements.fields.
func (p *plan) resolveValues() {
	for _, pi := range p.issues {
		// Forma salvata in elements.fields: chiavi dei campi scelti dall'utente.
		out := map[string]any{}
		for key, vals := range pi.raw {
			f := p.fields[key]
			if f == nil || f.id == "" {
				continue
			}
			var stored []any
			for _, v := range vals {
				if f.dataType == "enum" {
					id, ok := f.options[strings.ToLower(fmt.Sprint(v))]
					if !ok {
						continue
					}
					v = id
				}
				stored = append(stored, v)
			}
			switch {
			case len(stored) == 0:
			case f.multi:
				out[key] = stored
			default:
				out[key] = stored[0]
			}
		}
		pi.fields = out
	}
}

// writeSprints crea (o aggiorna) gli sprint nello spazio.
func (p *plan) writeSprints(ctx context.Context, tx pgx.Tx, runID string) error {
	if len(p.sprints) == 0 {
		return nil
	}
	st, err := engine.LoadType(ctx, tx, "sprint")
	if err != nil {
		return err
	}
	phase := func(state string) engine.State {
		cat := map[string]string{"planned": "todo", "active": "in_progress", "closed": "done"}[state]
		for _, s := range st.States {
			if s.Category == cat {
				return s
			}
		}
		return st.States[0]
	}
	var version *string
	if st.Process != nil {
		version = &st.Process.VersionID
	}
	var fresh []*pSprint
	for _, s := range p.sprints {
		if !s.existing {
			fresh = append(fresh, s)
		}
	}
	q := importsql.New(tx)
	var first int64
	if len(fresh) > 0 {
		if err := audit.LockChain(ctx, tx); err != nil {
			return err
		}
		if first, err = q.ReserveSpaceNumbers(ctx, importsql.ReserveSpaceNumbersParams{ID: p.space.id, Count: int64(len(fresh))}); err != nil {
			return err
		}
	}
	n := first
	now := time.Now().UTC()
	for _, s := range p.sprints {
		w := sprintWrite{s: s, phase: phase(s.state), typeID: st.ID, number: n, version: version}
		w.resolved, w.started, w.closed = sprintTimes(s, now)
		if err := p.writeSprint(ctx, tx, q, runID, w); err != nil {
			return err
		}
		if !s.existing {
			n++
		}
	}
	return nil
}

// sprintWrite raccoglie ciò che serve a scrivere uno sprint: fase, numero e date calcolate.
type sprintWrite struct {
	s                         *pSprint
	phase                     engine.State
	typeID                    string
	number                    int64
	version                   *string
	resolved, started, closed *time.Time
}

// sprintTimes ricava risoluzione, inizio e chiusura dallo stato: gli sprint chiusi finiscono
// alla data di fine, quelli già iniziati partono dalla data di inizio (o da adesso).
func sprintTimes(s *pSprint, now time.Time) (resolved, started, closed *time.Time) {
	if s.state == "closed" {
		t := now
		if s.end != nil {
			t = *s.end
		}
		resolved, closed = &t, &t
	}
	if s.state != "planned" {
		t := now
		if s.start != nil {
			t = *s.start
		}
		started = &t
	}
	return resolved, started, closed
}

func (p *plan) writeSprint(ctx context.Context, tx pgx.Tx, q *importsql.Queries, runID string, w sprintWrite) error {
	s := w.s
	actor := sqlval.OptionalString(p.actor.MemberID)
	if s.existing {
		if err := q.UpdateSprintElement(ctx, importsql.UpdateSprintElementParams{ID: s.id, Title: s.name, StateID: w.phase.ID, StartAt: s.start,
			DueAt: s.end, ResolvedAt: w.resolved, UpdatedBy: actor}); err != nil {
			return err
		}
		if err := q.UpdateSprintDates(ctx, importsql.UpdateSprintDatesParams{ElementID: s.id, StartedAt: w.started, ClosedAt: w.closed}); err != nil {
			return err
		}
	} else {
		if err := q.InsertSprintElement(ctx, importsql.InsertSprintElementParams{ID: s.id, SpaceID: p.space.id, TypeID: w.typeID, Number: w.number,
			Title: s.name, StateID: w.phase.ID, StartAt: s.start, DueAt: s.end, ResolvedAt: w.resolved, ProcessVersionID: w.version, ActorID: actor}); err != nil {
			return err
		}
		if err := q.InsertSprintDates(ctx, importsql.InsertSprintDatesParams{ElementID: s.id, Goal: s.goal, StartedAt: w.started, ClosedAt: w.closed}); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, s.id, p.actor.MemberID, "import", "created", sprintCreated{Source: p.system, Sprint: s.name, RunID: runID}, nil); err != nil {
			return err
		}
	}
	return q.UpsertSprintOrigin(ctx, importsql.UpsertSprintOriginParams{System: p.system, SourceKey: s.key, TargetID: s.id, RunID: runID})
}

// writeSprintRelations collega gli elementi al loro sprint: al massimo uno per elemento (relazione «pianificato in»).
func (p *plan) writeSprintRelations(ctx context.Context, q *importsql.Queries, batch []*pIssue, rec *recorder) error {
	planned, ok := p.relTypes[work.RelPlannedIn]
	if !ok {
		return nil
	}
	var src, dst, touched []string
	for _, pi := range batch {
		if pi.existing && pi.sprint >= 0 {
			touched = append(touched, pi.id)
		}
		if pi.sprint >= 0 {
			src, dst = append(src, pi.id), append(dst, p.sprints[pi.sprint].id)
		}
	}
	if len(touched) > 0 {
		if err := q.DeletePlannedRelations(ctx, importsql.DeletePlannedRelationsParams{TypeID: planned, SourceIds: touched}); err != nil {
			return err
		}
	}
	if len(src) == 0 {
		return nil
	}
	ids, err := q.InsertPlannedRelations(ctx, importsql.InsertPlannedRelationsParams{TypeID: planned,
		ActorID: sqlval.OptionalString(p.actor.MemberID), Sources: src, Targets: dst})
	if err != nil {
		return err
	}
	for _, id := range ids {
		rec.add("relation", id)
	}
	return nil
}

// writeLinks scrive le relazioni tra elementi (blocca, duplica, collegato a…).
func (p *plan) writeLinks(ctx context.Context, tx pgx.Tx, runID string, links []pLink, rec *recorder) (int, error) {
	var types, src, dst []string
	for _, l := range links {
		t, ok := p.relTypes[l.relType]
		if !ok {
			continue
		}
		a, b := p.linkEnd(l.source, l.sourceID), p.linkEnd(l.target, l.target2)
		if a == "" || b == "" || a == b {
			continue
		}
		types, src, dst = append(types, t), append(src, a), append(dst, b)
	}
	if len(src) == 0 {
		return 0, nil
	}
	ids, err := importsql.New(tx).InsertLinkRelations(ctx, importsql.InsertLinkRelationsParams{ActorID: sqlval.OptionalString(p.actor.MemberID),
		TypeIds: types, Sources: src, Targets: dst})
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		rec.add("relation", id)
	}
	return len(ids), rec.flush(ctx, tx, runID)
}

type commentRow struct {
	pi *pIssue
	c  pComment
}

// writeComments scrive i commenti con autore e data originali.
func (p *plan) writeComments(ctx context.Context, tx pgx.Tx, runID string, list []commentRow) error {
	if len(list) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `create temp table if not exists imp_cm (id uuid, element_id uuid, author_id uuid, body_text text, created_at timestamptz) on commit drop;
		truncate imp_cm`); err != nil {
		return err
	}
	rows := make([][]any, len(list))
	keys, ids := make([]string, len(list)), make([]string, len(list))
	for i, r := range list {
		id := db.NewID()
		author := r.c.author
		if author == nil {
			author = &p.holderID
		}
		rows[i] = []any{uid(id), uid(r.pi.id), uidp(author), r.c.body, r.c.created}
		keys[i], ids[i] = r.c.key, id
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"imp_cm"}, []string{"id", "element_id", "author_id", "body_text", "created_at"}, pgx.CopyFromRows(rows)); err != nil {
		return err
	}
	// Legge la tabella temporanea imp_cm, che sqlc non conosce: resta testuale.
	if _, err := tx.Exec(ctx, `insert into comments (tenant_id, id, element_id, author_id, body, body_text, created_at, updated_at)
		select app_tenant(), id, element_id, author_id, '{"format": "markdown", "mentions": []}'::jsonb, body_text, created_at, created_at from imp_cm`); err != nil {
		return err
	}
	return importsql.New(tx).UpsertCommentOrigins(ctx, importsql.UpsertCommentOriginsParams{System: p.system, RunID: runID, Keys: keys, TargetIds: ids})
}

type worklogRow struct {
	pi *pIssue
	w  pWorklog
}

// writeWorklogs scrive le ore in work_logs; restituisce gli id per il calcolo dei costi.
func (p *plan) writeWorklogs(ctx context.Context, tx pgx.Tx, runID string, list []worklogRow) ([]string, error) {
	if len(list) == 0 {
		return nil, nil
	}
	n := len(list)
	ids, els, members, texts, keys := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	days := make([]time.Time, n)
	mins := make([]int32, n)
	for i, r := range list {
		ids[i], els[i], keys[i] = db.NewID(), r.pi.id, r.w.key
		m := r.w.member
		if m == nil {
			m = &p.holderID
		}
		members[i] = *m
		days[i] = r.w.day
		mins[i] = int32(math.Min(float64(r.w.minutes), 1_000_000))
		// Il testo vuoto diventa NULL nella query (nullif).
		texts[i] = strings.TrimSpace(r.w.text)
	}
	q := importsql.New(tx)
	if err := q.InsertWorkLogs(ctx, importsql.InsertWorkLogsParams{ActorID: sqlval.OptionalString(p.actor.MemberID), Ids: ids, ElementIds: els,
		MemberIds: members, Days: days, Minutes: mins, Texts: texts}); err != nil {
		return nil, err
	}
	err := q.UpsertWorklogOrigins(ctx, importsql.UpsertWorklogOriginsParams{System: p.system, RunID: runID, Keys: keys, TargetIds: ids})
	return ids, err
}

var errTrial = errors.New("prova: nessuna modifica salvata")
