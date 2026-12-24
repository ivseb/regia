package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/sandbox/internal/sandboxsql"
	"regia/internal/platform/db"
)

// Copia della configurazione di un tenant in un altro (ambiente di prova, migrazione 0065).
//
// La copia mantiene gli stessi id: la chiave primaria è (tenant_id, id), quindi lo stesso id può
// stare in due tenant. Così i riferimenti interni (tipi, campi, insiemi di valori, spazi) e quelli
// dentro i JSON (processi, regole) restano validi senza rimappare niente, e «promuovere» un oggetto
// nuovo nel principale non crea conflitti. Si rimappano solo i riferimenti a persone (tutti sulla
// persona che amministra la prova) e al gruppo «tutti i membri».
//
// Ogni lettura e ogni scrittura avviene dopo aver legato la transazione al tenant giusto
// (set_config su app.tenant_id): la RLS vale sempre.

// copySpec è una tabella di configurazione da copiare; l'ordine rispetta le chiavi esterne.
type copySpec struct {
	table string
	where string // filtro sulle righe da copiare («true» = tutte)
	// patch: oggetto JSON sovrapposto a ogni riga letta (colonne da azzerare perché puntano a righe non copiate).
	patch string
	// clearWhere: filtro della pulizia, se diverso da where (che può dipendere da tabelle già svuotate).
	clearWhere string
}

var copyTables = []copySpec{
	{table: "option_sets", where: "true"},
	{table: "options", where: "true"},
	{table: "workflows", where: "true"},
	{table: "element_types", where: "true", clearWhere: "not exists (select from scorecards s where s.type_id = element_types.id)"},
	{table: "field_defs", where: "true"},
	{table: "groups", where: "system_kind is null"},
	{table: "spaces", where: "true"},
	{table: "space_types", where: "true"},
	{table: "type_fields", where: "true"},
	// Blocchi per fase dei dati dei moduli e modo dei predefiniti (migrazione 0181).
	{table: "type_data_locks", where: "true"},
	{table: "type_lock_settings", where: "true"},
	{table: "type_lock_corrections", where: "true"},
	{table: "relation_types", where: "true"},
	// I ruoli solo per oggetto dell'organizzazione; «Fornitore» nasce già con la prova.
	{table: "roles", where: "scopes = '{object}' and key <> 'supplier'"},
	{table: "governance_bodies", where: "true"},
	{table: "approval_policies", where: "true"},
	// Le unità che valutano: le sole che i tipi di valutazione e le competenze richiedono, senza padre né legami con altre
	// righe. L'azienda della prova c'è già: se è lei a dare un parere, nella prova resta da assegnare.
	{table: "org_units", where: "kind <> 'company' and id in (select unit_id from review_types union select unit_id from advice_areas)",
		patch:      `'{"parent_id": null, "space_id": null, "triage_id": null, "member_role_id": null}'::jsonb`,
		clearWhere: "kind in ('team', 'department') and parent_id is null and code is not null"},
	{table: "advice_areas", where: "true", patch: withoutCompanyUnit},
	{table: "review_types", where: "true", patch: withoutCompanyUnit},
	{table: "questionnaire_templates", where: "status = 'published'"},
	{table: "process_definitions", where: "true"},
	{table: "process_versions", where: "status = 'published'"},
	{table: "gate_policies", where: "true"},
	{table: "tenant_modules", where: "true"},
	{table: "requirement_catalogs", where: "status = 'published'"},
	{table: "scorecards", where: "true", clearWhere: "status = 'draft'"},
	{table: "grc_settings", where: "true"},
	{table: "risk_settings", where: "true"},
	{table: "ea_settings", where: "true"},
	{table: "portfolio_settings", where: "true"},
	{table: "devsecops_settings", where: "true"},
	{table: "time_settings", where: "true"},
	{table: "report_settings", where: "true"},
	{table: "dora_settings", where: "true"},
	{table: "tenant_appearance", where: "true"},
}

// withoutCompanyUnit toglie l'unità quando è l'azienda, che non si copia.
const withoutCompanyUnit = `case when exists (select from org_units c where c.id = t.unit_id and c.kind = 'company') then '{"unit_id": null}'::jsonb else '{}'::jsonb end`

// appendOnlyTables: tabelle di versioni pubblicate immutabili (non si cancellano): la copia aggiunge una
// versione nuova se il contenuto differisce, e la pulizia toglie solo le bozze.
var appendOnlyTables = map[string]bool{"questionnaire_templates": true, "requirement_catalogs": true}

// sampleLimit: quanti elementi per tipo entrano nel campione.
const sampleLimit = 6

// auxNumberBase è il numero da cui parte la numerazione ausiliaria degli spazi (come engine.AuxNumberBase).
const auxNumberBase = 1_000_000_000

// BindTo lega la transazione a un tenant: da qui in poi la RLS mostra solo i suoi dati.
func BindTo(ctx context.Context, tx pgx.Tx, tenantID string) error {
	return sandboxsql.New(tx).BindTenant(ctx, tenantID)
}

// readRows legge, nel tenant corrente, le righe della tabella come JSON.
func readRows(ctx context.Context, tx pgx.Tx, table, where string) (string, error) {
	return readRowsPatched(ctx, tx, table, where, "")
}

// readRowsPatched è readRows con un oggetto JSON (espressione SQL) sovrapposto a ogni riga.
// Il nome della tabella e i filtri vengono dall'elenco copyTables, non dall'utente: l'istruzione
// si compone a runtime su tabelle diverse e resta testuale.
func readRowsPatched(ctx context.Context, tx pgx.Tx, table, where, patch string) (string, error) {
	row := "to_jsonb(t)"
	if patch != "" {
		row += " || " + patch
	}
	var raw []byte
	err := tx.QueryRow(ctx, fmt.Sprintf("select coalesce(jsonb_agg(%s), '[]'::jsonb) from %s t where %s", row, table, where)).Scan(&raw)
	return string(raw), err
}

// writeRows scrive nel tenant corrente le righe lette da readRows. La tabella è scelta a runtime
// (elenco copyTables), quindi l'INSERT resta testuale. Con skipExisting una riga già
// presente (stessa chiave) resta com'è.
func writeRows(ctx context.Context, tx pgx.Tx, table, rows string, skipExisting bool) error {
	if rows == "[]" {
		return nil
	}
	conflict := ""
	if skipExisting {
		conflict = " on conflict do nothing"
	}
	_, err := tx.Exec(ctx, fmt.Sprintf("insert into %[1]s select * from jsonb_populate_recordset(null::%[1]s, $1::jsonb)%[2]s", table, conflict), rows)
	return err
}

// Remapper sostituisce gli id (tenant, persone, gruppi) nel testo JSON delle righe.
type Remapper map[string]string

func (m Remapper) apply(rows string) string {
	if len(m) == 0 {
		return rows
	}
	pairs := make([]string, 0, len(m)*2)
	for from, to := range m {
		pairs = append(pairs, from, to)
	}
	return strings.NewReplacer(pairs...).Replace(rows)
}

// copyTable porta le righe di una tabella da un tenant all'altro.
func copyTable(ctx context.Context, tx pgx.Tx, from, to string, spec copySpec, remap Remapper, skipExisting bool) error {
	if err := BindTo(ctx, tx, from); err != nil {
		return err
	}
	rows, err := readRowsPatched(ctx, tx, spec.table, spec.where, spec.patch)
	if err != nil {
		return fmt.Errorf("lettura di %s: %w", spec.table, err)
	}
	if err := BindTo(ctx, tx, to); err != nil {
		return err
	}
	if spec.table == "element_types" {
		return copyTypes(ctx, tx, remap.apply(rows))
	}
	if err := writeRows(ctx, tx, spec.table, remap.apply(rows), skipExisting); err != nil {
		return fmt.Errorf("copia di %s: %w", spec.table, err)
	}
	return nil
}

// copyRemap prepara le sostituzioni da principale a prova: tenant, persone → l'amministratore della
// prova, gruppo «tutti i membri» → quello della prova.
func copyRemap(ctx context.Context, tx pgx.Tx, mainID, sbxID, sbxAdminMember string) (Remapper, error) {
	remap := Remapper{mainID: sbxID}
	if err := BindTo(ctx, tx, mainID); err != nil {
		return nil, err
	}
	q := sandboxsql.New(tx)
	ids, err := q.ListMemberIDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		remap[id] = sbxAdminMember
	}
	mainAll, err := q.GetAllMembersGroupID(ctx)
	if err != nil {
		return nil, err
	}
	if err := BindTo(ctx, tx, sbxID); err != nil {
		return nil, err
	}
	sbxAll, err := q.GetAllMembersGroupID(ctx)
	if err != nil {
		return nil, err
	}
	remap[mainAll] = sbxAll
	return remap, nil
}

// CopyConfig copia la configurazione del principale nella prova (vuota o appena svuotata).
func CopyConfig(ctx context.Context, tx pgx.Tx, mainID, sbxID, sbxAdminMember string, withSample bool) error {
	remap, err := copyRemap(ctx, tx, mainID, sbxID, sbxAdminMember)
	if err != nil {
		return err
	}
	for _, spec := range copyTables {
		var err error
		if appendOnlyTables[spec.table] {
			err = copyAppendOnly(ctx, tx, mainID, sbxID, spec, remap)
		} else {
			err = copyTable(ctx, tx, mainID, sbxID, spec, remap, spec.table == "scorecards")
		}
		if err != nil {
			return err
		}
	}
	if err := copySharedRoles(ctx, tx, mainID, sbxID); err != nil {
		return err
	}
	if withSample {
		if err := copySample(ctx, tx, mainID, sbxID, sbxAdminMember, remap); err != nil {
			return err
		}
	}
	return BindTo(ctx, tx, sbxID)
}

// copySharedRoles porta nella prova le capacità e l'ambito dei ruoli che valgono sia per l'organizzazione sia
// per gli elementi (richiedente, architetto, finanza…): nella prova esistono già, con un altro id, perché
// i ruoli di sistema nascono con il tenant; si abbinano per chiave.
func copySharedRoles(ctx context.Context, tx pgx.Tx, mainID, sbxID string) error {
	if err := BindTo(ctx, tx, mainID); err != nil {
		return err
	}
	rows, err := readRows(ctx, tx, "roles", "key is not null and 'object' = any(scopes) and scopes <> '{object}'")
	if err != nil {
		return fmt.Errorf("lettura dei ruoli condivisi: %w", err)
	}
	if err := BindTo(ctx, tx, sbxID); err != nil {
		return err
	}
	return sandboxsql.New(tx).UpdateSharedRoles(ctx, []byte(rows))
}

// copySample porta nella prova un campione anonimizzato di elementi: solo i tipi senza estensione
// di dominio (le tabelle dei moduli non si copiano), titoli generici, nessun testo, nessun valore di
// campo, nessuna persona; stati e spazi sono quelli veri. Si rinumerano per spazio.
func copySample(ctx context.Context, tx pgx.Tx, mainID, sbxID, sbxAdminMember string, remap Remapper) error {
	if err := BindTo(ctx, tx, mainID); err != nil {
		return err
	}
	q := sandboxsql.New(tx)
	raw, err := q.ReadSample(ctx, sampleLimit)
	if err != nil {
		return fmt.Errorf("lettura del campione: %w", err)
	}
	// Righe di elements lette come JSON: le colonne sono quelle della tabella, copiata senza interpretarle.
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	if len(rows) == 0 {
		return BindTo(ctx, tx, sbxID)
	}
	// «tname» e «rk» sono colonne d'appoggio della query: non esistono nella tabella. La chiave
	// (ref) la riassegna il database con la numerazione della prova.
	for _, r := range rows {
		delete(r, "tname")
		delete(r, "rk")
		delete(r, "n")
	}
	out, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if err := BindTo(ctx, tx, sbxID); err != nil {
		return err
	}
	if err := writeRows(ctx, tx, "elements", remap.apply(string(out)), false); err != nil {
		return fmt.Errorf("copia del campione: %w", err)
	}
	// Il prossimo numero di ogni spazio riparte dopo l'ultimo del campione.
	return q.ResetSpaceCounters(ctx, auxNumberBase)
}

// ErrPublishedScorecard dice che la prova ha schede di valutazione pubblicate in conflitto con quelle
// dell'organizzazione principale: la copia si ferma, perché non si sovrascrivono versioni già in uso.
var ErrPublishedScorecard = errors.New("la prova contiene schede di valutazione pubblicate")

// ClearConfig svuota la prova dalla configurazione e dagli elementi, per ricopiarla.
func ClearConfig(ctx context.Context, tx pgx.Tx, mainID, sbxID string) error {
	if err := BindTo(ctx, tx, sbxID); err != nil {
		return err
	}
	if err := preserveScorecards(ctx, tx, mainID, sbxID); err != nil {
		return err
	}
	// Prima gli elementi (e quel che ne dipende), poi la configurazione in ordine inverso.
	q := sandboxsql.New(tx)
	if err := q.DeleteAllElements(ctx); err != nil {
		return fmt.Errorf("pulizia degli elementi: %w", err)
	}
	// I contatori delle chiavi con prefisso (WP-1...) ripartono con il nuovo campione.
	if err := q.DeleteElementRefCounters(ctx); err != nil {
		return fmt.Errorf("pulizia dei contatori delle chiavi: %w", err)
	}
	return clearTables(ctx, tx, copyTables)
}

// clearTables svuota le tabelle della configurazione dell'organizzazione legata alla transazione, in ordine inverso alle
// chiavi esterne. Le versioni pubblicate non si cancellano: spariscono con il loro oggetto (cascata) o le supera la copia.
func clearTables(ctx context.Context, tx pgx.Tx, specs []copySpec) error {
	for i := len(specs) - 1; i >= 0; i-- {
		spec := specs[i]
		if spec.table == "process_versions" {
			continue
		}
		where := spec.where
		if spec.clearWhere != "" {
			where = spec.clearWhere
		}
		if appendOnlyTables[spec.table] {
			where = "status = 'draft'"
		}
		// Tabelle e filtri vengono dagli elenchi di questo pacchetto e si compongono a runtime: l'istruzione resta testuale.
		if _, err := tx.Exec(ctx, fmt.Sprintf("delete from %s where %s", spec.table, where)); err != nil {
			return fmt.Errorf("pulizia di %s: %w", spec.table, err)
		}
	}
	return nil
}

// copyAppendOnly porta le versioni pubblicate di una tabella immutabile: se la prova ha già un contenuto
// uguale non fa niente; altrimenti supera la versione pubblicata della prova e ne aggiunge una nuova (il
// numero di versione della prova è suo: il confronto guarda il contenuto, non il numero).
func copyAppendOnly(ctx context.Context, tx pgx.Tx, from, to string, spec copySpec, remap Remapper) error {
	if err := BindTo(ctx, tx, from); err != nil {
		return err
	}
	raw, err := readRows(ctx, tx, spec.table, spec.where)
	if err != nil {
		return fmt.Errorf("lettura di %s: %w", spec.table, err)
	}
	// Righe lette come JSON generico: le tabelle (cataloghi e schede) hanno colonne diverse e si copiano senza interpretarle.
	var rows []map[string]any
	if err := json.Unmarshal([]byte(remap.apply(raw)), &rows); err != nil {
		return err
	}
	if err := BindTo(ctx, tx, to); err != nil {
		return err
	}
	// Le due tabelle append-only hanno la stessa forma e il nome si sceglie a runtime: le istruzioni
	// che seguono restano testuali.
	for _, r := range rows {
		var same bool
		err := tx.QueryRow(ctx, fmt.Sprintf(`select exists (select 1 from %s where key = $1 and status = 'published' and name = $2 and description = $3 and definition = $4::jsonb)`, spec.table),
			r["key"], r["name"], r["description"], r["definition"]).Scan(&same)
		if err != nil {
			return err
		}
		if same {
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf("update %s set status = 'superseded' where key = $1 and status = 'published'", spec.table), r["key"]); err != nil {
			return err
		}
		var next int
		if err := tx.QueryRow(ctx, fmt.Sprintf("select coalesce(max(version), 0) + 1 from %s where key = $1", spec.table), r["key"]).Scan(&next); err != nil {
			return err
		}
		r["version"] = next
		r["id"] = db.NewID()
		one, _ := json.Marshal([]map[string]any{r})
		if err := writeRows(ctx, tx, spec.table, string(one), false); err != nil {
			return fmt.Errorf("copia di %s: %w", spec.table, err)
		}
	}
	return nil
}
