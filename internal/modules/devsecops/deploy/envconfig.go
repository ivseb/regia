package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Ambienti e rami governati (Prepara → «Ambienti e rami»): tipo, alias e «da ignorare» per ogni
// ambiente visto, i rami duraturi che si mostrano nella matrice, l'ambiente detto da un'analisi.

// EnvKinds sono i tipi di ambiente, dal primo all'ultimo del percorso. Vuoto: non detto.
var EnvKinds = []string{"development", "integration", "testing", "preproduction", "production"}

var kindByName = map[string]string{
	"dev": "development", "development": "development", "sviluppo": "development", "alpha": "development",
	"int": "integration", "integration": "integration", "integrazione": "integration",
	"test": "testing", "qa": "testing", "collaudo": "testing", "uat": "testing", "staging": "testing", "stage": "testing",
	"pre": "preproduction", "preprod": "preproduction", "pre-prod": "preproduction", "preproduzione": "preproduction", "beta": "preproduction",
}

// envKind è il tipo che Regia propone per un ambiente nuovo, dal nome.
func envKind(name string, prod bool) string {
	if prod {
		return "production"
	}
	return kindByName[strings.ToLower(name)]
}

// EnvConfig è un ambiente nella configurazione.
type EnvConfig struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Production bool     `json:"production"`
	Ordinal    int      `json:"ordinal"`
	Kind       string   `json:"kind"`
	Ignored    bool     `json:"ignored"`
	Aliases    []string `json:"aliases"`
	// Services e LastDeploy: quanti servizi ci hanno girato e quando l'ultimo deploy.
	Services   int        `json:"services"`
	LastDeploy *time.Time `json:"last_deploy"`
}

func envConfigs(ctx context.Context, tx pgx.Tx) ([]EnvConfig, error) {
	rows, err := deploysql.New(tx).EnvironmentConfigs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]EnvConfig, len(rows))
	for i, r := range rows {
		out[i] = EnvConfig{ID: r.ID, Name: r.Name, Production: r.IsProduction, Ordinal: r.Ordinal, Kind: r.Kind, Ignored: r.Ignored,
			Aliases: r.Aliases, Services: int(r.Services), LastDeploy: r.LastDeploy}
	}
	return out, nil
}

// DefaultDurableBranches: i rami che durano, nei flussi più comuni. Il tenant li cambia.
var DefaultDurableBranches = []string{"main", "master", "develop", "release/*", "hotfix/*"}

// DurableBranches sono i modelli dei rami duraturi (glob: release/* vale per release/2.6).
func DurableBranches(ctx context.Context, tx pgx.Tx) ([]string, error) {
	bs, err := deploysql.New(tx).DurableBranches(ctx)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && bs == nil) {
		return slices.Clone(DefaultDurableBranches), nil
	}
	return bs, err
}

// BranchIsDurable dice se il ramo è duraturo: confronta il nome (senza il prefisso refs/heads/)
// con i modelli glob e, in alternativa, a parità di nome ignorando le maiuscole.
func BranchIsDurable(patterns []string, branch string) bool {
	b := strings.TrimPrefix(strings.TrimSpace(branch), "refs/heads/")
	for _, p := range patterns {
		if ok, _ := path.Match(p, b); ok || strings.EqualFold(p, b) {
			return true
		}
	}
	return false
}

// BranchSettings sono i rami duraturi (Default: valgono quelli predefiniti) e dopo quanti giorni un ramo
// fermo esce dalla vista. Days a zero in salvataggio lascia il valore che c'è.
type BranchSettings struct {
	Durable []string `json:"durable_branches"`
	Default bool     `json:"default"`
	Days    int      `json:"branch_days"`
}

// Branches restituisce i rami duraturi.
func (s *Service) Branches(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*BranchSettings, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	row, err := deploysql.New(tx).BranchSettings(ctx)
	days := DefaultBranchDays
	if err == nil {
		days = int(row.BranchDays)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	bs := row.DurableBranches
	if bs == nil {
		return &BranchSettings{Durable: slices.Clone(DefaultDurableBranches), Default: true, Days: days}, nil
	}
	return &BranchSettings{Durable: bs, Days: days}, nil
}

// SaveBranches salva i rami duraturi. Un elenco vuoto vuol dire nessun ramo nella matrice.
func (s *Service) SaveBranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BranchSettings) (*BranchSettings, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	out := []string{}
	for _, p := range in.Durable {
		p = strings.TrimPrefix(strings.TrimSpace(p), "refs/heads/")
		if p == "" || slices.Contains(out, p) {
			continue
		}
		if _, err := path.Match(p, "x"); err != nil || len(p) > 120 {
			return nil, engine.InvalidValue("durable_branches", "modello di ramo non valido: %s", p)
		}
		out = append(out, p)
	}
	if len(out) > 50 {
		return nil, engine.OutOfRange("durable_branches", 0, 50, "al massimo 50 modelli di ramo")
	}
	if in.Days != 0 && (in.Days < 1 || in.Days > 365) {
		return nil, engine.OutOfRange("branch_days", 1, 365, "i giorni vanno da 1 a 365")
	}
	// Senza impostazioni salvate i tempi di supporto dei runtime sono quelli predefiniti:
	// la riga nuova li copia, così non spariscono.
	raw, err := json.Marshal(core.DefaultRuntimes)
	if err != nil {
		return nil, err
	}
	saved, err := deploysql.New(tx).SaveBranchSettings(ctx, deploysql.SaveBranchSettingsParams{Runtimes: raw, DurableBranches: out,
		UpdatedBy: core.IngestOptional(actor.MemberID), Days: int32(in.Days), DefaultDays: DefaultBranchDays}) // Days è già limitato a 0-365
	if err != nil {
		return nil, err
	}
	days := int(saved)
	if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.branches.update", "devsecops_settings", "", branchesAudit{DurableBranches: out, BranchDays: days}); err != nil {
		return nil, err
	}
	return &BranchSettings{Durable: out, Days: days}, nil
}

// DeclareFromReport: un'analisi che dice l'ambiente (l'analisi periodica di prod) fa da
// dichiarazione solo se Regia non ha mai visto deploy del servizio in quell'ambiente. Se li ha
// visti valgono quelli: un'analisi non sposta la versione che gira.
func (s *Service) DeclareFromReport(ctx context.Context, tx pgx.Tx, ref vulns.SvcRef, env, version, digest string, at time.Time) error {
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return err
	}
	envID, _, err := ensureEnv(ctx, tx, env, st)
	if err != nil {
		return err
	}
	known, err := deploysql.New(tx).EnvironmentSeen(ctx, deploysql.EnvironmentSeenParams{ID: envID, ServiceID: &ref.ID})
	if err != nil {
		return err
	}
	if known.Ignored || known.Seen {
		return nil
	}
	extRef := "scan:" + env + ":" + version
	if err := deploysql.New(tx).DeclareScanDeployment(ctx, deploysql.DeclareScanDeploymentParams{ID: db.NewID(), ApplicationID: sqlval.OptionalString(ref.AppID),
		EnvironmentID: envID, Version: version, At: at, ExternalRef: &extRef, ServiceID: &ref.ID, Digest: core.IngestOptional(digest)}); err != nil {
		return err
	}
	if err := markInstalled(ctx, tx, ref.ID, envID, at); err != nil {
		return err
	}
	return s.RefreshFindings(ctx, tx, ref.ID)
}

const (
	// DefaultBranchDays sono i giorni di inattività dopo cui un ramo esce dalla vista, finché
	// il tenant non ne sceglie altri.
	DefaultBranchDays = 30
	// ReadyDays: una proposta automatica con la pipeline verde e non unita si segnala dopo due giorni.
	ReadyDays = 2
	// ReviewDays: una pull request con la pipeline verde che aspetta la revisione, dopo tre.
	ReviewDays = 3
)
