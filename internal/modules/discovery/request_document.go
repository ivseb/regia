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

// Le parti di un documento, nell'ordine in cui si leggono. Le applicazioni stanno dopo PartScope.
const (
	PartSummary = "summary"
	PartScope   = "scope"
	PartAreas   = "areas"
	PartSettled = "settled"
	PartTimes   = "times"
	PartDecide  = "decide"
	PartLater   = "later"
	PartGoals   = "goals"
	// ownPart apre la chiave di una parte aggiunta da una persona.
	ownPart = "own-"
)

// DocumentParts sono le parti che scrive l'AI, nell'ordine di lettura.
var DocumentParts = []string{PartSummary, PartScope, PartAreas, PartSettled, PartTimes, PartDecide, PartLater, PartGoals}

const (
	partPiece = "part:"
	appPiece  = "app:"
	// MaxOwnParts è il massimo di parti aggiunte a mano: oltre, il documento non si legge più in pochi minuti.
	MaxOwnParts = 10
	// MaxDocumentApps è il massimo di applicazioni nel documento, per lo stesso motivo.
	MaxDocumentApps = 20
)

// DocumentPart è una parte del documento. Title c'è solo nelle parti aggiunte da una persona: le altre hanno il nome
// della loro chiave. By è chi l'ha scritta a mano, vuoto se è dell'AI; Newer è come l'AI la scriverebbe adesso.
type DocumentPart struct {
	Key   string     `json:"key"`
	Title string     `json:"title,omitempty"`
	Text  string     `json:"text"`
	Cites []string   `json:"cites"`
	By    string     `json:"by,omitempty"`
	At    *time.Time `json:"at,omitempty"`
	Newer string     `json:"newer,omitempty"`
}

// DocumentApp è un'applicazione toccata dal lavoro. ID è vuoto se nel catalogo non c'è. Effect dice che cosa le succede
// (new, change, same, unsure), Said che cosa ne dicono i testi, Differs dove testi e catalogo non vanno d'accordo. Own è
// vero se Said l'ha riscritto una persona.
//
// Piece è il nome con cui si ritrova fra gli aggiornamenti: l'identificativo, o il nome se nel catalogo non c'è.
type DocumentApp struct {
	Piece   string     `json:"piece"`
	ID      string     `json:"id,omitempty"`
	Name    string     `json:"name"`
	Effect  string     `json:"effect"`
	Note    string     `json:"note"`
	Said    string     `json:"said,omitempty"`
	Own     bool       `json:"own,omitempty"`
	Differs string     `json:"differs,omitempty"`
	Cites   []string   `json:"cites"`
	By      string     `json:"by,omitempty"`
	At      *time.Time `json:"at,omitempty"`
}

// AppPiece è il nome con cui si salva una modifica a un'applicazione.
func AppPiece(a DocumentApp) string {
	if a.ID != "" {
		return appPiece + a.ID
	}
	return appPiece + "~" + strings.ToLower(strings.Join(strings.Fields(a.Name), " "))
}

// Valid controlla nome, effetto e lunghezza dei testi di un'applicazione scritta a mano.
func (a DocumentApp) Valid() bool {
	return Valid(a.Name, 120) && slices.Contains([]string{"new", "change", "same", "unsure"}, a.Effect) && within(a.Note, 600) && within(a.Said, 1000) && within(a.Differs, 600)
}

// DocumentContent è ciò che scrive l'AI.
type DocumentContent struct {
	Parts []DocumentPart `json:"parts"`
	Apps  []DocumentApp  `json:"apps"`
}

// DocumentState dice a che punto è il documento. Stale è vero se dopo è stato riscritto il quadro da cui nasce.
type DocumentState struct {
	State string     `json:"state"`
	Error string     `json:"error,omitempty"`
	Built *time.Time `json:"built"`
	Rev   int        `json:"rev"`
	Stale bool       `json:"stale"`
}

// DocumentPiece è una cosa tolta dal documento, che si può rimettere.
type DocumentPiece struct {
	Piece string `json:"piece"`
	Name  string `json:"name"`
	By    string `json:"by"`
}

// RequestDocument è il documento come lo vede chi lo apre. Gone è vero se poggiava su una fonte che non è più comune: ciò
// che aveva scritto l'AI non si mostra finché non si riscrive.
type RequestDocument struct {
	DocumentState
	DocumentContent
	Name    string          `json:"name"`
	Sources int             `json:"sources"`
	Gone    bool            `json:"gone"`
	Removed []DocumentPiece `json:"removed"`
}

// DocumentEdit è ciò che una persona ha fatto a un pezzo del documento. Seen è il testo dell'AI che aveva davanti: se
// poi l'AI ne scrive un altro, glielo si propone.
type DocumentEdit struct {
	Dropped bool         `json:"dropped,omitempty"`
	Title   string       `json:"title,omitempty"`
	Text    string       `json:"text,omitempty"`
	Seen    string       `json:"seen,omitempty"`
	App     *DocumentApp `json:"app,omitempty"`

	Piece string     `json:"-"`
	By    string     `json:"-"`
	At    *time.Time `json:"-"`
}

// PartPiece è il nome con cui si salva una modifica a una parte; ok è falso se la chiave non esiste.
func PartPiece(key string) (piece string, ok bool) {
	return partPiece + key, slices.Contains(DocumentParts, key) || strings.HasPrefix(key, ownPart) && len(key) <= 60
}

// OwnPart è la chiave di una parte nuova aggiunta da una persona.
func OwnPart(id string) string { return ownPart + id }

// AskDocument chiede di scrivere o aggiornare il documento; false se è già in coda o in corso.
func AskDocument(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	n, err := discoverysql.New(tx).AskDocument(ctx, id)
	return n == 1, err
}

// DocumentProgress dice a che punto è il documento, senza leggerlo. State è vuoto se nessuno l'ha chiesto.
func DocumentProgress(ctx context.Context, tx pgx.Tx, id string, pictureRev int) (DocumentState, error) {
	r, err := discoverysql.New(tx).DocumentState(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return DocumentState{}, nil
	}
	return DocumentState{State: r.State, Error: r.Error, Built: instant(r.Built), Rev: int(r.Rev), Stale: r.Built.Valid && int(r.PictureRev) < pictureRev}, err
}

// LoadDocument legge il documento con ciò che le persone hanno scritto, aggiunto e tolto.
func LoadDocument(ctx context.Context, tx pgx.Tx, id string) (RequestDocument, error) {
	out := RequestDocument{DocumentContent: DocumentContent{Parts: []DocumentPart{}, Apps: []DocumentApp{}}, Removed: []DocumentPiece{}}
	picture, err := PictureProgress(ctx, tx, id)
	if err != nil {
		return out, err
	}
	if out.DocumentState, err = DocumentProgress(ctx, tx, id, picture.Rev); err != nil {
		return out, err
	}
	q := discoverysql.New(tx)
	if out.State != "" {
		r, err := q.Document(ctx, id)
		if err != nil {
			return out, err
		}
		out.Name, out.Sources = r.Name, len(r.Sources)
		if err := json.Unmarshal(r.Content, &out.DocumentContent); err != nil {
			return out, err
		}
		if out.Gone, err = lostSource(ctx, q, id, r.Sources); err != nil {
			return out, err
		}
		if out.Gone {
			out.Parts, out.Apps = []DocumentPart{}, []DocumentApp{}
		}
		for i := range out.Apps {
			out.Apps[i].Piece = AppPiece(out.Apps[i])
		}
	}
	edits, err := DocumentEdits(ctx, tx, id)
	if err != nil {
		return out, err
	}
	out.apply(edits)
	return out, nil
}

// lostSource dice se una delle fonti lette non è più comune.
func lostSource(ctx context.Context, q *discoverysql.Queries, id string, read []string) (bool, error) {
	now, err := q.PictureSources(ctx, id)
	if err != nil {
		return false, err
	}
	shared := map[string]bool{}
	for _, s := range now {
		shared[refSource(s.Ref)] = true
	}
	return slices.ContainsFunc(read, func(ref string) bool { return !shared[refSource(ref)] }), nil
}

// DocumentEdits legge ciò che le persone hanno fatto sul documento, dalla modifica più vecchia.
func DocumentEdits(ctx context.Context, tx pgx.Tx, id string) ([]DocumentEdit, error) {
	rows, err := discoverysql.New(tx).DocumentEdits(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]DocumentEdit, len(rows))
	for i, r := range rows {
		if err := json.Unmarshal(r.Content, &out[i]); err != nil {
			return nil, err
		}
		out[i].Piece, out[i].By, out[i].At = r.Piece, r.Name, instant(r.At)
	}
	return out, nil
}

// apply mette nel documento le modifiche delle persone, che valgono più di ciò che scrive l'AI.
func (d *RequestDocument) apply(edits []DocumentEdit) {
	for _, e := range edits {
		if key, ok := strings.CutPrefix(e.Piece, partPiece); ok {
			d.applyPart(key, e)
		} else {
			d.applyApp(e)
		}
	}
	d.Apps = onlyOnce(d.Apps)
	slices.SortStableFunc(d.Parts, func(a, b DocumentPart) int { return partOrder(a.Key) - partOrder(b.Key) })
}

// onlyOnce tiene una sola scheda per applicazione del catalogo, quella toccata da una persona se c'è: può averne
// riconosciuta una che l'AI chiama ancora con un altro nome.
func onlyOnce(apps []DocumentApp) []DocumentApp {
	out := []DocumentApp{}
	for _, a := range apps {
		i := slices.IndexFunc(out, func(o DocumentApp) bool { return a.ID != "" && o.ID == a.ID })
		switch {
		case i < 0:
			out = append(out, a)
		case out[i].By == "" && a.By != "":
			out[i] = a
		}
	}
	return out
}

func partOrder(key string) int {
	if i := slices.Index(DocumentParts, key); i >= 0 {
		return i
	}
	return len(DocumentParts)
}

func (d *RequestDocument) applyPart(key string, e DocumentEdit) {
	i := slices.IndexFunc(d.Parts, func(p DocumentPart) bool { return p.Key == key })
	if e.Dropped {
		if i >= 0 {
			d.Parts = slices.Delete(d.Parts, i, i+1)
		}
		d.Removed = append(d.Removed, DocumentPiece{Piece: e.Piece, Name: e.Title, By: e.By})
		return
	}
	part := DocumentPart{Key: key, Title: e.Title, Text: e.Text, Cites: []string{}, By: e.By, At: e.At}
	if i < 0 {
		d.Parts = append(d.Parts, part)
		return
	}
	part.Cites = d.Parts[i].Cites
	if now := d.Parts[i].Text; now != e.Seen && now != e.Text {
		part.Newer = now
	}
	d.Parts[i] = part
}

func (d *RequestDocument) applyApp(e DocumentEdit) {
	i := slices.IndexFunc(d.Apps, func(a DocumentApp) bool { return a.Piece == e.Piece })
	if e.App == nil {
		return
	}
	if e.Dropped {
		if i >= 0 {
			d.Apps = slices.Delete(d.Apps, i, i+1)
		}
		d.Removed = append(d.Removed, DocumentPiece{Piece: e.Piece, Name: e.App.Name, By: e.By})
		return
	}
	app := *e.App
	app.Piece, app.By, app.At = e.Piece, e.By, e.At
	if app.Cites == nil {
		app.Cites = []string{}
	}
	if i < 0 {
		d.Apps = append(d.Apps, app)
		return
	}
	// Quello che dicono i testi può essere aggiornato, se la persona non l'ha corretto; che cosa succede all'applicazione
	// lo ha deciso lei.
	if !app.Own {
		app.Said = d.Apps[i].Said
	}
	app.Differs, app.Cites = d.Apps[i].Differs, d.Apps[i].Cites
	d.Apps[i] = app
}

// SetDocumentEdit salva ciò che chi chiama ha fatto a un pezzo del documento.
func SetDocumentEdit(ctx context.Context, tx pgx.Tx, id string, e DocumentEdit) error {
	if e.App != nil {
		app := *e.App
		app.Piece, app.By, app.At = "", "", nil
		e.App = &app
	}
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return discoverysql.New(tx).SetDocumentEdit(ctx, discoverysql.SetDocumentEditParams{DiscoveryID: id, Piece: e.Piece, Content: body})
}

// ClearDocumentEdit riporta un pezzo a come l'ha scritto l'AI; false se nessuno l'aveva cambiato.
func ClearDocumentEdit(ctx context.Context, tx pgx.Tx, id, piece string) (bool, error) {
	n, err := discoverysql.New(tx).ClearDocumentEdit(ctx, discoverysql.ClearDocumentEditParams{DiscoveryID: id, Piece: piece})
	return n == 1, err
}

// DueDocument è un documento da scrivere, con la persona a nome della quale si legge.
type DueDocument struct {
	TenantID, DiscoveryID, MemberID string
	Tries                           int
}

// DueDocuments elenca i documenti da scrivere in tutte le organizzazioni. Va chiamata con la connessione di servizio.
func DueDocuments(ctx context.Context, conn discoverysql.DBTX) ([]DueDocument, error) {
	rows, err := discoverysql.New(conn).DueDocuments(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DueDocument, len(rows))
	for i, r := range rows {
		out[i] = DueDocument{TenantID: r.TenantID, DiscoveryID: r.DiscoveryID, MemberID: r.MemberID, Tries: int(r.Tries)}
	}
	return out, nil
}

// ClaimDocument prende un documento da scrivere; false se nel frattempo l'ha preso un altro.
func ClaimDocument(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	n, err := discoverysql.New(tx).ClaimDocument(ctx, id)
	return n == 1, err
}

// KeepDocument rinnova la prenotazione di un documento in corso. Va chiamata con la connessione di servizio.
func KeepDocument(ctx context.Context, conn discoverysql.DBTX, d DueDocument) error {
	return discoverysql.New(conn).KeepDocument(ctx, discoverysql.KeepDocumentParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID})
}

// FinishDocument salva il documento con il quadro e le fonti da cui nasce; false se nel frattempo è stato chiuso.
func FinishDocument(ctx context.Context, tx pgx.Tx, id string, pictureRev int, sources []string, c DocumentContent) (bool, error) {
	content, err := json.Marshal(c)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).FinishDocument(ctx, discoverysql.FinishDocumentParams{DiscoveryID: id, PictureRev: int32(pictureRev), Sources: sources, Content: content})
	return n == 1, err
}

// PauseDocument rimette in attesa un documento che non ha trovato il servizio AI. Va chiamata con la connessione di servizio.
func PauseDocument(ctx context.Context, conn discoverysql.DBTX, d DueDocument, reason string) error {
	return discoverysql.New(conn).PauseDocument(ctx, discoverysql.PauseDocumentParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID, Error: reason})
}

// FailDocument chiude un tentativo non riuscito con il motivo; il documento di prima resta leggibile. Va chiamata con la
// connessione di servizio: chi l'ha chiesto può aver perso l'accesso.
func FailDocument(ctx context.Context, conn discoverysql.DBTX, d DueDocument, reason string) error {
	return discoverysql.New(conn).FailDocument(ctx, discoverysql.FailDocumentParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID, Error: reason})
}
