package architecture

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/audit"
)

// Import del catalogo applicativo da CSV (export di un CMDB o foglio di calcolo).
// Colonne riconosciute (intestazione obbligatoria, italiano o inglese, ordine libero):
//
//	codice, nome, descrizione, criticita, funzione_critica, classificazione_dati,
//	hosting, rto_minuti, rpo_minuti, team, asset, origine
//
// origine (facoltativa): «sviluppata da noi» (internal) o «di terze parti» (third_party); vuota = non cambia.
//
// Il codice identifica l'applicazione: se esiste si aggiorna; se non esiste ma il nome è già in
// catalogo si aggiorna quella (il codice si corregge così, senza doppioni); altrimenti si crea.
// classificazione_dati: i tipi di dati separati da "," o "|" (personali, particolari, giudiziari,
// finanziari, credenziali, nessuno).
// "team" crea il team se manca; "asset" (più nomi separati da "|") crea gli asset
// mancanti e li collega con "composto da". Separatore ";" o "," rilevato dalla prima riga.

// ErrDryRun fa annullare la transazione della prova senza errore per l'utente.
var ErrDryRun = errors.New("prova: nessuna modifica salvata")

// ImportRow è l'esito di una riga dell'importazione delle applicazioni; Outcome è created, updated o error.
type ImportRow struct {
	Line    int    `json:"line"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Outcome string `json:"outcome"` // created | updated | error
	Message string `json:"message,omitempty"`
}

// importAudit è il contenuto della traccia di un'importazione.
type importAudit struct {
	Created int  `json:"created"`
	Updated int  `json:"updated"`
	Errors  int  `json:"errors"`
	DryRun  bool `json:"dry_run"`
}

// ImportReport è l'esito dell'importazione delle applicazioni da CSV: i totali, i team e gli asset creati lungo la strada e una riga per applicazione.
type ImportReport struct {
	DryRun        bool        `json:"dry_run"`
	Created       int         `json:"created"`
	Updated       int         `json:"updated"`
	Errors        int         `json:"errors"`
	TeamsCreated  []string    `json:"teams_created"`
	AssetsCreated []string    `json:"assets_created"`
	Rows          []ImportRow `json:"rows"`
}

var headerAliases = map[string]string{
	"codice": "code", "code": "code", "id": "code",
	"nome": "name", "name": "name", "applicazione": "name", "application": "name",
	"descrizione": "description", "description": "description",
	"criticita": "criticality", "criticità": "criticality", "criticality": "criticality",
	"funzione_critica": "critical", "critical_function": "critical", "funzione critica": "critical",
	"classificazione_dati": "data", "data_classification": "data", "classificazione dati": "data", "dati": "data", "data": "data",
	"hosting":    "hosting",
	"rto_minuti": "rto", "rto": "rto", "rto_minutes": "rto",
	"rpo_minuti": "rpo", "rpo": "rpo", "rpo_minutes": "rpo",
	"team": "team", "team_owner": "team", "owner": "team",
	"asset": "asset", "assets": "asset", "asset_logici": "asset",
	"origine": "origin", "origin": "origin",
}

const maxImportRows = 5000

// ImportApplications importa applicazioni da CSV (al massimo 5000 righe; separatore «;» o «,» riconosciuto dalla prima riga); serve PermWrite.
// Un errore su una riga non ferma le altre. Con dryRun fa la prova senza salvare.
func (s *Service) ImportApplications(ctx context.Context, tx pgx.Tx, actor engine.Actor, data string, dryRun bool) (*ImportReport, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	r, cols, err := openImportCSV(data)
	if err != nil {
		return nil, err
	}
	rep := &ImportReport{DryRun: dryRun, TeamsCreated: []string{}, AssetsCreated: []string{}, Rows: []ImportRow{}}
	line := 1
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line++
		if err != nil {
			rep.Rows = append(rep.Rows, ImportRow{Line: line, Outcome: "error", Message: err.Error()})
			rep.Errors++
			continue
		}
		if len(rep.Rows) >= maxImportRows {
			return nil, engine.InvalidParams("validation.architecture.import_too_many_rows", "csv", map[string]any{"max": maxImportRows}, "troppe righe (massimo %d per import)", maxImportRows)
		}
		if strings.Join(rec, "") == "" {
			continue
		}
		if err := s.importRecord(ctx, tx, actor, line, cols, rec, rep); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "application.import", EntityType: AppType,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		importAudit{Created: rep.Created, Updated: rep.Updated, Errors: rep.Errors, DryRun: dryRun}); err != nil {
		return nil, err
	}
	if dryRun {
		return rep, ErrDryRun
	}
	return rep, nil
}

// openImportCSV prepara il lettore (BOM, separatore) e mappa le colonne del file sui campi noti.
func openImportCSV(data string) (*csv.Reader, map[string]int, error) {
	data = strings.TrimPrefix(data, "\ufeff") // BOM di Excel
	first, _, _ := strings.Cut(data, "\n")
	r := csv.NewReader(strings.NewReader(data))
	if strings.Count(first, ";") > strings.Count(first, ",") {
		r.Comma = ';'
	}
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	header, err := r.Read()
	if err != nil {
		return nil, nil, engine.InvalidParams("validation.architecture.csv_unreadable", "csv", map[string]any{"detail": err}, "file vuoto o non leggibile: %v", err)
	}
	cols := map[string]int{}
	for i, h := range header {
		key, ok := headerAliases[strings.ToLower(strings.TrimSpace(h))]
		if !ok {
			return nil, nil, engine.InvalidValue("csv", "colonna %q non riconosciuta (codice, nome, descrizione, criticita, funzione_critica, classificazione_dati, hosting, rto_minuti, rpo_minuti, team, asset, origine)", h)
		}
		cols[key] = i
	}
	if _, ok := cols["name"]; !ok {
		return nil, nil, engine.Required("csv", "manca la colonna \"nome\"")
	}
	return r, cols, nil
}

// importRecord importa una riga non vuota e ne registra l'esito nel resoconto.
func (s *Service) importRecord(ctx context.Context, tx pgx.Tx, actor engine.Actor, line int, cols map[string]int, rec []string, rep *ImportReport) error {
	get := func(k string) string {
		if i, ok := cols[k]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	row := ImportRow{Line: line, Code: get("code"), Name: get("name")}
	// Ogni riga in un savepoint: una riga sbagliata non annulla le altre.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	outcome, teams, assets, err := s.importRow(ctx, sp, actor, get)
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *engine.ValidationError
		if !errors.As(err, &ve) {
			return err
		}
		row.Outcome, row.Message = "error", ve.Error()
		rep.Errors++
	} else {
		if err := sp.Commit(ctx); err != nil {
			return err
		}
		row.Outcome = outcome
		rep.TeamsCreated = append(rep.TeamsCreated, teams...)
		rep.AssetsCreated = append(rep.AssetsCreated, assets...)
		if outcome == "created" {
			rep.Created++
		} else {
			rep.Updated++
		}
	}
	rep.Rows = append(rep.Rows, row)
	return nil
}

// importRowInput legge la riga in un ApplicationInput; crea il team se non esiste e ne riporta il nome.
func importRowInput(ctx context.Context, tx pgx.Tx, actor engine.Actor, get func(string) string) (in ApplicationInput, teams []string, err error) {
	name := get("name")
	if name == "" {
		return in, nil, engine.Required("nome", "manca il nome")
	}
	in = ApplicationInput{Name: &name}
	set := func(k string, dst **string) {
		if v := get(k); v != "" {
			*dst = &v
		}
	}
	set("description", &in.Description)
	set("code", &in.Code)
	set("criticality", &in.Criticality)
	set("data", &in.DataClassification)
	set("hosting", &in.Hosting)
	set("origin", &in.Origin)
	if v := strings.ToLower(get("critical")); v != "" {
		b := v == "sì" || v == "si" || v == "yes" || v == "true" || v == "1" || v == "x"
		if !b && v != "no" && v != "false" && v != "0" {
			return in, nil, engine.InvalidValue("funzione_critica", "valore %q non valido (sì o no)", v)
		}
		in.CriticalFunction = &b
	}
	for k, dst := range map[string]**int{"rto": &in.RTOMinutes, "rpo": &in.RPOMinutes} {
		if v := get(k); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return in, nil, engine.InvalidParams("validation.architecture.minutes_not_number", k, map[string]any{"value": v}, "%q non è un numero di minuti", v)
			}
			*dst = &n
		}
	}
	if t := get("team"); t != "" {
		id, err := teamByName(ctx, tx, t)
		if err != nil {
			return in, nil, err
		}
		if id == "" {
			if id, err = createTeam(ctx, tx, actor, TeamInput{Name: t}); err != nil {
				return in, nil, err
			}
			teams = append(teams, t)
		}
		in.TeamID = &id
	}
	return in, teams, nil
}

// importRowAssets collega l'applicazione agli asset elencati, creando quelli che mancano.
func (s *Service) importRowAssets(ctx context.Context, tx pgx.Tx, actor engine.Actor, list, appID string) (assets []string, err error) {
	for _, an := range strings.Split(list, "|") {
		an = strings.TrimSpace(an)
		if an == "" {
			continue
		}
		id, err := assetByName(ctx, tx, an)
		if err != nil {
			return nil, err
		}
		if id == "" {
			if id, err = s.createAsset(ctx, tx, actor, AssetInput{Name: an}); err != nil {
				return nil, fmt.Errorf("asset %q: %w", an, err)
			}
			assets = append(assets, an)
		}
		if err := s.AddComponent(ctx, tx, actor, id, appID, RelComposedOf); err != nil {
			return nil, err
		}
	}
	return assets, nil
}

func (s *Service) importRow(ctx context.Context, tx pgx.Tx, actor engine.Actor, get func(string) string) (outcome string, teams, assets []string, err error) {
	fail := func(e error) (string, []string, []string, error) { return "", nil, nil, e }
	in, teams, err := importRowInput(ctx, tx, actor, get)
	if err != nil {
		return fail(err)
	}
	name := get("name")
	appID, err := appByCode(ctx, tx, in.Code)
	if err != nil {
		return fail(err)
	}
	// Codice nuovo (o assente) ma nome già in catalogo: è la stessa applicazione, con il codice
	// corretto o non ancora assegnato. Si aggiorna invece di crearne un doppione. Se il nome è di più applicazioni si chiede il codice.
	if appID == "" {
		if appID, err = appByName(ctx, tx, name); err != nil {
			return fail(err)
		}
	}
	if appID == "" {
		app, err := s.CreateApplication(ctx, tx, actor, in)
		if err != nil {
			return fail(err)
		}
		appID, outcome = app.ID, "created"
	} else {
		if _, err := s.UpdateApplication(ctx, tx, actor, appID, in); err != nil {
			return fail(err)
		}
		outcome = "updated"
	}
	assets, err = s.importRowAssets(ctx, tx, actor, get("asset"), appID)
	if err != nil {
		return fail(err)
	}
	return outcome, teams, assets, nil
}

// appByName: l'applicazione con quel nome (maiuscole a parte), "" se non c'è. Errore se il nome è
// di più applicazioni: allora serve il codice.
// appByCode cerca l'applicazione per codice, senza distinguere maiuscole: vuoto se il codice manca o non esiste.
func appByCode(ctx context.Context, tx pgx.Tx, code *string) (string, error) {
	if code == nil {
		return "", nil
	}
	id, err := archsql.New(tx).ApplicationByCode(ctx, *code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func appByName(ctx context.Context, tx pgx.Tx, name string) (string, error) {
	ids, err := archsql.New(tx).ApplicationsByName(ctx, strings.TrimSpace(name))
	if err != nil {
		return "", err
	}
	switch len(ids) {
	case 0:
		return "", nil
	case 1:
		return ids[0], nil
	}
	return "", engine.InvalidParams("validation.architecture.name_ambiguous", "nome", map[string]any{"name": name},
		"più applicazioni si chiamano %q: indica il codice", name)
}
