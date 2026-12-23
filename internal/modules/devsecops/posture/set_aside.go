package posture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/modules/devsecops/vulns"
)

// SetAsideInput dice di non correggere adesso: il rischio si accetta fino a una data (accept), o il problema qui non conta
// (not_ours, con la giustificazione). Vale per una libreria (package) o, se non viene da una libreria, per un problema.
type SetAsideInput struct {
	Application   string `json:"application"`
	Package       string `json:"package"`
	Problem       string `json:"problem"`
	Choice        string `json:"choice"`
	Reason        string `json:"reason"`
	Justification string `json:"justification"`
	Until         string `json:"until"`
}

// SetAsideResult: quanti problemi riguarda, e se manca ancora la risposta di qualcun altro.
type SetAsideResult struct {
	Problems int  `json:"problems"`
	Pending  bool `json:"pending"`
}

// SetAside chiede di accettare il rischio o dichiara che i problemi non contano, tutti insieme: chi decide ragiona sulla
// libreria, non su ogni codice. Le regole sono quelle delle eccezioni e delle dichiarazioni.
func (s *Service) SetAside(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SetAsideInput) (*SetAsideResult, error) {
	if !engine.IsUUID(in.Application) {
		return nil, engine.ErrNotFound
	}
	if err := core.AppReadable(ctx, tx, in.Application); err != nil {
		return nil, err
	}
	rows, err := posturesql.New(tx).ProblemsToSetAside(ctx, posturesql.ProblemsToSetAsideParams{ApplicationID: in.Application, Package: in.Package, Problem: in.Problem})
	if err != nil {
		return nil, err
	}
	ids, cves := []string{}, []string{}
	for _, r := range rows {
		ids, cves = append(ids, r.ID), addOnce(cves, r.Cve)
	}
	if len(ids) == 0 {
		return nil, engine.InvalidCode("validation.devsecops.action_nothing", "package", "non c'è più niente da correggere in produzione: aggiorna gli altri ambienti")
	}
	out := &SetAsideResult{Problems: len(cves)}
	switch in.Choice {
	case "accept":
		list, err := s.RequestException(ctx, tx, actor, vulns.ExceptionInput{IDs: ids, Reason: in.Reason, Until: in.Until})
		if err != nil {
			return nil, err
		}
		for _, x := range list {
			out.Pending = out.Pending || x.Status == "pending"
		}
	case "not_ours":
		for _, cve := range cves {
			r, err := s.CreateStatement(ctx, tx, actor, vulns.StatementInput{CVE: cve, Package: in.Package, Application: in.Application, Status: "not_affected",
				Justification: in.Justification, Note: in.Reason, Until: in.Until})
			if err != nil {
				return nil, err
			}
			out.Pending = out.Pending || r.Waiting > 0
		}
	default:
		return nil, engine.InvalidValue("choice", "scelta sconosciuta")
	}
	_, err = s.confirm(ctx, tx, posturesql.AsksToConfirmParams{})
	return out, err
}
