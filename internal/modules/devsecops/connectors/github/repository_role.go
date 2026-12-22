package github

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/i18n"
	"strings"
)

// Un cambio successivo alla conferma richiede la revisione della scheda in Architettura.
func initialRole(ctx context.Context, tx pgx.Tx, cur repoRow, in MapInput) error {
	if in.Role == "" || in.Role == cur.Role {
		return nil
	}
	if in.Status != "confirmed" || cur.Status == "confirmed" || !in.Role.Valid() {
		return invalid("role", i18n.T(i18n.Lang(ctx), "validation.devsecops.repository_role"))
	}
	if n := len([]rune(strings.TrimSpace(in.Reason))); n < 10 || n > 500 {
		return invalid("reason", i18n.T(i18n.Lang(ctx), "validation.devsecops.source_reason"))
	}
	return saveRole(ctx, tx, cur.ID, in.Role, false)
}

func saveRole(ctx context.Context, tx pgx.Tx, id string, role contract.RepositoryRole, checks bool) error {
	// Le impronte di una versione senza ambiente non valgono per un rilascio applicativo.
	return githubsql.New(tx).SetRepositoryRole(ctx, githubsql.SetRepositoryRoleParams{ID: id, Role: string(role), Checks: checks})
}

func changeRole(ctx context.Context, tx pgx.Tx, admin bool, in SourceChange) error {
	if in.Role == "" && !in.DocumentationChecks {
		return nil
	}
	if !admin {
		return engine.ErrForbidden
	}
	if in.Repository == "" || !in.Role.Valid() || (in.DocumentationChecks && in.Role != contract.Documentation) {
		return invalidSource(ctx, "role", "validation.devsecops.repository_role")
	}
	return saveRole(ctx, tx, in.Repository, in.Role, in.DocumentationChecks)
}

func (r Repository) syncEnabled() bool {
	return r.Role != contract.Documentation || r.DocumentationChecks
}

func unsupportedVersion(ctx context.Context) error {
	return invalid("role", i18n.T(i18n.Lang(ctx), "validation.devsecops.repository_version"))
}

// Anche un profilo condiviso che imposta l'ambiente o legge il change dal
// verbale deve produrre una semplice versione per librerie e infrastruttura.
func (r Repository) separateVersion(v *contract.Release) {
	if !r.Role.Application() {
		v.Environment, v.ChangeNumber, v.ChangeTitle = "", "", ""
		v.RequestedBy, v.ApprovedBy, v.ApprovedAt, v.PlannedFor = "", "", nil, nil
		v.ChangeAliases, v.IncludedKeys, v.ChangeProvisional = nil, nil, false
	}
}

// Fra la lettura remota e il salvataggio un amministratore può aver
// cambiato ruolo o associazione. In tal caso si scarta la lettura.
func (r Repository) lockBinding(ctx context.Context, tx pgx.Tx) error {
	if r.Application == nil {
		return engine.ErrConflict
	}
	current, err := githubsql.New(tx).RepositoryBindingCurrent(ctx, githubsql.RepositoryBindingCurrentParams{ID: r.ID, Role: string(r.Role),
		Checks: r.DocumentationChecks, ServiceName: r.ServiceName, FullName: r.FullName, ApplicationID: r.Application.ID})
	if err != nil {
		return err
	}
	if !current {
		return engine.ErrConflict
	}
	return nil
}
