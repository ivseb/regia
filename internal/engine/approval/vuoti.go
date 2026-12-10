package approval

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// K9 (valutazione di usabilità): un passo che nessuno può fare.
//
// Prima si pubblicava in «Chi approva» un passo senza nessuno sugli elementi a cui si applica, e l'errore
// arrivava solo all'invio, con un rimando a «Persone e ruoli» che sulla pagina di un documento non esiste.
// Ora (1) l'anteprima di «Chi approva» avvisa passo per passo (stepGaps) e (2) il messaggio dell'invio dice
// dove il ruolo si assegna davvero per quel tipo di elemento (roleHomes).

var (
	roleHomesMu sync.RWMutex
	roleHomes   = map[string]map[string]string{}
)

// RegisterRoleHomes dice, per un tipo di elemento senza il pannello «Persone e ruoli», dove si assegna ogni
// ruolo (la chiave è il ruolo, il valore un codice del posto: «control» = «Documento controllato»). Un ruolo
// del tipo non elencato non si assegna da nessuna parte: il messaggio rimanda a «Chi approva».
func RegisterRoleHomes(typeKey string, homes map[string]string) {
	roleHomesMu.Lock()
	defer roleHomesMu.Unlock()
	roleHomes[typeKey] = homes
}

// roleMissing è l'errore di un ruolo senza titolari all'apertura della richiesta: il codice dice dove si rimedia.
func roleMissing(el *engine.Element, roleKey, name string) error {
	params := map[string]any{"role": name, "role_key": roleKey, "type": el.TypeName, "key": el.Key, "type_key": el.TypeKey}
	roleHomesMu.RLock()
	homes, special := roleHomes[el.TypeKey]
	roleHomesMu.RUnlock()
	switch {
	case !special:
		return engine.InvalidParams("validation.approval.role_missing", "approval", params,
			"%s %s: manca «%s». Assegnalo in Persone e ruoli prima di chiedere l'approvazione", el.TypeName, el.Key, name)
	case homes[roleKey] != "":
		params["where"] = homes[roleKey]
		return engine.InvalidParams("validation.approval.role_missing_control", "approval", params,
			"%s %s: manca «%s». Assegnalo prima di chiedere l'approvazione", el.TypeName, el.Key, name)
	default:
		return engine.InvalidParams("validation.approval.role_unassignable", "approval", params,
			"%s %s: il passo chiede «%s», che su questo elemento non si assegna: cambia chi approva in «Chi approva»", el.TypeName, el.Key, name)
	}
}

// stepGaps: per ogni passo che, sugli elementi aperti del tipo della politica, non avrebbe nessuno che possa
// decidere, un avviso «step_without_people» con il conteggio. I ruoli li conta roleGaps (titolari mancanti per elemento);
// qui si guardano organi (nessun membro votante), persone (non attive) e gruppi (nessun membro attivo): per
// questi la risposta non cambia da un elemento all'altro, quindi vale per tutti gli elementi aperti del tipo.
func stepGaps(ctx context.Context, tx pgx.Tx, typeID string, p Policy) ([]Change, error) {
	if typeID == "" {
		return nil, nil
	}
	var open int
	if err := tx.QueryRow(ctx, `select count(*) from elements e
		where e.type_id = $1 and e.deleted_at is null and e.process_version_id is not null
		  and not exists (select 1 from options o where o.tenant_id = e.tenant_id and o.id = e.state_id and o.category in ('done', 'cancelled'))`, typeID).Scan(&open); err != nil {
		return nil, err
	}
	out := []Change{}
	if open == 0 {
		return out, nil
	}
	names, err := approverNames(ctx, tx, p.Rules)
	if err != nil {
		return nil, err
	}
	for ri, r := range p.Rules {
		for si, st := range r.Steps {
			for _, a := range st.Approvers {
				if a.Role != "" {
					continue
				}
				empty, err := approverEmpty(ctx, tx, a)
				if err != nil {
					return nil, err
				}
				if !empty {
					continue
				}
				name := names[ApproverKey(a)]
				if name == "" {
					name = a.Group + a.Body + a.Member
				}
				out = append(out, Change{"step_without_people", map[string]any{
					"rule": ri + 1, "step": si + 1, "name": name, "kind": approverKind(a), "id": a.Group + a.Body + a.Member, "count": open,
				}})
			}
		}
	}
	return out, nil
}

func approverKind(a Approver) string {
	switch {
	case a.Group != "":
		return "group"
	case a.Body != "":
		return "body"
	default:
		return "member"
	}
}

// approverEmpty: la persona non è attiva, l'organo non ha membri votanti attivi, il gruppo non ha membri attivi.
func approverEmpty(ctx context.Context, tx pgx.Tx, a Approver) (bool, error) {
	var n int
	var err error
	switch {
	case a.Group != "":
		err = tx.QueryRow(ctx, `select count(*) from group_effective_members($1::uuid) gm(member_id)
			join members m on m.id = gm.member_id and m.status = 'active'`, a.Group).Scan(&n)
	case a.Body != "":
		id, e := resolveBody(ctx, tx, a.Body)
		if e != nil || id == "" {
			return true, e
		}
		err = tx.QueryRow(ctx, `select count(*) from body_effective_members($1::uuid) bm
			join members m on m.id = bm.member_id and m.status = 'active' where bm.voting`, id).Scan(&n)
	default:
		err = tx.QueryRow(ctx, `select count(*) from members where id::text = $1 and status = 'active'`, a.Member).Scan(&n)
	}
	return n == 0, err
}
