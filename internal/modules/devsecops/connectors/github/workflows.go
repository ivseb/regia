package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"go.yaml.in/yaml/v3"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/contract"
)

// Le pipeline di un repository: l'elenco dei workflow (GET /repos/{r}/actions/workflows, permesso
// «Actions» in lettura) e, per ognuno, gli eventi che lo avviano e i nomi dei job letti dal file
// YAML nel ramo predefinito (permesso «Contents» in lettura). Se l'elenco non si può leggere
// (403 o 404) la sincronizzazione prosegue e la scheda dell'applicazione lo dice. L'elenco si
// consegna solo quando cambia (impronta in repoCursors.Workflows) o con una lettura completa.

const (
	maxWorkflowFiles = 40
	workflowDir      = ".github/workflows/"
)

// parseWorkflowYAML ricava dal file di un workflow gli eventi che lo avviano (la chiave «on») e i
// nomi dei job, nell'ordine del file (il nome scritto nel job, altrimenti la sua chiave).
func parseWorkflowYAML(b []byte) (triggers, jobs []string, err error) {
	var doc yaml.Node
	if err = yaml.Unmarshal(b, &doc); err != nil {
		return nil, nil, err
	}
	root := &doc
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("il file non è un workflow")
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, val := root.Content[i], root.Content[i+1]
		switch key.Value {
		// «on» come chiave è un testo per YAML 1.2; alcuni file hanno «true» per l'antico «on» di YAML 1.1.
		case "on", "true":
			switch val.Kind {
			case yaml.ScalarNode:
				triggers = append(triggers, val.Value)
			case yaml.SequenceNode:
				for _, e := range val.Content {
					triggers = append(triggers, e.Value)
				}
			case yaml.MappingNode:
				for j := 0; j+1 < len(val.Content); j += 2 {
					triggers = append(triggers, val.Content[j].Value)
				}
			}
		case "jobs":
			if val.Kind != yaml.MappingNode {
				continue
			}
			for j := 0; j+1 < len(val.Content); j += 2 {
				name := val.Content[j].Value
				if job := val.Content[j+1]; job.Kind == yaml.MappingNode {
					for k := 0; k+1 < len(job.Content); k += 2 {
						if job.Content[k].Value == "name" && job.Content[k+1].Kind == yaml.ScalarNode && strings.TrimSpace(job.Content[k+1].Value) != "" {
							name = job.Content[k+1].Value
						}
					}
				}
				jobs = append(jobs, name)
			}
		}
	}
	return triggers, jobs, nil
}

// workflowMark è l'impronta dell'elenco: cambia quando un workflow nasce, sparisce o viene modificato.
func workflowMark(list []ghapi.Workflow) string {
	parts := make([]string, 0, len(list))
	for _, w := range list {
		parts = append(parts, strconv.FormatInt(w.ID, 10)+"@"+w.UpdatedAt.UTC().Format("20060102T150405")+":"+w.State)
	}
	sort.Strings(parts)
	h := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(h[:8])
}

// readWorkflows legge l'elenco dei workflow e i loro file. set nil: niente da consegnare (l'elenco è
// invariato). Un errore del fornitore diverso da 403 e 404 è un avviso; solo il limite di velocità
// e l'annullamento del contesto sono errori.
func (s *Service) readWorkflows(ctx context.Context, cl *ghapi.Client, r repoRow, svc contract.Service, prevMark string, full bool) (set *contract.WorkflowSet, mark string, warns []string, err error) {
	list, lerr := cl.Workflows(ctx, r.FullName)
	if lerr != nil {
		if _, ok := ghapi.IsRateLimited(lerr); ok || ctx.Err() != nil {
			return nil, prevMark, nil, lerr
		}
		reason := ""
		switch {
		case ghapi.IsForbidden(lerr):
			reason = contract.WorkflowsForbidden
		case ghapi.IsNotFound(lerr):
			reason = contract.WorkflowsNotFound
		default:
			return nil, prevMark, []string{"elenco dei workflow non letto: " + lerr.Error()}, nil
		}
		// Nessun permesso: lo si dice una volta sola, finché non cambia.
		if mark = "unreadable:" + reason; !full && mark == prevMark {
			return nil, mark, nil, nil
		}
		return &contract.WorkflowSet{Service: svc, Unreadable: reason, At: s.o.Now().UTC()}, mark, nil, nil
	}
	mark = workflowMark(list)
	if !full && mark == prevMark {
		return nil, mark, nil, nil
	}
	out := &contract.WorkflowSet{Service: svc, Items: []contract.Workflow{}, At: s.o.Now().UTC()}
	files := 0
	for _, w := range list {
		cw := contract.Workflow{ExternalID: strconv.FormatInt(w.ID, 10), Name: w.Name, Path: w.Path, State: w.State, URL: w.HTMLURL, UpdatedAt: w.UpdatedAt,
			Triggers: []string{}, Jobs: []string{}}
		// I workflow dinamici di GitHub (Pages, Dependabot) non hanno un file in .github/workflows.
		if strings.HasPrefix(w.Path, workflowDir) && files < maxWorkflowFiles {
			files++
			b, _, ferr := cl.FileOrNil(ctx, r.FullName, w.Path, r.DefaultBranch)
			switch {
			case ferr != nil:
				if _, ok := ghapi.IsRateLimited(ferr); ok || ctx.Err() != nil {
					return nil, prevMark, warns, ferr
				}
				warns = append(warns, fmt.Sprintf("file del workflow %s non letto: %v", w.Path, ferr))
				mark = "" // si riprova alla prossima lettura
			case b != nil:
				tr, jobs, perr := parseWorkflowYAML(b)
				if perr != nil {
					warns = append(warns, fmt.Sprintf("file del workflow %s non interpretato: %v", w.Path, perr))
					break
				}
				if tr != nil {
					cw.Triggers = tr
				}
				if jobs != nil {
					cw.Jobs = jobs
				}
			}
		}
		out.Items = append(out.Items, cw)
	}
	return out, mark, warns, nil
}

// stepWorkflows è il passo della sincronizzazione di un repository che legge i workflow.
func (s *Service) stepWorkflows(ctx context.Context, cl *ghapi.Client, r repoRow, svc contract.Service, cur repoCursors, next *repoCursors, objs *repoObjects, full bool) ([]string, error) {
	set, mark, warns, err := s.readWorkflows(ctx, cl, r, svc, cur.Workflows, full)
	if err != nil {
		return warns, err
	}
	objs.workflows = set
	next.Workflows = mark
	return warns, nil
}

// ingestWorkflows consegna l'elenco dei workflow, se c'è e se l'Ingestor li conserva.
func ingestWorkflows(ctx context.Context, tx pgx.Tx, ing contract.Ingestor, act engine.Actor, set *contract.WorkflowSet) error {
	if wi, ok := ing.(contract.WorkflowIngestor); ok && set != nil {
		return wi.IngestWorkflows(ctx, tx, act, *set)
	}
	return nil
}
