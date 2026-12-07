package devsecops

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
)

// Un prodotto di terze parti, più installazioni. L'inventario crea un'applicazione per servizio: lo
// stesso software su tre macchine diventa tre applicazioni. JoinProduct le riunisce in quella scelta:
// i servizi, con le loro versioni, installazioni e analisi, passano sotto di lei e le altre, rimaste
// vuote, risultano ritirate. L'associazione diventa «manual», e l'inventario la rispetta
// (inventoryApplication).

// maxJoin è il numero massimo di applicazioni riunite in una volta.
const maxJoin = 50

// JoinInput sono le applicazioni da riunire in quella scelta. Con DryRun si guarda soltanto che cosa cambierebbe.
type JoinInput struct {
	Applications []string `json:"applications"`
	DryRun       bool     `json:"dry_run"`
}

// JoinedApplication è un'applicazione riunita, con i servizi che passano.
type JoinedApplication struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Services []string `json:"services"`
}

// JoinResult dice che cosa passa (o passerebbe) e quali dichiarazioni «VEX» cambiano portata.
type JoinResult struct {
	Applications []JoinedApplication `json:"applications"`
	// StatementsLost: dichiarazioni in vigore delle applicazioni riunite. Non si spostano: varrebbero anche
	// per installazioni che nessuno ha valutato.
	StatementsLost int `json:"statements_lost"`
	// StatementsGained: dichiarazioni in vigore del prodotto, che ora valgono anche per i servizi arrivati.
	StatementsGained int `json:"statements_gained"`
}

// JoinProduct riunisce altre applicazioni di terze parti in quella indicata.
func (s *Service) JoinProduct(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in JoinInput) (*JoinResult, error) {
	if !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	target, _, _, typ, err := elementRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if typ != architecture.AppType {
		return nil, engine.ErrNotFound
	}
	out := &JoinResult{Applications: []JoinedApplication{}}
	var ids []string
	for _, r := range in.Applications {
		id, key, title, typ, err := elementRef(ctx, tx, r)
		if err != nil || typ != architecture.AppType {
			if err != nil && !errors.Is(err, engine.ErrNotFound) {
				return nil, err
			}
			return nil, engine.NotFound("applications", "application", "applicazione inesistente: %s", strings.TrimSpace(r))
		}
		if id == target {
			return nil, engine.InvalidCode("validation.devsecops.join_self", "applications", "non si può riunire un'applicazione con sé stessa")
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
			out.Applications = append(out.Applications, JoinedApplication{Key: key, Title: title, Services: []string{}})
		}
	}
	if len(ids) == 0 || len(ids) > maxJoin {
		return nil, engine.InvalidValue("applications", "scegli da 1 a %d applicazioni", maxJoin)
	}
	// Solo terze parti, e con la stessa riservatezza: i servizi di un'applicazione riservata non devono
	// diventare visibili a chi vede l'altra.
	all := append([]string{target}, ids...)
	if _, err := tx.Exec(ctx, "select 1 from ext_application where element_id = any($1::uuid[]) order by element_id for update", all); err != nil {
		return nil, err
	}
	var internal, confidential int
	if err := tx.QueryRow(ctx, `select count(*) filter (where a.origin <> 'third_party'),
			count(*) filter (where e.confidential_root_id is distinct from t.confidential_root_id)
		from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		join elements t on t.tenant_id = e.tenant_id and t.id = $2 where e.id = any($1::uuid[])`, all, target).Scan(&internal, &confidential); err != nil {
		return nil, err
	}
	if internal > 0 {
		return nil, engine.InvalidCode("validation.devsecops.join_third_party", "applications", "si riuniscono solo applicazioni di terze parti")
	}
	if confidential > 0 {
		return nil, engine.InvalidCode("validation.devsecops.join_confidential", "applications", "le applicazioni da riunire devono avere la stessa riservatezza")
	}
	if err := tx.QueryRow(ctx, `select count(*) filter (where application_id <> $2), count(*) filter (where application_id = $2)
		from vuln_statements where application_id = any($1::uuid[]) and revoked_at is null and until >= $3::date`, all, target, s.today()).
		Scan(&out.StatementsLost, &out.StatementsGained); err != nil {
		return nil, err
	}

	var moved []string
	rows, err := tx.Query(ctx, "select id::text, name, application_element_id::text from services where application_element_id = any($1::uuid[]) order by lower(name)", ids)
	if err != nil {
		return nil, err
	}
	var sid, name, app string
	if _, err := pgx.ForEachRow(rows, []any{&sid, &name, &app}, func() error {
		i := slices.Index(ids, app)
		out.Applications[i].Services = append(out.Applications[i].Services, name)
		moved = append(moved, sid)
		return nil
	}); err != nil {
		return nil, err
	}
	if in.DryRun {
		return out, nil
	}

	for _, id := range moved {
		if _, err := s.UpdateService(ctx, tx, actor, id, ServiceInput{Application: &target}); err != nil {
			return nil, err
		}
	}
	// Le eccezioni elencano le singole vulnerabilità: seguono i servizi senza allargarsi.
	if _, err := tx.Exec(ctx, "update vuln_exceptions set application_id = $2 where application_id = any($1::uuid[])", ids, target); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "update fix_attempts set application_element_id = $2 where application_element_id = any($1::uuid[])", ids, target); err != nil {
		return nil, err
	}
	// Scadenze e team sono quelli del prodotto, e le dichiarazioni si ricalcolano.
	for _, id := range moved {
		if err := s.refreshFindings(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	if _, _, err := s.applyStatements(ctx, tx); err != nil {
		return nil, err
	}
	// Anche quelle riunite prima in una di queste ora puntano al prodotto.
	if _, err := tx.Exec(ctx, `update ext_application set joined_into = $2, lifecycle = 'retired'
		where element_id = any($1::uuid[]) or (joined_into = any($1::uuid[]) and element_id <> $2)`, ids, target); err != nil {
		return nil, err
	}
	for i, id := range ids {
		if err := auditEvent(ctx, tx, actor, "devsecops.application.join", "application", id, map[string]any{"into": target, "services": out.Applications[i].Services}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// unjoin riporta in esercizio un'applicazione riunita in un'altra, quando le torna un servizio.
func unjoin(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID string) error {
	tag, err := tx.Exec(ctx, "update ext_application set joined_into = null, lifecycle = 'run' where element_id = $1 and joined_into is not null", appID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return auditEvent(ctx, tx, actor, "devsecops.application.restore", "application", appID, map[string]any{"by": "service"})
}
