package engine

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Regola unica: chi amministra l'organizzazione può tutto, «d'ufficio».
//
// Ogni controllo che può dire di no a una persona (ruolo sull'elemento, team o gruppo, sezione
// assegnata, separazione dei compiti, referente, cancello di un passaggio, campo bloccato per fase,
// sola lettura per stato, decisione in seduta, firma di una correzione) lascia passare chi ha
// tenant.admin, chiamando ActsAsAdmin. Quando l'amministratore passa solo grazie a quel ruolo,
// l'azione è «d'ufficio» e RecordByAdmin la rende difendibile:
//
//   - chiede una motivazione breve quando scavalca qualcuno (un team, una persona, un cancello):
//     ByAdmin.NeedReason; il codice dell'errore è validation.by_admin_reason;
//   - la scrive nella storia dell'elemento (attività «by_admin») e nell'audit (admin.by_admin, con
//     by_admin: true);
//   - avvisa chi avrebbe dovuto agire (ByAdmin.Members), tolto chi agisce.
//
// Le schede ricevono gli stessi poteri (i pulsanti restano visibili all'amministratore) con la frase
// «stai agendo d'ufficio al posto di …» (ByAdmin.InPlaceOf). La prova trasversale
// internal/itest/admin_can_do_all_test.go fa provare a un amministratore senza altri ruoli le azioni
// principali di ogni modulo: un controllo nuovo che dimentica questa regola la fa fallire.

// ActsAsAdmin dice se l'attore amministra l'organizzazione (tenant.admin, o «*») ed è una persona:
// i token di servizio senza membro, le regole e il motore non agiscono d'ufficio.
func ActsAsAdmin(a Actor) bool { return a.MemberID != "" && a.Has(permTenantAdminKey) }

// ByAdmin descrive un'azione compiuta d'ufficio.
type ByAdmin struct {
	// Action è la chiave breve dell'azione (review.answer, review.decide, gate.override, field.lock…):
	// sceglie il testo della storia e dell'avviso.
	Action string
	// ElementID: l'elemento su cui si agisce (storia e avviso); vuoto se l'azione non ne ha uno.
	ElementID string
	// InPlaceOf: chi avrebbe dovuto agire, in parole («team Sicurezza: Giulia Sala»).
	InPlaceOf string
	// Members: chi avvisare (le persone che avrebbero dovuto agire).
	Members []string
	// Reason: la motivazione; NeedReason la rende obbligatoria.
	Reason     string
	NeedReason bool
	// Once: storia e avviso solo la prima volta che l'attore agisce d'ufficio con questa azione su
	// questo elemento (i salvataggi automatici di un questionario non riempiono la storia).
	Once bool
	// Extra: dettagli dell'azione, nella storia e nell'audit.
	Extra map[string]any
}

// ErrByAdminReason è l'errore della motivazione mancante di un'azione d'ufficio.
func ErrByAdminReason(inPlaceOf string) error {
	instead := "al posto di chi avrebbe dovuto farlo"
	if inPlaceOf != "" {
		instead = AlPostoDi(inPlaceOf)
	}
	return InvalidParams("validation.by_admin_reason", "reason", map[string]any{"who": inPlaceOf},
		"agisci d'ufficio %s: scrivi perché, resta nella storia e lo legge chi avrebbe dovuto agire", instead)
}

// errByAdminReasonFor è ErrByAdminReason con l'azione, perché il dialogo dica cosa si fa (aprire una riservata non è
// «agire al posto di qualcuno»).
func errByAdminReasonFor(action, inPlaceOf string) error {
	err := ErrByAdminReason(inPlaceOf)
	var ve *ValidationError
	if errors.As(err, &ve) {
		ve.Params["action"] = action
	}
	return err
}

// AlPostoDi è «al posto di …» in italiano (per il dettaglio dell'errore), con la preposizione articolata se chi avrebbe dovuto agire
// comincia con l'articolo («al posto del team Sicurezza: Giulia Sala», «al posto di chi fa sicurezza»).
func AlPostoDi(who string) string {
	for _, a := range [][2]string{{"il ", "del "}, {"lo ", "dello "}, {"la ", "della "}, {"i ", "dei "}, {"gli ", "degli "}, {"le ", "delle "}, {"l'", "dell'"}} {
		if strings.HasPrefix(who, a[0]) {
			return "al posto " + a[1] + strings.TrimPrefix(who, a[0])
		}
	}
	return "al posto di " + who
}

// RecordByAdmin registra un'azione d'ufficio: motivazione (se serve), storia, audit, avviso.
func RecordByAdmin(ctx context.Context, tx pgx.Tx, actor Actor, b ByAdmin) error {
	reason := strings.TrimSpace(b.Reason)
	if reason == "" {
		reason = ByAdminReasonOf(ctx)
	}
	if b.NeedReason && reason == "" {
		return errByAdminReasonFor(b.Action, b.InPlaceOf)
	}
	if b.Once && b.ElementID != "" {
		var seen bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from activities where element_id = $1 and kind = 'by_admin'
			and field_key = $2 and actor_id = $3)`, b.ElementID, b.Action, sqlval.Nullable(actor.MemberID)).Scan(&seen); err != nil {
			return err
		}
		if seen {
			return nil
		}
	}
	payload := map[string]any{"by_admin": true, "action": b.Action}
	if b.InPlaceOf != "" {
		payload["in_place_of"] = b.InPlaceOf
	}
	if reason != "" {
		payload["reason"] = reason
	}
	for k, v := range b.Extra {
		if _, taken := payload[k]; !taken {
			payload[k] = v
		}
	}
	if b.ElementID != "" {
		if err := addActivity(ctx, tx, b.ElementID, actor.MemberID, "by_admin", b.Action, payload, nil); err != nil {
			return err
		}
	}
	entity := b.ElementID
	if err := audit.Append(ctx, tx, audit.Event{Action: "admin.by_admin", EntityType: "element", EntityID: entity,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return err
	}
	if err := QueueAdminReview(ctx, tx, actor, b.Action, b.ElementID, reason); err != nil {
		return err
	}
	if b.ElementID == "" || len(b.Members) == 0 {
		return nil
	}
	members := make([]string, 0, len(b.Members))
	for _, m := range b.Members {
		if m != "" && m != actor.MemberID && IsUUID(m) {
			members = append(members, m)
		}
	}
	if len(members) == 0 {
		return nil
	}
	np := map[string]any{"event": strings.ReplaceAll(b.Action, ".", "_"), "in_place_of": b.InPlaceOf, "reason": reason}
	_, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindByAdmin, ElementID: b.ElementID, ActorID: actor.MemberID,
		Members: members, Payload: np})
	return err
}

// GroupMembers sono le persone attive di un gruppo (con l'ereditarietà), per avvisare un team scavalcato.
func GroupMembers(ctx context.Context, tx pgx.Tx, groupID string) ([]string, error) {
	if groupID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select gm.member_id::text from group_effective_members($1::uuid) gm(member_id)
		join members m on m.id = gm.member_id and m.status = 'active'`, groupID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// GroupWho descrive un gruppo con le sue persone, per le frasi «la compila il team Sicurezza: Giulia
// Sala» (al massimo quattro nomi, poi «e altri N»).
func GroupWho(ctx context.Context, tx pgx.Tx, groupID string) (name string, people []string, err error) {
	if groupID == "" {
		return "", nil, nil
	}
	err = tx.QueryRow(ctx, `select g.name, coalesce((select array_agg(m.display_name order by m.display_name)
		from group_effective_members(g.id) gm(member_id) join members m on m.id = gm.member_id and m.status = 'active'), '{}')
		from groups g where g.id = $1::uuid`, groupID).Scan(&name, &people)
	if err == pgx.ErrNoRows {
		return "", nil, nil
	}
	return name, people, err
}

// NamesShort unisce i nomi per una frase: al massimo quattro, poi «e altri N».
func NamesShort(names []string) string {
	if len(names) <= 4 {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:4], ", ") + " e altri " + strconv.Itoa(len(names)-4)
}

// La motivazione di un'azione d'ufficio può arrivare con la richiesta invece che nel corpo: l'interfaccia,
// quando il server risponde validation.by_admin_reason, la chiede una volta in un dialogo unico e ripete
// la richiesta con l'intestazione X-Regia-Reason (api.withReason). Così ogni modulo che chiama
// RecordByAdmin la ottiene senza un campo proprio.
type reasonKey struct{}

// WithByAdminReason mette nel contesto la motivazione dell'azione d'ufficio.
func WithByAdminReason(ctx context.Context, reason string) context.Context {
	if reason = strings.TrimSpace(reason); reason == "" {
		return ctx
	}
	if len(reason) > 2000 {
		reason = reason[:2000]
	}
	return context.WithValue(ctx, reasonKey{}, reason)
}

// ByAdminReasonOf è la motivazione arrivata con la richiesta (vuota se non c'è).
func ByAdminReasonOf(ctx context.Context) string {
	r, _ := ctx.Value(reasonKey{}).(string)
	return r
}

// readBack è l'attore con cui si rilegge un elemento appena scritto: solo la lettura, tranne per chi amministra
// l'organizzazione, che tiene i suoi poteri (con la sola lettura uno spazio o una richiesta riservati gli
// risulterebbero invisibili subito dopo averli scritti, e l'operazione fallirebbe).
func readBack(actor Actor) Actor {
	if ActsAsAdmin(actor) {
		return Actor{AccountID: actor.AccountID, MemberID: actor.MemberID, Permissions: actor.Permissions, IP: actor.IP}
	}
	return Actor{MemberID: actor.MemberID, Permissions: []string{"element.read"}}
}

// RoleHolders sono le persone attive con uno dei ruoli per l'elemento (sull'oggetto o, in mancanza, sull'unità
// responsabile e sopra di essa, poi sull'organizzazione; anche tramite gruppo), con i nomi:
// chi avrebbe dovuto agire, per «al posto di …» e per l'avviso.
func RoleHolders(ctx context.Context, tx pgx.Tx, elementID string, roles []string) (ids, names []string, err error) {
	rows, err := tx.Query(ctx, `select m.id::text, m.display_name from unnest($2::text[]) k(key)
		join roles ro on ro.key = k.key
		cross join lateral role_signer_level($1::uuid, ro.key) lv
		cross join lateral signer_holders($1::uuid, ro.id, lv.level, lv.unit_id) h(member_id)
		join members m on m.id = h.member_id
		group by m.id, m.display_name order by m.display_name`, elementID, roles)
	if err != nil {
		return nil, nil, err
	}
	var id, name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		ids, names = append(ids, id), append(names, name)
		return nil
	})
	return ids, names, err
}

// InPlaceOfRole è «al posto di …» per chi ha un ruolo sull'elemento: i nomi, o il ruolo se nessuno lo ha.
func InPlaceOfRole(names []string, role string) string {
	if len(names) == 0 {
		return role + " (nessuno ha il ruolo)"
	}
	return role + ": " + NamesShort(names)
}

// QueueAdminReview è successivo all'intervento. Nessun revisore disponibile impedisce l'azione.
func QueueAdminReview(ctx context.Context, tx pgx.Tx, a Actor, action, elementID, reason string) error {
	if !ActsAsAdmin(a) {
		return nil
	}
	if _, err := tx.Exec(ctx, `insert into admin_reviews(tenant_id,actor,action,element_id,reason)
 values(app_tenant(),$1,$2,$3,$4)`, a.MemberID, action, sqlval.Nullable(elementID), reason); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select distinct m.id::text from members m join role_assignments ra on ra.tenant_id=m.tenant_id
 and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
 and assignment_active(ra.valid_from, ra.expires_at) and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)
 join roles r on r.tenant_id=ra.tenant_id and r.id=ra.role_id
 where m.status='active' and m.id<>$1 and r.permissions && array['*','tenant.admin']`, a.MemberID)
	if err != nil {
		return err
	}
	to, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(to) == 0 {
		return err
	}
	_, err = notify.EmitDirect(ctx, tx, notify.KindByAdmin, to, map[string]any{"event": "review_needed"})
	return err
}
