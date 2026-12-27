package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/collab"
	"regia/internal/modules/finance"
	"regia/internal/modules/work"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
)

type createIn struct {
	Space  string `json:"space"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	Body   string `json:"text"`
	Parent string `json:"parent"`
}

func prepareCreate(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x createIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	x.Space, x.Type, x.Title, x.Parent = strings.ToUpper(strings.TrimSpace(x.Space)), strings.TrimSpace(x.Type), strings.TrimSpace(x.Title), strings.TrimSpace(x.Parent)
	if x.Type == "" {
		x.Type = "task"
	}
	switch {
	case x.Space == "":
		return nil, bad("serve la chiave dello spazio di lavoro (es. APP)")
	case x.Title == "" || utf8.RuneCountInString(x.Title) > 500:
		return nil, bad("serve un titolo (al massimo 500 caratteri)")
	case utf8.RuneCountInString(x.Body) > 20000:
		return nil, bad("testo troppo lungo")
	}
	res := &Result{Input: normalized(x)}
	if x.Parent != "" {
		p, err := readable(ctx, s, tx, env, x.Parent)
		if err != nil {
			return nil, err
		}
		res.Refs = append(res.Refs, ref(p))
		x.Parent = p.Key
		res.Input = normalized(x)
	}
	res.Summary = fmt.Sprintf("Creare %s «%s» nello spazio %s", x.Type, x.Title, x.Space)
	if x.Parent != "" {
		res.Summary += " sotto " + x.Parent
	}
	return res, nil
}

func applyCreate(ctx context.Context, s *Services, env Env, in json.RawMessage) (*Result, error) {
	var x createIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	var el *engine.Element
	err := s.DB.InTenant(ctx, env.TenantID, db.TenantOpts{Member: env.Actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		el, err = s.Work.CreateItem(ctx, tx, env.Actor, x.Space, work.ItemInput{Type: x.Type, Title: x.Title, Body: x.Body, ParentID: x.Parent})
		return err
	})
	if err != nil {
		return nil, err
	}
	r := ref(el)
	return &Result{Refs: []Ref{r}, Data: r, Summary: "Creato " + r.Key}, nil
}

type linkIn struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	Target string `json:"target"`
}

func prepareLink(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x linkIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	x.Type = strings.TrimSpace(x.Type)
	src, err := readable(ctx, s, tx, env, x.Source)
	if err != nil {
		return nil, err
	}
	tgt, err := readable(ctx, s, tx, env, x.Target)
	if err != nil {
		return nil, err
	}
	types, err := s.Arch.RelationTypes(ctx, tx, env.Actor)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(types, func(t architecture.RelationType) bool { return t.Key == x.Type && !t.Archived })
	if i < 0 {
		var keys []string
		for _, t := range types {
			if !t.Archived && t.Category != "" {
				keys = append(keys, t.Key+" ("+t.OutwardName+")")
			}
		}
		return nil, bad("tipo di relazione %q sconosciuto; tipi disponibili: %s", x.Type, strings.Join(keys, ", "))
	}
	x.Source, x.Target = src.ID, tgt.ID
	return &Result{Refs: []Ref{ref(src), ref(tgt)}, Input: normalized(x),
		Summary: fmt.Sprintf("Collegare %s %s %s", ref(src).Key, types[i].OutwardName, ref(tgt).Key)}, nil
}

func applyLink(ctx context.Context, s *Services, env Env, in json.RawMessage) (*Result, error) {
	var x linkIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	err := s.DB.InTenant(ctx, env.TenantID, db.TenantOpts{Member: env.Actor.MemberID}, func(tx pgx.Tx) error {
		_, err := s.Arch.CreateRelation(ctx, tx, env.Actor, architecture.RelationInput{Type: x.Type, Source: x.Source, Target: x.Target})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &Result{Summary: "Collegamento creato"}, nil
}

type commentIn struct {
	Element string `json:"element"`
	Text    string `json:"text"`
}

func prepareComment(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x commentIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	x.Text = strings.TrimSpace(x.Text)
	if x.Text == "" || utf8.RuneCountInString(x.Text) > 10000 {
		return nil, bad("serve il testo del commento (al massimo 10000 caratteri)")
	}
	el, err := readable(ctx, s, tx, env, x.Element)
	if err != nil {
		return nil, err
	}
	if !env.Actor.Has("comment.write") {
		return nil, bad("non hai il permesso di commentare")
	}
	x.Element = el.ID
	return &Result{Refs: []Ref{ref(el)}, Input: normalized(x),
		Summary: fmt.Sprintf("Commentare %s: «%s»", ref(el).Key, clip.Ellipsis(x.Text, 300))}, nil
}

func applyComment(ctx context.Context, s *Services, env Env, in json.RawMessage) (*Result, error) {
	var x commentIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	var c *collab.Comment
	err := s.DB.InTenant(ctx, env.TenantID, db.TenantOpts{Member: env.Actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		c, err = s.Collab.AddComment(ctx, tx, env.Actor, x.Element, x.Text)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &Result{Data: map[string]any{"comment_id": c.ID}, Summary: "Commento aggiunto"}, nil
}

type timeIn struct {
	Element  string `json:"element"`
	Duration string `json:"duration"`
	Date     string `json:"date"`
	Note     string `json:"note"`
}

// timesheetOn rifiuta le ore quando l'organizzazione ha spento il timesheet, come fanno le sue API.
func timesheetOn(ctx context.Context, tx pgx.Tx) error {
	off, err := modules.AllOff(ctx, tx, modules.Timesheet)
	if err == nil && off {
		return bad("il timesheet è spento in questa organizzazione: le ore non si registrano")
	}
	return err
}

func prepareTime(ctx context.Context, s *Services, tx pgx.Tx, env Env, in json.RawMessage) (*Result, error) {
	var x timeIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	if err := timesheetOn(ctx, tx); err != nil {
		return nil, err
	}
	x.Duration, x.Date, x.Note = strings.TrimSpace(x.Duration), strings.TrimSpace(x.Date), strings.TrimSpace(x.Note)
	m, err := work.ParseMinutes(x.Duration)
	if err != nil || m <= 0 || m > 24*60 {
		return nil, bad("durata non valida: usa per esempio 1h30, 2h o 45m (al massimo 24 ore)")
	}
	if utf8.RuneCountInString(x.Note) > 2000 {
		return nil, bad("nota troppo lunga")
	}
	el, err := readable(ctx, s, tx, env, x.Element)
	if err != nil {
		return nil, err
	}
	x.Element = el.ID
	when := "oggi"
	if x.Date != "" {
		when = "il " + x.Date
	}
	return &Result{Refs: []Ref{ref(el)}, Input: normalized(x),
		Summary: fmt.Sprintf("Registrare %s su %s %s", x.Duration, ref(el).Key, when)}, nil
}

func applyTime(ctx context.Context, s *Services, env Env, in json.RawMessage) (*Result, error) {
	var x timeIn
	if err := decode(in, &x); err != nil {
		return nil, err
	}
	var id string
	err := s.DB.InTenant(ctx, env.TenantID, db.TenantOpts{Member: env.Actor.MemberID}, func(tx pgx.Tx) error {
		err := timesheetOn(ctx, tx)
		if err != nil {
			return err
		}
		id, err = s.Work.LogTime(ctx, tx, env.Actor, x.Element, work.TimeInput{Duration: x.Duration, Date: x.Date, Text: x.Note})
		return err
	})
	if err != nil {
		return nil, err
	}
	// Il costo si calcola come dall'interfaccia: transazione di sistema, chi registra non vede tariffe.
	_ = s.DB.InTenant(ctx, env.TenantID, db.TenantOpts{Finance: true}, func(tx pgx.Tx) error {
		_, err := finance.CostWorkLogs(ctx, tx, env.Actor.MemberID, []string{id})
		return err
	})
	return &Result{Data: map[string]any{"work_log_id": id}, Summary: "Ore registrate"}, nil
}
