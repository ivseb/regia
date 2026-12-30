package architecture

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/sqlval"
)

// Le applicazioni citate dal documento da cui la richiesta è nata (request_applications). Quelle da cambiare già in
// catalogo diventano impatti proposti; le altre si vedono qui, con ciò che si può fare: registrarle, dire quale
// applicazione del catalogo sono, chiedere una verifica a chi le segue, o toglierle.

// CitedApp è un'applicazione citata. Effect dice che cosa le succede (new, change, same, unsure); Registered se in
// Architettura c'è. Chiave e team mancano se chi legge non può vedere l'applicazione.
type CitedApp struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Effect        string  `json:"effect"`
	Note          string  `json:"note"`
	Registered    bool    `json:"registered"`
	ApplicationID *string `json:"application_id,omitempty"`
	Key           *string `json:"application_key,omitempty"`
	Team          *string `json:"team,omitempty"`
}

// ToChange dice se l'applicazione va costruita o modificata.
func (c CitedApp) ToChange() bool { return c.Effect == "new" || c.Effect == "change" }

func citedApps(ctx context.Context, tx pgx.Tx, requestID string) ([]CitedApp, error) {
	rows, err := archsql.New(tx).CitedApplications(ctx, requestID)
	if err != nil {
		return nil, err
	}
	out := make([]CitedApp, len(rows))
	for i, r := range rows {
		out[i] = CitedApp{ID: r.ID, Name: r.Name, Effect: r.Effect, Note: r.Note, Registered: r.Registered,
			ApplicationID: r.ApplicationID, Key: r.ApplicationKey, Team: r.Team}
	}
	return out, nil
}

// KeepCitedApp tiene un'applicazione citata sulla richiesta, o la aggiorna se c'è già. Chi chiama ha già controllato il
// diritto di scrivere la richiesta.
func (s *Service) KeepCitedApp(ctx context.Context, tx pgx.Tx, requestID, applicationID, name, effect, note string, position int) error {
	return archsql.New(tx).SaveCitedApplication(ctx, archsql.SaveCitedApplicationParams{RequestID: requestID, ApplicationID: sqlval.OptionalString(applicationID),
		Name: clip.Runes(strings.TrimSpace(name), 200), Effect: effect, Note: clip.Runes(strings.TrimSpace(note), 1000), Ordinal: int32(position)})
}

// ForgetCitedApps toglie dalla richiesta le applicazioni che il documento non cita più.
func (s *Service) ForgetCitedApps(ctx context.Context, tx pgx.Tx, requestID string, names []string) error {
	keep := make([]string, len(names))
	for i, n := range names {
		keep[i] = strings.ToLower(clip.Runes(strings.TrimSpace(n), 200))
	}
	return archsql.New(tx).ForgetCitedApplications(ctx, archsql.ForgetCitedApplicationsParams{RequestID: requestID, Names: keep})
}

// citedToEdit legge un'applicazione citata e la sua richiesta, e controlla che chi agisce possa cambiarne il perimetro.
func (s *Service) citedToEdit(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (archsql.CitedApplicationRow, *engine.Element, error) {
	if !engine.IsUUID(id) {
		return archsql.CitedApplicationRow{}, nil, engine.ErrNotFound
	}
	row, err := archsql.New(tx).CitedApplication(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, nil, engine.ErrNotFound
	}
	if err != nil {
		return row, nil, err
	}
	req, err := s.request(ctx, tx, actor, row.RequestID)
	if err != nil {
		return row, nil, err
	}
	if ok, err := s.canAnalyse(ctx, tx, actor, req); err != nil || !ok {
		return row, nil, firstErr(err, engine.ErrForbidden)
	}
	return row, req, s.eng.CheckContent(ctx, tx, actor, req)
}

// LinkCitedApp dice quale applicazione del catalogo è quella citata, e la restituisce con la richiesta a cui appartiene.
func (s *Service) LinkCitedApp(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, applicationID string) (CitedApp, string, error) {
	row, req, err := s.citedToEdit(ctx, tx, actor, id)
	if err != nil {
		return CitedApp{}, "", err
	}
	if !engine.IsUUID(applicationID) {
		return CitedApp{}, "", engine.NotFound("application_id", "application", "applicazione inesistente")
	}
	app, err := s.eng.Get(ctx, tx, actor, applicationID)
	if err != nil {
		return CitedApp{}, "", err
	}
	if app.TypeKey != AppType {
		return CitedApp{}, "", engine.NotFound("application_id", "application", "applicazione inesistente")
	}
	if err := archsql.New(tx).LinkCitedApplication(ctx, archsql.LinkCitedApplicationParams{ID: id, ApplicationID: app.ID}); err != nil {
		return CitedApp{}, "", err
	}
	return CitedApp{ID: id, Name: row.Name, Effect: row.Effect, Note: row.Note, Registered: true, ApplicationID: &app.ID, Key: &app.Key}, req.ID,
		auditCited(ctx, tx, actor, req.ID, "demand.cited_app_link")
}

// DropCitedApp toglie dall'elenco un'applicazione che non c'entra.
func (s *Service) DropCitedApp(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	_, req, err := s.citedToEdit(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if err := archsql.New(tx).DropCitedApplication(ctx, id); err != nil {
		return err
	}
	return auditCited(ctx, tx, actor, req.ID, "demand.cited_app_drop")
}

func auditCited(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, action string) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: RequestType, EntityID: requestID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}
