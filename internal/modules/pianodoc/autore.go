package pianodoc

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge"
)

// Autore dal portale (esito dell'ondata 6 §5, aderenza §2.3). Chi il piano indica come autore di un documento lo
// scrive anche se non legge lo spazio dei documenti: di solito la referente di business, col solo ruolo
// «Richiedente», che entra dal portale e scrive i requisiti di business.
//
// Il diritto viene dal dato, non da un ruolo, come la firma dell'UAT dal passo (testmgmt/accettazione.go): è autore
// chi è indicato sul deliverable interno (author_member_id) o fa parte del gruppo autore (author_group_id), finché il
// documento è richiesto. Vale per la sola pagina legata al deliverable: leggerla, prendere il blocco dell'editor,
// salvarla, mandarla in revisione e, se non ha approvatori, segnarla completata. Non dà lo spazio, le altre pagine,
// revisori e approvatori, né la decisione. Verificato l'autore, il modulo agisce con sysActor, che tiene la persona
// come autrice delle versioni, dell'attività e dell'audit. Chi amministra l'organizzazione passa comunque
// (engine.ActsAsAdmin): lo spazio lo legge già.

// AuthorDoc è un documento del piano di cui la persona è autrice.
type AuthorDoc struct {
	DeliverableID   string    `json:"deliverable_id"`
	Key             string    `json:"key"`   // chiave della pagina
	Title           string    `json:"title"` // titolo della pagina
	Name            string    `json:"name"`  // nome del documento nel piano
	Project         Ref       `json:"project"`
	Phase           string    `json:"phase"`
	Status          string    `json:"status"` // pending | delivered | accepted
	State           string    `json:"state"`  // fase della pagina (Bozza, In revisione, Approvata)
	StateCategory   string    `json:"state_category"`
	Controlled      bool      `json:"controlled"`
	Version         int       `json:"version"`
	ApprovedVersion *int      `json:"approved_version"`
	Approvers       []string  `json:"approvers"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// AuthorPage è la pagina da scrivere, con ciò che serve all'editor del portale e nient'altro dello spazio.
type AuthorPage struct {
	PageID         string                 `json:"page_id"`
	Doc            AuthorDoc              `json:"doc"`
	Body           string                 `json:"body"`
	ElementVersion int                    `json:"element_version"`
	Lock           *knowledge.Lock        `json:"lock"`
	Approved       *knowledge.VersionView `json:"approved"` // versione in vigore, se diversa da quella che si scrive
	Reviewers      []knowledge.Person     `json:"reviewers"`
	CanEdit        bool                   `json:"can_edit"`     // né in revisione né obsoleto
	CanSend        bool                   `json:"can_send"`     // «Manda in revisione» è possibile adesso
	Blocked        []string               `json:"blocked"`      // perché non si può mandare in revisione
	CanComplete    bool                   `json:"can_complete"` // senza approvatori: l'autore lo segna completato
	Review         *engine.TransitionView `json:"-"`
}

const authorSelect = `select d.element_id::text, pe.id::text, coalesce(pe.ref, ''), pe.title, de.title, coalesce(pj.ref, ''), pj.title,
		coalesce(ph.name, ''), d.status, coalesce(po.name, ''), coalesce(po.category, ''), coalesce(k.controlled, false),
		coalesce(k.version, 0), k.approved_version, pe.updated_at,
		coalesce((select array_agg(coalesce(m.display_name, g.name) order by coalesce(m.display_name, g.name))
			from stakeholders sh join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'doc_approver'
			left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
			left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
			where sh.element_id = d.kb_page_id), '{}')
	from ext_deliverable d
	join elements de on de.tenant_id = d.tenant_id and de.id = d.element_id and de.deleted_at is null
	join elements pe on pe.tenant_id = d.tenant_id and pe.id = d.kb_page_id and pe.deleted_at is null
	join elements pj on pj.tenant_id = d.tenant_id and pj.id = d.project_id and pj.deleted_at is null
		and (pj.confidential_root_id is null or conf_viewer_ok(pj.confidential_root_id))
	left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
	left join kb_pages k on k.tenant_id = d.tenant_id and k.element_id = d.kb_page_id
	left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
	where d.internal and d.status <> 'cancelled'`

// authorOf: la persona è autrice del deliverable (direttamente o con il suo gruppo).
const authorOf = ` and (d.author_member_id = $1::uuid or d.author_group_id in (select member_groups($1::uuid)))`

func scanAuthorDoc(row pgx.Row) (AuthorDoc, string, error) {
	var d AuthorDoc
	var pageID string
	err := row.Scan(&d.DeliverableID, &pageID, &d.Key, &d.Title, &d.Name, &d.Project.Key, &d.Project.Title, &d.Phase, &d.Status,
		&d.State, &d.StateCategory, &d.Controlled, &d.Version, &d.ApprovedVersion, &d.UpdatedAt, &d.Approvers)
	if d.Approvers == nil {
		d.Approvers = []string{}
	}
	return d, pageID, err
}

// AuthoredDocs elenca i documenti richiesti di cui la persona è autrice: prima quelli da scrivere, poi quelli in
// revisione, poi gli approvati.
func (s *Service) AuthoredDocs(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]AuthorDoc, error) {
	out := []AuthorDoc{}
	if !engine.IsUUID(actor.MemberID) {
		return out, nil
	}
	// Un progetto chiuso o annullato non chiede più documenti: quelli ancora da scrivere escono dall'elenco (se il
	// progetto si riapre tornano), quelli già scritti restano leggibili.
	rows, err := tx.Query(ctx, authorSelect+authorOf+` and not (d.status = 'pending' and pj.resolved_at is not null)
		order by case d.status when 'pending' then 0 when 'delivered' then 1 else 2 end, pj.number, ph.ordinal nulls last, de.number`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		d, _, err := scanAuthorDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// authorDoc trova il documento della pagina se la persona ne è autrice (o amministra l'organizzazione).
func (s *Service) authorDoc(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (AuthorDoc, string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" || !engine.IsUUID(actor.MemberID) {
		return AuthorDoc{}, "", engine.ErrNotFound
	}
	q := authorSelect + ` and (upper(pe.ref) = upper($2) or pe.id::text = $2)`
	if engine.ActsAsAdmin(actor) {
		q += ` and $1::uuid is not null`
	} else {
		q += authorOf
	}
	d, pageID, err := scanAuthorDoc(tx.QueryRow(ctx, q+` limit 1`, actor.MemberID, ref))
	if errors.Is(err, pgx.ErrNoRows) {
		return AuthorDoc{}, "", engine.ErrNotFound
	}
	return d, pageID, err
}

// authorActor: la persona con i diritti del sistema sulla sola pagina (verificata da authorDoc).
func authorActor(actor engine.Actor) engine.Actor {
	a := sysActor(actor)
	a.MemberID = actor.MemberID
	return a
}

// AuthorPage restituisce la pagina all'autore: testo, blocco, versione in vigore e se si può mandare in revisione.
func (s *Service) AuthorPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*AuthorPage, error) {
	d, pageID, err := s.authorDoc(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	sys := authorActor(actor)
	pv, err := s.kb.GetPage(ctx, tx, sys, pageID)
	if err != nil {
		return nil, err
	}
	out := &AuthorPage{PageID: pageID, Doc: d, Body: pv.Page.Body, ElementVersion: pv.Page.ElementVersion, Lock: pv.Lock, Approved: pv.Approved,
		Reviewers: pv.Reviewers, Blocked: []string{}}
	out.Doc.Title, out.Doc.Version, out.Doc.State, out.Doc.StateCategory = pv.Page.Title, pv.Page.Version, pv.Page.State, pv.Page.StateCategory
	cat := pv.Page.StateCategory
	out.CanEdit = !(pv.Page.Controlled && (cat == "in_progress" || cat == "cancelled"))
	if pv.Page.Controlled {
		el, err := s.eng.Get(ctx, tx, sys, pageID)
		if err != nil {
			return nil, err
		}
		trs, err := s.eng.Available(ctx, tx, sys, el)
		if err != nil {
			return nil, err
		}
		for i := range trs {
			if trs[i].To == knowledge.ReviewPhase {
				out.Review = &trs[i]
				out.Blocked = append(out.Blocked, trs[i].Blocked...)
				out.CanSend = len(trs[i].Blocked) == 0
			}
		}
	} else {
		out.CanComplete = (d.Status == "pending" || d.Status == "delivered") && pv.Page.Version >= 2
	}
	return out, nil
}

// AuthorSave salva il testo come nuova versione (stesse regole dell'editor della Knowledge: blocco, versione di
// partenza, niente modifiche in revisione). Il titolo resta quello del piano.
func (s *Service) AuthorSave(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in knowledge.SaveInput) (*AuthorPage, error) {
	_, pageID, err := s.authorDoc(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	in.Title = nil
	if _, err := s.kb.SavePage(ctx, tx, authorActor(actor), pageID, in); err != nil {
		return nil, err
	}
	return s.AuthorPage(ctx, tx, actor, pageID)
}

// AuthorLock prende o rinnova il blocco dell'editor (con force subentra, e il subentro resta nell'audit).
func (s *Service) AuthorLock(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, force bool) (*knowledge.LockResult, error) {
	_, pageID, err := s.authorDoc(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	return s.kb.AcquireLock(ctx, tx, authorActor(actor), pageID, force)
}

// AuthorUnlock lascia il proprio blocco.
func (s *Service) AuthorUnlock(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) error {
	_, pageID, err := s.authorDoc(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	return s.kb.ReleaseLock(ctx, tx, authorActor(actor), pageID)
}

// AuthorSend manda il documento in revisione: si apre la richiesta di approvazione del documento controllato, che
// decidono revisori e approvatori indicati dal piano (chi invia non decide).
func (s *Service) AuthorSend(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, comment string) (*AuthorPage, error) {
	pg, err := s.AuthorPage(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	pageID := pg.Doc.Key
	if !pg.Doc.Controlled {
		return nil, engine.InvalidCode("validation.pianodoc.author_no_review", "ref", "il documento non ha approvatori: non va in revisione, si segna completato")
	}
	if pg.Review == nil {
		return nil, engine.InvalidCode("validation.pianodoc.author_not_draft", "ref", "il documento si manda in revisione dalla bozza")
	}
	if len(pg.Blocked) > 0 {
		why := strings.Join(pg.Blocked, "; ")
		return nil, engine.InvalidParams("validation.pianodoc.author_blocked", "ref", map[string]any{"reasons": why}, "non si può ancora mandare in revisione: %s", why)
	}
	if pg.Doc.Version < 2 {
		return nil, engine.InvalidCode("validation.pianodoc.author_no_version", "ref", "scrivi e salva almeno una versione del testo prima di mandarlo in revisione")
	}
	sys := authorActor(actor)
	el, err := s.eng.Get(ctx, tx, sys, pageID)
	if err != nil {
		return nil, err
	}
	if _, err := s.eng.Transition(ctx, tx, sys, el.ID, knowledge.ReviewPhase, strings.TrimSpace(comment), engine.TransitionOpts{}); err != nil {
		return nil, err
	}
	return s.AuthorPage(ctx, tx, actor, el.ID)
}

// AuthorComplete segna completato un documento senza approvatori (come «Completa» nella scheda Documenti).
func (s *Service) AuthorComplete(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*AuthorPage, error) {
	d, pageID, err := s.authorDoc(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if _, err := s.Complete(ctx, tx, authorActor(actor), d.DeliverableID); err != nil {
		return nil, err
	}
	return s.AuthorPage(ctx, tx, actor, pageID)
}
