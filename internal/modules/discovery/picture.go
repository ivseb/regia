package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
)

// PictureCite è il passaggio di una fonte su cui poggia una voce del quadro, con le parole esatte.
type PictureCite struct {
	SourceID string `json:"source_id"`
	Version  int    `json:"version"`
	Quote    string `json:"quote"`
	Moment   string `json:"moment,omitempty"`
}

// PicturePart è una delle posizioni di un disaccordo, con chi la sostiene, oppure un indizio di una deduzione.
type PicturePart struct {
	Text  string        `json:"text"`
	Who   string        `json:"who,omitempty"`
	Cites []PictureCite `json:"cites"`
}

// PictureItem è una voce del quadro: known (un fatto), conflict (un disaccordo), insight (una deduzione, che nessuno
// ha detto) o gap (una cosa che manca). Area è il titolo sotto cui sta e sotto cui va nel documento. Why, WrongIf,
// Ask e Who servono alle deduzioni e alle cose che mancano: che cosa comportano, che cosa le smentirebbe, che cosa
// chiedere e a chi. Mark è ciò che ha deciso una persona, vuoto finché nessuno l'ha fatto.
type PictureItem struct {
	ID      string        `json:"id"`
	Kind    string        `json:"kind"`
	Area    string        `json:"area"`
	Text    string        `json:"text"`
	Why     string        `json:"why,omitempty"`
	WrongIf string        `json:"wrong_if,omitempty"`
	Ask     string        `json:"ask,omitempty"`
	Who     string        `json:"who,omitempty"`
	Cites   []PictureCite `json:"cites"`
	Parts   []PicturePart `json:"parts"`
	// By è chi ha scritto la domanda, se non viene dall'AI: riscrivendo il quadro una domanda così resta. Answer è la
	// risposta e Said chi l'ha data, se non è chi l'ha scritta.
	By     string `json:"by,omitempty"`
	Answer string `json:"answer,omitempty"`
	Said   string `json:"said,omitempty"`
	// New è vero se la voce non c'era nel quadro di prima.
	New bool `json:"new,omitempty"`
	// Newer è come l'AI direbbe adesso una deduzione già confermata, quando poggia su testi arrivati dopo la conferma.
	Newer *PictureNewer `json:"newer,omitempty"`

	Mark     string     `json:"mark,omitempty"`
	MarkedBy string     `json:"marked_by,omitempty"`
	MarkedAt *time.Time `json:"marked_at,omitempty"`
}

// PictureNewer è la versione nuova di una deduzione confermata: vale solo se una persona la sceglie.
type PictureNewer struct {
	Text string `json:"text"`
	Why  string `json:"why,omitempty"`
}

// PictureContent è ciò che si salva di un quadro. Problem, Asked e Blocks sono le tre righe in cima: che cosa non va
// oggi, che cosa si chiede, che cosa lo ferma. Brief è il riassunto dei quadri che non le hanno ancora. Skipped sono
// le fonti che non è stato possibile guardare.
type PictureContent struct {
	Problem string        `json:"problem,omitempty"`
	Asked   string        `json:"asked,omitempty"`
	Blocks  string        `json:"blocks,omitempty"`
	Brief   string        `json:"brief,omitempty"`
	Changes []string      `json:"changes"`
	Items   []PictureItem `json:"items"`
	Skipped []string      `json:"skipped"`
}

// PictureState dice a che punto è il quadro. News è quante fonti comuni sono cambiate o arrivate dopo, Size quanti
// caratteri di testo ci sono in tutto.
type PictureState struct {
	State string     `json:"state"`
	Error string     `json:"error,omitempty"`
	Built *time.Time `json:"built"`
	Read  int        `json:"read"`
	News  int        `json:"news"`
	Size  int        `json:"-"`
	Rev   int        `json:"rev"`
}

// Picture è il quadro come lo vede chi lo apre. Gone è vero se poggiava su una fonte che non è più comune: il
// riassunto non si mostra finché non si riscrive.
type Picture struct {
	PictureState
	PictureContent
	Name string `json:"name"`
	Gone bool   `json:"gone"`
}

// DuePicture è un quadro da scrivere, con la persona a nome della quale si legge.
type DuePicture struct {
	TenantID, DiscoveryID, MemberID string
	Tries                           int
}

// AskPicture chiede di scrivere o aggiornare il quadro; false se è già in coda o in corso.
func AskPicture(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	n, err := discoverysql.New(tx).AskPicture(ctx, id)
	return n == 1, err
}

// PictureProgress dice a che punto è il quadro e se è arrivato materiale nuovo.
func PictureProgress(ctx context.Context, tx pgx.Tx, id string) (PictureState, error) {
	q := discoverysql.New(tx)
	out := PictureState{}
	now, err := q.PictureSources(ctx, id)
	if err != nil {
		return out, err
	}
	r, err := q.PictureState(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	out = PictureState{State: r.State, Error: r.Error, Built: instant(r.Built), Read: len(r.Sources), Rev: int(r.Rev)}
	for _, s := range now {
		out.Size += int(s.Size)
		if !slices.Contains(r.Sources, s.Ref) {
			out.News++
		}
	}
	return out, nil
}

// LoadPicture legge il quadro con le scelte delle persone. Le citazioni di fonti eliminate o tornate personali si
// tolgono, e con loro le voci che non poggiano più su niente.
func LoadPicture(ctx context.Context, tx pgx.Tx, id string) (Picture, error) {
	out := Picture{PictureContent: PictureContent{Changes: []string{}, Items: []PictureItem{}, Skipped: []string{}}}
	var err error
	if out.PictureState, err = PictureProgress(ctx, tx, id); err != nil || out.State == "" {
		return out, err
	}
	q := discoverysql.New(tx)
	r, err := q.Picture(ctx, id)
	if err != nil {
		return out, err
	}
	out.Name = r.Name
	if err := json.Unmarshal(r.Content, &out.PictureContent); err != nil {
		return out, err
	}
	now, err := q.PictureSources(ctx, id)
	if err != nil {
		return out, err
	}
	shared := map[string]bool{}
	for _, s := range now {
		shared[refSource(s.Ref)] = true
	}
	if slices.ContainsFunc(r.Sources, func(ref string) bool { return !shared[refSource(ref)] }) {
		out.Gone, out.Problem, out.Asked, out.Blocks, out.Brief, out.Changes = true, "", "", "", "", []string{}
	}
	marks, err := PictureMarks(ctx, tx, id)
	if err != nil {
		return out, err
	}
	out.Items = standing(applyMarks(out.Items, marks), shared)
	return out, nil
}

// PictureMarks sono le voci su cui una persona ha deciso, com'erano in quel momento, dalla prima.
func PictureMarks(ctx context.Context, tx pgx.Tx, id string) ([]PictureItem, error) {
	rows, err := discoverysql.New(tx).PictureMarks(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]PictureItem, len(rows))
	for i, r := range rows {
		if err := json.Unmarshal(r.Item, &out[i]); err != nil {
			return nil, err
		}
		out[i].ID, out[i].Mark, out[i].MarkedBy, out[i].MarkedAt = r.ItemID, r.Mark, r.Name, instant(r.At)
	}
	return out, nil
}

// SetPictureMark scrive che cosa ha deciso chi chiama su una voce, con la voce com'è adesso.
func SetPictureMark(ctx context.Context, tx pgx.Tx, id, mark string, item PictureItem) error {
	item.Mark, item.MarkedBy, item.MarkedAt, item.New, item.Newer = "", "", nil, false, nil
	body, err := json.Marshal(item)
	if err != nil {
		return err
	}
	return discoverysql.New(tx).SetPictureMark(ctx, discoverysql.SetPictureMarkParams{DiscoveryID: id, ItemID: item.ID, Mark: mark, Item: body})
}

// ClearPictureMark riporta una voce com'era prima della decisione; false se non ce n'era una.
func ClearPictureMark(ctx context.Context, tx pgx.Tx, id, item string) (bool, error) {
	n, err := discoverysql.New(tx).ClearPictureMark(ctx, discoverysql.ClearPictureMarkParams{DiscoveryID: id, ItemID: item})
	return n == 1, err
}

// applyMarks mette sulle voci le decisioni prese. Una voce decisa che il quadro non ha riportato resta lo stesso, salvo
// una domanda in attesa o un disaccordo deciso: se il quadro non li riporta più hanno avuto risposta.
func applyMarks(items, marks []PictureItem) []PictureItem {
	out := slices.Clone(items)
	for _, m := range marks {
		i := slices.IndexFunc(out, func(x PictureItem) bool { return x.ID == m.ID })
		if i < 0 {
			if m.By != "" || m.Mark != "asked" && (m.Mark != "done" || m.Kind != "conflict") {
				out = append(out, openQuestion(m))
			}
			continue
		}
		// Un fatto corretto o già nel documento ha le parole di una persona; il resto della voce può essere aggiornato.
		if m.Kind == "known" && (m.Mark == "fixed" || m.Mark == "done") {
			out[i].Text = m.Text
		}
		// Chi ha confermato una deduzione ha detto di sì a quella frase, non a come l'AI la riscrive dopo.
		if m.Kind == "insight" && (m.Mark == "kept" || m.Mark == "done") {
			if m.Mark == "kept" && out[i].Text != m.Text && hasNewSource(out[i], m) {
				out[i].Newer = &PictureNewer{Text: out[i].Text, Why: out[i].Why}
			}
			out[i].Text, out[i].Why = m.Text, m.Why
		}
		// A chi si è chiesto, e che cosa, lo ha scritto una persona: il suggerimento dell'AI non lo sostituisce. Anche una
		// domanda già partita tiene le parole con cui è stata mandata.
		if m.Mark == "asked" {
			out[i].Who, out[i].Ask = m.Who, m.Ask
			if m.Kind == "gap" {
				out[i].Text = m.Text
			}
		}
		if m.Kind == "gap" && (m.By != "" || m.Mark == "done") {
			m.Area, m.Why = out[i].Area, out[i].Why
			out[i] = openQuestion(m)
			continue
		}
		out[i].Mark, out[i].MarkedBy, out[i].MarkedAt = m.Mark, m.MarkedBy, m.MarkedAt
	}
	return out
}

// openQuestion riporta fra quelle da fare una domanda scritta o riassegnata da una persona: il segno serve solo a tenerla.
func openQuestion(m PictureItem) PictureItem {
	if m.Kind == "gap" && m.Mark == "kept" {
		m.Mark, m.MarkedBy, m.MarkedAt = "", "", nil
	}
	return m
}

// hasNewSource dice se una deduzione poggia su una fonte che non c'era quando è stata confermata. L'AI cambia qualche
// parola a ogni aggiornamento: senza un testo nuovo sotto non c'è niente da richiedere a chi ha già risposto.
func hasNewSource(now, then PictureItem) bool {
	known := map[string]bool{}
	for _, p := range then.Parts {
		for _, c := range p.Cites {
			known[c.SourceID] = true
		}
	}
	return slices.ContainsFunc(now.Parts, func(p PicturePart) bool {
		return slices.ContainsFunc(p.Cites, func(c PictureCite) bool { return !known[c.SourceID] })
	})
}

// standing toglie i passaggi di fonti non più comuni, e le voci che restano senza niente sotto.
func standing(items []PictureItem, shared map[string]bool) []PictureItem {
	keep := func(cites []PictureCite) []PictureCite {
		out := []PictureCite{}
		for _, c := range cites {
			if shared[c.SourceID] {
				out = append(out, c)
			}
		}
		return out
	}
	out := []PictureItem{}
	for _, x := range items {
		had := len(x.Cites) + len(x.Parts)
		x.Cites = keep(x.Cites)
		parts := []PicturePart{}
		for _, p := range x.Parts {
			if p.Cites = keep(p.Cites); len(p.Cites) > 0 {
				parts = append(parts, p)
			}
		}
		x.Parts = parts
		// Un disaccordo con una posizione sola non è più un disaccordo; una deduzione poggia su almeno due indizi.
		if had > 0 && len(x.Cites)+len(x.Parts) == 0 || (x.Kind == "conflict" || x.Kind == "insight") && len(x.Parts) < 2 {
			continue
		}
		out = append(out, x)
	}
	return out
}

// DuePictures elenca i quadri da scrivere in tutte le organizzazioni. Va chiamata con la connessione di servizio.
func DuePictures(ctx context.Context, conn discoverysql.DBTX) ([]DuePicture, error) {
	rows, err := discoverysql.New(conn).DuePictures(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DuePicture, len(rows))
	for i, r := range rows {
		out[i] = DuePicture{TenantID: r.TenantID, DiscoveryID: r.DiscoveryID, MemberID: r.MemberID, Tries: int(r.Tries)}
	}
	return out, nil
}

// ClaimPicture prende un quadro da scrivere; false se nel frattempo l'ha preso un altro.
func ClaimPicture(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	n, err := discoverysql.New(tx).ClaimPicture(ctx, id)
	return n == 1, err
}

// KeepPicture rinnova la prenotazione di un quadro in corso. Va chiamata con la connessione di servizio.
func KeepPicture(ctx context.Context, conn discoverysql.DBTX, d DuePicture) error {
	return discoverysql.New(conn).KeepPicture(ctx, discoverysql.KeepPictureParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID})
}

// FinishPicture salva il quadro con le versioni delle fonti da cui nasce; false se nel frattempo è stato chiuso.
func FinishPicture(ctx context.Context, tx pgx.Tx, id string, sources []string, c PictureContent) (bool, error) {
	content, err := json.Marshal(c)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).FinishPicture(ctx, discoverysql.FinishPictureParams{DiscoveryID: id, Sources: sources, Content: content})
	return n == 1, err
}

// PausePicture rimette in attesa un quadro che non ha trovato il servizio AI. Va chiamata con la connessione di servizio.
func PausePicture(ctx context.Context, conn discoverysql.DBTX, d DuePicture, reason string) error {
	return discoverysql.New(conn).PausePicture(ctx, discoverysql.PausePictureParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID, Error: reason})
}

// FailPicture chiude un tentativo non riuscito con il motivo; il quadro di prima resta leggibile. Va chiamata con la
// connessione di servizio: chi l'ha chiesto può aver perso l'accesso.
func FailPicture(ctx context.Context, conn discoverysql.DBTX, d DuePicture, reason string) error {
	return discoverysql.New(conn).FailPicture(ctx, discoverysql.FailPictureParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID, Error: reason})
}

func refSource(ref string) string {
	const uuidLen = 36
	return ref[:min(len(ref), uuidLen)]
}

// Mentioning dice in quali Discovery visibili una fonte comune contiene una delle parole, e in quante fonti.
func Mentioning(ctx context.Context, tx pgx.Tx, terms []string) (map[string]int, error) {
	rows, err := discoverysql.New(tx).Mentioning(ctx, terms)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, r := range rows {
		out[r.ID] = int(r.Sources)
	}
	return out, nil
}

// PictureText è il quadro come testo per il modello, con ogni voce chiamata per quello che è: un fatto, un disaccordo,
// una deduzione, una cosa che manca. Le voci scartate da una persona restano fuori.
func PictureText(p Picture) string {
	var b strings.Builder
	for _, l := range [][2]string{{"In breve", p.Brief}, {"Il problema", p.Problem}, {"Si chiede", p.Asked}, {"Che cosa blocca", p.Blocks}} {
		if l[1] != "" {
			b.WriteString(l[0] + ": " + l[1] + "\n")
		}
	}
	for _, x := range p.Items {
		if x.Mark == "dropped" || x.Kind == "conflict" && x.Mark == "done" {
			continue
		}
		switch x.Kind {
		case "known":
			b.WriteString("Fatto (" + x.Area + "): " + x.Text)
		case "conflict":
			b.WriteString("Non c'è accordo: " + x.Text)
			for _, s := range x.Parts {
				b.WriteString("\n- " + s.Text)
				if s.Who != "" {
					b.WriteString(" (" + s.Who + ")")
				}
			}
		case "insight":
			b.WriteString("Deduzione, nessuno l'ha detto: " + x.Text)
			if x.Mark == "kept" {
				b.WriteString(" (per il gruppo ha senso)")
			}
			for _, c := range x.Parts {
				b.WriteString("\n- indizio: " + c.Text)
			}
		case "gap":
			if x.Answer != "" {
				b.WriteString("Chiesto: " + x.Text + " Risposta: " + x.Answer)
				break
			}
			b.WriteString("Non si sa: " + x.Text)
			if x.Who != "" {
				b.WriteString(" (da chiedere a " + x.Who + ")")
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}
