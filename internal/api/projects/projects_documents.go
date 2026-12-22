package projects

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	knowledgehttp "regia/internal/api/knowledge"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// projectDocumentationSheet crea nello spazio di documentazione indicato la scheda del progetto, collegata al progetto. Lo spazio è obbligatorio; l'elemento deve essere un progetto.
func (s *Server) projectDocumentationSheet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in spaceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&knowledgehttp.Server{State: s.State}).KbPageJSON(w, r, p, false, http.StatusCreated, func(tx pgx.Tx, actor engine.Actor) (*knowledge.PageView, error) {
		if s.Knowledge == nil || s.Projects == nil {
			return nil, engine.ErrNotFound
		}
		ctx := r.Context()
		if strings.TrimSpace(in.Space) == "" {
			return nil, engine.Required("space", "scegli lo spazio di documentazione")
		}
		el, err := s.Engine.Get(ctx, tx, actor, r.PathValue("ref"))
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
		return s.Knowledge.CreateFromTemplate(ctx, tx, actor, knowledge.FromTemplateInput{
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

	people, err := knowledge.RoleHoldersOf(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if len(people) > 0 {
		var b strings.Builder
		b.WriteString("| ruolo | persona |\n|---|---|\n")
		for _, x := range people {
			fmt.Fprintf(&b, "| %s | %s |\n", tabCell(x.Role), tabCell(x.Who))
		}
		vars["persone"] = b.String()
	}

	n, plan, err := s.Projects.Numbers(ctx, tx, actor, el.ID)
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
		fmt.Fprintf(&ms, "| %s | %s | %s |\n", tabCell(it.Title), date, tabCell(it.State))
	}
	vars["milestone"] = ms.String()

	if b := n.Budget; b != nil && b.ApprovedCents != nil {
		vars["budget"] = fmt.Sprintf("Budget approvato: **%s %s**.", eurCents(*b.ApprovedCents), b.Currency)
	}
	return vars, nil
}

// tabCell rende sicuro un testo dentro una cella di tabella Markdown.
func tabCell(s string) string {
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
