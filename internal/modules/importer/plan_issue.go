package importer

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"regia/internal/platform/db"
)

// issue risolve tipo, fase, date, persone e campi di una issue.
func (p *plan) issue(is *Issue) *pIssue {
	for _, pr := range is.Problems {
		p.addWarning(is, "", "%s", pr)
	}
	src := is.Type
	if src == "" {
		src = "(senza tipo)"
	}
	typ, ok := p.m.Types[src]
	if !ok {
		typ = defaultType(src)
	}
	if typ == "" {
		p.skipped++
		return nil
	}
	tt := p.types[typ]
	if tt == nil {
		p.addError(is, "type", "tipo %q sconosciuto", typ)
		return nil
	}
	is.Summary, is.Description = clean(is.Summary), clean(is.Description)
	for i := range is.Comments {
		is.Comments[i].Body = clean(is.Comments[i].Body)
	}
	for k, vals := range is.Custom {
		for i := range vals {
			vals[i] = clean(vals[i])
		}
		is.Custom[k] = vals
	}
	title := strings.TrimSpace(strings.ReplaceAll(is.Summary, "\n", " "))
	if title == "" {
		p.addError(is, "summary", "manca il titolo")
		return nil
	}
	if utf8.RuneCountInString(title) > 500 {
		title = string([]rune(title)[:497]) + "…"
		p.addWarning(is, "summary", "titolo troppo lungo: accorciato a 500 caratteri")
	}
	pi := &pIssue{src: is, id: db.NewID(), typ: typ, title: title, parent: -1, sprint: -1, raw: map[string][]any{}, userNote: map[string]string{}}
	p.issuePhase(pi, is, tt, typ)
	p.issueDates(pi, is)
	// Persone.
	pi.assignee = p.member(is.Assignee, pi, "assignee")
	pi.reporter = p.member(is.Reporter, pi, "reporter")
	p.issueBody(pi, is)
	p.issueFields(pi, is)
	p.issueComments(pi, is)
	p.issueWorklogs(pi, is)
	return pi
}

// issuePhase sceglie la fase di destinazione dallo stato di origine; se manca usa quella iniziale e lo conta.
func (p *plan) issuePhase(pi *pIssue, is *Issue, tt *typeTarget, typ string) {
	st := is.Status
	if st == "" {
		st = "(senza stato)"
	}
	phase := p.m.States[typ][st]
	if phase == "" {
		phase = defaultPhase(tt, st, is.StatusCat)
	}
	found := false
	for _, s := range tt.info.States {
		if strings.EqualFold(s.Name, phase) {
			pi.state, found = s, true
			break
		}
	}
	if !found {
		pi.state = tt.initial
		p.unmapped[typ+"/"+st]++
	}
}

// dateOf legge una data dell'origine; se non è riconoscibile avvisa e restituisce nil.
func (p *plan) dateOf(is *Issue, field, v string) *time.Time {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	t, err := parseDate(v, p.dateFmt, p.loc)
	if err != nil {
		p.addWarning(is, field, "data %q non riconosciuta: scegli il formato delle date nella mappatura", short(v))
		return nil
	}
	return &t
}

// issueDates calcola creazione, aggiornamento, risoluzione, scadenza e inizio.
func (p *plan) issueDates(pi *pIssue, is *Issue) {
	now := time.Now().UTC()
	if c := p.dateOf(is, "created", is.Created); c != nil {
		pi.created = *c
	} else {
		pi.created = now
	}
	if u := p.dateOf(is, "updated", is.Updated); u != nil && !u.Before(pi.created) {
		pi.updated = *u
	} else {
		pi.updated = pi.created
	}
	if pi.state.Category == "done" || pi.state.Category == "cancelled" {
		if r := p.dateOf(is, "resolved", is.Resolved); r != nil {
			pi.resolved = r
		} else {
			r := pi.updated
			pi.resolved = &r
		}
	}
	if d := p.dateOf(is, "due", is.Due); d != nil {
		x := dayOnly(*d, p.loc)
		pi.due = &x
	}
	if s := p.dateOf(is, "start", is.Start); s != nil {
		x := dayOnly(*s, p.loc)
		pi.start = &x
	}
}

// issueBody compone il testo: descrizione e allegati come link (dall'API si scaricano, se richiesto).
func (p *plan) issueBody(pi *pIssue, is *Issue) {
	body := is.Description
	if p.system == "jira" {
		body = wikiToMarkdown(body)
	}
	var links []string
	for _, a := range is.Attachments {
		if p.ds.Format == "api" && p.ds.canDownload && p.m.Include.Attachments && a.URL != "" {
			pi.atts = append(pi.atts, a)
			continue
		}
		if a.URL != "" {
			name := a.Name
			if name == "" {
				name = a.URL
			}
			links = append(links, fmt.Sprintf("- [%s](%s)", strings.ReplaceAll(name, "]", ""), a.URL))
			p.attLinks++
		}
	}
	if len(links) > 0 {
		if body != "" {
			body += "\n\n"
		}
		body += "**Allegati nell'origine**\n\n" + strings.Join(links, "\n")
	}
	if utf8.RuneCountInString(body) > 200_000 {
		body = string([]rune(body)[:200_000])
		p.addWarning(is, "description", "descrizione troppo lunga: accorciata a 200.000 caratteri")
	}
	pi.body = body
}

// issueFields riempie priorità, etichette, stima e campi personalizzati.
func (p *plan) issueFields(pi *pIssue, is *Issue) {
	p.setRaw(pi, p.originField, is.Key)
	if p.priorityField != "" && is.Priority != "" {
		name := p.m.Priority.Values[is.Priority]
		if name == "" {
			name = defaultPriority(p.fields[p.priorityField], is.Priority)
		}
		p.setRaw(pi, p.priorityField, p.optionName(p.fields[p.priorityField], name))
	}
	if p.labelsField != "" {
		f := p.fields[p.labelsField]
		for _, l := range is.Labels {
			if f.dataType == "enum" {
				p.setRaw(pi, f.key, p.optionName(f, l))
			} else {
				p.setRaw(pi, f.key, l)
			}
		}
	}
	if p.estimateField != "" && is.Estimate != nil && *is.Estimate > 0 {
		p.setRaw(pi, p.estimateField, math.Round(*is.Estimate))
	}
	for name, vals := range is.Custom {
		t, ok := p.m.Fields[name]
		if !ok || t.Mode == "" || t.Mode == "ignore" {
			continue
		}
		f := p.fields[t.Key]
		if f == nil {
			continue
		}
		for _, v := range vals {
			cv, err := p.convert(f, v)
			if err != nil {
				p.addWarning(is, name, "%v: il valore si salta", err)
				continue
			}
			if cv != nil {
				p.setRaw(pi, f.key, cv)
			}
		}
	}
}

// issueComments converte i commenti, attribuendoli al titolare dell'import se l'autore non c'è.
func (p *plan) issueComments(pi *pIssue, is *Issue) {
	if p.m.Include.Comments {
		for i, c := range is.Comments {
			body := strings.TrimSpace(c.Body)
			if body == "" {
				continue
			}
			if p.system == "jira" {
				body = wikiToMarkdown(body)
			}
			pc := pComment{key: commentKey(is.Key, c, i), body: body}
			if t := p.dateOf(is, "comment", c.Created); t != nil {
				pc.created = *t
			} else {
				pc.created = pi.created
			}
			if mid := p.memberOnly(c.Author); mid != nil {
				pc.author = mid
			} else {
				p.needHolder = true
				name := "sconosciuto"
				if c.Author != nil && c.Author.Name != "" {
					name = c.Author.Name
				}
				pc.body = "_Importato da " + name + "_\n\n" + body
			}
			if utf8.RuneCountInString(pc.body) > 50_000 {
				pc.body = string([]rune(pc.body)[:50_000])
			}
			pi.comments = append(pi.comments, pc)
		}
	}
}

// issueWorklogs converte le ore registrate.
func (p *plan) issueWorklogs(pi *pIssue, is *Issue) {
	if p.m.Include.Worklogs {
		for i, w := range is.Worklogs {
			mins := int(math.Round(w.Minutes))
			if mins <= 0 {
				continue
			}
			pw := pWorklog{key: worklogKey(is.Key, w, i), minutes: mins, text: w.Comment}
			if t := p.dateOf(is, "worklog", w.Started); t != nil {
				pw.day = dayOnly(*t, p.loc)
			} else {
				pw.day = dayOnly(pi.created, p.loc)
			}
			pw.member = p.memberOnly(w.Author)
			if pw.member == nil {
				p.needHolder = true
				if w.Author != nil && w.Author.Name != "" {
					pw.text = strings.TrimSpace("Importato da " + w.Author.Name + ". " + pw.text)
				}
			}
			pi.worklogs = append(pi.worklogs, pw)
		}
	}
}

// clean toglie ciò che Postgres non accetta in un testo (NUL, UTF-8 non valido).
func clean(s string) string {
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	return s
}

func (p *plan) setRaw(pi *pIssue, key string, v any) {
	if key == "" || v == nil {
		return
	}
	f := p.fields[key]
	if f == nil {
		return
	}
	if !f.multi {
		pi.raw[key] = []any{v}
		return
	}
	for _, x := range pi.raw[key] {
		if fmt.Sprint(x) == fmt.Sprint(v) {
			return
		}
	}
	if len(pi.raw[key]) < 200 {
		pi.raw[key] = append(pi.raw[key], v)
	}
}

// optionName restituisce il nome dell'opzione (esistente, o da creare se manca).
func (p *plan) optionName(f *fieldMeta, name string) string {
	name = strings.TrimSpace(name)
	if name == "" || f == nil {
		return ""
	}
	if len([]rune(name)) > 200 {
		name = string([]rune(name)[:200])
	}
	low := strings.ToLower(name)
	if n, ok := f.optionNames[low]; ok {
		return n
	}
	f.optionNames[low] = name
	f.newOptions = append(f.newOptions, name)
	return name
}

// member risolve una persona come assegnatario o segnalatore.
func (p *plan) member(u *UserRef, pi *pIssue, role string) *string {
	if u == nil || u.Ref == "" {
		return nil
	}
	t, ok := p.m.Users[u.Ref]
	if !ok {
		t = UserTarget{Mode: "none"}
	}
	switch t.Mode {
	case "member":
		if mr, ok := p.members[t.MemberID]; ok && mr.status != "anonymized" {
			id := mr.id
			return &id
		}
		p.addWarning(pi.src, role, "il membro scelto per %s non esiste più", u.Name)
	case "placeholder":
		p.needHolder = true
		pi.userNote[role] = u.Name
		return &p.holderID // l'id si conosce dopo prepare: si legge allora
	}
	pi.userNote[role] = u.Name
	return nil
}

func (p *plan) memberOnly(u *UserRef) *string {
	if u == nil || u.Ref == "" {
		return nil
	}
	if t, ok := p.m.Users[u.Ref]; ok && t.Mode == "member" {
		if mr, ok := p.members[t.MemberID]; ok && mr.status != "anonymized" {
			id := mr.id
			return &id
		}
	}
	return nil
}

func commentKey(issue string, c Comment, i int) string {
	if c.ID != "" {
		return issue + "#c:" + c.ID
	}
	return issue + "#c:" + digest(c.Created, refOf(c.Author), c.Body, strconv.Itoa(i))
}

func worklogKey(issue string, w Worklog, i int) string {
	if w.ID != "" {
		return issue + "#w:" + w.ID
	}
	return issue + "#w:" + digest(w.Started, refOf(w.Author), strconv.FormatFloat(w.Minutes, 'f', 2, 64), w.Comment, strconv.Itoa(i))
}

func refOf(u *UserRef) string {
	if u == nil {
		return ""
	}
	return u.Ref
}

func digest(parts ...string) string {
	h := sha1.New()
	for _, s := range parts {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}
