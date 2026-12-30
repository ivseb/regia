package discovery

import (
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	dai "regia/internal/ai/discovery"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	dsc "regia/internal/modules/discovery"
)

// reachLinkRequest è un collegamento visto nel codice da scrivere in Architettura. Reverse: è l'altra applicazione a
// chiamare, leggere o inviare.
type reachLinkRequest struct {
	App     string `json:"app"`
	Target  string `json:"target"`
	Type    string `json:"type"`
	Reverse bool   `json:"reverse"`
}

func sameName(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// addReachLink scrive in Architettura un collegamento trovato nel codice, con i permessi di chi lo conferma.
func (s *Server) addReachLink(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest) (bool, error) {
	if e.off["architecture"] {
		return false, engine.ErrForbidden
	}
	if !engine.IsUUID(in.ID) {
		return false, engine.ErrNotFound
	}
	result, ok, err := dsc.LockReach(e.ctx, tx, h.ID, in.ID)
	if err != nil || !ok {
		return false, err
	}
	links := result.Reach.Links
	i := slices.IndexFunc(links, func(l dsc.ReachLink) bool {
		return l.App == in.Link.App && l.Target == in.Link.Target && l.Target != "" && !l.Added
	})
	if i < 0 {
		return false, nil
	}
	rel := architecture.RelationInput{Type: in.Link.Type, Source: links[i].App, Target: links[i].Target}
	if in.Link.Reverse {
		rel.Source, rel.Target = rel.Target, rel.Source
	}
	if _, err := s.Architecture.CreateRelation(e.ctx, tx, e.actor, rel); err != nil {
		return false, err
	}
	links[i].Added = true
	return true, dsc.SaveReach(e.ctx, tx, h.ID, in.ID, result)
}

// proposeReach mette le applicazioni da cambiare fra gli impatti proposti della richiesta. Le conferma chi ne fa
// l'analisi: qui non nasce nessun impatto.
func (s *Server) proposeReach(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in discoveryRequest, apps []dsc.ProposalApp, requestID string) error {
	if len(in.Reach) > maxOpenLookups {
		return engine.InvalidValue("reach", "Scegli al massimo cinque ricerche.")
	}
	var hints []dai.ImpactHint
	for _, id := range in.Reach {
		if !engine.IsUUID(id) {
			return engine.ErrNotFound
		}
		result, ok, err := dsc.LockReach(e.ctx, tx, h.ID, id)
		if err != nil {
			return err
		}
		if !ok {
			return engine.ErrNotFound
		}
		for _, a := range result.Reach.Apps {
			if a.Verdict == dsc.ReachChange && a.Type == architecture.AppType {
				hints = append(hints, dai.ImpactHint{ApplicationID: a.ID, Reason: a.Note})
			}
		}
	}
	for _, a := range apps {
		if a.ID == "" || !a.ToChange() {
			continue
		}
		el, err := s.Engine.Get(e.ctx, tx, e.actor, a.ID)
		if ignoreGone(err) != nil {
			return err
		}
		twice := slices.ContainsFunc(hints, func(h dai.ImpactHint) bool { return h.ApplicationID == a.ID })
		if err == nil && el.TypeKey == architecture.AppType && el.StateCategory != "cancelled" && !twice {
			hints = append(hints, dai.ImpactHint{ApplicationID: el.ID, Reason: a.Reason, New: a.Effect == "new"})
		}
	}
	return dai.ProposeImpacts(e.ctx, tx, requestID, e.p.MemberID, hints)
}

// keepApps tiene sulla richiesta tutte le applicazioni che il documento cita, anche quelle che nessuno deve cambiare. Una
// bozza senza applicazioni non ne parla: quelle che la richiesta ha già restano.
func (s *Server) keepApps(tx pgx.Tx, e *discoveryEnv, requestID string, apps []dsc.ProposalApp) error {
	var names []string
	for i, a := range apps {
		if a.Effect == "" || strings.TrimSpace(a.Name) == "" {
			continue
		}
		known := ""
		if a.ID != "" {
			if _, err := s.Engine.Get(e.ctx, tx, e.actor, a.ID); err == nil {
				known = a.ID
			} else if ignoreGone(err) != nil {
				return err
			}
		}
		if err := s.Architecture.KeepCitedApp(e.ctx, tx, requestID, known, a.Name, a.Effect, a.Reason, i); err != nil {
			return err
		}
		names = append(names, a.Name)
	}
	if len(names) == 0 {
		return nil
	}
	return s.Architecture.ForgetCitedApps(e.ctx, tx, requestID, names)
}
