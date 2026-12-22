package docplan

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/docplan/internal/docplansql"
)

type holders struct {
	members []string
	groups  []string
}

// roleHolders: chi ha il ruolo sul progetto (solo persone attive).
func roleHolders(ctx context.Context, tx pgx.Tx, projectID, role string) (holders, error) {
	var h holders
	if role == "" {
		return h, nil
	}
	// Più ruoli separati da virgola sono un ripiego: vale il primo che sul progetto ha almeno un titolare
	// («project_pmo,project_manager»: chi coordina, e se nessuno è nominato il project manager).
	if parts := splitRoles(role); len(parts) > 1 {
		for _, r := range parts {
			got, err := roleHolders(ctx, tx, projectID, r)
			if err != nil || !got.empty() {
				return got, err
			}
		}
		return h, nil
	}
	rows, err := docplansql.New(tx).RoleHolders(ctx, docplansql.RoleHoldersParams{ProjectID: projectID, Role: role})
	if err != nil {
		return h, err
	}
	for _, r := range rows {
		if r.MemberID != nil {
			h.members = append(h.members, *r.MemberID)
		}
		if r.GroupID != nil {
			h.groups = append(h.groups, *r.GroupID)
		}
	}
	return h, nil
}

// splitRoles separa l'elenco di ruoli di ripiego di una riga del piano («a,b»), senza voci vuote.
func splitRoles(role string) []string {
	var out []string
	for _, r := range strings.Split(role, ",") {
		if r = strings.TrimSpace(r); r != "" {
			out = append(out, r)
		}
	}
	return out
}

func groupID(ctx context.Context, tx pgx.Tx, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	id, err := docplansql.New(tx).GroupID(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func addUnique(list []string, v string) []string {
	if v == "" {
		return list
	}
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// docRoles: autore, approvatori e revisori di una riga del piano sul progetto. Senza un revisore indicato, i revisori
// sono gli approvatori (la politica dei documenti decide se servono due passi).
func docRoles(ctx context.Context, tx pgx.Tx, projectID string, r Row) (author, approvers, reviewers holders, err error) {
	if author, err = roleHolders(ctx, tx, projectID, r.AuthorRole); err != nil {
		return
	}
	var g string
	if g, err = groupID(ctx, tx, r.AuthorGroup); err != nil {
		return
	}
	author.groups = addUnique(author.groups, g)
	if approvers, err = roleHolders(ctx, tx, projectID, r.ApproverRole); err != nil {
		return
	}
	if g, err = groupID(ctx, tx, r.ApproverGroup); err != nil {
		return
	}
	approvers.groups = addUnique(approvers.groups, g)
	reviewers = approvers
	if r.ReviewerRole != "" {
		var rv holders
		if rv, err = roleHolders(ctx, tx, projectID, r.ReviewerRole); err != nil {
			return
		}
		if !rv.empty() {
			reviewers = rv
		}
	}
	return
}

func setDocStakeholders(ctx context.Context, tx pgx.Tx, act engine.Actor, pageID string, reviewers, approvers holders) error {
	for role, h := range map[string]holders{"doc_reviewer": reviewers, "doc_approver": approvers} {
		for _, m := range h.members {
			if err := engine.SetStakeholder(ctx, tx, act, pageID, role, m, "", false); err != nil {
				return err
			}
		}
		for _, g := range h.groups {
			if err := engine.SetStakeholder(ctx, tx, act, pageID, role, "", g, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// fillRoles: il documento è nato quando il progetto non aveva ancora chi lo scrive o chi lo approva (per esempio un
// progetto senza PM). Appena il ruolo c'è, il documento lo riceve: l'autore se manca, e gli approvatori se la pagina
// non ne ha ancora nessuno (quindi non è mai andata in revisione). Chi è già indicato non si tocca.
func (s *Service) fillRoles(ctx context.Context, tx pgx.Tx, act engine.Actor, proj *engine.Element, r Row, d existing) error {
	if d.pageID == "" {
		return nil
	}
	author, approvers, reviewers, err := docRoles(ctx, tx, proj.ID, r)
	if err != nil {
		return err
	}
	q := docplansql.New(tx)
	noAuthor, err := q.HasNoAuthor(ctx, d.id)
	if err != nil {
		return err
	}
	if noAuthor && !author.empty() {
		var m, g *string
		if len(author.members) > 0 {
			m = &author.members[0]
			if err := q.FillPageAssignee(ctx, docplansql.FillPageAssigneeParams{ID: d.pageID, MemberID: m}); err != nil {
				return err
			}
		}
		if len(author.groups) > 0 {
			g = &author.groups[0]
		}
		if err := q.FillAuthor(ctx, docplansql.FillAuthorParams{ElementID: d.id, MemberID: m, GroupID: g}); err != nil {
			return err
		}
	}
	if approvers.empty() {
		return nil
	}
	hasApprover, err := q.PageHasApprover(ctx, d.pageID)
	if err != nil {
		return err
	}
	if hasApprover {
		return nil
	}
	if err := s.kb.ControlWith(ctx, tx, act, d.pageID); err != nil {
		return err
	}
	return setDocStakeholders(ctx, tx, act, d.pageID, reviewers, approvers)
}
