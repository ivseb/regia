package docplan

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/docplan/internal/docplansql"
	"regia/internal/modules/knowledge"
)

// Autore dal portale. Chi il piano indica come autore di un documento lo
// scrive anche se non legge lo spazio dei documenti: di solito la referente di business, col solo ruolo
// «Richiedente», che entra dal portale e scrive i requisiti di business.
//
// Il diritto viene dal dato, non da un ruolo, come la firma dell'UAT dal passo (testmgmt/acceptance.go): è autore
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

// authorRow è la riga del documento dell'autore, come la legge il database.
type authorRow struct {
	DeliverableID, PageID, PageKey, PageTitle, Name, ProjectKey, ProjectTitle, Phase, Status, State, StateCategory string
	Controlled                                                                                                     bool
	Version                                                                                                        int32
	ApprovedVersion                                                                                                *int32
	UpdatedAt                                                                                                      time.Time
	Approvers                                                                                                      []string
}

// authorDocOf converte la riga letta dal database nel documento mostrato all'autore e nell'id della pagina.
func authorDocOf(r authorRow) (AuthorDoc, string) {
	d := AuthorDoc{DeliverableID: r.DeliverableID, Key: r.PageKey, Title: r.PageTitle, Name: r.Name, Project: Ref{Key: r.ProjectKey, Title: r.ProjectTitle},
		Phase: r.Phase, Status: r.Status, State: r.State, StateCategory: r.StateCategory, Controlled: r.Controlled, Version: int(r.Version),
		ApprovedVersion: intPtr(r.ApprovedVersion), UpdatedAt: r.UpdatedAt, Approvers: r.Approvers}
	if d.Approvers == nil {
		d.Approvers = []string{}
	}
	return d, r.PageID
}

func intPtr(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

// AuthoredDocs elenca i documenti richiesti di cui la persona è autrice: prima quelli da scrivere, poi quelli in
// revisione, poi gli approvati.
func (s *Service) AuthoredDocs(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]AuthorDoc, error) {
	out := []AuthorDoc{}
	if !engine.IsUUID(actor.MemberID) {
		return out, nil
	}
	// Un progetto chiuso o annullato non chiede più i documenti: quelli ancora da scrivere escono dall'elenco (se il
	// progetto si riapre tornano), quelli già scritti restano leggibili.
	rows, err := docplansql.New(tx).AuthoredDocs(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		d, _ := authorDocOf(authorRow(r))
		out = append(out, d)
	}
	return out, nil
}

// authorDoc trova il documento della pagina se la persona ne è autrice (o amministra l'organizzazione).
func (s *Service) authorDoc(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (AuthorDoc, string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" || !engine.IsUUID(actor.MemberID) {
		return AuthorDoc{}, "", engine.ErrNotFound
	}
	r, err := docplansql.New(tx).AuthorDocByRef(ctx, docplansql.AuthorDocByRefParams{MemberID: actor.MemberID, Ref: ref, AsAdmin: engine.ActsAsAdmin(actor)})
	if errors.Is(err, pgx.ErrNoRows) {
		return AuthorDoc{}, "", engine.ErrNotFound
	}
	if err != nil {
		return AuthorDoc{}, "", err
	}
	d, pageID := authorDocOf(authorRow(r))
	return d, pageID, nil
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
		return nil, engine.InvalidCode("validation.docplan.author_no_review", "ref", "il documento non ha approvatori: non va in revisione, si segna completato")
	}
	if pg.Review == nil {
		return nil, engine.InvalidCode("validation.docplan.author_not_draft", "ref", "il documento si manda in revisione dalla bozza")
	}
	if len(pg.Blocked) > 0 {
		why := strings.Join(pg.Blocked, "; ")
		// I parametri di traduzione degli errori sono dati liberi del motore: restano una mappa.
		return nil, engine.InvalidParams("validation.docplan.author_blocked", "ref", map[string]any{"reasons": why}, "non si può ancora mandare in revisione: %s", why)
	}
	if pg.Doc.Version < 2 {
		return nil, engine.InvalidCode("validation.docplan.author_no_version", "ref", "scrivi e salva almeno una versione del testo prima di mandarlo in revisione")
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
