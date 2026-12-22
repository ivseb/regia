package identityrules

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/identityrules/internal/identityrulessql"
	"regia/internal/platform/sqlval"
)

const (
	scopePrimaryUnit = "primary_unit"
	scopeOrg         = "org"
)

// Rule è una regola «gruppo IdP ⇒ ruolo» come la legge la pagina Identità aziendale.
type Rule struct {
	ID           string `json:"id"`
	IdPGroupID   string `json:"idp_group_id"`
	IdPGroupName string `json:"idp_group_name"`
	RoleID       string `json:"role_id"`
	RoleName     string `json:"role_name"`
	Scope        string `json:"scope"`
}

// RuleInput è la regola da creare o da provare. Un ambito «org» vale solo con ConfirmOrg.
type RuleInput struct {
	IdPGroupID string `json:"idp_group_id"`
	RoleID     string `json:"role_id"`
	Scope      string `json:"scope"`
	ConfirmOrg bool   `json:"confirm_org"`
}

// List elenca le regole.
func List(ctx context.Context, tx pgx.Tx) ([]Rule, error) {
	rows, err := identityrulessql.New(tx).ListRules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Rule, len(rows))
	for i, r := range rows {
		out[i] = Rule{ID: r.ID, IdPGroupID: r.IdpGroupID, IdPGroupName: r.IdpGroupName, RoleID: r.RoleID, RoleName: r.RoleName, Scope: sqlval.Deref(r.Scope)}
	}
	return out, nil
}

// RoleOption è un ruolo che si può dare per regola, con gli ambiti in cui vale.
type RoleOption struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

// RoleOptions elenca i ruoli che una regola può dare (mai quelli di amministrazione).
func RoleOptions(ctx context.Context, tx pgx.Tx) ([]RoleOption, error) {
	rows, err := identityrulessql.New(tx).RoleOptions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RoleOption, len(rows))
	for i, r := range rows {
		out[i] = RoleOption(r)
	}
	return out, nil
}

// check verifica gruppo IdP, ruolo e ambito della regola. I ruoli di amministrazione non si danno
// per regola.
func check(ctx context.Context, tx pgx.Tx, in RuleInput) error {
	if in.Scope != scopePrimaryUnit && in.Scope != scopeOrg {
		return engine.InvalidCode("validation.idp_rule.scope", "scope", "ambito non valido")
	}
	if !engine.IsUUID(in.IdPGroupID) {
		return engine.ErrNotFound
	}
	if !engine.IsUUID(in.RoleID) {
		return engine.InvalidCode("validation.idp_rule.role", "role_id", "ruolo non valido")
	}
	ok, err := identityrulessql.New(tx).CheckRule(ctx, identityrulessql.CheckRuleParams{IdpGroupID: in.IdPGroupID, RoleID: in.RoleID, Scope: in.Scope})
	if err != nil {
		return err
	}
	if !ok.GroupOk {
		return engine.ErrNotFound
	}
	if !ok.RoleOk {
		return engine.InvalidCode("validation.idp_rule.role", "role_id", "questo ruolo non si può dare per regola con questo ambito")
	}
	return nil
}

// Create salva la regola e riconcilia le persone del gruppo IdP.
func Create(ctx context.Context, tx pgx.Tx, a engine.Actor, in RuleInput) (string, error) {
	if !engine.ActsAsAdmin(a) {
		return "", engine.ErrForbidden
	}
	if err := check(ctx, tx, in); err != nil {
		return "", err
	}
	if in.Scope == scopeOrg && !in.ConfirmOrg {
		return "", engine.InvalidCode("validation.idp_rule.confirm_org", "confirm_org", "una regola sull'organizzazione si conferma esplicitamente")
	}
	id, err := identityrulessql.New(tx).InsertRule(ctx, identityrulessql.InsertRuleParams{
		IdpGroupID: in.IdPGroupID, RoleID: in.RoleID, Scope: in.Scope, MemberID: a.MemberID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.idp_rule.duplicate", "role_id", "la regola c'è già")
	}
	if err != nil {
		return "", err
	}
	if err := syncGroup(ctx, tx, in.IdPGroupID); err != nil {
		return "", err
	}
	return id, record(ctx, tx, a, "idp.rule.create", "idp_group", in.IdPGroupID,
		&ruleAudit{Rule: id, RoleID: in.RoleID, Scope: in.Scope})
}

// Delete toglie la regola: gli incarichi che dava cadono, e solo quelli.
func Delete(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	if !engine.ActsAsAdmin(a) {
		return engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	deleted, err := identityrulessql.New(tx).DeleteRule(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := syncGroup(ctx, tx, deleted.IdpGroupID); err != nil {
		return err
	}
	return record(ctx, tx, a, "idp.rule.delete", "idp_group", deleted.IdpGroupID,
		&ruleAudit{Rule: id, RoleID: deleted.RoleID, Scope: sqlval.Deref(deleted.Scope)})
}

func syncGroup(ctx context.Context, tx pgx.Tx, idpGroupID string) error {
	ids, err := identityrulessql.New(tx).IdpGroupMembers(ctx, idpGroupID)
	if err != nil {
		return err
	}
	return Sync(ctx, tx, ids)
}

// Preview è l'effetto di una regola prima di salvarla.
type Preview struct {
	// People: chi riceverà il ruolo; Units: su quante unità diverse (solo per l'ambito «primary_unit»).
	People int `json:"people"`
	Units  int `json:"units"`
	// WithoutUnit: persone del gruppo senza unità principale, che non ricevono nulla.
	WithoutUnit int `json:"without_unit"`
	// Externals: persone esterne del gruppo, che non ricevono mai un ruolo.
	Externals    int      `json:"externals"`
	Names        []string `json:"names"`
	WithoutNames []string `json:"without_names"`
	NeedsConfirm bool     `json:"needs_confirm"`
}

// PreviewRule conta chi riceverebbe il ruolo, senza scrivere nulla.
func PreviewRule(ctx context.Context, tx pgx.Tx, in RuleInput) (*Preview, error) {
	if err := check(ctx, tx, in); err != nil {
		return nil, err
	}
	out := &Preview{Names: []string{}, WithoutNames: []string{}, NeedsConfirm: in.Scope == scopeOrg}
	q := identityrulessql.New(tx)
	p, err := q.PreviewRule(ctx, identityrulessql.PreviewRuleParams{IdpGroupID: in.IdPGroupID, Scope: in.Scope})
	if err != nil {
		return nil, err
	}
	out.People, out.Units, out.WithoutUnit = int(p.People), int(p.Units), int(p.WithoutUnit)
	out.Names, out.WithoutNames = p.Names, p.WithoutNames
	externals, err := q.PreviewExternals(ctx, in.IdPGroupID)
	out.Externals = int(externals)
	return out, err
}
