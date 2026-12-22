package finance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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

// validateHours controlla la mappatura delle ore; seen sono i campi con una colonna.
func (m *Mapping) validateHours(seen map[string]bool) error {
	if !seen["work_date"] {
		return engine.Required("mapping.columns", "manca la colonna per il campo %q", hoursFields["work_date"])
	}
	if !seen["element"] && m.Defaults["element"] == "" {
		return engine.Required("mapping.columns", "serve la colonna dell'attività o dell'elemento o una chiave di default")
	}
	if !seen["member"] && m.Defaults["member"] == "" {
		return engine.Required("mapping.columns", "serve la colonna della persona o un'email di default")
	}
	if seen["hours"] == seen["minutes"] {
		return engine.InvalidCode("validation.finance.mapping_hours_or_minutes", "mapping.columns", "mappa una sola colonna tra ore e minuti")
	}
	return nil
}

// parseHours legge le ore ("1,5", "0.25", "1h30", "1:30") e restituisce i minuti.
// decimal è il separatore decimale del profilo ("," di default).
func parseHours(v, decimal string) (int, error) {
	orig := v
	if strings.ContainsAny(v, ":hHmMgG") { // durata scritta a mano
		n, err := work.ParseMinutes(v)
		if err != nil {
			return 0, fmt.Errorf("ore %q non valide", orig)
		}
		return n, nil
	}
	if decimal == "" {
		decimal = ","
	}
	v = strings.NewReplacer(" ", "", " ", "", "'", "").Replace(v)
	if decimal == "," {
		v = strings.ReplaceAll(strings.ReplaceAll(v, ".", ""), ",", ".")
	} else {
		v = strings.ReplaceAll(v, ",", "")
	}
	r, ok := new(big.Rat).SetString(v)
	if v == "" || !ok {
		return 0, fmt.Errorf("ore %q non valide", orig)
	}
	r.Mul(r, big.NewRat(60, 1))
	f, _ := r.Float64()
	if f > 1e9 || f < -1e9 {
		return 0, fmt.Errorf("ore %q fuori misura", orig)
	}
	if f < 0 {
		return int(f - 0.5), nil
	}
	return int(f + 0.5), nil
}

func (s *Service) analyzeHours(ctx context.Context, tx pgx.Tx, actor engine.Actor, m Mapping, content string) (*analysis, error) {
	sh, err := openSheet(m, content)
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
		layout: dateLayouts[m.DateFormat], refs: map[string]bool{}}
	a := &analysis{}
	err = sh.each(a, func(line int, get func(f string) string, fail func(field, msg string)) error {
		return hi.row(a, line, get, fail)
	})
	if err != nil {
		return nil, err
	}
	// Ore già importate (anche da file precedenti).
	if len(a.rows) > 0 {
		if err := hi.markImported(a); err != nil {
			return nil, err
		}
	}
	for _, r := range a.rows {
		if r.Duplicate {
			a.duplicates++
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
	sh       *sheet
	people   map[string]hoursPerson
	elements map[string]*engine.Element
	roles    map[string]*string // spazio|persona → ruolo nel team
	open     map[string]string  // persona|settimana → errore ("" = aperta)
	layout   string
	refs     map[string]bool
}

// row analizza una riga del file: se valida la aggiunge all'analisi, altrimenti segnala gli errori con fail.
func (hi *hoursImport) row(a *analysis, line int, get func(f string) string, fail func(field, msg string)) error {
	var p parsedRow
	p.Row = line
	ok := true
	el, err := hi.lookupElement(strings.ToUpper(get("element")), fail)
	if err != nil {
		return err
	}
	if el == nil {
		ok = false
	} else {
		p.elementID, p.ElementKey = el.ID, el.Key
	}
	// Persona.
	email := strings.ToLower(get("member"))
	if pe, found := hi.people[email]; found {
		p.memberID, p.Person = pe.id, pe.name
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
		sum := sha256.Sum256([]byte(strings.Join([]string{p.elementID, p.memberID, p.EntryDate, fmt.Sprint(p.Minutes),
			p.ActivityType, p.Description}, "\x1f")))
		p.SourceRef = "sha:" + hex.EncodeToString(sum[:16])
	}
	if hi.refs[p.SourceRef] {
		p.Duplicate = true
	}
	hi.refs[p.SourceRef] = true
	a.rows = append(a.rows, p)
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
func (hi *hoursImport) rowValues(p *parsedRow, get func(f string) string, fail func(field, msg string)) bool {
	ok := true
	// Data.
	if d, err := time.Parse(hi.layout, get("work_date")); err != nil {
		fail("work_date", fmt.Sprintf("data %q non valida (formato %s)", get("work_date"), dateFormatName(hi.m.DateFormat)))
		ok = false
	} else {
		p.date, p.EntryDate = d, d.Format(time.DateOnly)
	}
	// Ore (decimali) o minuti: una sola delle due colonne è mappata.
	mf := "hours"
	if _, isMin := hi.sh.fieldCol["minutes"]; isMin {
		mf = "minutes"
	}
	switch n, err := parseDuration(mf, get(mf), hi.m.Decimal); {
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
		p.capitalizable = true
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
func (hi *hoursImport) dayOpenMessage(p *parsedRow) (string, error) {
	wk := p.memberID + "|" + p.EntryDate
	msg, done := hi.open[wk]
	if !done {
		if err := work.CheckDayOpen(hi.ctx, hi.tx, p.memberID, p.date); err != nil {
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
func (hi *hoursImport) snapshotRole(p *parsedRow, el *engine.Element) error {
	rk := el.SpaceID + "|" + p.memberID
	role, seen := hi.roles[rk]
	if !seen {
		var err error
		if role, err = hi.q.TeamRoleOf(hi.ctx, structuresql.TeamRoleOfParams{SpaceID: &el.SpaceID, MemberID: p.memberID}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		hi.roles[rk] = role
	}
	p.roleKey = role
	return nil
}

// markImported segna come duplicate le righe i cui riferimenti risultano già importati da file precedenti.
func (hi *hoursImport) markImported(a *analysis) error {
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
	for i := range a.rows {
		if existing[a.rows[i].SourceRef] {
			a.rows[i].Duplicate = true
		}
	}
	return nil
}

// parseDuration legge la durata di una riga: ore (decimali o scritte a mano) o minuti interi.
func parseDuration(field, v, decimal string) (int, error) {
	if field == "hours" {
		return parseHours(v, decimal)
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("minuti %q non validi", v)
	}
	return n, nil
}

// insertHours scrive le ore nuove in un solo insert; i riferimenti già presenti sono
// ignorati. Poi calcola il costo delle ore appena scritte, se le impostazioni hanno la
// categoria dei costi del lavoro.
func (s *Service) insertHours(ctx context.Context, tx pgx.Tx, actor engine.Actor, runID string, rows []parsedRow) (int64, error) {
	p := structuresql.InsertImportedHoursParams{RunID: runID, CreatedBy: sqlval.OptionalString(actor.MemberID)}
	for _, r := range rows {
		if r.Duplicate {
			continue
		}
		p.Elements, p.Members, p.Refs, p.Activities = append(p.Elements, r.elementID), append(p.Members, r.memberID), append(p.Refs, r.SourceRef), append(p.Activities, r.ActivityType)
		p.Texts, p.Dates = append(p.Texts, r.Description), append(p.Dates, r.date)
		p.Roles, p.RoleNulls = append(p.Roles, sqlval.Deref(r.roleKey)), append(p.RoleNulls, r.roleKey == nil)
		p.Minutes, p.Caps = append(p.Minutes, int32(r.Minutes)), append(p.Caps, r.capitalizable)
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
