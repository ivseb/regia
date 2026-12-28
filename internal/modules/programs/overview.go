package programs

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/programs/internal/programsql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
	"strings"
)

// Configuration dà in JSON la configurazione dei programmi (programmi, incarichi e applicazioni). Solo per chi
// amministra l'organizzazione; per gli altri ErrForbidden.
func Configuration(ctx context.Context, tx pgx.Tx, a engine.Actor) (json.RawMessage, error) {
	if !a.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	data, err := programsql.New(tx).ProgramsConfiguration(ctx)
	return data, err
}

// Overview è il quadro della pagina Programmi per chi chiama: i programmi visibili con i suoi incarichi, le prove e le
// riserve che lo riguardano e le unità che può scegliere come perimetro. Scegliere un'unità restringe soltanto gli
// elenchi, quindi quelle proposte dipendono da che cosa serve alla persona e non da che cosa può leggere.
func Overview(ctx context.Context, tx pgx.Tx, a engine.Actor) (json.RawMessage, error) {
	q, viewer := programsql.New(tx), sqlval.OptionalString(a.MemberID)
	units, err := q.FocusUnits(ctx, programsql.FocusUnitsParams{Viewer: viewer, Admin: a.Has("tenant.admin"),
		Whole: rbac.WatchesCompany(a.Permissions)})
	if err != nil {
		return nil, err
	}
	return q.ProgramsOverview(ctx, programsql.ProgramsOverviewParams{Viewer: viewer, Admin: a.Has("tenant.admin"),
		Reads: a.Has("element.read"), Units: units})
}

// Publication è l'assegnazione di una richiesta o di un progetto (Ref) a un programma, con i partecipanti e,
// se Headline e Summary sono entrambi compilati, la sintesi che l'organizzazione pubblica con la scadenza
// Milestone (AAAA-MM-GG).
type Publication struct {
	Ref          string   `json:"ref"`
	Program      string   `json:"program"`
	Participants []string `json:"participants"`
	Headline     string   `json:"headline"`
	Summary      string   `json:"summary"`
	Milestone    string   `json:"milestone"`
	Reason       string   `json:"reason"`
}

// Publish assegna una richiesta o un progetto a un programma e ne imposta partecipanti e sintesi pubblicata.
// Solo per chi amministra l'organizzazione; un elemento riservato non può essere pubblicato né avere
// partecipanti. ErrNotFound se il riferimento non esiste.
func Publish(ctx context.Context, tx pgx.Tx, a engine.Actor, p Publication) error {
	if !a.Has("tenant.admin") {
		return engine.ErrForbidden
	}
	if !engine.IsUUID(p.Program) || !validDate(p.Milestone) || len(p.Summary) > 1000 || len(p.Headline) > 200 {
		return invalid(ctx)
	}
	q := programsql.New(tx)
	target, err := q.PublishableElement(ctx, strings.ToUpper(strings.TrimSpace(p.Ref)))
	if err != nil {
		return engine.ErrNotFound
	}
	id, private := target.ID, target.Private
	published := strings.TrimSpace(p.Headline) != "" && strings.TrimSpace(p.Summary) != ""
	if private && (published || len(p.Participants) > 0) {
		return engine.ErrForbidden
	}
	// Azione rimasta quella già scritta nel registro, che non si riscrive (catena di hash).
	if err = record(ctx, tx, a, "area.share", "element", id, p.Reason); err != nil {
		return err
	}
	err = q.UpsertPublication(ctx, programsql.UpsertPublicationParams{Element: id, Program: p.Program, Headline: p.Headline,
		Summary: p.Summary, Milestone: sqlval.OptionalString(p.Milestone), Published: published})
	if err != nil {
		return invalid(ctx)
	}
	if err = q.ClearProgramParticipants(ctx, id); err != nil {
		return err
	}
	for _, pid := range p.Participants {
		if !engine.IsUUID(pid) || pid == p.Program {
			return invalid(ctx)
		}
		if err = q.InsertProgramParticipant(ctx, programsql.InsertProgramParticipantParams{Element: id, Program: pid}); err != nil {
			return invalid(ctx)
		}
	}
	return q.ClaimProgramTree(ctx, id)
}

// Items dà in JSON le richieste e i progetti dei programmi visibili alla persona; program può essere vuoto,
// «all» o l'id di un programma, mine restringe a ciò che la riguarda. Richiede element.read.
func Items(ctx context.Context, tx pgx.Tx, a engine.Actor, program string, mine bool) (json.RawMessage, error) {
	if !a.Has("element.read") {
		return nil, engine.ErrForbidden
	}
	if program != "" && program != "all" && !engine.IsUUID(program) {
		return nil, invalid(ctx)
	}
	data, err := programsql.New(tx).ProgramsItems(ctx, programsql.ProgramsItemsParams{Viewer: a.MemberID, Program: program, Mine: mine, Admin: a.Has("tenant.admin")})
	return data, err
}
