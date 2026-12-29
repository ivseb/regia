package discovery

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	dai "regia/internal/ai/discovery"
	"regia/internal/ai/queue"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/auth"
	"regia/internal/platform/clip"
	"regia/internal/platform/i18n"
)

// censusMost è quante applicazioni del catalogo si mandano all'AI: con un catalogo più grande passano quelle nominate
// di più nei testi.
const censusMost = 60

// documentSoon scrive subito i documenti in coda, senza aspettare il prossimo giro.
func (s *Server) documentSoon(ctx context.Context) {
	go func() {
		if _, err := s.documentDue(context.WithoutCancel(ctx)); err != nil {
			s.Log.Warn("documento delle Discovery", "error", err)
		}
	}()
}

// documentDue scrive i documenti in coda. Aspettano il loro turno insieme ai quadri: sono richieste lunghe uguali.
func (s *Server) documentDue(ctx context.Context) (int, error) {
	if s.Assistant == nil {
		return 0, nil
	}
	select {
	case pictureSlot <- struct{}{}:
		defer func() { <-pictureSlot }()
	default:
		return 0, nil
	}
	done := 0
	seen := map[string]bool{}
	for ctx.Err() == nil {
		due, err := dsc.DueDocuments(ctx, s.DB.Owner)
		if err != nil {
			return done, err
		}
		due = slices.DeleteFunc(due, func(d dsc.DueDocument) bool { return seen[d.TenantID] || seen[d.DiscoveryID] })
		if len(due) == 0 {
			return done, nil
		}
		seen[due[0].DiscoveryID] = true
		switch err := s.documentOne(ctx, due[0]); {
		case errors.Is(err, errAiDown):
			seen[due[0].TenantID] = true
		case err != nil:
			return done, err
		default:
			done++
		}
	}
	return done, nil
}

// documentRun è un documento in corso a nome di chi l'ha chiesto. facts sono le voci del quadro mandate, refs le fonti
// nell'ordine dei testi.
type documentRun struct {
	s          *Server
	e          *discoveryEnv
	due        dsc.DueDocument
	in         dai.DocumentInput
	refs       []dsc.AssistantSource
	pictureRev int
	run        *dai.Run
	// closed è ciò che il gruppo ha già deciso, saputo o scartato; repeats quante domande lo ripetevano.
	closed  []dai.PictureClosed
	repeats int
}

// documentOne scrive un documento. Un esito negativo si scrive sul documento: l'errore restituito è solo del servizio.
func (s *Server) documentOne(ctx context.Context, d dsc.DueDocument) error {
	ctx, cancel := context.WithTimeout(queue.Background(ctx), pictureTime)
	defer cancel()
	if d.Tries >= pictureTries {
		return dsc.FailDocument(ctx, s.DB.Owner, d, "timeout")
	}
	actor, lang, err := s.Assistant.MemberActor(ctx, d.TenantID, d.MemberID)
	if err != nil && !errors.Is(err, ai.ErrForbidden) {
		return err
	}
	r := &documentRun{s: s, due: d, run: &dai.Run{TenantID: d.TenantID, Actor: actor, Lang: lang}}
	if err == nil {
		r.e = &discoveryEnv{ctx: i18n.WithLang(ctx, lang), actor: actor, p: &auth.Principal{TenantID: d.TenantID, MemberID: d.MemberID, AccountID: actor.AccountID, MemberType: "standard"}}
		err = r.write()
	}
	return s.closeRun(ctx, r.e, r.run, "document", d.DiscoveryID, err,
		func(ctx context.Context, reason string) error { return dsc.PauseDocument(ctx, s.DB.Owner, d, reason) },
		func(ctx context.Context, reason string) error { return dsc.FailDocument(ctx, s.DB.Owner, d, reason) })
}

func (r *documentRun) write() error {
	if err := r.s.discoveryTx(r.e, false, r.gather); err != nil {
		return err
	}
	defer r.s.keepLease(r.e.ctx, func(ctx context.Context) error { return dsc.KeepDocument(ctx, r.s.DB.Owner, r.due) })()
	found, err := r.s.discoveryAI().Document(r.e.ctx, r.run, r.in)
	if err != nil {
		return err
	}
	r.withoutClosed(&found)
	r.e.ctx = context.WithoutCancel(r.e.ctx)
	return r.s.discoveryTx(r.e, false, func(tx pgx.Tx) error { return r.save(tx, found) })
}

// gather prende la prenotazione e mette insieme il quadro, ciò che hanno scritto le persone, il catalogo e i testi.
func (r *documentRun) gather(tx pgx.Tx) error {
	e, id := r.e, r.due.DiscoveryID
	h, err := e.writable(tx, id, false)
	if err != nil {
		return err
	}
	if ok, err := dsc.ClaimDocument(e.ctx, tx, id); err != nil || !ok {
		return cmp.Or(err, errTaken)
	}
	r.in.Goal = h.Purpose()
	picture, err := dsc.LoadPicture(e.ctx, tx, id)
	if err != nil {
		return err
	}
	book, err := dsc.LoadNotebook(e.ctx, tx, id)
	if err != nil {
		return err
	}
	r.pictureRev = picture.Rev
	r.in.Facts = documentFacts(picture, book.Decisions)
	r.in.Notes = documentNotes(book)
	marks, err := dsc.PictureMarks(e.ctx, tx, id)
	if err != nil {
		return err
	}
	for _, c := range closedItems(marks, book.Decisions) {
		if c.State != dai.ClosedAsked {
			r.closed = append(r.closed, c.PictureClosed)
		}
	}
	edits, err := dsc.DocumentEdits(e.ctx, tx, id)
	if err != nil {
		return err
	}
	r.handWritten(edits)
	sources, err := dsc.SourcesForAssistant(e.ctx, tx, id, false)
	if err != nil {
		return err
	}
	points, err := dsc.Suggestions(e.ctx, tx, id, "", false)
	if err != nil {
		return err
	}
	picked := pickTexts(sources, points)
	r.in.Texts, r.refs = picked.texts, picked.refs
	census, err := r.s.census(tx, e)
	if err != nil {
		return err
	}
	for _, a := range mentioned(census, picked.refs) {
		r.in.Census = append(r.in.Census, censusLine(a))
	}
	state, err := dsc.LoadAssistant(e.ctx, tx, id)
	r.run.Room = state.Limit - state.Spent
	return err
}

// census elenca le applicazioni del catalogo che la persona può aprire; vuoto se Architettura è spenta o non è per lei.
func (s *Server) census(tx pgx.Tx, e *discoveryEnv) ([]architecture.CensusApp, error) {
	if e.off["architecture"] || !e.actor.Has("element.read") {
		return nil, nil
	}
	out, err := s.Architecture.Census(e.ctx, tx, e.actor)
	if errors.Is(err, engine.ErrForbidden) {
		return nil, nil
	}
	return out, err
}

// mentioned sceglie le applicazioni da mandare. Un catalogo piccolo va intero, perché nei testi un'applicazione può
// essere chiamata in un altro modo.
func mentioned(census []architecture.CensusApp, sources []dsc.AssistantSource) []architecture.CensusApp {
	if len(census) <= censusMost {
		return census
	}
	var b strings.Builder
	for _, src := range sources {
		b.WriteString(strings.ToLower(src.Title + " " + src.Body + "\n"))
	}
	text := b.String()
	score := map[string]int{}
	for _, a := range census {
		for _, name := range []string{a.Name, a.Code} {
			if len([]rune(name)) > 2 {
				score[a.ID] += 20 * strings.Count(text, strings.ToLower(name))
			}
		}
		for _, word := range dsc.Topics(a.Name) {
			score[a.ID] += min(strings.Count(text, strings.ToLower(word)), 10)
		}
	}
	ranked := slices.DeleteFunc(slices.Clone(census), func(a architecture.CensusApp) bool { return score[a.ID] == 0 })
	slices.SortStableFunc(ranked, func(a, b architecture.CensusApp) int { return score[b.ID] - score[a.ID] })
	return ranked[:min(len(ranked), censusMost)]
}

func censusLine(a architecture.CensusApp) dai.CensusApp {
	facts := []string{}
	for _, f := range [][2]string{{"", clip.Runes(a.Summary, 300)}, {"codice", a.Code}, {"criticità", a.Criticality}, {"dati", a.Data}, {"esposizione", a.Exposure}, {"squadra", a.Team}} {
		switch {
		case f[1] == "":
		case f[0] == "":
			facts = append(facts, f[1])
		default:
			facts = append(facts, f[0]+": "+f[1])
		}
	}
	out := dai.CensusApp{ID: a.ID, Name: a.Name, Facts: strings.Join(facts, " · ")}
	for _, l := range a.Links[:min(len(a.Links), 12)] {
		line := l.Source + " " + l.Name + " " + l.Target
		if l.Data != "" {
			line += " (" + l.Data + ")"
		}
		out.Links = append(out.Links, line)
	}
	return out
}

// documentFacts porta il quadro a chi scrive il documento, con ogni voce chiamata per quello che è. Le voci scartate da
// una persona restano fuori.
func documentFacts(p dsc.Picture, decisions []dsc.Decision) (out []dai.DocumentFact) {
	add := func(label, text string, cites []string) {
		out = append(out, dai.DocumentFact{Label: label, Text: clip.Runes(strings.TrimSpace(text), 800), Cites: cites})
	}
	for _, d := range decisions {
		if d.Chosen != nil {
			add("deciso", decided(d), d.Options[*d.Chosen].Cites)
		}
	}
	for _, x := range p.Items {
		if x.Mark == "dropped" || x.Kind == "conflict" && x.Mark == "done" {
			continue
		}
		cites := citesOf(x.Cites)
		for _, part := range x.Parts {
			cites = append(cites, citesOf(part.Cites)...)
		}
		switch x.Kind {
		case "known":
			add("fatto · "+x.Area, x.Text, cites)
		case "conflict":
			label, text := openConflict(x)
			add(label, text, cites)
		case "insight":
			label := "deduzione da confermare"
			if x.Mark == "kept" || x.Mark == "done" {
				label = "deduzione confermata"
			}
			add(label, x.Text+" "+x.Why, cites)
		case "gap":
			if x.Answer != "" {
				add("ha già risposta · "+x.Text, x.Answer, cites)
				break
			}
			text := x.Text
			if x.Who != "" {
				text += " (da chiedere a " + x.Who + ")"
			}
			add("non si sa", text, cites)
		}
	}
	return out
}

// openConflict racconta un disaccordo aperto. Se a parlare è una persona sola non c'è niente da scegliere: ha ragionato ad
// alta voce, e si riporta ciò che ha detto.
func openConflict(x dsc.PictureItem) (label, text string) {
	sides := make([]string, len(x.Parts))
	oneVoice := len(x.Parts) > 0 && x.Parts[0].Who != ""
	for i, part := range x.Parts {
		sides[i] = strings.TrimSuffix(part.Text, ".") + " (" + part.Who + ")"
		oneVoice = oneVoice && strings.EqualFold(part.Who, x.Parts[0].Who)
	}
	if oneVoice {
		return "detto da " + x.Parts[0].Who, strings.Join(sides, ". ")
	}
	return "da decidere", x.Text + " " + strings.Join(sides, "; oppure ")
}

// decided racconta una scelta fatta. Una posizione resta scritta con le parole di chi la sosteneva, che lette da sole
// sembrano ancora un desiderio: si dice che il gruppo l'ha scelta e che le altre non valgono più.
func decided(d dsc.Decision) string {
	o := d.Options[*d.Chosen]
	out := d.Question + " → È deciso: " + o.Text
	if o.Who != "" {
		out += " È la posizione di " + o.Who + ", e il gruppo l'ha scelta."
	}
	rest := []string{}
	for i, x := range d.Options {
		if i != *d.Chosen {
			rest = append(rest, x.Text)
		}
	}
	if len(rest) > 0 {
		out += " Non vale più: " + strings.Join(rest, " ")
	}
	return out
}

// documentNotes sono i testi e le cose che servono scritti dal gruppo sotto i suoi argomenti.
func documentNotes(book dsc.Notebook) (out []string) {
	for _, t := range book.Topics {
		if text := strings.TrimSpace(t.Known); text != "" {
			out = append(out, t.Title+": "+clip.Runes(strings.ReplaceAll(text, "\n", " "), 2000))
		}
	}
	for _, n := range book.Needs {
		out = append(out, "Serve: "+n.Text)
	}
	return out
}

// handWritten dice all'AI che cosa hanno già scritto, confermato e tolto le persone.
func (r *documentRun) handWritten(edits []dsc.DocumentEdit) {
	for _, x := range edits {
		switch {
		case x.App != nil && x.Dropped:
			r.in.Removed = append(r.in.Removed, x.App.Name)
		case x.App != nil:
			line := x.App.Name + ": " + x.App.Note
			if x.App.Own {
				line = strings.TrimSpace(line + " " + x.App.Said)
			}
			r.in.Apps = append(r.in.Apps, line)
		case !x.Dropped:
			r.in.Written = append(r.in.Written, clip.Runes(strings.ReplaceAll(x.Text, "\n", " "), 1500))
		}
	}
}

// withoutClosed toglie dalle cose da decidere e da chiarire quelle a cui il gruppo ha già risposto. Se il confronto non
// riesce il documento resta com'è.
func (r *documentRun) withoutClosed(found *dai.Document) {
	var asks []dai.PictureItem
	for _, row := range found.Decide {
		asks = append(asks, dai.PictureItem{Kind: "gap", Text: row.Cells[0]})
	}
	for _, text := range found.Later {
		asks = append(asks, dai.PictureItem{Kind: "gap", Text: text})
	}
	if len(asks) == 0 || len(r.closed) == 0 {
		return
	}
	same, err := r.s.discoveryAI().PictureRepeats(r.e.ctx, r.run, r.closed, asks)
	if err != nil {
		r.s.Log.Warn("confronto del documento con le voci già chiuse", "error", err)
		return
	}
	r.repeats = len(same)
	i := -1
	closed := func() bool { i++; _, ok := same[i]; return ok }
	found.Decide = slices.DeleteFunc(found.Decide, func(dai.DocumentRow) bool { return closed() })
	found.Later = slices.DeleteFunc(found.Later, func(string) bool { return closed() })
}

// save scrive il documento. Ciò che hanno scritto le persone sta a parte e non si tocca.
func (r *documentRun) save(tx pgx.Tx, found dai.Document) error {
	e, id := r.e, r.due.DiscoveryID
	if _, err := e.writable(tx, id, false); err != nil {
		return err
	}
	read := []string{}
	for _, src := range r.refs {
		read = append(read, dsc.SourceRef(src.ID, src.Version))
	}
	if err := dsc.AddUse(e.ctx, tx, id, "document", r.run.Cost, r.run.Tokens); err != nil {
		return err
	}
	w := documentWriter{lang: i18n.Lang(e.ctx), cites: r.cites}
	ok, err := dsc.FinishDocument(e.ctx, tx, id, r.pictureRev, read, w.content(found))
	if err != nil || !ok {
		return err
	}
	if err := dsc.Touch(e.ctx, tx, id); err != nil {
		return err
	}
	return e.auditDiscovery(tx, id, "ai.document", assistantAudit{Tokens: r.run.Tokens, Sources: len(read), Repeats: r.repeats})
}

// cites sono le fonti di un pezzo del documento: quelle delle voci del quadro e quelle delle righe dei testi.
func (r *documentRun) cites(all ...dai.DocumentRefs) []string {
	out := []string{}
	add := func(ref string) {
		if !slices.Contains(out, ref) {
			out = append(out, ref)
		}
	}
	for _, refs := range all {
		for _, i := range refs.Facts {
			for _, ref := range r.in.Facts[i].Cites {
				add(ref)
			}
		}
		for _, l := range refs.Lines {
			add(dsc.SourceRef(r.refs[l.Text].ID, r.refs[l.Text].Version))
		}
	}
	return out
}
