package visibility

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/controlsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
)

// Riservatezza della singola richiesta (migrazione 0167, docs/development/confidentiality.md).
//
// Una richiesta si marca «riservata» con un elenco di persone e gruppi (element_visibility).
// Ogni elemento riservato, e ogni suo discendente, porta in elements.confidential_root_id la
// richiesta marcata da cui dipende (la mantengono i trigger della migrazione). La vedono sempre:
// chi l'ha creata o segnalata, i suoi stakeholder, le persone e i gruppi dell'elenco,
// l'amministratore ("*", tenant.admin) e l'auditor (audit.read). L'amministratore fuori dal pubblico apre
// la scheda d'ufficio, con una motivazione (confidential_admin.go).
// Una parte condivisa con un'unità si apre anche a chi legge nell'unità (conf_shared_ok), con ciò che contiene:
// la radice e le parti accanto restano riservate.
//
// Il filtro sta nel posto più basso possibile:
//   - SQL: conf_can_see(radice, membro) e conf_viewer_ok(radice), che legge la persona da
//     app.viewer (la imposta db.InTenant dal contesto della richiesta);
//   - Go: confVisible per un solo elemento (CanRead), ConfHidden per le ricerche (spaceScope),
//     ConfOK per i moduli che scrivono SQL a mano.

// ConfOK è la condizione SQL «l'elemento con alias a non è una richiesta riservata nascosta alla
// persona che guarda» (app.viewer). Per le query dei moduli che restituiscono elementi o
// conteggi a una persona: senza persona (lavoro di sistema) non esclude nulla.
func ConfOK(a string) string {
	return "(" + a + ".confidential_root_id is null or conf_viewer_ok(" + a + ".confidential_root_id) or conf_shared_ok(" + a + ".shared_read, conf_viewer()))"
}

// ConfText è l'espressione SQL che dà expr se l'elemento con alias a si può vedere, altrimenti un testo vuoto.
// Serve dove una voce riservata resta nell'elenco perché conta nei totali (budget, costi, ore), ma chiave,
// titolo e testi liberi non devono uscire: la riga porta «restricted» e l'interfaccia scrive «Voce riservata».
func ConfText(a, expr string) string {
	return "case when " + ConfOK(a) + " then " + expr + " else '' end"
}

// ConfName è come ConfText ma, al posto del nome nascosto, scrive ConfLabel: per i nomi che finiscono dentro una
// frase o un percorso, dove la riga non può portare «restricted».
func ConfName(ctx context.Context, a, expr string) string {
	return "case when " + ConfOK(a) + " then " + expr + " else '" + ConfLabel(ctx) + "' end"
}

// ConfLabel è il nome che si legge al posto di una voce riservata, nella lingua del contesto.
func ConfLabel(ctx context.Context) string { return i18n.Tc(ctx, "engine.restricted") }

// confBypass: chi vede ogni riservata (amministratore e auditor) o non è una persona.
func confBypass(actor core.Actor) bool {
	return actor.MemberID == "" || actor.Has("*") || actor.Has("tenant.admin") || actor.Has("audit.read")
}

// confVisible dice se l'attore può vedere l'elemento rispetto alla riservatezza.
func (s *Service) confVisible(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (bool, error) {
	if confBypass(actor) {
		return true, nil
	}
	return controlsql.New(tx).ConfVisible(ctx, controlsql.ConfVisibleParams{ElementID: elementID, MemberID: actor.MemberID})
}

// ConfHidden restituisce le radici riservate che l'attore non vede (nil per chi vede tutto).
// Si calcola una volta per ricerca: le richieste riservate sono poche.
func ConfHidden(ctx context.Context, tx pgx.Tx, actor core.Actor) ([]string, error) {
	if confBypass(actor) {
		return nil, nil
	}
	return controlsql.New(tx).ConfHiddenRoots(ctx, actor.MemberID)
}

// ConfHiddenSQL: condizione SQL per l'alias a, con le radici nascoste già calcolate; arg è
// l'argomento già legato (array di uuid).
func ConfHiddenSQL(a, arg string) string {
	return "(" + a + ".confidential_root_id is null or " + a + ".confidential_root_id <> all(" + arg + "::uuid[]) or conf_shared_ok(" + a + ".shared_read, conf_viewer()))"
}

// ConfHolder è una persona o un gruppo dell'elenco «chi la vede».
type ConfHolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Confidentiality è lo stato di riservatezza di un elemento, per la scheda.
type Confidentiality struct {
	// On: l'elemento è riservato (marcato o per via di un genitore).
	On bool `json:"on"`
	// RootID e RootKey: la richiesta marcata da cui dipende (l'elemento stesso se è la radice).
	RootID  string `json:"root_id,omitempty"`
	RootKey string `json:"root_key,omitempty"`
	// Inherited: riservato perché lo è un genitore; l'elenco si cambia sulla radice.
	Inherited bool         `json:"inherited"`
	Members   []ConfHolder `json:"members"`
	Groups    []ConfHolder `json:"groups"`
	// CanEdit: l'attore può marcare e cambiare l'elenco.
	CanEdit bool `json:"can_edit"`
	// CanRemove: l'attore può togliere la riservatezza (confCanRemove); sempre falso se non c'è o si eredita.
	CanRemove bool `json:"can_remove"`
}

// ConfidentialityOf legge lo stato di riservatezza dell'elemento per l'attore.
func (s *Service) ConfidentialityOf(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (*Confidentiality, error) {
	out := &Confidentiality{Members: []ConfHolder{}, Groups: []ConfHolder{}}
	q := controlsql.New(tx)
	rootRow, err := q.ConfRootOf(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if root := rootRow.RootID; root != nil {
		out.On, out.RootID, out.RootKey = true, *root, rootRow.RootKey
		out.Inherited = *root != el.ID
		holders, err := q.ConfHolders(ctx, *root)
		if err != nil {
			return nil, err
		}
		for _, h := range holders {
			if h.MemberID != nil {
				out.Members = append(out.Members, ConfHolder{ID: *h.MemberID, Name: h.Name})
			} else if h.GroupID != nil {
				out.Groups = append(out.Groups, ConfHolder{ID: *h.GroupID, Name: h.Name})
			}
		}
	}
	out.CanEdit = confCanEdit(actor, el) && (!out.On || !out.Inherited)
	if out.On && !out.Inherited {
		if out.CanRemove, err = confCanRemove(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// confCanEdit: chi la vede e può modificarla, più l'amministratore. Chi arriva qui vede già
// l'elemento (Get l'ha controllato).
func confCanEdit(actor core.Actor, el *core.Element) bool {
	if actor.Has("*") || actor.Has("tenant.admin") {
		return true
	}
	return canWrite(actor, el)
}

// confCanRemove: togliere la riservatezza espone l'elemento a tutti, quindi non basta poterlo modificare. Può farlo
// chi l'ha messa (l'ultima volta che è stata messa), il responsabile dell'elemento (l'assegnatario, o chi ne ha un
// ruolo di responsabilità: correctionRoles) e l'amministratore.
func confCanRemove(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	if actor.Has("*") || actor.Has("tenant.admin") || (el.AssigneeID != nil && *el.AssigneeID == actor.MemberID) {
		return true, nil
	}
	mine, err := controlsql.New(tx).ConfMarkedByActor(ctx, controlsql.ConfMarkedByActorParams{ElementID: el.ID, MemberID: actor.MemberID})
	if err != nil || mine {
		return mine, err
	}
	return HasRole(ctx, tx, el.ID, actor.MemberID, CorrectionRoles[el.TypeKey])
}

// SetConfidential marca (on) o smarca la richiesta e imposta chi la vede. La propagazione ai
// discendenti si ferma alle radici annidate (un figlio marcato a sua volta): il loro elenco
// resta, anche quando la madre si smarca. Non si può marcare un
// elemento già riservato da un genitore: si cambia la radice. Chi marca resta nell'elenco se
// altrimenti perderebbe la vista. Smarcare è più stretto di marcare (confCanRemove). Ogni cambio va nell'audit e
// nella storia.
func (s *Service) SetConfidential(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string, on bool, members, groups []string) (*Confidentiality, error) {
	el, err := s.LockForWrite(ctx, tx, actor, elementID)
	if err != nil {
		return nil, err
	}
	allowed := confCanEdit(actor, el) && actor.MemberID != ""
	if !on {
		if allowed, err = confCanRemove(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	}
	if !allowed {
		return nil, core.ErrForbidden
	}
	q := controlsql.New(tx)
	root, err := q.ConfRootID(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if root != nil && *root != el.ID {
		return nil, core.InvalidCode("validation.confidential_inherited", "confidential",
			"la riservatezza viene dalla richiesta madre: si cambia da lì")
	}
	oldM, oldG, err := confList(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if !on {
		return s.confTurnOff(ctx, tx, actor, el, q, root, oldM, oldG)
	}
	return s.confTurnOn(ctx, tx, actor, el, q, root, members, groups, oldM, oldG)
}

// confTurnOff smarca la richiesta: toglie l'elenco di chi la vede e la radice dai discendenti, e lo registra.
func (s *Service) confTurnOff(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, q *controlsql.Queries, root *string, oldM, oldG []string) (*Confidentiality, error) {
	if root == nil {
		return s.ConfidentialityOf(ctx, tx, actor, el)
	}
	if err := q.ConfClearVisibility(ctx, el.ID); err != nil {
		return nil, err
	}
	if err := q.ConfUnmarkTree(ctx, el.ID); err != nil {
		return nil, err
	}
	if err := confRecord(ctx, tx, actor, el, "off", nil, nil, oldM, oldG); err != nil {
		return nil, err
	}
	return s.ConfidentialityOf(ctx, tx, actor, el)
}

// confTurnOn marca la richiesta (o ne cambia l'elenco) e la propaga ai discendenti; chi marca resta nell'elenco se altrimenti perderebbe la vista.
func (s *Service) confTurnOn(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, q *controlsql.Queries, root *string, members, groups, oldM, oldG []string) (*Confidentiality, error) {
	members, groups = dedupe(members), dedupe(groups)
	if err := confCheckHolders(ctx, tx, members, groups); err != nil {
		return nil, err
	}
	if err := q.ConfClearVisibility(ctx, el.ID); err != nil {
		return nil, err
	}
	for _, m := range members {
		if err := q.ConfAddMember(ctx, controlsql.ConfAddMemberParams{ElementID: el.ID, MemberID: m}); err != nil {
			return nil, err
		}
	}
	for _, g := range groups {
		if err := q.ConfAddGroup(ctx, controlsql.ConfAddGroupParams{ElementID: el.ID, GroupID: g}); err != nil {
			return nil, err
		}
	}
	// La richiesta e i suoi discendenti prendono la radice.
	if err := q.ConfMarkTree(ctx, el.ID); err != nil {
		return nil, err
	}
	// Chi marca non deve perdere la vista della propria richiesta.
	sees, err := q.ConfCanSee(ctx, controlsql.ConfCanSeeParams{ElementID: el.ID, MemberID: actor.MemberID})
	if err != nil {
		return nil, err
	}
	if !sees {
		if err := q.ConfAddMemberIfMissing(ctx, controlsql.ConfAddMemberIfMissingParams{ElementID: el.ID, MemberID: actor.MemberID}); err != nil {
			return nil, err
		}
		members = append(members, actor.MemberID)
	}
	kind := "on"
	if root != nil {
		kind = "list"
	}
	if err := confRecord(ctx, tx, actor, el, kind, members, groups, oldM, oldG); err != nil {
		return nil, err
	}
	return s.ConfidentialityOf(ctx, tx, actor, el)
}

func confList(ctx context.Context, tx pgx.Tx, id string) (members, groups []string, err error) {
	rows, err := controlsql.New(tx).ConfList(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		if r.MemberID != "" {
			members = append(members, r.MemberID)
		}
		if r.GroupID != "" {
			groups = append(groups, r.GroupID)
		}
	}
	return members, groups, nil
}

func confCheckHolders(ctx context.Context, tx pgx.Tx, members, groups []string) error {
	q := controlsql.New(tx)
	for _, m := range members {
		if ok, err := q.ConfMemberActive(ctx, m); err != nil || !ok {
			return core.InvalidCode("validation.member_not_found", "members", "persona inesistente")
		}
	}
	for _, g := range groups {
		if ok, err := q.ConfGroupExists(ctx, g); err != nil || !ok {
			return core.InvalidCode("validation.group_not_found", "groups", "gruppo inesistente")
		}
	}
	return nil
}

func dedupe(in []string) []string {
	var out []string
	for _, v := range in {
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// confRecord scrive la storia dell'elemento e l'audit del cambio.
func confRecord(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, kind string, members, groups, oldM, oldG []string) error {
	added := config.ConfidentialAdded{Change: kind, Members: members, Groups: groups}
	removed := config.ConfidentialRemoved{Members: oldM, Groups: oldG}
	if err := config.AddActivity(ctx, tx, el.ID, actor.MemberID, "confidential", "", added, removed); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{
		Action: "element.confidential", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
	}, config.ConfidentialAudit{Change: kind, Key: el.Key, Members: len(members), Groups: len(groups)})
}
