package engine

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Collegamenti generici tra elementi, dalla scheda: «collegato a», «blocca», «duplica», i tipi
// di relazione creati dal tenant e i «Documenti collegati». Le altre relazioni di sistema si
// gestiscono nei loro moduli (sprint, test, rischi, dipendenze...): qui si leggono soltanto.

const (
	relRelates    = "relates"
	relBlocks     = "blocks"
	relDuplicates = "duplicates"
	relDocuments  = "documents"   // pagina → elemento («Documenti collegati»)
	relRaisedFrom = "raised_from" // problema → incidente («nasce da»)
	typePage      = "page"
)

// BaseRelation: i tre tipi base di collegamento, creati con l'organizzazione (e dalla migrazione
// 0380 per quelle esistenti). I nomi stanno in italiano come quelli dell'import.
var BaseRelations = []struct {
	Key, Out, In string
	Directed     bool
}{
	{relBlocks, "blocca", "è bloccato da", true},
	{relRelates, "collegato a", "collegato a", false},
	{relDuplicates, "duplica", "è duplicato da", true},
}

// EnsureBaseRelations crea i tipi base se mancano (idempotente).
func EnsureBaseRelations(ctx context.Context, tx pgx.Tx) error {
	for _, r := range BaseRelations {
		if _, err := tx.Exec(ctx, `insert into relation_types (tenant_id, id, key, outward_name, inward_name, directed, is_system)
			values (app_tenant(), $1, $2, $3, $4, $5, false) on conflict do nothing`, db.NewID(), r.Key, r.Out, r.In, r.Directed); err != nil {
			return err
		}
	}
	return nil
}

// AddType è un tipo di collegamento che si può aggiungere dalla scheda, nel verso indicato.
type AddType struct {
	Key       string `json:"key"`
	Direction string `json:"direction"` // out: l'elemento è la sorgente; in: è il bersaglio
	Label     string `json:"label"`
	// TargetType: se l'altro elemento può essere di un solo tipo, la sua chiave.
	TargetType string `json:"target_type,omitempty"`
}

// removableRelation: i collegamenti dei tipi del tenant, i tre base, «nasce da» e i documenti si
// tolgono dalla scheda; le relazioni di sistema si tolgono dove si gestiscono.
func removableRelation(key string, system bool) bool {
	if !system {
		return true
	}
	return key == relRaisedFrom || key == relDocuments
}

// manageOf dice dove si gestisce una relazione di sistema (chiave breve per il testo «si cambia da…»).
func manageOf(key string) string {
	switch key {
	case "planned_in":
		return "sprint"
	case "verifies":
		return "test"
	case "risk_of", "mitigates", "materializes", "incident_impacts", "corrective_for", "caused_by_change":
		return "risk"
	case "depends_on", "uses", "uses_app", "calls_api", "reads_data_from", "sends_events_to", "provided_by":
		return "dependencies"
	case "concerns", "composed_of", "supports", "realizes":
		return "architecture"
	case "change_concerns":
		return "releases"
	}
	return ""
}

type relTypeRow struct {
	id, key, out, in string
	directed         bool
	system           bool
	src, dst         []string // chiavi dei tipi ammessi (vuoto = qualunque)
}

// addTypes elenca i collegamenti che si possono aggiungere partendo da questo elemento.
func (s *Service) addTypes(ctx context.Context, tx pgx.Tx, el *Element) ([]AddType, error) {
	rows, err := s.addableTypes(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	out := []AddType{}
	for _, r := range rows {
		out = append(out, r.add)
	}
	return out, nil
}

type addable struct {
	add  AddType
	id   string
	src  []string
	dst  []string
	self bool // simmetrico
}

func (s *Service) addableTypes(ctx context.Context, tx pgx.Tx, el *Element) ([]addable, error) {
	q, err := tx.Query(ctx, `select rt.id::text, rt.key, rt.outward_name, rt.inward_name, rt.directed, rt.is_system,
			coalesce((select array_agg(t.key) from element_types t where t.id = any(rt.source_type_ids)), '{}'),
			coalesce((select array_agg(t.key) from element_types t where t.id = any(rt.target_type_ids)), '{}'),
			rt.source_type_ids is null, rt.target_type_ids is null
		from relation_types rt
		where not rt.archived and (not rt.is_system or rt.key = $1)
		order by case rt.key when $2 then 0 when $3 then 1 when $4 then 2 when $1 then 4 else 3 end, lower(rt.outward_name)`,
		relDocuments, relRelates, relBlocks, relDuplicates)
	if err != nil {
		return nil, err
	}
	defer q.Close()
	var out []addable
	for q.Next() {
		var r relTypeRow
		var anySrc, anyDst bool
		if err := q.Scan(&r.id, &r.key, &r.out, &r.in, &r.directed, &r.system, &r.src, &r.dst, &anySrc, &anyDst); err != nil {
			return nil, err
		}
		if anySrc {
			r.src = nil
		}
		if anyDst {
			r.dst = nil
		}
		okSrc := len(r.src) == 0 || slices.Contains(r.src, el.TypeKey)
		okDst := len(r.dst) == 0 || slices.Contains(r.dst, el.TypeKey)
		// Gli elementi che possono stare dall'altra parte: se ce n'è uno solo lo si dice.
		one := func(keys []string) string {
			if len(keys) == 1 {
				return keys[0]
			}
			return ""
		}
		switch {
		case r.key == relDocuments:
			// Solo «documentato da»: la pagina è la sorgente.
			if okDst {
				out = append(out, addable{add: AddType{Key: r.key, Direction: "in", Label: r.in, TargetType: typePage}, id: r.id, src: []string{typePage}})
			}
		case r.key == relRelates || (!r.directed && r.key != relBlocks && r.key != relDuplicates):
			if okSrc {
				out = append(out, addable{add: AddType{Key: r.key, Direction: "out", Label: r.out, TargetType: one(r.dst)}, id: r.id, dst: r.dst, self: true})
			}
		default:
			if okSrc {
				out = append(out, addable{add: AddType{Key: r.key, Direction: "out", Label: r.out, TargetType: one(r.dst)}, id: r.id, dst: r.dst})
			}
			if okDst && r.in != r.out {
				out = append(out, addable{add: AddType{Key: r.key, Direction: "in", Label: r.in, TargetType: one(r.src)}, id: r.id, src: r.src})
			}
		}
	}
	return out, q.Err()
}

// AddLink collega l'elemento a un altro. Serve poter scrivere l'elemento della scheda e poter
// leggere l'altro (se non lo si vede, è come se non esistesse). Vale anche su un elemento chiuso.
func (s *Service) AddLink(ctx context.Context, tx pgx.Tx, actor Actor, ref, relKey, direction, target string) (*Links, error) {
	el, err := s.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el, err = s.lockForWrite(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	if ok, err := s.writeBySpace(ctx, tx, actor, el); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForbidden
	}
	if strings.TrimSpace(target) == "" {
		return nil, Required("target", "indica l'elemento da collegare")
	}
	other, err := s.Get(ctx, tx, actor, strings.TrimSpace(target))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, NotFound("target", "element", "elemento %q inesistente o non visibile", target)
		}
		return nil, err
	}
	if other.ID == el.ID {
		return nil, InvalidCode("validation.links.self", "target", "un elemento non si collega a sé stesso")
	}
	if direction == "" {
		direction = "out"
	}
	list, err := s.addableTypes(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	var a *addable
	for i := range list {
		if list[i].add.Key == relKey && list[i].add.Direction == direction {
			a = &list[i]
			break
		}
	}
	if a == nil {
		return nil, InvalidCode("validation.links.type_not_allowed", "type", "questo collegamento non è ammesso su un elemento di tipo %s", el.TypeKey)
	}
	// L'altro estremo deve essere di un tipo ammesso dal tipo di collegamento.
	allowed := a.dst
	if direction == "in" {
		allowed = a.src
	}
	if len(allowed) > 0 && !slices.Contains(allowed, other.TypeKey) {
		return nil, InvalidCode("validation.links.target_type", "target", "con questo collegamento non si può scegliere un elemento di tipo %s", other.TypeKey)
	}
	src, dst := el.ID, other.ID
	if direction == "in" {
		src, dst = other.ID, el.ID
	}
	// «Collegato a» vale nei due versi: se c'è già l'opposto non si crea il doppione.
	if a.self {
		var dup bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from relations where type_id = $1 and source_id = $2 and target_id = $3)`,
			a.id, dst, src).Scan(&dup); err != nil {
			return nil, err
		}
		if dup {
			return s.ElementLinks(ctx, tx, actor, el)
		}
	}
	tag, err := tx.Exec(ctx, `insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
		values (app_tenant(), $1, $2, $3, $4, $5) on conflict do nothing`, db.NewID(), a.id, src, dst, sqlval.Nullable(actor.MemberID))
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() > 0 {
		if err := AddActivity(ctx, tx, src, actor.MemberID, "relation", relKey, map[string]any{"target": dst}, nil); err != nil {
			return nil, err
		}
		if err := AddActivity(ctx, tx, dst, actor.MemberID, "relation", relKey+".inverse", map[string]any{"source": src}, nil); err != nil {
			return nil, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "element.link", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"relation": relKey, "direction": direction, "other_id": other.ID}}); err != nil {
			return nil, err
		}
	}
	return s.ElementLinks(ctx, tx, actor, el)
}

// RemoveLink toglie un collegamento dell'elemento (solo dei tipi che si aggiungono da qui, più
// «nasce da»). Chi non vede l'altro elemento non può toglierlo: per lui non esiste.
func (s *Service) RemoveLink(ctx context.Context, tx pgx.Tx, actor Actor, ref, relationID string) (*Links, error) {
	el, err := s.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el, err = s.lockForWrite(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	if ok, err := s.writeBySpace(ctx, tx, actor, el); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForbidden
	}
	if !uuidRe.MatchString(strings.ToLower(relationID)) {
		return nil, ErrNotFound
	}
	var key, src, dst string
	var system bool
	err = tx.QueryRow(ctx, `select rt.key, rt.is_system, r.source_id::text, r.target_id::text
		from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
		where r.id = $1 and (r.source_id = $2 or r.target_id = $2) for update of r`, strings.ToLower(relationID), el.ID).Scan(&key, &system, &src, &dst)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	otherID := dst
	if dst == el.ID {
		otherID = src
	}
	if ok, err := s.CanRead(ctx, tx, actor, otherID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotFound
	}
	if !removableRelation(key, system) {
		return nil, InvalidCode("validation.links.not_removable", "relation", "questo collegamento non si toglie da qui")
	}
	if _, err := tx.Exec(ctx, `delete from relations where id = $1`, strings.ToLower(relationID)); err != nil {
		return nil, err
	}
	if err := AddActivity(ctx, tx, src, actor.MemberID, "relation", "removed", nil, map[string]any{"target": dst}); err != nil {
		return nil, err
	}
	if err := AddActivity(ctx, tx, dst, actor.MemberID, "relation", "removed", nil, map[string]any{"source": src}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "element.unlink", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"relation": key, "other_id": otherID}}); err != nil {
		return nil, err
	}
	return s.ElementLinks(ctx, tx, actor, el)
}
