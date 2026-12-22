package deploy

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/vulns"
)

// Un prodotto di terze parti, più installazioni. L'inventario crea un'applicazione per servizio: lo
// stesso software su tre macchine diventa tre applicazioni. JoinProduct le riunisce in quella scelta:
// i servizi, con le loro versioni, installazioni e analisi, passano sotto di lei e le altre, rimaste
// vuote, risultano ritirate. L'associazione diventa «manual», e l'inventario la rispetta
// (inventoryApplication).

// maxJoin è il numero massimo di applicazioni riunite in una volta.
const maxJoin = 50

// JoinInput sono le applicazioni da riunire in quella scelta. Con DryRun si guarda soltanto che cosa cambierebbe.
type JoinInput struct {
	Applications []string `json:"applications"`
	DryRun       bool     `json:"dry_run"`
}

// JoinedApplication è un'applicazione riunita, con i servizi che passano.
type JoinedApplication struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Services []string `json:"services"`
}

// JoinResult dice che cosa passa (o passerebbe) e quali dichiarazioni «VEX» cambiano portata.
type JoinResult struct {
	Applications []JoinedApplication `json:"applications"`
	// StatementsLost: dichiarazioni in vigore delle applicazioni riunite. Non si spostano: varrebbero anche
	// per installazioni che nessuno ha valutato.
	StatementsLost int `json:"statements_lost"`
	// StatementsGained: dichiarazioni in vigore del prodotto, che ora valgono anche per i servizi arrivati.
	StatementsGained int `json:"statements_gained"`
}

// JoinProduct riunisce altre applicazioni di terze parti in quella indicata.
func (s *Service) JoinProduct(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in JoinInput) (*JoinResult, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	target, _, _, typ, err := vulns.ElementRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if typ != architecture.AppType {
		return nil, engine.ErrNotFound
	}
	out, ids, err := resolveJoinApplications(ctx, tx, target, in)
	if err != nil {
		return nil, err
	}
	q := deploysql.New(tx)
	moved, err := s.planJoin(ctx, q, target, ids, out)
	if err != nil {
		return nil, err
	}
	if in.DryRun {
		return out, nil
	}
	if err := s.applyJoin(ctx, tx, q, actor, target, ids, moved, out); err != nil {
		return nil, err
	}
	return out, nil
}

// resolveJoinApplications risolve le applicazioni da riunire, senza doppioni e senza il prodotto stesso.
func resolveJoinApplications(ctx context.Context, tx pgx.Tx, target string, in JoinInput) (*JoinResult, []string, error) {
	out := &JoinResult{Applications: []JoinedApplication{}}
	var ids []string
	for _, r := range in.Applications {
		id, key, title, typ, err := vulns.ElementRef(ctx, tx, r)
		if err != nil || typ != architecture.AppType {
			if err != nil && !errors.Is(err, engine.ErrNotFound) {
				return nil, nil, err
			}
			return nil, nil, engine.NotFound("applications", "application", "applicazione inesistente: %s", strings.TrimSpace(r))
		}
		if id == target {
			return nil, nil, engine.InvalidCode("validation.devsecops.join_self", "applications", "non si può riunire un'applicazione con sé stessa")
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
			out.Applications = append(out.Applications, JoinedApplication{Key: key, Title: title, Services: []string{}})
		}
	}
	if len(ids) == 0 || len(ids) > maxJoin {
		return nil, nil, engine.InvalidValue("applications", "scegli da 1 a %d applicazioni", maxJoin)
	}
	return out, ids, nil
}

// planJoin blocca le applicazioni, verifica che si possano riunire, conta le dichiarazioni che cambiano portata
// e riempie i servizi che passano; restituisce gli identificatori dei servizi spostati.
func (s *Service) planJoin(ctx context.Context, q *deploysql.Queries, target string, ids []string, out *JoinResult) ([]string, error) {
	// Solo terze parti, e con la stessa riservatezza: i servizi di un'applicazione riservata non devono
	// diventare visibili a chi vede l'altra.
	all := append([]string{target}, ids...)
	if err := q.LockApplicationsToJoin(ctx, all); err != nil {
		return nil, err
	}
	compat, err := q.JoinCompatibility(ctx, deploysql.JoinCompatibilityParams{Ids: all, Target: target})
	if err != nil {
		return nil, err
	}
	if compat.Internal > 0 {
		return nil, engine.InvalidCode("validation.devsecops.join_third_party", "applications", "si riuniscono solo applicazioni di terze parti")
	}
	if compat.Confidential > 0 {
		return nil, engine.InvalidCode("validation.devsecops.join_confidential", "applications", "le applicazioni da riunire devono avere la stessa riservatezza")
	}
	scope, err := q.JoinStatementScope(ctx, deploysql.JoinStatementScopeParams{Ids: all, Target: target, Today: s.Today()})
	if err != nil {
		return nil, err
	}
	out.StatementsLost, out.StatementsGained = int(scope.Lost), int(scope.Gained)

	var moved []string
	services, err := q.ServicesOfApplications(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, sv := range services {
		i := slices.Index(ids, sv.ApplicationID)
		out.Applications[i].Services = append(out.Applications[i].Services, sv.Name)
		moved = append(moved, sv.ID)
	}
	return moved, nil
}

// applyJoin sposta i servizi sotto il prodotto, ricalcola ciò che ne dipende e ritira le applicazioni riunite.
func (s *Service) applyJoin(ctx context.Context, tx pgx.Tx, q *deploysql.Queries, actor engine.Actor, target string, ids, moved []string, out *JoinResult) error {
	for _, id := range moved {
		if _, err := s.UpdateService(ctx, tx, actor, id, ServiceInput{Application: &target}); err != nil {
			return err
		}
	}
	// Le eccezioni elencano le singole vulnerabilità: seguono i servizi senza allargarsi.
	if err := q.MoveJoinedExceptions(ctx, deploysql.MoveJoinedExceptionsParams{Ids: ids, Target: target}); err != nil {
		return err
	}
	if err := q.MoveJoinedFixAttempts(ctx, deploysql.MoveJoinedFixAttemptsParams{Ids: ids, Target: &target}); err != nil {
		return err
	}
	// Scadenze e team sono quelli del prodotto, e le dichiarazioni si ricalcolano.
	for _, id := range moved {
		if err := s.RefreshFindings(ctx, tx, id); err != nil {
			return err
		}
	}
	if _, _, err := s.ApplyStatements(ctx, tx); err != nil {
		return err
	}
	// Anche quelle riunite prima in una di queste ora puntano al prodotto.
	if err := q.RetireJoinedApplications(ctx, deploysql.RetireJoinedApplicationsParams{Ids: ids, Target: &target}); err != nil {
		return err
	}
	for i, id := range ids {
		if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.application.join", "application", id, applicationJoinAudit{Into: target, Services: out.Applications[i].Services}); err != nil {
			return err
		}
	}
	return nil
}

// unjoin riporta in esercizio un'applicazione riunita in un'altra, quando le torna un servizio.
func unjoin(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID string) error {
	changed, err := deploysql.New(tx).UnjoinApplication(ctx, appID)
	if err != nil || changed == 0 {
		return err
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.application.restore", "application", appID, applicationUnjoinAudit{By: "service"})
}
