package programs

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/programs/internal/programsql"
	"regia/internal/platform/sqlval"
	"strings"
)

// Configuration dà in JSON la configurazione dei programmi (programmi, incarichi e applicazioni). Solo per chi
// amministra l'organizzazione; per gli altri ErrForbidden.
func Configuration(ctx context.Context, tx pgx.Tx, a engine.Actor) (json.RawMessage, error) {
	if !a.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	data, err := programsql.New(tx).ProgramsConfiguration(ctx)
	return data, err
}

// focusUnits: le unità che la persona può scegliere come perimetro, nell'ordine dell'albero. Chi amministra
// e chi, interno, legge tutta l'organizzazione le ha tutte; gli altri quelle di cui fa parte, che guida o su
// cui ha un incarico. Scegliere un'unità restringe soltanto gli elenchi, quindi non serve altro controllo.
const focusUnits = `array(with recursive tree(id, name, kind, depth, path) as (
 select id, name, kind, 0, array[name::text] from org_units where parent_id is null and kind <> 'program' and not archived
 union all
 select u.id, u.name, u.kind, t.depth + 1, t.path || u.name::text from org_units u join tree t on u.parent_id = t.id
 where u.kind <> 'program' and not u.archived)
 select json_build_object('id', id, 'name', name, 'kind', kind, 'depth', depth) from tree
 where $2 or ($3 and member_internal($1)) or id in (select unit_id from unit_grants($1))
 or id in (select unit_id from unit_members where member_id = $1 and (valid_to is null or valid_to >= current_date))
 order by path)`

// Overview resta SQL testuale: sqlc 1.30 va in errore interno sulle espressioni array(...) che leggono le
// tabelle temporanee (CTE) della query, e il documento è composto interamente dal database.
func Overview(ctx context.Context, tx pgx.Tx, a engine.Actor) (json.RawMessage, error) {
	var data json.RawMessage
	err := tx.QueryRow(ctx, `with mine as materialized(select * from program_duties($1)), accessible as (
 select w.* from live_programs() w where $2 or id in(select program_id from mine)
 )
 select json_build_object('admin',$2,'explore',$3 and exists(select from members where id=$1 and member_type='standard'),
 'planning',exists(select from program_applications x join mine m on x.program_id=m.program_id
 where x.planner_id=$1 and m.duty in ('test','business','coordinate')),
 'shared',$3 and exists(select from members where id=$1 and member_type='standard') and exists(
 select from program_publications p join live_programs() w on w.id=p.program_id
 where w.visibility='open' or w.visibility='summary' and p.published),
 'conditions',array(select json_build_object('id',c.id,'name',d.external_id,'cycle',c.cycle_id,'app',e.title,'application',e.id,
 'due',c.due_on,'target',c.target_version,'canClose',(c.verifier_id=$1 or $2) and not d.open,'workaround',c.workaround)
 from acceptance_conditions c join test_sets s on s.id=c.cycle_id and s.acceptance_status='signed'
 join test_defects d on d.id=c.defect_id join elements e on e.id=s.application_element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 where c.closed_at is null and ($2 or c.verifier_id=$1 or c.owner_id=$1 or s.acceptance_signed_by=$1 or (c.due_on<current_date and exists(
 select from acceptance_targets t join program_duties($1) a on a.program_id=t.program_id and a.duty='coordinate'
 join org_units w on w.id=t.program_id where t.cycle_id=c.cycle_id and w.manager_id=$1))) order by c.due_on),
 'tasks',array(select distinct jsonb_build_object('id',i.id,'name',e.title,'cycle',s.name,'version',s.release)
 from test_set_items i join test_sets s on i.test_set_id=s.id and s.origin='native' and s.status='open'
 join acceptance_targets t on t.cycle_id=s.id join mine m on m.program_id=t.program_id and m.duty in ('test','business','coordinate')
 join elements e on e.id=i.test_case_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 where i.assignee_id=$1 and s.acceptance_status not in ('signed','requested') and i.status not in ('passed','na')),
 'programs',array(select json_build_object('name',w.name,'id',w.id,'mode',w.visibility,
 'duties',array(select duty from mine where program_id=w.id),
 'apps',array(select json_build_object('id',e.id,'name',e.title) from program_applications x join elements e on e.id=x.application_id
 where x.program_id=w.id and e.deleted_at is null and e.confidential_root_id is null and ($2 or exists(select from mine where program_id=w.id and duty in ('business','test','coordinate'))) order by e.title)
 ) from accessible w order by w.name),
 'units',`+focusUnits+`)`, sqlval.Nullable(a.MemberID), a.Has("tenant.admin"), a.Has("element.read")).Scan(&data)
	return data, err
}

// Publication è l'assegnazione di una richiesta o di un progetto (Ref) a un programma, con i partecipanti e,
// se Headline e Summary sono entrambi compilati, la sintesi che l'organizzazione pubblica con la scadenza
// Milestone (AAAA-MM-GG).
type Publication struct {
	Ref          string   `json:"ref"`
	Program      string   `json:"program"`
	Participants []string `json:"participants"`
	Headline     string   `json:"headline"`
	Summary      string   `json:"summary"`
	Milestone    string   `json:"milestone"`
	Reason       string   `json:"reason"`
}

// Publish assegna una richiesta o un progetto a un programma e ne imposta partecipanti e sintesi pubblicata.
// Solo per chi amministra l'organizzazione; un elemento riservato non può essere pubblicato né avere
// partecipanti. ErrNotFound se il riferimento non esiste.
func Publish(ctx context.Context, tx pgx.Tx, a engine.Actor, p Publication) error {
	if !a.Has("tenant.admin") {
		return engine.ErrForbidden
	}
	if !engine.IsUUID(p.Program) || !validDate(p.Milestone) || len(p.Summary) > 1000 || len(p.Headline) > 200 {
		return invalid(ctx)
	}
	q := programsql.New(tx)
	target, err := q.PublishableElement(ctx, strings.ToUpper(strings.TrimSpace(p.Ref)))
	if err != nil {
		return engine.ErrNotFound
	}
	id, private := target.ID, target.Private
	published := strings.TrimSpace(p.Headline) != "" && strings.TrimSpace(p.Summary) != ""
	if private && (published || len(p.Participants) > 0) {
		return engine.ErrForbidden
	}
	// Azione rimasta quella già scritta nel registro, che non si riscrive (catena di hash).
	if err = record(ctx, tx, a, "area.share", "element", id, p.Reason); err != nil {
		return err
	}
	err = q.UpsertPublication(ctx, programsql.UpsertPublicationParams{Element: id, Program: p.Program, Headline: p.Headline,
		Summary: p.Summary, Milestone: sqlval.OptionalString(p.Milestone), Published: published})
	if err != nil {
		return invalid(ctx)
	}
	if err = q.ClearProgramParticipants(ctx, id); err != nil {
		return err
	}
	for _, pid := range p.Participants {
		if !engine.IsUUID(pid) || pid == p.Program {
			return invalid(ctx)
		}
		if err = q.InsertProgramParticipant(ctx, programsql.InsertProgramParticipantParams{Element: id, Program: pid}); err != nil {
			return invalid(ctx)
		}
	}
	return q.ClaimProgramTree(ctx, id)
}

// Items dà in JSON le richieste e i progetti dei programmi visibili alla persona; program può essere vuoto,
// «all» o l'id di un programma, mine restringe a ciò che la riguarda. Richiede element.read.
func Items(ctx context.Context, tx pgx.Tx, a engine.Actor, program string, mine bool) (json.RawMessage, error) {
	if !a.Has("element.read") {
		return nil, engine.ErrForbidden
	}
	if program != "" && program != "all" && !engine.IsUUID(program) {
		return nil, invalid(ctx)
	}
	data, err := programsql.New(tx).ProgramsItems(ctx, programsql.ProgramsItemsParams{Viewer: a.MemberID, Program: program, Mine: mine, Admin: a.Has("tenant.admin")})
	return data, err
}
