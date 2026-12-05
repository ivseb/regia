package knowledge

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Modello «Scheda di progetto»: la documentazione di un progetto in una pagina. Nasce dal progetto
// (scheda «Documenti»), già collegata a lui, con le parti che il sistema conosce già compilate.

// TemplateProjectSheet è la chiave del modello.
const TemplateProjectSheet = "scheda_progetto"

// ProjectSheetVars sono i segnaposto del modello che si compilano dal progetto.
var ProjectSheetVars = []string{"obiettivo", "persone", "milestone", "budget"}

// ProjectSheetBody è il testo del modello (lo stesso della migrazione 0281).
const ProjectSheetBody = `> [!NOTA] La scheda è il punto di partenza di chi arriva sul progetto: tienila breve e aggiornala quando cambia qualcosa di importante.

## Obiettivo e benefici attesi
Perché si fa il progetto e quali benefici si misurano a fine lavori.

{{obiettivo}}

## Perimetro
### Dentro
-

### Fuori
-

## Persone e ruoli
{{persone}}

## Piano e milestone
{{milestone}}

## Budget
{{budget}}

## Rischi e dipendenze
-

## Decisioni
| data | decisione | chi ha deciso |
|---|---|---|
| | | |

## Stato
Dove siamo, che cosa blocca, che cosa serve da chi legge.
`

// FromTemplateInput descrive una pagina che nasce da un modello e si collega a un elemento.
type FromTemplateInput struct {
	Space    string
	Title    string
	Template string
	Vars     map[string]string
	LinkTo   string // elemento che la pagina documenta (vuoto = nessuno)
	Note     string
}

// CreateFromTemplate crea una pagina dal modello con i segnaposto compilati e, se richiesto, la
// collega a un elemento (relazione «documenta»). Se il modello non esiste più nel tenant (chi lo
// amministra l'ha tolto) usa quello di partenza della scheda di progetto.
func (s *Service) CreateFromTemplate(ctx context.Context, tx pgx.Tx, actor engine.Actor, in FromTemplateInput) (*PageView, error) {
	sp, err := s.readableSpace(ctx, tx, actor, in.Space)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Write {
		return nil, engine.ErrForbidden
	}
	title := strings.TrimSpace(in.Title)
	tplRef, text := in.Template, ""
	tpl, err := templateFor(ctx, tx, sp.ID, in.Template)
	switch {
	case err == nil:
		text = tpl.Body
	case isValidation(err) && in.Template == TemplateProjectSheet:
		tplRef, text = "", ProjectSheetBody
	default:
		return nil, err
	}
	var author string
	_ = tx.QueryRow(ctx, `select display_name from members where id::text = $1`, actor.MemberID).Scan(&author)
	body := fillWith(text, title, author, time.Now(), in.Vars)
	pv, err := s.CreatePage(ctx, tx, actor, sp.Key, CreateInput{Title: title, Template: tplRef, Body: body, Note: in.Note})
	if err != nil {
		return nil, err
	}
	if in.LinkTo != "" {
		return s.Link(ctx, tx, actor, pv.Page.Key, in.LinkTo)
	}
	return pv, nil
}

func isValidation(err error) bool {
	var ve *engine.ValidationError
	return errors.As(err, &ve)
}
