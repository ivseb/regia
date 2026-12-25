package admin

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/idpsql"
	"regia/internal/platform/admin/internal/rolesql"
	"regia/internal/platform/db"
)

// Importazione dei gruppi da un file CSV: nome, ruoli e provenienza delle persone. Aggiunge soltanto: un gruppo che c'è
// già si riconosce dal nome e non perde i ruoli che ha.

// groupColumns: le intestazioni riconosciute, in italiano e in inglese.
var groupColumns = map[string]string{
	"gruppo": "name", "group": "name", "nome": "name", "name": "name",
	"ruoli": "roles", "ruolo": "roles", "roles": "roles", "role": "roles",
	"gruppo aziendale": "corporate", "gruppo_aziendale": "corporate", "corporate group": "corporate", "corporate_group": "corporate",
	"reparto": "unit", "unità": "unit", "unita": "unit", "department": "unit", "unit": "unit",
}

const maxGroupImportRows = 500

// GroupImportRow è l'esito di una riga del file.
type GroupImportRow struct {
	Line  int    `json:"line"`
	Group string `json:"group"`
	// Action: create, update, unchanged o error.
	Action string `json:"action"`
	// Roles, Corporate e Unit: solo ciò che la riga aggiunge o cambia.
	Roles     []string `json:"roles"`
	Corporate string   `json:"corporate"`
	Unit      string   `json:"unit"`
	// Leaving: quante persone escono dal gruppo perché cambia la provenienza.
	Leaving int               `json:"leaving"`
	Error   *GroupImportError `json:"error"`
}

// GroupImportError è il motivo per cui una riga non si può importare, con gli stessi codici delle altre risposte.
type GroupImportError struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Params  ErrorParams `json:"params"`
}

// GroupImportReport è l'esito dell'importazione: Applied dice se è stata applicata o era l'anteprima.
type GroupImportReport struct {
	SHA256    string           `json:"sha256"`
	Rows      []GroupImportRow `json:"rows"`
	Create    int              `json:"create"`
	Update    int              `json:"update"`
	Unchanged int              `json:"unchanged"`
	Errors    int              `json:"errors"`
	Applied   bool             `json:"applied"`
}

type groupImportPayload struct {
	SHA256 string `json:"sha256"`
	Create int    `json:"create"`
	Update int    `json:"update"`
}

type groupLine struct {
	line                  int
	name, corporate, unit string
	roles                 []string
}

func importInvalid(code, msg string, params ErrorParams) error {
	return &Error{Status: 422, Code: code, Field: "csv", Msg: msg, Params: params}
}

func groupCSVReader(data string) *csv.Reader {
	r := csv.NewReader(strings.NewReader(data))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	first, _, _ := strings.Cut(data, "\n")
	for _, sep := range []rune{';', '\t'} {
		if strings.ContainsRune(first, sep) {
			r.Comma = sep
			break
		}
	}
	return r
}

func parseGroupCSV(data string) ([]groupLine, error) {
	r := groupCSVReader(strings.TrimPrefix(data, "\ufeff"))
	head, err := r.Read()
	if err != nil {
		return nil, importInvalid("validation.groups.csv_empty", "Il file è vuoto o non si legge.", nil)
	}
	cols := map[int]string{}
	named := false
	for i, h := range head {
		cols[i] = groupColumns[strings.ToLower(strings.TrimSpace(h))]
		named = named || cols[i] == "name"
	}
	if !named {
		return nil, importInvalid("validation.groups.csv_header", "Nella prima riga serve la colonna «gruppo».", nil)
	}
	out := []groupLine{}
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line, _ := r.FieldPos(0)
		if err != nil {
			return nil, importInvalid("validation.groups.csv_row", fmt.Sprintf("La riga %d del file non si legge.", line), ErrorParams{"row": line})
		}
		if g := groupLineOf(rec, cols, line); g != nil {
			out = append(out, *g)
		}
		if len(out) > maxGroupImportRows {
			return nil, importInvalid("validation.groups.csv_too_many", fmt.Sprintf("Al massimo %d gruppi per file.", maxGroupImportRows), ErrorParams{"max": maxGroupImportRows})
		}
	}
	if len(out) == 0 {
		return nil, importInvalid("validation.groups.csv_empty", "Il file è vuoto o non si legge.", nil)
	}
	return out, nil
}

// groupLineOf legge una riga; nil se è vuota.
func groupLineOf(rec []string, cols map[int]string, line int) *groupLine {
	g := groupLine{line: line}
	empty := true
	for i, v := range rec {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		empty = false
		switch cols[i] {
		case "name":
			g.name = cleanName(v, 120)
		case "corporate":
			g.corporate = v
		case "unit":
			g.unit = v
		case "roles":
			for _, r := range strings.FieldsFunc(v, func(c rune) bool { return c == ',' || c == '|' }) {
				if r = strings.TrimSpace(r); r != "" {
					g.roles = append(g.roles, r)
				}
			}
		}
	}
	if empty {
		return nil
	}
	return &g
}

// errPreviewOnly annulla la transazione dell'anteprima: così anteprima e conferma passano dalle stesse regole.
var errPreviewOnly = errors.New("solo anteprima")

// ImportGroups legge il file e applica le righe. Con apply = false annulla tutto e restituisce che cosa succederebbe;
// con apply = true serve l'impronta del file visto in anteprima, e una sola riga con un errore ferma tutto.
func (s *Service) ImportGroups(ctx context.Context, a Actor, data, sha string, apply bool) (*GroupImportReport, error) {
	sum := sha256.Sum256([]byte(data))
	rep := &GroupImportReport{SHA256: hex.EncodeToString(sum[:]), Rows: []GroupImportRow{}}
	if apply && sha != rep.SHA256 {
		return nil, importInvalid("validation.groups.csv_changed", "Il file è diverso da quello visto in anteprima: sceglilo di nuovo.", nil)
	}
	lines, err := parseGroupCSV(data)
	if err != nil {
		return nil, err
	}
	err = s.tx(ctx, a, func(tx pgx.Tx) error {
		if err := importLines(ctx, tx, a, lines, rep); err != nil {
			return err
		}
		if !apply {
			return errPreviewOnly
		}
		if rep.Errors > 0 {
			return importInvalid("validation.groups.csv_errors", "Ci sono righe con errori: correggi il file e sceglilo di nuovo.", ErrorParams{"n": rep.Errors})
		}
		rep.Applied = true
		return a.audit(ctx, tx, "group.import", "group", "", groupImportPayload{SHA256: rep.SHA256, Create: rep.Create, Update: rep.Update})
	})
	if err != nil && !errors.Is(err, errPreviewOnly) {
		return nil, err
	}
	return rep, nil
}

func importLines(ctx context.Context, tx pgx.Tx, a Actor, lines []groupLine, rep *GroupImportReport) error {
	roles, err := rolesql.New(tx).OrganizationRoles(ctx)
	if err != nil {
		return err
	}
	for _, l := range lines {
		row := GroupImportRow{Line: l.line, Group: l.name, Roles: []string{}}
		// Ogni riga in un punto di ripristino: un errore non ferma la lettura delle altre.
		sp, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		err = importLine(ctx, sp, a, l, roles, &row)
		var known *Error
		switch {
		case errors.As(err, &known):
			if err := sp.Rollback(ctx); err != nil {
				return err
			}
			row = GroupImportRow{Line: l.line, Group: l.name, Action: "error", Roles: []string{},
				Error: &GroupImportError{Code: known.Code, Message: known.Msg, Params: known.Params}}
			rep.Errors++
		case err != nil:
			return err
		default:
			if err := sp.Commit(ctx); err != nil {
				return err
			}
			switch row.Action {
			case "create":
				rep.Create++
			case "update":
				rep.Update++
			default:
				rep.Unchanged++
			}
		}
		rep.Rows = append(rep.Rows, row)
	}
	return nil
}

func importLine(ctx context.Context, tx pgx.Tx, a Actor, l groupLine, roles []rolesql.OrganizationRolesRow, row *GroupImportRow) error {
	if l.name == "" {
		return importInvalid("validation.groups.name_missing", "Manca il nome del gruppo.", nil)
	}
	if l.corporate != "" && l.unit != "" {
		return importInvalid("validation.groups.two_sources", "Scegli una provenienza sola: gruppo aziendale o reparto.", nil)
	}
	id, system, err := importedGroup(ctx, tx, a, l.name, row)
	if err != nil {
		return err
	}
	if system && (l.corporate != "" || l.unit != "") {
		return conflict("group.system", "«Tutti i membri» comprende già ogni membro: scegli un altro gruppo")
	}
	if err := importRoles(ctx, tx, a, id, l.roles, roles, row); err != nil {
		return err
	}
	if err := importSource(ctx, tx, a, id, l, row); err != nil {
		return err
	}
	if row.Action == "" {
		row.Action = "unchanged"
		if len(row.Roles) > 0 || row.Corporate != "" || row.Unit != "" {
			row.Action = "update"
		}
	}
	return nil
}

func importedGroup(ctx context.Context, tx pgx.Tx, a Actor, name string, row *GroupImportRow) (id string, system bool, err error) {
	g, err := rolesql.New(tx).GroupIDByName(ctx, name)
	if err == nil {
		return g.ID, g.System, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	row.Action = "create"
	id = db.NewID()
	return id, false, insertGroup(ctx, tx, a, id, name)
}

func importRoles(ctx context.Context, tx pgx.Tx, a Actor, groupID string, wanted []string, roles []rolesql.OrganizationRolesRow, row *GroupImportRow) error {
	for _, w := range wanted {
		i := slices.IndexFunc(roles, func(r rolesql.OrganizationRolesRow) bool {
			return strings.EqualFold(r.Name, w) || (r.Key != "" && strings.EqualFold(r.Key, w))
		})
		if i < 0 {
			return importInvalid("validation.groups.role_unknown", "Non c'è un ruolo che si chiama «"+w+"».", ErrorParams{"role": w})
		}
		_, err := assignRole(ctx, tx, a, db.NewID(), roles[i].ID, "", groupID, nil, "")
		var known *Error
		if errors.As(err, &known) && known.Code == codeAlreadyAssigned {
			continue
		}
		if err != nil {
			return err
		}
		row.Roles = append(row.Roles, roles[i].Name)
	}
	return nil
}

func importSource(ctx context.Context, tx pgx.Tx, a Actor, groupID string, l groupLine, row *GroupImportRow) error {
	if l.corporate == "" && l.unit == "" {
		return nil
	}
	q := rolesql.New(tx)
	before, err := q.GroupMemberIDs(ctx, groupID)
	if err != nil {
		return err
	}
	var changed bool
	if l.unit != "" {
		changed, err = importUnit(ctx, tx, a, groupID, l.unit)
		if changed {
			row.Unit = l.unit
		}
	} else {
		changed, err = importCorporate(ctx, tx, a, groupID, l.corporate)
		if changed {
			row.Corporate = l.corporate
		}
	}
	if err != nil || !changed || len(before) == 0 {
		return err
	}
	after, err := q.GroupMemberIDs(ctx, groupID)
	for _, m := range before {
		if !slices.Contains(after, m) {
			row.Leaving++
		}
	}
	return err
}

func importUnit(ctx context.Context, tx pgx.Tx, a Actor, groupID, ref string) (bool, error) {
	q := rolesql.New(tx)
	unit, err := q.UnitForGroup(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, importInvalid("validation.groups.unit_unknown", "Non c'è un reparto che si chiama «"+ref+"».", ErrorParams{"unit": ref})
	}
	if err != nil {
		return false, err
	}
	cur, err := q.GroupSource(ctx, groupID)
	if err != nil {
		return false, err
	}
	if cur.UnitID == unit {
		return false, nil
	}
	return true, setGroupUnit(ctx, tx, a, groupID, unit, false)
}

func importCorporate(ctx context.Context, tx pgx.Tx, a Actor, groupID, name string) (bool, error) {
	q := idpsql.New(tx)
	idpGroup, err := q.IdPGroupIDByName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		if len(name) > 300 {
			return false, invalid("external_id", "serve l'identificativo con cui l'IdP nomina il gruppo")
		}
		idpGroup = db.NewID()
		err = insertIdPGroup(ctx, tx, a, idpGroup, name, "")
	}
	if err != nil {
		return false, err
	}
	mapped, err := q.GroupMappedTo(ctx, idpsql.GroupMappedToParams{GroupID: groupID, IdpGroupID: idpGroup})
	if err != nil || mapped {
		return false, err
	}
	return true, mapGroup(ctx, tx, a, db.NewID(), idpGroup, groupID)
}
