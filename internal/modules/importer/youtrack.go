package importer

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Lettura dall'API REST di YouTrack (documentata pubblicamente), con un token permanente:
//   - GET /api/issues?query=project: X con $top e $skip, campi scelti con «fields»;
//   - GET /api/workItems per le ore del progetto;
//   - GET /api/agiles per gli sprint con le date e gli elementi pianificati.
// Il tipo «Subtask» dei collegamenti diventa la gerarchia (genitore e figli).

const ytIssueFields = "id,idReadable,summary,description,created,updated,resolved,project(shortName)," +
	"reporter(login,fullName,email),tags(name)," +
	"customFields(name,$type,value(name,login,fullName,email,minutes,presentation,text,id))," +
	"links(direction,linkType(name),issues(idReadable))," +
	"comments(id,text,created,author(login,fullName,email))," +
	"attachments(id,name,url,created,size,author(login,fullName,email))"

type ytUser struct {
	Login    string `json:"login"`
	FullName string `json:"fullName"`
	Email    string `json:"email"`
}

func (u *ytUser) ref() *UserRef {
	if u == nil || (u.Login == "" && u.FullName == "") {
		return nil
	}
	r := u.Login
	if r == "" {
		r = u.FullName
	}
	name := u.FullName
	if name == "" {
		name = r
	}
	return &UserRef{Ref: r, Name: name, Email: strings.ToLower(u.Email)}
}

// ytCustomField è un campo personalizzato di una issue YouTrack, con il valore ancora da interpretare.
type ytCustomField struct {
	Name  string          `json:"name"`
	Type  string          `json:"$type"`
	Value json.RawMessage `json:"value"`
}

// ytLink è un gruppo di legami di uno stesso tipo e direzione.
type ytLink struct {
	Direction string `json:"direction"`
	LinkType  struct {
		Name string `json:"name"`
	} `json:"linkType"`
	Issues []struct {
		IDReadable string `json:"idReadable"`
	} `json:"issues"`
}

type ytIssue struct {
	IDReadable  string `json:"idReadable"`
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Created     int64  `json:"created"`
	Updated     int64  `json:"updated"`
	Resolved    *int64 `json:"resolved"`
	Project     struct {
		ShortName string `json:"shortName"`
	} `json:"project"`
	Reporter *ytUser `json:"reporter"`
	Tags     []struct {
		Name string `json:"name"`
	} `json:"tags"`
	CustomFields []ytCustomField `json:"customFields"`
	Links        []ytLink        `json:"links"`
	Comments     []struct {
		ID      string  `json:"id"`
		Text    string  `json:"text"`
		Created int64   `json:"created"`
		Author  *ytUser `json:"author"`
	} `json:"comments"`
	Attachments []struct {
		ID      string  `json:"id"`
		Name    string  `json:"name"`
		URL     string  `json:"url"`
		Created int64   `json:"created"`
		Size    int64   `json:"size"`
		Author  *ytUser `json:"author"`
	} `json:"attachments"`
}

func ms(v int64) string {
	if v <= 0 {
		return ""
	}
	return time.UnixMilli(v).UTC().Format(time.RFC3339)
}

// fetchYouTrackIssues scarica le issue a pagine (al più limit) e restituisce l'indice chiave → posizione.
func fetchYouTrackIssues(ctx context.Context, a *api, ds *Dataset, query string, limit int, progress func(int)) (map[string]int, error) {
	index := map[string]int{}
	for skip := 0; len(ds.Issues) < limit; {
		var page []ytIssue
		if err := a.get(ctx, "/api/issues", url.Values{"query": {query + " sort by: created asc"}, "fields": {ytIssueFields},
			"$top": {"100"}, "$skip": {strconv.Itoa(skip)}}, &page); err != nil {
			return nil, err
		}
		for _, yi := range page {
			is := ytToIssue(yi, a, ds.Users)
			index[strings.ToUpper(is.Key)] = len(ds.Issues)
			ds.Issues = append(ds.Issues, is)
			if len(ds.Issues) >= limit {
				break
			}
		}
		progress(len(ds.Issues))
		if len(page) < 100 {
			break
		}
		skip += len(page)
	}
	return index, nil
}

// fetchYouTrackWorkItems aggiunge alle issue scaricate le ore registrate del progetto.
func fetchYouTrackWorkItems(ctx context.Context, a *api, ds *Dataset, query string, index map[string]int) error {
	for skip := 0; ; {
		var page []struct {
			ID       string  `json:"id"`
			Date     int64   `json:"date"`
			Text     string  `json:"text"`
			Author   *ytUser `json:"author"`
			Duration struct {
				Minutes float64 `json:"minutes"`
			} `json:"duration"`
			Issue struct {
				IDReadable string `json:"idReadable"`
			} `json:"issue"`
		}
		if err := a.get(ctx, "/api/workItems", url.Values{"query": {query}, "fields": {"id,date,text,author(login,fullName,email),duration(minutes),issue(idReadable)"},
			"$top": {"500"}, "$skip": {strconv.Itoa(skip)}}, &page); err != nil {
			return err
		}
		for _, w := range page {
			i, ok := index[strings.ToUpper(w.Issue.IDReadable)]
			if !ok {
				continue
			}
			u := w.Author.ref()
			if u != nil {
				ds.Users[u.Ref] = *u
			}
			ds.Issues[i].Worklogs = append(ds.Issues[i].Worklogs, Worklog{ID: w.ID, Author: u, Started: ms(w.Date), Minutes: w.Duration.Minutes, Comment: w.Text})
		}
		if len(page) < 500 {
			break
		}
		skip += len(page)
	}
	return nil
}

// fetchYouTrackSprints legge le sprint delle board agili che contengono il progetto; se la lettura fallisce non aggiunge nulla.
func fetchYouTrackSprints(ctx context.Context, a *api, ds *Dataset, index map[string]int) {
	var agiles []struct {
		Name     string `json:"name"`
		Projects []struct {
			ShortName string `json:"shortName"`
		} `json:"projects"`
		Sprints []struct {
			Name     string `json:"name"`
			Start    int64  `json:"start"`
			Finish   int64  `json:"finish"`
			Archived bool   `json:"archived"`
			Goal     string `json:"goal"`
			Issues   []struct {
				IDReadable string `json:"idReadable"`
			} `json:"issues"`
		} `json:"sprints"`
	}
	if err := a.get(ctx, "/api/agiles", url.Values{"fields": {"name,projects(shortName),sprints(name,start,finish,archived,goal,issues(idReadable))"}, "$top": {"200"}}, &agiles); err != nil {
		return
	}
	now := time.Now().UnixMilli()
	for _, ag := range agiles {
		mine := a.c.Project == ""
		for _, p := range ag.Projects {
			mine = mine || strings.EqualFold(p.ShortName, a.c.Project)
		}
		if !mine {
			continue
		}
		for _, sp := range ag.Sprints {
			used := false
			for _, x := range sp.Issues {
				if i, ok := index[strings.ToUpper(x.IDReadable)]; ok {
					ds.Issues[i].Sprints = appendUnique(ds.Issues[i].Sprints, sp.Name)
					used = true
				}
			}
			if !used {
				continue
			}
			state := "future"
			switch {
			case sp.Archived || (sp.Finish > 0 && sp.Finish < now):
				state = "closed"
			case sp.Start > 0 && sp.Start <= now:
				state = "active"
			}
			ds.Sprints = append(ds.Sprints, SprintInfo{Name: sp.Name, State: state, Start: ms(sp.Start), End: ms(sp.Finish), Goal: sp.Goal})
		}
	}
}

// fetchYouTrack scarica issue, ore registrate e sprint di un progetto YouTrack.
func fetchYouTrack(ctx context.Context, a *api, progress func(int)) (*Dataset, error) {
	query := strings.TrimSpace(a.c.Query)
	if a.c.Project != "" {
		query = strings.TrimSpace("project: {" + strings.ReplaceAll(a.c.Project, "}", "") + "} " + query)
	}
	ds := &Dataset{System: "youtrack", Format: "api", Instance: a.base.Host, Users: map[string]UserRef{}}
	limit := a.c.Limit
	if limit <= 0 || limit > maxAPIIssues {
		limit = maxAPIIssues
	}
	index, err := fetchYouTrackIssues(ctx, a, ds, query, limit, progress)
	if err != nil {
		return nil, err
	}
	if err := fetchYouTrackWorkItems(ctx, a, ds, query, index); err != nil {
		return nil, err
	}
	fetchYouTrackSprints(ctx, a, ds, index)
	return ds, nil
}

// ytRegisterUser registra la persona nell'elenco utenti dell'origine e la restituisce.
func ytRegisterUser(users map[string]UserRef, u *ytUser) *UserRef {
	r := u.ref()
	if r != nil {
		users[r.Ref] = *r
	}
	return r
}

// ytKnownField applica i campi YouTrack che hanno un posto fisso nella issue; dice se il campo era uno di questi.
func ytKnownField(is *Issue, cf ytCustomField, users map[string]UserRef) bool {
	switch strings.ToLower(cf.Name) {
	case "type":
		is.Type = ytName(cf.Value)
	case "state":
		is.Status = ytName(cf.Value)
	case "priority":
		is.Priority = ytName(cf.Value)
	case "assignee":
		var u ytUser
		if json.Unmarshal(cf.Value, &u) == nil {
			is.Assignee = ytRegisterUser(users, &u)
		}
	case "estimation", "stima", "original estimation":
		var p struct {
			Minutes float64 `json:"minutes"`
		}
		if json.Unmarshal(cf.Value, &p) == nil && p.Minutes > 0 {
			m := p.Minutes
			is.Estimate = &m
		}
	case "spent time":
	case "due date", "scadenza":
		var n int64
		if json.Unmarshal(cf.Value, &n) == nil {
			is.Due = ms(n)
		}
	case "start date":
		var n int64
		if json.Unmarshal(cf.Value, &n) == nil {
			is.Start = ms(n)
		}
	default:
		return false
	}
	return true
}

// ytCustomFields copia i campi della issue: quelli noti al loro posto, gli altri tra i personalizzati.
func ytCustomFields(is *Issue, fields []ytCustomField, users map[string]UserRef) {
	for _, cf := range fields {
		if string(cf.Value) == "null" || len(cf.Value) == 0 {
			continue
		}
		if ytKnownField(is, cf, users) {
			continue
		}
		var vals []string
		if strings.Contains(cf.Type, "Date") {
			var n int64
			if json.Unmarshal(cf.Value, &n) == nil {
				vals = []string{ms(n)}
			}
		} else {
			vals = ytValues(cf.Value)
		}
		if len(vals) > 0 {
			is.Custom[cf.Name] = appendUnique(is.Custom[cf.Name], vals...)
		}
	}
}

// ytLinks copia i legami; «subtask of» diventa il padre, «parent for» si ignora.
func ytLinks(is *Issue, links []ytLink) {
	for _, l := range links {
		for _, t := range l.Issues {
			switch {
			case strings.EqualFold(l.LinkType.Name, "Subtask") && l.Direction == "INWARD":
				is.Parent = t.IDReadable // «subtask of»
			case strings.EqualFold(l.LinkType.Name, "Subtask"):
				// «parent for»: il figlio dice già chi è il genitore.
			default:
				is.Links = append(is.Links, Link{Type: l.LinkType.Name, Out: l.Direction != "INWARD", Target: t.IDReadable})
			}
		}
	}
}

// ytToIssue converte una issue dell'API YouTrack registrando le persone incontrate.
func ytToIssue(yi ytIssue, a *api, users map[string]UserRef) Issue {
	is := Issue{Key: yi.IDReadable, Summary: yi.Summary, Description: yi.Description, Project: yi.Project.ShortName,
		Created: ms(yi.Created), Updated: ms(yi.Updated), Custom: map[string][]string{}}
	if yi.Resolved != nil {
		is.Resolved = ms(*yi.Resolved)
	}
	is.Reporter = ytRegisterUser(users, yi.Reporter)
	for _, t := range yi.Tags {
		is.Labels = appendUnique(is.Labels, t.Name)
	}
	ytCustomFields(&is, yi.CustomFields, users)
	ytLinks(&is, yi.Links)
	for _, c := range yi.Comments {
		is.Comments = append(is.Comments, Comment{ID: c.ID, Author: ytRegisterUser(users, c.Author), Created: ms(c.Created), Body: c.Text})
	}
	for _, x := range yi.Attachments {
		u := x.URL
		if ref, err := url.Parse(u); err == nil && !ref.IsAbs() {
			u = a.base.ResolveReference(ref).String()
		}
		is.Attachments = append(is.Attachments, Attachment{ID: x.ID, Name: x.Name, URL: u, Created: ms(x.Created), Size: x.Size, Author: ytRegisterUser(users, x.Author)})
	}
	if len(is.Custom) == 0 {
		is.Custom = nil
	}
	return is
}

func ytName(raw json.RawMessage) string {
	var v struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(raw, &v)
	return v.Name
}

func ytValues(raw json.RawMessage) []string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	var out []string
	var add func(x any)
	add = func(x any) {
		switch t := x.(type) {
		case string:
			if t != "" {
				out = append(out, t)
			}
		case float64:
			out = append(out, strconv.FormatFloat(t, 'f', -1, 64))
		case bool:
			out = append(out, strconv.FormatBool(t))
		case []any:
			for _, e := range t {
				add(e)
			}
		case map[string]any:
			for _, k := range []string{"name", "fullName", "login", "presentation", "text"} {
				if s, ok := t[k].(string); ok && s != "" {
					out = append(out, s)
					return
				}
			}
			if m, ok := t["minutes"].(float64); ok {
				out = append(out, strconv.FormatFloat(m, 'f', -1, 64))
			}
		}
	}
	add(v)
	return out
}
