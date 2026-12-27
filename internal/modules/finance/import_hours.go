package finance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/importsheet"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/modules/work"
	"regia/internal/platform/sqlval"
)

// Import CSV delle ore (target work_logs): stesso flusso dei costi (profilo, prova, conferma,
// annullamento), righe diverse. Ogni riga è una registrazione di ore di una persona
// su un elemento, con le stesse regole delle ore inserite a mano: elemento visibile, persona
// del tenant, settimana del timesheet ancora aperta.

// maxDayMinutes: una riga non supera le 24 ore (come l'inserimento normale).
const maxDayMinutes = 24 * 60

func (s *Service) analyzeHours(ctx context.Context, tx pgx.Tx, actor engine.Actor, m Mapping, content string) (*importsheet.Analysis, error) {
	sh, err := importsheet.Open(m, content)
	if err != nil {
		return nil, err
	}
	// Persone del tenant, per email.
	q := structuresql.New(tx)
	memberRows, err := q.MembersByEmail(ctx)
	if err != nil {
		return nil, err
	}
	people := map[string]hoursPerson{}
	for _, m := range memberRows {
		people[m.Email] = hoursPerson{m.ID, m.DisplayName}
	}
	hi := &hoursImport{s: s, ctx: ctx, tx: tx, actor: actor, m: m, q: q, sh: sh, people: people,
		elements: map[string]*engine.Element{}, roles: map[string]*string{}, open: map[string]string{},
		layout: importsheet.DateLayouts[m.DateFormat], refs: map[string]bool{}}
	a := &importsheet.Analysis{}
	err = sh.Each(a, func(line int, get func(f string) string, fail func(field, msg string)) error {
		return hi.row(a, line, get, fail)
	})
	if err != nil {
		return nil, err
	}
	// Ore già importate (anche da file precedenti).
	if len(a.Rows) > 0 {
		if err := hi.markImported(a); err != nil {
			return nil, err
		}
	}
	for _, r := range a.Rows {
		if r.Duplicate {
			a.Duplicates++
		}
	}
	return a, nil
}

// hoursPerson è l'identità di una persona del tenant trovata per email.
type hoursPerson struct{ id, name string }

// hoursImport tiene lo stato dell'analisi del file delle ore: le cache di elementi, ruoli e settimane già controllate
// e i riferimenti visti, per non rileggere dal database la stessa cosa a ogni riga.
type hoursImport struct {
	s        *Service
	ctx      context.Context
	tx       pgx.Tx
	actor    engine.Actor
	m        Mapping
	q        *structuresql.Queries
	sh       *importsheet.Sheet
	people   map[string]hoursPerson
	elements map[string]*engine.Element
	roles    map[string]*string // spazio|persona → ruolo nel team
	open     map[string]string  // persona|settimana → errore ("" = aperta)
	layout   string
	refs     map[string]bool
}

// row analizza una riga del file: se valida la aggiunge all'analisi, altrimenti segnala gli errori con fail.
func (hi *hoursImport) row(a *importsheet.Analysis, line int, get func(f string) string, fail func(field, msg string)) error {
	var p importsheet.ParsedRow
	p.Row = line
	ok := true
	el, err := hi.lookupElement(strings.ToUpper(get("element")), fail)
	if err != nil {
		return err
	}
	if el == nil {
		ok = false
	} else {
		p.ElementID, p.ElementKey = el.ID, el.Key
	}
	// Persona.
	email := strings.ToLower(get("member"))
	if pe, found := hi.people[email]; found {
		p.MemberID, p.Person = pe.id, pe.name
	} else {
		fail("member", fmt.Sprintf("la persona %q non è un membro dell'organizzazione", email))
		ok = false
	}
	if !hi.rowValues(&p, get, fail) {
		ok = false
	}
	if !ok {
		return nil
	}
	if msg, err := hi.dayOpenMessage(&p); err != nil {
		return err
	} else if msg != "" {
		fail("work_date", msg)
		return nil
	}
	if err := hi.snapshotRole(&p, el); err != nil {
		return err
	}
	// Riferimento per l'idempotenza.
	if ref := get("source_ref"); ref != "" {
		p.SourceRef = "ref:" + ref
	} else {
		sum := sha256.Sum256([]byte(strings.Join([]string{p.ElementID, p.MemberID, p.EntryDate, fmt.Sprint(p.Minutes),
			p.ActivityType, p.Description}, "\x1f")))
		p.SourceRef = "sha:" + hex.EncodeToString(sum[:16])
	}
	if hi.refs[p.SourceRef] {
		p.Duplicate = true
	}
	hi.refs[p.SourceRef] = true
	a.Rows = append(a.Rows, p)
	return nil
}

// lookupElement trova l'elemento della riga (con cache) e segnala con fail se non esiste o non è visibile; nil in quel caso.
func (hi *hoursImport) lookupElement(key string, fail func(field, msg string)) (*engine.Element, error) {
	var el *engine.Element
	if key != "" {
		var seen bool
		if el, seen = hi.elements[key]; !seen {
			if e, err := hi.s.eng.Get(hi.ctx, hi.tx, hi.actor, key); err == nil {
				el = e
			} else if !errors.Is(err, engine.ErrNotFound) {
				return nil, err
			}
			hi.elements[key] = el
		}
	}
	if el == nil {
		fail("element", fmt.Sprintf("attività o elemento %q inesistente o non visibile", key))
	}
	return el, nil
}

// rowValues legge e controlla data, durata, tipo di attività, capitalizzabile e testo; false se qualcosa non va.
func (hi *hoursImport) rowValues(p *importsheet.ParsedRow, get func(f string) string, fail func(field, msg string)) bool {
	ok := true
	// Data.
	if d, err := time.Parse(hi.layout, get("work_date")); err != nil {
		fail("work_date", fmt.Sprintf("data %q non valida (formato %s)", get("work_date"), importsheet.DateFormatName(hi.m.DateFormat)))
		ok = false
	} else {
		p.Date, p.EntryDate = d, d.Format(time.DateOnly)
	}
	// Ore (decimali) o minuti: una sola delle due colonne è mappata.
	mf := "hours"
	if hi.sh.HasColumn("minutes") {
		mf = "minutes"
	}
	switch n, err := importsheet.ParseDuration(mf, get(mf), hi.m.Decimal); {
	case err != nil:
		fail(mf, err.Error())
		ok = false
	case n <= 0:
		fail(mf, "le ore devono essere maggiori di zero")
		ok = false
	case n > maxDayMinutes:
		fail(mf, "una riga non supera le 24 ore")
		ok = false
	default:
		p.Minutes = n
	}
	// Tipo di attività, capitalizzabile, testo.
	p.ActivityType = get("activity_type")
	if p.ActivityType == "" {
		p.ActivityType = "work"
	}
	if len(p.ActivityType) > 60 {
		fail("activity_type", "tipo di attività troppo lungo (massimo 60 caratteri)")
		ok = false
	}
	switch strings.ToLower(get("capitalizable")) {
	case "", "no", "n", "false", "0":
	case "si", "sì", "s", "yes", "y", "true", "1":
		p.Capitalizable = true
	default:
		fail("capitalizable", "valore non riconosciuto (sì o no)")
		ok = false
	}
	p.Description = get("text")
	if len(p.Description) > 1000 {
		fail("text", "testo troppo lungo (massimo 1000 caratteri)")
		ok = false
	}
	return ok
}

// dayOpenMessage dice perché la settimana del timesheet della riga non accetta ore ("" se è ancora aperta); il verdetto si ricorda per settimana.
func (hi *hoursImport) dayOpenMessage(p *importsheet.ParsedRow) (string, error) {
	wk := p.MemberID + "|" + p.EntryDate
	msg, done := hi.open[wk]
	if !done {
		if err := work.CheckDayOpen(hi.ctx, hi.tx, p.MemberID, p.Date); err != nil {
			var ve *engine.ValidationError
			if !errors.As(err, &ve) {
				return "", err
			}
			msg = ve.Msg
		}
		hi.open[wk] = msg
	}
	return msg, nil
}

// snapshotRole fotografa il ruolo con cui la persona ha lavorato (quello nel team dello spazio), come nelle ore normali.
func (hi *hoursImport) snapshotRole(p *importsheet.ParsedRow, el *engine.Element) error {
	rk := el.SpaceID + "|" + p.MemberID
	role, seen := hi.roles[rk]
	if !seen {
		var err error
		if role, err = hi.q.TeamRoleOf(hi.ctx, structuresql.TeamRoleOfParams{SpaceID: &el.SpaceID, MemberID: p.MemberID}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		hi.roles[rk] = role
	}
	p.RoleKey = role
	return nil
}

// markImported segna come duplicate le righe i cui riferimenti risultano già importati da file precedenti.
func (hi *hoursImport) markImported(a *importsheet.Analysis) error {
	all := make([]string, 0, len(hi.refs))
	for r := range hi.refs {
		all = append(all, r)
	}
	found, err := hi.q.ImportedHourRefs(hi.ctx, all)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for _, r := range found {
		existing[sqlval.Deref(r)] = true
	}
	for i := range a.Rows {
		if existing[a.Rows[i].SourceRef] {
			a.Rows[i].Duplicate = true
		}
	}
	return nil
}

// insertHours scrive le ore nuove in un solo insert; i riferimenti già presenti sono
// ignorati. Poi calcola il costo delle ore appena scritte, se le impostazioni hanno la
// categoria dei costi del lavoro.
func (s *Service) insertHours(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, rows []importsheet.ParsedRow) (int64, error) {
	p := structuresql.InsertImportedHoursParams{RunID: runID, CreatedBy: sqlval.OptionalString(actor.MemberID)}
	for _, r := range rows {
		if r.Duplicate {
			continue
		}
		p.Elements, p.Members, p.Refs, p.Activities = append(p.Elements, r.ElementID), append(p.Members, r.MemberID), append(p.Refs, r.SourceRef), append(p.Activities, r.ActivityType)
		p.Texts, p.Dates = append(p.Texts, r.Description), append(p.Dates, r.Date)
		p.Roles, p.RoleNulls = append(p.Roles, sqlval.Deref(r.RoleKey)), append(p.RoleNulls, r.RoleKey == nil)
		p.Minutes, p.Caps = append(p.Minutes, int32(r.Minutes)), append(p.Caps, r.Capitalizable)
	}
	if len(p.Elements) == 0 {
		return 0, nil
	}
	// I ruoli mancanti viaggiano con un array di indicatori: un array di testo tipizzato non ammette elementi nulli.
	ids, err := structuresql.New(tx).InsertImportedHours(ctx, p)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if st, err := GetSettings(ctx, tx); err != nil {
		return 0, err
	} else if st.LaborCategoryID != nil {
		if _, err := s.recompute(ctx, tx, actor, workLogScope{ids: ids}); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), nil
}
