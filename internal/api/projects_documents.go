package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// «Scrivi la scheda di progetto»: dalla scheda «Documenti» del progetto nasce una pagina del modello
// «Scheda di progetto», già collegata al progetto, con ciò che il sistema sa già (obiettivo dalla
// descrizione, persone dai ruoli, milestone dal piano, budget approvato se chi scrive lo vede).

func (s *Server) projectDocumentationSheet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Space string `json:"space"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	s.kbPageJSON(w, r, p, false, http.StatusCreated, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		if s.kb == nil || s.proj == nil {
			return nil, engine.ErrNotFound
		}
		ctx := r.Context()
		if strings.TrimSpace(in.Space) == "" {
			return nil, engine.Required("space", "scegli lo spazio di documentazione")
		}
		el, err := s.eng.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if el.TypeKey != projects.TypeProject {
			return nil, engine.InvalidCode("validation.projects.sheet_type", "ref", "la scheda di progetto si scrive su un progetto")
		}
		vars, err := s.projectSheetVars(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		return s.kb.CreateFromTemplate(ctx, tx, actor, knowledge.FromTemplateInput{
			Space:    strings.TrimSpace(in.Space),
			Title:    fmt.Sprintf("%s · %s: scheda di progetto", el.Key, el.Title),
			Template: knowledge.TemplateProjectSheet,
			Vars:     vars,
			LinkTo:   el.ID,
			Note:     "Scheda creata dal progetto",
		})
	})
}

// projectSheetVars compila i segnaposto del modello con ciò che l'attore può vedere del progetto.
func (s *Server) projectSheetVars(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (map[string]string, error) {
	vars := map[string]string{"obiettivo": strings.TrimSpace(el.BodyText)}

	rows, err := tx.Query(ctx, `select r.name, coalesce(m.display_name, g.name, u.name, '')
		from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		left join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.org_unit_id
		where sh.element_id = $1 order by r.name, 2`, el.ID)
	if err != nil {
		return nil, err
	}
	type pair struct{ role, who string }
	var people []pair
	for rows.Next() {
		var x pair
		if err := rows.Scan(&x.role, &x.who); err != nil {
			rows.Close()
			return nil, err
		}
		people = append(people, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(people) > 0 {
		var b strings.Builder
		b.WriteString("| ruolo | persona |\n|---|---|\n")
		for _, x := range people {
			fmt.Fprintf(&b, "| %s | %s |\n", schedaCella(x.role), schedaCella(x.who))
		}
		vars["persone"] = b.String()
	}

	n, plan, err := s.proj.Numbers(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	var ms strings.Builder
	for _, it := range plan.Items {
		if it.Kind != projects.TypeMilestone || it.Restricted || it.StateCategory == "cancelled" {
			continue
		}
		if ms.Len() == 0 {
			ms.WriteString("| milestone | prevista | stato |\n|---|---|---|\n")
		}
		date := ""
		if it.End != nil {
			date = isoToIT(*it.End)
		}
		fmt.Fprintf(&ms, "| %s | %s | %s |\n", schedaCella(it.Title), date, schedaCella(it.State))
	}
	vars["milestone"] = ms.String()

	if b := n.Budget; b != nil && b.ApprovedCents != nil {
		vars["budget"] = fmt.Sprintf("Budget approvato: **%s %s**.", eurCents(*b.ApprovedCents), b.Currency)
	}
	return vars, nil
}

// schedaCella rende sicuro un testo dentro una cella di tabella Markdown.
func schedaCella(s string) string {
	return strings.TrimSpace(strings.NewReplacer("|", "/", "\n", " ", "\r", " ").Replace(s))
}

// isoToIT riscrive 2026-03-31 come 31/03/2026.
func isoToIT(d string) string {
	if len(d) >= 10 && d[4] == '-' && d[7] == '-' {
		return d[8:10] + "/" + d[5:7] + "/" + d[0:4]
	}
	return d
}

// eurCents scrive un importo in centesimi con il punto alle migliaia e la virgola ai decimali.
func eurCents(c int64) string {
	neg := c < 0
	if neg {
		c = -c
	}
	whole := fmt.Sprintf("%d", c/100)
	var out []byte
	for i := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, whole[i])
	}
	s := fmt.Sprintf("%s,%02d", out, c%100)
	if neg {
		s = "-" + s
	}
	return s
}
