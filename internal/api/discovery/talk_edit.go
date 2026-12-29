package discovery

import (
	"slices"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

// talkChoice sono le modifiche confermate da una persona. Chat e Seq dicono da quale risposta dell'assistente vengono;
// senza, la persona ha scritto la risposta da sé.
type talkChoice struct {
	Chat    string       `json:"chat"`
	Seq     int          `json:"seq"`
	Changes []dsc.Change `json:"changes"`
}

const maxTalkChanges = 12

// talkApply è una conferma in corso: ref e source sono la nota in cui restano le parole da cui vengono le modifiche.
type talkApply struct {
	tx        pgx.Tx
	e         *discoveryEnv
	id        string
	items     []dsc.PictureItem
	decisions []dsc.Decision
	source    string
	version   int
}

// editTalk salva tutte insieme le modifiche confermate: o valgono tutte o nessuna.
func editTalk(tx pgx.Tx, e *discoveryEnv, id string, in *discoveryRequest, result *editResult) (bool, error) {
	c := in.Talk
	if len(c.Changes) == 0 || len(c.Changes) > maxTalkChanges {
		return false, engine.InvalidValue("changes", "Scegli che cosa salvare.")
	}
	said, err := closeTalk(tx, e, id, c)
	if err != nil {
		return false, err
	}
	a := &talkApply{tx: tx, e: e, id: id}
	picture, err := dsc.LoadPicture(e.ctx, tx, id)
	if err != nil {
		return false, err
	}
	book, err := dsc.LoadNotebook(e.ctx, tx, id)
	if err != nil {
		return false, err
	}
	a.items, a.decisions = picture.Items, book.Decisions
	seen := map[string]bool{}
	for i := range c.Changes {
		x := &c.Changes[i]
		x.Title, x.Text, x.Who = strings.TrimSpace(x.Title), strings.TrimSpace(x.Text), strings.TrimSpace(x.Who)
		if !x.Valid() || x.On != "" && seen[x.On] {
			return false, engine.InvalidValue("changes", "Scegli che cosa salvare.")
		}
		seen[x.On] = true
	}
	if err := a.keepWords(said, c.Changes); err != nil {
		return false, err
	}
	in.ID, result.ID = c.Changes[0].On, a.source
	for _, x := range c.Changes {
		if err := a.apply(x); err != nil {
			return false, err
		}
	}
	return true, a.settleLeads(book.Leads)
}

// closeTalk chiude la bozza da cui vengono le modifiche e restituisce le parole della persona, se stava rispondendo.
func closeTalk(tx pgx.Tx, e *discoveryEnv, id string, c talkChoice) (said string, err error) {
	if c.Chat == "" {
		return "", nil
	}
	if !engine.IsUUID(c.Chat) {
		return "", engine.ErrNotFound
	}
	_, past, err := dsc.LoadChat(e.ctx, tx, id, c.Chat)
	if err != nil {
		return "", err
	}
	ok, err := dsc.CloseDraft(e.ctx, tx, id, c.Chat, c.Seq, c.Changes)
	if err == nil && !ok {
		err = engine.ErrConflict
	}
	if err != nil {
		return "", err
	}
	words := []string{}
	for _, x := range past {
		// Le parole già salvate con una conferma di prima non si riscrivono.
		if x.Answer.Closed {
			words = words[:0]
		} else if x.Answer.Reply {
			words = append(words, strings.Join(strings.Fields(x.Question), " "))
		}
	}
	return strings.Join(words, " "), nil
}

// keepWords scrive nella nota del giorno di chi conferma che cosa è cambiato e, se stava rispondendo, le sue parole.
// Così il quadro, quando si riscrive, ne tiene conto e ogni decisione ha una fonte. Una domanda da fare non è una cosa
// che si sa: resta fra quelle da chiedere e nella nota non entra.
func (a *talkApply) keepWords(said string, changes []dsc.Change) error {
	lang := i18n.Lang(a.e.ctx)
	lines := []string{}
	if said != "" {
		lines = append(lines, i18n.T(lang, "discovery.talk.said", i18n.P{"text": said}))
	}
	for _, c := range changes {
		if c.Do == "ask" {
			continue
		}
		who := ""
		if c.Who != "" {
			who = i18n.T(lang, "discovery.talk.who", i18n.P{"name": c.Who})
		}
		about := c.Title
		if about != "" && !strings.ContainsAny(about[len(about)-1:], ".?!") {
			about += "."
		}
		line := i18n.T(lang, "discovery.talk."+a.saying(c), i18n.P{"about": about, "text": c.Text, "who": who})
		lines = append(lines, strings.Join(strings.Fields(line), " "))
	}
	if len(lines) == 0 {
		return nil
	}
	now := time.Now()
	day := now.Format("02/01/2006")
	if lang != i18n.It {
		day = now.Format("2 Jan 2006")
	}
	title := i18n.T(lang, "discovery.talk.title", i18n.P{"name": clip.Runes(a.e.p.DisplayName, 160), "day": day})
	source, version, body, err := dsc.OwnNote(a.e.ctx, a.tx, a.id, title)
	if err != nil {
		return err
	}
	text := strings.Join(lines, "\n")
	if source == "" || len(body)+len(text) > maxSourceText {
		source, version = db.NewID(), 0
	} else {
		text = body + "\n\n" + text
	}
	a.source, a.version = source, version+1
	hash := dsc.Hash(strings.Join(strings.Fields(text), " "))
	return dsc.InsertSource(a.e.ctx, a.tx, a.id, source, a.version, title, "note", text, hash, false)
}

// saying è la frase con cui si racconta una modifica: togliere una domanda non è dire che una cosa è falsa.
func (a *talkApply) saying(c dsc.Change) string {
	question := slices.ContainsFunc(a.items, func(x dsc.PictureItem) bool { return x.ID == c.On && x.Kind == "gap" })
	if c.Do == "reject" && question {
		return "unneeded"
	}
	return c.Do
}

func (a *talkApply) cite() []string { return []string{dsc.SourceRef(a.source, a.version)} }

// apply salva una modifica. Se la voce non c'è più, o quell'azione per lei non vale, il quadro è cambiato sotto gli
// occhi di chi conferma: non si salva niente.
func (a *talkApply) apply(c dsc.Change) error {
	if c.On == "" {
		return a.applyNew(c)
	}
	if i := slices.IndexFunc(a.decisions, func(d dsc.Decision) bool { return d.ID == c.On }); i >= 0 && c.Do == "decide" {
		return a.redecide(a.decisions[i], c.Text)
	}
	i := slices.IndexFunc(a.items, func(x dsc.PictureItem) bool { return x.ID == c.On })
	if i < 0 {
		return engine.ErrConflict
	}
	x := &a.items[i]
	switch x.Kind {
	case "conflict":
		if c.Do == "decide" {
			return decideItem(a.tx, a.e, a.id, *x, nil, c.Text, a.cite())
		}
	case "gap":
		return a.applyToQuestion(x, c)
	default:
		return a.applyToFact(*x, c)
	}
	return engine.ErrConflict
}

func (a *talkApply) applyNew(c dsc.Change) error {
	switch {
	case c.Do == "note" && c.Text != "":
		return nil
	case c.Do == "ask" && c.Text != "":
		return dsc.SetPictureMark(a.e.ctx, a.tx, a.id, "kept", dsc.PictureItem{ID: db.NewID(), Kind: "gap", Text: c.Text, Ask: c.Text, Who: c.Who,
			By: a.e.p.DisplayName, Cites: []dsc.PictureCite{}, Parts: []dsc.PicturePart{}})
	case c.Do == "decide" && c.Text != "":
		question := c.Title
		if question == "" {
			question = c.Text
		}
		topic, _, err := pictureTopic(a.tx, a.e, a.id, dsc.PictureItem{Area: i18n.T(i18n.Lang(a.e.ctx), "discovery.talk.topic")})
		if err != nil {
			return err
		}
		d := dsc.Decision{ID: db.NewID(), TopicID: topic.ID, Question: clip.Runes(question, 240), Options: []dsc.Option{{Text: c.Text, Cites: a.cite()}}}
		return closeDecision(d, 0, func(d *dsc.Decision) (bool, error) { return dsc.SaveDecision(a.e.ctx, a.tx, a.id, *d) })
	}
	return engine.InvalidValue("changes", "Scegli che cosa salvare.")
}

// redecide cambia una decisione già presa, o chiude una scelta aperta: la scelta nuova si aggiunge alle altre.
func (a *talkApply) redecide(d dsc.Decision, text string) error {
	if text == "" {
		return engine.InvalidValue("side", "Scegli una posizione o scrivi la decisione.")
	}
	chosen := slices.IndexFunc(d.Options, func(o dsc.Option) bool { return strings.EqualFold(o.Text, text) })
	if chosen < 0 {
		const most = 6
		if len(d.Options) == most {
			first := 0
			if d.Chosen != nil && *d.Chosen == 0 {
				first = 1
			}
			d.Options = slices.Delete(slices.Clone(d.Options), first, first+1)
		}
		d.Options = append(d.Options, dsc.Option{Text: text, Cites: a.cite()})
		chosen = len(d.Options) - 1
	}
	d.Chosen = &chosen
	return saved(saveDecision(a.tx, a.e, a.id, &d))
}

// applyToQuestion segna la risposta a una domanda, la affida a una persona o la toglie se non serve più.
func (a *talkApply) applyToQuestion(x *dsc.PictureItem, c dsc.Change) error {
	mark := ""
	switch {
	case c.Do == "answer" && c.Text != "":
		mark, x.Mark = "done", "done"
		x.Answer, x.Said = c.Text, c.Who
		x.Cites = append(slices.Clone(x.Cites), dsc.PictureCite{SourceID: a.source, Version: a.version, Quote: c.Text})
	case c.Do == "ask":
		mark, x.Mark = "kept", ""
		x.By, x.Answer, x.Said = a.e.p.DisplayName, "", ""
		if c.Who != "" {
			x.Who = c.Who
		}
		if c.Text != "" {
			x.Ask = c.Text
		}
	case c.Do == "reject":
		mark = "dropped"
	default:
		return engine.ErrConflict
	}
	return dsc.SetPictureMark(a.e.ctx, a.tx, a.id, mark, *x)
}

// applyToFact conferma, scarta o corregge un fatto o una deduzione. Una deduzione corretta ha le parole di una persona,
// quindi vale come confermata.
func (a *talkApply) applyToFact(x dsc.PictureItem, c dsc.Change) error {
	mark := map[string]string{"confirm": "kept", "reject": "dropped", "correct": "fixed"}[c.Do]
	switch {
	case mark == "" || mark == "fixed" && c.Text == "" || mark == "kept" && x.Kind == "known":
		return engine.ErrConflict
	case mark == "kept" && x.Mark == "done":
		return nil
	case mark == "fixed":
		x.Text = c.Text
		if x.Kind == "insight" {
			mark = "kept"
		}
	}
	return dsc.SetPictureMark(a.e.ctx, a.tx, a.id, mark, x)
}

// settleLeads chiude le attese di una persona quando tutte le domande che le erano state fatte hanno una risposta.
func (a *talkApply) settleLeads(leads []dsc.Lead) error {
	waiting := map[string]bool{}
	for _, x := range a.items {
		if x.Mark == "asked" {
			waiting[x.Who] = true
		}
	}
	for _, l := range leads {
		answered := slices.ContainsFunc(a.items, func(x dsc.PictureItem) bool { return x.Answer != "" && x.Who == l.Title })
		if l.State != "waiting" || waiting[l.Title] || !answered {
			continue
		}
		l.State = "done"
		if err := saved(saveLead(a.tx, a.e, a.id, &l)); err != nil {
			return err
		}
	}
	return nil
}

// saved trasforma «nel frattempo è cambiata» in un errore.
func saved(ok bool, err error) error {
	if err == nil && !ok {
		return engine.ErrConflict
	}
	return err
}

// closeDecision salva una scelta aperta e poi la chiude: così il registro dice chi l'ha presa e quando.
func closeDecision(d dsc.Decision, chosen int, save func(*dsc.Decision) (bool, error)) error {
	for _, step := range []*int{nil, &chosen} {
		d.Chosen = step
		if err := saved(save(&d)); err != nil {
			return err
		}
		d.Rev++
	}
	return nil
}

// dropDraft lascia perdere la bozza di una propria conversazione: nella Discovery non cambia niente.
func dropDraft(tx pgx.Tx, e *discoveryEnv, id string, c talkChoice) error {
	if !engine.IsUUID(c.Chat) {
		return engine.ErrNotFound
	}
	return saved(dsc.CloseDraft(e.ctx, tx, id, c.Chat, c.Seq, nil))
}
