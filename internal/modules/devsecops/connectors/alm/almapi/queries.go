package almapi

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------
// Lettura
// ---------------------------------------------------------------------

// Domain è un dominio con i suoi progetti.
type Domain struct {
	Name     string   `json:"name"`
	Projects []string `json:"projects"`
}

// Projects elenca i domini e i progetti visibili all'utente.
func (c *Client) Projects(ctx context.Context) ([]Domain, error) {
	var out struct {
		Domains struct {
			Domain []struct {
				Name     string `json:"Name"`
				Projects struct {
					Project []struct {
						Name string `json:"Name"`
					} `json:"Project"`
				} `json:"Projects"`
			} `json:"Domain"`
		} `json:"Domains"`
	}
	if err := c.get(ctx, "/rest/domains", url.Values{"include-projects-info": {"y"}}, &out); err != nil {
		return nil, err
	}
	list := []Domain{}
	for _, d := range out.Domains.Domain {
		dd := Domain{Name: d.Name, Projects: []string{}}
		for _, p := range d.Projects.Project {
			dd.Projects = append(dd.Projects, p.Name)
		}
		list = append(list, dd)
	}
	return list, nil
}

// Query è una lettura di una collezione di un progetto.
type Query struct {
	Domain, Project string
	Collection      string   // test-sets, test-instances, runs, defects, release-cycles, releases, test-set-folders, tests, defect-links
	Filter          string   // il contenuto delle graffe di query, per esempio last-modified[>="2026-01-01 00:00:00"]
	Fields          []string // campi minimi
	OrderBy         string   // per esempio last-modified[ASC];id[ASC]
	Limit           int      // entità massime in tutto (0 = 5000)
}

// Entity è un'entità di ALM: nome del campo → valore (stringa; vuota se il campo non ha valore).
type Entity map[string]string

type entitiesJSON struct {
	Entities []struct {
		Fields []struct {
			Name   string `json:"Name"`
			Values []struct {
				Value          any `json:"value"`
				ReferenceValue any `json:"ReferenceValue"`
			} `json:"values"`
		} `json:"Fields"`
	} `json:"entities"`
	TotalResults int `json:"TotalResults"`
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// Entities legge una collezione pagina per pagina; each può fermare la lettura.
func (c *Client) Entities(ctx context.Context, q Query, each func(Entity) (stop bool, err error)) error {
	max := q.Limit
	if max <= 0 {
		max = 5000
	}
	path := "/rest/domains/" + url.PathEscape(q.Domain) + "/projects/" + url.PathEscape(q.Project) + "/" + q.Collection
	read := 0
	for start := 1; read < max; start += PageSize {
		v := url.Values{}
		if q.Filter != "" {
			v.Set("query", "{"+q.Filter+"}")
		}
		if len(q.Fields) > 0 {
			v.Set("fields", strings.Join(q.Fields, ","))
		}
		if q.OrderBy != "" {
			v.Set("order-by", "{"+q.OrderBy+"}")
		}
		n := min(PageSize, max-read)
		v.Set("page-size", strconv.Itoa(n))
		v.Set("start-index", strconv.Itoa(start))
		var out entitiesJSON
		if err := c.get(ctx, path, v, &out); err != nil {
			return err
		}
		for _, e := range out.Entities {
			ent := make(Entity, len(e.Fields))
			for _, f := range e.Fields {
				val := ""
				if len(f.Values) > 0 {
					val = str(f.Values[0].Value)
					if val == "" {
						val = str(f.Values[0].ReferenceValue)
					}
				}
				ent[f.Name] = val
			}
			read++
			stop, err := each(ent)
			if err != nil || stop {
				return err
			}
		}
		if len(out.Entities) < n || (out.TotalResults > 0 && start-1+len(out.Entities) >= out.TotalResults) {
			return nil
		}
	}
	return nil
}

// Count dice quante entità della collezione rispondono al filtro (TotalResults), leggendo una
// pagina di un'entità sola: serve all'anteprima della migrazione.
func (c *Client) Count(ctx context.Context, q Query) (int, error) {
	path := "/rest/domains/" + url.PathEscape(q.Domain) + "/projects/" + url.PathEscape(q.Project) + "/" + q.Collection
	v := url.Values{}
	if q.Filter != "" {
		v.Set("query", "{"+q.Filter+"}")
	}
	v.Set("fields", "id")
	v.Set("page-size", "1")
	v.Set("start-index", "1")
	var out entitiesJSON
	if err := c.get(ctx, path, v, &out); err != nil {
		return 0, err
	}
	return out.TotalResults, nil
}

// BaseURL è l'indirizzo di qcbin del client (per i link agli allegati).
func (c *Client) BaseURL() string { return c.o.BaseURL }

// ParseTime legge una data di ALM nell'ora del server; vuota o non valida = nil. Accetta anche
// la sola data (exec-date) e la data con l'ora separata (execution-date ed execution-time).
func (c *Client) ParseTime(s string) *time.Time { return ParseTime(s, c.o.Location) }

// ParseTime legge una data di ALM nel fuso indicato.
func ParseTime(s string, loc *time.Location) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, layout := range []string{TimeLayout, time.DateOnly} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return &t
		}
	}
	return nil
}

// FormatTime scrive una data per un filtro, nell'ora del server.
func (c *Client) FormatTime(t time.Time) string { return t.In(c.o.Location).Format(TimeLayout) }

// Quote mette un valore tra virgolette per un filtro di ALM.
func Quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, ``) + `"` }

// IDs scrive un filtro «campo[1 or 2 or 3]» (solo id numerici).
func IDs(field string, ids []string) string {
	ok := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, err := strconv.Atoi(id); err == nil {
			ok = append(ok, id)
		}
	}
	return field + "[" + strings.Join(ok, " or ") + "]"
}
