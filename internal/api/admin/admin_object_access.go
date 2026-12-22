package admin

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/requirements"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Il motivo è un codice localizzato nella scheda della persona e nella verifica inversa.
type accessDecision struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
	Detail  string `json:"detail,omitempty"`
}

type fieldAccess struct {
	Key     string         `json:"key"`
	Name    string         `json:"name"`
	Visible bool           `json:"visible"`
	Write   accessDecision `json:"write"`
}

type objectPerson struct {
	Channels   map[string]accessDecision `json:"channels"`
	Fields     []fieldAccess             `json:"fields"`
	ID         string                    `json:"member_id"`
	Name       string                    `json:"name"`
	MemberType string                    `json:"-"`
	Account    string                    `json:"-"`
	Active     bool                      `json:"-"`
	Read       accessDecision            `json:"read"`
	Write      accessDecision            `json:"write"`
	Sign       accessDecision            `json:"sign"`
	Export     accessDecision            `json:"export"`
	Sources    []string                  `json:"sources"`
}

const objectAccessPage = 12

// adminObjectAccess serve sia la scheda della persona (member_id) sia il controllo
// inverso su un elemento. I permessi si ricalcolano ad ogni interrogazione.
func (s *Server) adminObjectAccess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	params := r.URL.Query()
	member := params.Get("member_id")
	filter := strings.TrimSpace(params.Get("q"))
	offset, _ := strconv.Atoi(params.Get("offset"))
	if offset < 0 || offset > 1_000_000 || len(filter) > 250 || (member != "" && !admin.ValidID(member)) {
		shared.WriteProblem(w, r, http.StatusBadRequest, "validation", "Filtro non valido.")
		return
	}
	var out struct {
		PageSize int            `json:"page_size"`
		Key      string         `json:"key"`
		Title    string         `json:"title"`
		Items    []objectPerson `json:"items"`
		More     bool           `json:"more"`
	}
	out.PageSize = objectAccessPage
	err := s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		// Chi amministra deve poter aprire l'oggetto prima di chiederne la diagnosi.
		el, err := s.Engine.Get(ctx, tx, shared.ActorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return err
		}
		if el.Key == "" {
			return engine.ErrNotFound
		}
		out.Key, out.Title = el.Key, el.Title
		off, err := shared.OffModules(ctx, tx)
		if err != nil {
			return err
		}
		scope, err := s.channelScope(ctx, tx, el, off)
		if err != nil {
			return err
		}
		people, err := admin.ObjectAccessMembers(ctx, tx, member, filter, offset, objectAccessPage+1)
		if err != nil {
			return err
		}
		for _, m := range people {
			out.Items = append(out.Items, objectPerson{ID: m.ID, Name: m.Name, MemberType: m.MemberType, Account: m.Account, Active: m.Active})
		}
		if member != "" && len(out.Items) == 0 {
			return engine.ErrNotFound
		}
		if len(out.Items) > objectAccessPage {
			out.Items = out.Items[:objectAccessPage]
			out.More = true
		}
		for i := range out.Items {
			m := &out.Items[i]
			if err := admin.ActAsMember(ctx, tx, m.ID); err != nil {
				return err
			}
			if err := s.objectDecisions(db.WithViewer(ctx, m.ID), tx, p.TenantID, el, m, scope); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) objectDecisions(ctx context.Context, tx pgx.Tx, tenant string, el *engine.Element, m *objectPerson, scope accessScope) error {
	initObjectDecisions(el, m, scope)
	switch {
	case !m.Active:
		m.Read.Reason = "inactive"
		return nil
	case m.MemberType == "supplier":
		m.Read.Reason = "supplier"
		return nil
	}
	perms, err := auth.MemberPermissions(ctx, tx, auth.Membership{TenantID: tenant, MemberID: m.ID, MemberType: m.MemberType})
	if err != nil {
		return err
	}
	a := engine.Actor{Person: true, MemberID: m.ID, AccountID: m.Account, Permissions: perms}
	rights, err := s.Engine.Rights(ctx, tx, a, el.SpaceID)
	if err != nil {
		return err
	}
	obj, err := s.Engine.Get(ctx, tx, a, el.ID)
	if err != nil {
		return readDenial(err, el, m, rights)
	}
	m.Read = accessDecision{Allowed: true, Reason: "role"}
	switch {
	case a.Has("*"):
		m.Read.Reason = "admin"
	case rights.Restricted || !a.Has("element.read") && rights.Read:
		m.Read.Reason = "space"
	case !a.Has("element.read") || !engine.CanReadType(a, obj.TypeKey):
		m.Read.Reason = "involved"
	}
	if err := s.writeDecision(ctx, tx, a, obj, m, rights); err != nil {
		return err
	}
	if err := s.signDecision(ctx, tx, a, obj, m); err != nil {
		return err
	}
	if err := s.exportDecision(ctx, tx, a, obj, m); err != nil {
		return err
	}
	if err := s.channelDecisions(ctx, tx, a, obj, m, scope); err != nil {
		return err
	}
	// Solo le fonti pertinenti all’oggetto, al suo spazio e ai permessi di lettura e modifica.
	m.Sources, err = admin.ObjectAccessSources(ctx, tx, m.ID, el.SpaceID, el.ID, engine.ReadPermissionOf(el.TypeKey), rights.Restricted && !a.Has("*"))
	return err
}

// initObjectDecisions parte da «nascosto» per scrittura, firma ed esportazione e prepara i canali.
func initObjectDecisions(el *engine.Element, m *objectPerson, scope accessScope) {
	m.Sources = []string{}
	m.Fields = []fieldAccess{}
	m.Channels = map[string]accessDecision{}
	for k, reason := range scope.reasons {
		m.Channels[k] = accessDecision{Reason: reason}
	}
	m.Write = accessDecision{Reason: "hidden"}
	m.Sign = m.Write
	m.Export = m.Write
	switch el.TypeKey {
	case requirements.RequestType, requirements.ProjectType, requirements.WorkPackageType, requirements.ImpactType:
		if scope.csvOff {
			m.Export.Reason = "disabled"
		}
	default:
		m.Export.Reason = "na"
	}
}

// readDenial traduce il rifiuto di lettura nel motivo mostrato; un errore imprevisto torna al chiamante.
func readDenial(err error, el *engine.Element, m *objectPerson, rights engine.SpaceRights) error {
	var byType *engine.TypeReadError
	switch {
	case errors.As(err, &byType):
		m.Read = accessDecision{Reason: "type", Detail: byType.Perm}
	case errors.Is(err, engine.ErrNotFound), errors.Is(err, engine.ErrForbidden):
		m.Read.Reason = "denied"
		if rights.Restricted && !rights.Read {
			m.Read.Reason = "restricted"
		} else if el.Confidential {
			m.Read.Reason = "confidential"
		}
	default:
		return err
	}
	return nil
}

// writeDecision decide se la persona può modificare l'oggetto a mano e per quale ragione.
func (s *Server) writeDecision(ctx context.Context, tx pgx.Tx, a engine.Actor, obj *engine.Element, m *objectPerson, rights engine.SpaceRights) error {
	err := s.Engine.ManualEditAccess(ctx, tx, a, obj)
	var invalid *engine.ValidationError
	switch {
	case err == nil:
		m.Write = accessDecision{Allowed: true, Reason: "role"}
		switch {
		case a.Has("*"):
			m.Write.Reason = "admin"
		case rights.Restricted || !a.Has("element.write") && rights.Write:
			m.Write.Reason = "space"
		case !a.Has("element.write"):
			m.Write.Reason = "reporter"
		}
	case errors.Is(err, engine.ErrForbidden):
		m.Write.Reason = "denied"
	case errors.As(err, &invalid):
		m.Write.Reason = "locked"
	default:
		return err
	}
	return nil
}

// signDecision decide se la persona ha una firma da dare sull'oggetto, scorrendo le approvazioni in corso.
func (s *Server) signDecision(ctx context.Context, tx pgx.Tx, a engine.Actor, obj *engine.Element, m *objectPerson) error {
	m.Sign.Reason = "none"
	approvals, err := s.Approvals.ForElement(ctx, tx, a, obj.ID)
	if err != nil {
		return err
	}
	for _, req := range approvals {
		if req.Status != "pending" {
			continue
		}
		if m.Sign.Reason == "none" {
			m.Sign.Reason = "notYourTurn"
		}
		for _, step := range req.Steps {
			if step.CanDecide {
				m.Sign = accessDecision{Allowed: true, Reason: "assigned", Detail: step.Approver}
				if step.ByAdmin {
					m.Sign.Reason = "override"
				} else if step.OnBehalfOf != nil {
					m.Sign.Reason = "delegation"
					m.Sign.Detail = *step.OnBehalfOf
				}
				break
			}
			if step.NotYou != "" || step.YouSigned {
				m.Sign.Reason = "independent"
			}
		}
		if m.Sign.Allowed {
			break
		}
	}
	return nil
}

// exportDecision decide se la persona può esportare la matrice, quando il tipo lo prevede e l'esportazione non è spenta.
func (s *Server) exportDecision(ctx context.Context, tx pgx.Tx, a engine.Actor, obj *engine.Element, m *objectPerson) error {
	if m.Export.Reason != "hidden" {
		return nil
	}
	_, _, err := s.Requirements.MatrixScope(ctx, tx, a, obj.ID)
	switch {
	case err == nil:
		m.Export = accessDecision{Allowed: true, Reason: "matrix"}
	case errors.Is(err, engine.ErrForbidden), errors.Is(err, engine.ErrNotFound):
		m.Export.Reason = "denied"
	default:
		return err
	}
	return nil
}
