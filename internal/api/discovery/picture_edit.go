package discovery

import (
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/clip"
	"regia/internal/platform/i18n"
)

// pictureChoice è ciò che una persona fa su una o più voci del quadro. Items sono le voci; Text è una correzione, una
// domanda da fare o una scelta scritta a mano; Who la persona a cui chiedere; Side la posizione scelta.
type pictureChoice struct {
	Items []string `json:"items"`
	Mark  string   `json:"mark"`
	Text  string   `json:"text"`
	Who   string   `json:"who"`
	Side  *int     `json:"side"`
}

const (
	maxPictureChoice = 30
	// maxPictureMessage è quanto può essere lungo il messaggio con tutte le domande per una persona.
	maxPictureMessage = 4000
)

// editPicture chiede il quadro o decide su una sua voce; handled dice se l'azione era una di queste.
func (s *Server) editPicture(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest, result *editResult) (handled, saved bool, err error) {
	if in.Action == "picture" {
		saved, err = askPicture(tx, e, h.ID, in.Consent)
		return true, saved, err
	}
	if in.Action == "talk" {
		saved, err = editTalk(tx, e, h.ID, in, result)
		return true, saved, err
	}
	act := map[string]func(pgx.Tx, *discoveryEnv, string, []dsc.PictureItem, pictureChoice) error{
		"picture_mark": markPicture, "picture_decide": decidePicture, "picture_ask": askAboutPicture, "picture_use": usePicture,
	}[in.Action]
	if act == nil {
		return false, false, nil
	}
	items, err := pictureItems(tx, e, h.ID, in.Picture.Items)
	if err != nil {
		return true, false, err
	}
	in.ID, result.ID = items[0].ID, items[0].ID
	in.Picture.Text, in.Picture.Who = strings.TrimSpace(in.Picture.Text), strings.TrimSpace(in.Picture.Who)
	err = act(tx, e, h.ID, items, in.Picture)
	return true, err == nil, err
}

// askPicture mette in coda il quadro. Quando il materiale è troppo per guardarlo tutto intero, prima si leggono i testi
// che nessuno ha ancora fatto leggere: il quadro parte quando le letture sono finite.
func askPicture(tx pgx.Tx, e *discoveryEnv, id string, consent bool) (bool, error) {
	if !consent {
		return false, engine.ErrForbidden
	}
	now, err := dsc.PictureProgress(e.ctx, tx, id)
	if err != nil {
		return false, err
	}
	if now.Size == 0 {
		return false, engine.InvalidValue("source", "Non c’è ancora un testo da leggere.")
	}
	if now.Size > pictureRunes {
		if _, err := queueReadings(tx, e, id); err != nil {
			return false, err
		}
	}
	return dsc.AskPicture(e.ctx, tx, id)
}

// pictureItems ritrova le voci indicate nel quadro com'è adesso: se nel frattempo è cambiato, chi ha premuto deve rileggere.
func pictureItems(tx pgx.Tx, e *discoveryEnv, id string, ids []string) ([]dsc.PictureItem, error) {
	if len(ids) == 0 || len(ids) > maxPictureChoice {
		return nil, engine.ErrNotFound
	}
	p, err := dsc.LoadPicture(e.ctx, tx, id)
	if err != nil {
		return nil, err
	}
	out := make([]dsc.PictureItem, 0, len(ids))
	for _, want := range ids {
		i := slices.IndexFunc(p.Items, func(x dsc.PictureItem) bool { return x.ID == want })
		if i < 0 {
			return nil, engine.ErrConflict
		}
		out = append(out, p.Items[i])
	}
	return out, nil
}

// markPicture segna una voce: ha senso, no, corretta. Un segno vuoto la riporta com'era. Confermare di nuovo una
// deduzione tiene le sue parole, o prende quelle della versione nuova se il testo che arriva è proprio quello proposto.
func markPicture(tx pgx.Tx, e *discoveryEnv, id string, items []dsc.PictureItem, c pictureChoice) error {
	x := items[0]
	switch {
	case c.Mark == "":
		ok, err := dsc.ClearPictureMark(e.ctx, tx, id, x.ID)
		if err == nil && !ok {
			err = engine.ErrConflict
		}
		return err
	case c.Mark == "fixed" && x.Kind == "known":
		if !dsc.Valid(c.Text, 600) {
			return engine.InvalidValue("text", "Scrivi il testo corretto, in 600 caratteri al massimo.")
		}
		x.Text = c.Text
	case c.Mark == "kept" && x.Kind == "insight" && c.Text != "":
		if x.Newer == nil || x.Newer.Text != c.Text {
			return engine.ErrConflict
		}
		x.Text, x.Why = x.Newer.Text, x.Newer.Why
	case c.Mark == "kept" && x.Kind == "insight", c.Mark == "dropped":
	default:
		return engine.ErrNotFound
	}
	return dsc.SetPictureMark(e.ctx, tx, id, c.Mark, x)
}

// decidePicture scrive nel documento la scelta su un disaccordo: una delle posizioni o un testo scritto a mano.
func decidePicture(tx pgx.Tx, e *discoveryEnv, id string, items []dsc.PictureItem, c pictureChoice) error {
	return decideItem(tx, e, id, items[0], c.Side, c.Text, []string{})
}

// decideItem salva la scelta con tutte le posizioni e le loro fonti; cites sono quelle di una scelta scritta a mano.
func decideItem(tx pgx.Tx, e *discoveryEnv, id string, x dsc.PictureItem, side *int, text string, cites []string) error {
	if x.Kind != "conflict" || x.Mark == "done" {
		return engine.ErrConflict
	}
	d := dsc.Decision{Question: clip.Runes(x.Text, 240)}
	for _, p := range x.Parts[:min(len(x.Parts), 5)] {
		d.Options = append(d.Options, dsc.Option{Text: p.Text, Who: p.Who, Cites: citesOf(p.Cites)})
	}
	chosen := slices.IndexFunc(d.Options, func(o dsc.Option) bool { return side == nil && strings.EqualFold(o.Text, text) })
	switch {
	case chosen >= 0:
	case side != nil && *side >= 0 && *side < len(d.Options):
		chosen = *side
	case side == nil && dsc.Valid(text, 600):
		chosen = len(d.Options)
		d.Options = append(d.Options, dsc.Option{Text: text, Cites: cites})
	default:
		return engine.InvalidValue("side", "Scegli una posizione o scrivi la decisione.")
	}
	topic, _, err := pictureTopic(tx, e, id, x)
	if err != nil {
		return err
	}
	d.TopicID = topic.ID
	if err := closeDecision(d, chosen, func(d *dsc.Decision) (bool, error) { return saveDecision(tx, e, id, d) }); err != nil {
		return err
	}
	return dsc.SetPictureMark(e.ctx, tx, id, "done", x)
}

// askAboutPicture segna che si aspetta una risposta. Più domande alla stessa persona partono in un messaggio solo: nasce
// una pista in attesa sola, che ricorda a chi e che cosa si è chiesto.
func askAboutPicture(tx pgx.Tx, e *discoveryEnv, id string, items []dsc.PictureItem, c pictureChoice) error {
	if !dsc.Valid(c.Who, 240) || !dsc.Valid(c.Text, maxPictureMessage) {
		return engine.InvalidValue("who", "Indica a chi chiedere e la domanda.")
	}
	for _, x := range items {
		if x.Kind == "known" || x.Mark == "asked" || x.Mark == "done" {
			return engine.ErrConflict
		}
	}
	topic, _, err := pictureTopic(tx, e, id, items[0])
	if err != nil {
		return err
	}
	ok, err := saveLead(tx, e, id, &dsc.Lead{TopicID: topic.ID, Kind: "person", Title: c.Who, Note: c.Text, State: "waiting"})
	if err == nil && !ok {
		err = engine.ErrConflict
	}
	if err != nil {
		return err
	}
	for _, x := range items {
		x.Who = c.Who
		if len(items) == 1 {
			x.Ask = c.Text
		}
		if err := dsc.SetPictureMark(e.ctx, tx, id, "asked", x); err != nil {
			return err
		}
	}
	return nil
}

// usePicture porta fatti e deduzioni nel documento, ognuno sotto il suo argomento e con le sue fonti. Una deduzione
// resta scritta come tale, perché chi legge il documento non la prenda per un fatto.
func usePicture(tx pgx.Tx, e *discoveryEnv, id string, items []dsc.PictureItem, _ pictureChoice) error {
	for _, x := range items {
		if x.Kind != "known" && x.Kind != "insight" || x.Mark == "done" || x.Mark == "dropped" {
			return engine.ErrConflict
		}
		topic, _, err := pictureTopic(tx, e, id, x)
		if err != nil {
			return err
		}
		text, cites := x.Text, citesOf(x.Cites)
		if x.Kind == "insight" {
			text = i18n.T(i18n.Lang(e.ctx), "discovery.picture.insight", i18n.P{"text": text})
			for _, p := range x.Parts {
				cites = append(cites, citesOf(p.Cites)...)
			}
		}
		for i, c := range cites {
			if i == 0 {
				topic.AddPoint(text, c)
			} else if !slices.Contains(topic.Cites, c) {
				topic.Cites = append(topic.Cites, c)
			}
		}
		if err := keepTopic(tx, e, id, &topic); err != nil {
			return err
		}
		if err := dsc.SetPictureMark(e.ctx, tx, id, "done", x); err != nil {
			return err
		}
	}
	return nil
}

// pictureTopic trova o crea l'argomento del documento sotto cui sta una voce.
func pictureTopic(tx pgx.Tx, e *discoveryEnv, id string, x dsc.PictureItem) (dsc.Topic, bool, error) {
	title := x.Area
	if title == "" {
		title = clip.Runes(x.Text, 160)
	}
	return suggestionTopic(tx, e, id, dsc.Verdict{NewTopic: title})
}

func citesOf(cites []dsc.PictureCite) []string {
	out := []string{}
	for _, c := range cites {
		if ref := dsc.SourceRef(c.SourceID, c.Version); !slices.Contains(out, ref) {
			out = append(out, ref)
		}
	}
	return out
}
