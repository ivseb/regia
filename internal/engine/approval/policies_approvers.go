package approval

import (
	"context"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
	"regia/internal/platform/sqlval"
)

// ApproverKey è la chiave dell'approvatore nella mappa dei nomi.
func ApproverKey(a Approver) string {
	switch {
	case a.Role != "":
		return "role:" + a.Role
	case a.Body != "":
		return "body:" + a.Body
	case a.Group != "":
		return "group:" + a.Group
	default:
		return "member:" + a.Member
	}
}

// approverRefs raccoglie i riferimenti agli approvatori citati dalle regole, divisi per tipo.
type approverRefs struct {
	roles, bodies, members, groups []string
}

// collectApproverRefs elenca ruoli, organi, gruppi e persone citati dalle regole, nell'ordine in cui compaiono.
func collectApproverRefs(rules [][]Rule) approverRefs {
	var roles, bodies, members, groups []string
	for _, rs := range rules {
		for _, r := range rs {
			for _, st := range r.Steps {
				for _, a := range st.Approvers {
					switch {
					case a.Role != "":
						roles = append(roles, a.Role)
					case a.Body != "":
						bodies = append(bodies, a.Body)
					case a.Group != "":
						groups = append(groups, a.Group)
					case engine.IsUUID(a.Member):
						members = append(members, a.Member)
					}
				}
			}
		}
	}
	return approverRefs{roles: roles, bodies: bodies, members: members, groups: groups}
}

// approverNames: nomi leggibili di ruoli, organi e persone citati dalle regole. Un riferimento
// che non esiste più resta senza nome (l'interfaccia lo segnala).
func approverNames(ctx context.Context, tx pgx.Tx, rules ...[]Rule) (map[string]string, error) {
	refs := collectApproverRefs(rules)
	roles, bodies, members, groups := refs.roles, refs.bodies, refs.members, refs.groups
	out := map[string]string{}
	q := policysql.New(tx)
	if len(roles) > 0 {
		rows, err := q.RoleNames(ctx, roles)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out["role:"+sqlval.Deref(r.Key)] = r.Name
		}
	}
	// Un organo preciso ha il suo nome (anche se archiviato: resta riconoscibile); un tipo, i nomi
	// degli organi attivi di quel tipo.
	if len(bodies) > 0 {
		rows, err := q.BodyNames(ctx, bodies)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out["body:"+r.K] = r.N
		}
		if err := standInNames(ctx, tx, bodies, out); err != nil {
			return nil, err
		}
	}
	if len(members) > 0 {
		rows, err := q.MemberNames(ctx, members)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out["member:"+r.ID] = r.DisplayName
		}
	}
	if len(groups) > 0 {
		rows, err := q.GroupNames(ctx, groups)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out["group:"+r.ID] = r.Name
		}
	}
	return out, nil
}

// Choice è un ruolo o un organo che si può scegliere come approvatore.
type Choice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Approvers: ruoli sugli oggetti e organi di governance, ognuno per sé (due organi dello
// stesso tipo sono due scelte), con il nome leggibile. Le persone si cercano con GET /api/v1/members.
func Approvers(ctx context.Context, tx pgx.Tx, actor engine.Actor) (roles, bodies, groups []Choice, err error) {
	if err := requireRead(ctx, tx, actor); err != nil {
		return nil, nil, nil, err
	}
	q := policysql.New(tx)
	roleRows, err := q.ObjectRoleChoices(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	roles = make([]Choice, 0, len(roleRows))
	for _, r := range roleRows {
		roles = append(roles, Choice{Key: sqlval.Deref(r.Key), Name: r.Name})
	}
	bodyRows, err := q.BodyChoices(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	bodies = make([]Choice, 0, len(bodyRows))
	for _, r := range bodyRows {
		bodies = append(bodies, Choice{Key: r.ID, Name: r.Name})
	}
	// Anche i gruppi si scelgono come approvatori.
	groupRows, err := q.GroupChoices(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	groups = make([]Choice, 0, len(groupRows))
	for _, r := range groupRows {
		groups = append(groups, Choice{Key: r.ID, Name: r.Name})
	}
	return roles, bodies, groups, nil
}
