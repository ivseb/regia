package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Chi firma un ciclo senza progetto.
//
// La politica dell'accettazione indica di solito un ruolo, e un ruolo si ha su un elemento. Con un progetto
// l'elemento è il progetto. Senza, la consegna la descrivono i legami che il ciclo ha già: il change, la richiesta
// da cui il change nasce, l'applicazione. La firma si apre sul primo di questi dove la politica trova qualcuno, e lì
// resta la sua storia; se non trova nessuno si dice chi manca e dove indicarlo.

// Genere dell'elemento su cui si apre la firma.
const (
	spotChange      = "change"
	spotRequest     = "request"
	spotApplication = "application"
)

// Motivi per cui nessuno può firmare, dal più generico al più preciso: fra più elementi si dice il più preciso.
const (
	whyContext = "context" // il ciclo non dice che cosa si consegna
	whyPolicy  = "policy"  // la politica non indica nessuno che possa firmare
	whySigner  = "signer"  // nessuno ha il ruolo che firma
	whySelf    = "self"    // potrebbe firmare solo chi sta chiedendo
)

var signerGaps = []string{whyContext, whyPolicy, whySigner, whySelf}

// AcceptanceSigner dice chi firmerà un ciclo senza progetto (Names) e su quale elemento è indicato (On, di genere
// Kind: change, request, application).
type AcceptanceSigner struct {
	Names []string `json:"names"`
	Kind  string   `json:"kind"`
	On    Ref      `json:"on"`
	el    *engine.Element
}

// MissingSigner dice che cosa manca perché qualcuno possa firmare: il ruolo senza persone (Role) e l'applicazione
// su cui indicarle, se il ciclo o il suo change ne hanno una.
type MissingSigner struct {
	Role        string `json:"role"`
	Application *Ref   `json:"application,omitempty"`
}

// requestState dice se l'accettazione si può chiedere: why è il motivo per cui no (vuoto = sì). Senza progetto porta
// anche chi firmerebbe, oppure che cosa manca.
type requestState struct {
	why     string
	signer  *AcceptanceSigner
	missing *MissingSigner
}

// askerRole è il ruolo che, oltre a chi gestisce i test, può chiedere la firma: chi conduce il change e chi risponde
// dell'applicazione, come il responsabile per il suo progetto.
func askerRole(kind string) string {
	switch kind {
	case spotChange:
		return "change_manager"
	case spotApplication:
		return "application_owner"
	}
	return ""
}

// mayAsk dice se l'attore può chiedere la firma di un ciclo senza progetto.
func mayAsk(ctx context.Context, tx pgx.Tx, actor engine.Actor, spots []testsql.AcceptanceSpotsRow) (bool, error) {
	if actor.Has(PermWrite) {
		return true, nil
	}
	for _, sp := range spots {
		role := askerRole(sp.Kind)
		if role == "" {
			continue
		}
		if ok, err := engine.HasRole(ctx, tx, sp.ID, actor.MemberID, []string{role}); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// findSigner cerca chi può firmare fra gli elementi del ciclo che l'attore legge. Chi ha il ruolo proprio
// sull'elemento viene prima di chi lo ha più in alto (reparto, organizzazione): altrimenti un titolare generale
// varrebbe sul change e nasconderebbe il responsabile indicato sull'applicazione.
func (s *Service) findSigner(ctx context.Context, tx pgx.Tx, actor engine.Actor, spots []testsql.AcceptanceSpotsRow) (requestState, error) {
	out := requestState{why: whyContext, missing: &MissingSigner{}}
	for _, sp := range spots {
		el, err := s.eng.Get(ctx, tx, actor, sp.ID)
		if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			continue
		}
		if err != nil {
			return out, err
		}
		routes, err := s.ap.PreviewCases(ctx, tx, actor, el, StageAcceptance, map[string]approval.Facts{"": {}})
		if err != nil {
			return out, err
		}
		route := routes[""]
		if route == nil || route.Gap || len(route.Entries) == 0 {
			out.note(sp.Kind, el, route)
			continue
		}
		found := &AcceptanceSigner{Names: signerNames(route), Kind: sp.Kind, On: Ref{ID: el.ID, Key: el.Key, Title: el.Title}, el: el}
		own, err := namedOn(ctx, tx, el.ID, route)
		if err != nil {
			return out, err
		}
		if own {
			return requestState{signer: found}, nil
		}
		if out.signer == nil {
			out.signer = found
		}
	}
	if out.signer != nil {
		return requestState{signer: out.signer}, nil
	}
	if out.why != whySigner {
		out.missing = nil
	}
	return out, nil
}

// note registra perché su questo elemento non firma nessuno, tenendo il motivo più preciso.
func (o *requestState) note(kind string, el *engine.Element, route *approval.Route) {
	why, role := whyPolicy, ""
	if route != nil {
		if i := slices.IndexFunc(route.Entries, func(d approval.Destination) bool { return d.Gap }); i >= 0 {
			switch d := route.Entries[i]; {
			case d.Excluded > 0:
				why = whySelf
			case d.Kind == "role":
				why, role = whySigner, d.Label
			}
		}
	}
	if slices.Index(signerGaps, why) > slices.Index(signerGaps, o.why) {
		o.why = why
	}
	if role != "" {
		o.missing.Role = role
	}
	if kind == spotApplication && o.missing.Application == nil {
		o.missing.Application = &Ref{ID: el.ID, Key: el.Key, Title: el.Title}
	}
}

// signerNames elenca una volta sola le persone del percorso di firma; per un organo, il suo nome.
func signerNames(route *approval.Route) []string {
	out := []string{}
	for _, d := range route.Entries {
		names := append(slices.Clone(d.Names), d.Substitutes...)
		if d.Kind == "body" {
			names = []string{d.Label}
		}
		for _, n := range names {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// namedOn dice se chi firma è indicato proprio su quell'elemento. Persone, gruppi e organi scelti dalla politica
// non dipendono dall'elemento: vale il primo.
func namedOn(ctx context.Context, tx pgx.Tx, elementID string, route *approval.Route) (bool, error) {
	roles := []string{}
	for _, d := range route.Entries {
		if d.Kind == "role" {
			roles = append(roles, d.Role)
		}
	}
	if len(roles) == 0 {
		return true, nil
	}
	return testsql.New(tx).RoleHeldOn(ctx, testsql.RoleHeldOnParams{ElementID: elementID, Roles: roles})
}

// AcceptanceRoles elenca i ruoli che la politica dell'accettazione chiama a firmare. La pagina dell'applicazione li
// propone in «Persone e ruoli»: è lì che un ciclo senza progetto trova il responsabile di business.
func AcceptanceRoles(ctx context.Context, tx pgx.Tx) ([]string, error) {
	_, raw, err := approval.ActiveStagePolicy(ctx, tx, StageAcceptance)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p approval.Policy
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	out := []string{}
	for _, r := range p.Rules {
		for _, st := range r.Steps {
			for _, a := range st.Approvers {
				if a.Role != "" && !slices.Contains(out, a.Role) {
					out = append(out, a.Role)
				}
			}
		}
	}
	return out, nil
}

// signerRefusal traduce in errore il motivo per cui nessuno può firmare un ciclo senza progetto.
func signerRefusal(st requestState) error {
	switch st.why {
	case whyContext:
		return engine.InvalidCode("validation.testing.acceptance_context", "project", "indica che cosa si consegna: il progetto, il change oppure l'applicazione con la versione")
	case whySelf:
		return engine.InvalidCode("validation.testing.acceptance_self", "approval", "può firmare solo chi sta chiedendo la firma: falla chiedere a un'altra persona")
	case whySigner:
		if app := st.missing.Application; app != nil {
			return engine.InvalidParams("validation.testing.acceptance_signer", "approval", i18n.P{"role": st.missing.Role, "application": app.Title},
				"nessuno può firmare: in Persone e ruoli dell'applicazione %s manca «%s»", app.Title, st.missing.Role)
		}
		return engine.InvalidParams("validation.testing.acceptance_signer_nowhere", "application", i18n.P{"role": st.missing.Role},
			"nessuno può firmare: manca «%s». Indica l'applicazione del ciclo oppure collega il change alla sua richiesta", st.missing.Role)
	}
	return engine.InvalidCode("validation.testing.acceptance_no_approvers", "approval", "nessuno è indicato per firmare l'accettazione: configuralo in Chi approva")
}

// decideRequest dice se l'attore può chiedere ora l'accettazione del ciclo, che è nello stato status.
func (s *Service) decideRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *CycleView, status string) (requestState, error) {
	switch {
	case sqlval.Deref(v.Kind) != KindAcceptance:
		return requestState{why: "kind"}, nil
	case status == AcceptRequested:
		return requestState{why: "requested"}, nil
	case status == AcceptSigned:
		return requestState{why: "signed"}, nil
	case v.Counts.Planned == 0:
		return requestState{why: "empty"}, nil
	case v.Origin == originImport && !v.Counts.anyOutcome():
		return requestState{why: "results"}, nil
	}
	if v.Project != nil {
		if actor.Has(PermWrite) {
			return requestState{}, nil
		}
		ok, err := engine.HasRole(ctx, tx, v.Project.ID, actor.MemberID, []string{"project_manager"})
		if err != nil || ok {
			return requestState{}, err
		}
		return requestState{why: "permission"}, nil
	}
	spots, err := testsql.New(tx).AcceptanceSpots(ctx, v.ID)
	if err != nil {
		return requestState{}, err
	}
	if ok, err := mayAsk(ctx, tx, actor, spots); err != nil || !ok {
		return requestState{why: "permission"}, err
	}
	return s.findSigner(ctx, tx, actor, spots)
}

// anyOutcome: almeno un caso ha un esito (i «non applicabili» non lo sono).
func (c Counts) anyOutcome() bool { return c.Passed+c.Failed+c.Blocked > 0 }
