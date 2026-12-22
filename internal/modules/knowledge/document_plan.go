package knowledge

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
)

// Pagine del piano documentale (modules/pianodoc): la pagina nasce dal modello indicato dalla riga del piano, con i
// segnaposto del progetto compilati, nello spazio di documentazione scelto. Chi la crea è il sistema, non la persona
// che ha cambiato il dato del progetto: i diritti sullo spazio li verifica il chiamante.

// PlanPageInput descrive una pagina del piano documentale.
type PlanPageInput struct {
	Space    string            // chiave dello spazio
	Title    string            // titolo della pagina
	Template string            // chiave del modello (vuoto o inesistente = pagina bianca)
	Vars     map[string]string // segnaposto in più, senza graffe (es. "progetto.titolo")
	LinkTo   string            // elemento che la pagina documenta
	Note     string
}

var restPlaceholder = regexp.MustCompile(`\{\{\s*progetto\.[a-z0-9_]+\s*\}\}`)

// FirstSpaceKey restituisce la chiave del primo spazio di documentazione non archiviato ("" se non ce n'è).
func (s *Service) FirstSpaceKey(ctx context.Context, tx pgx.Tx) (string, error) {
	key, err := knowledgesql.New(tx).FirstSpaceKey(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return key, err
}

// SpaceExists dice se lo spazio di documentazione esiste e non è archiviato.
func (s *Service) SpaceExists(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	return knowledgesql.New(tx).SpaceExists(ctx, strings.ToUpper(strings.TrimSpace(key)))
}

// TemplateExists dice se esiste un modello di pagina (comune o di qualche spazio) non archiviato con quella chiave.
func (s *Service) TemplateExists(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	return knowledgesql.New(tx).TemplateExists(ctx, key)
}

// CreatePlanPage crea la pagina dal modello, con i segnaposto del progetto, e la collega all'elemento.
func (s *Service) CreatePlanPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, in PlanPageInput) (*PageView, error) {
	sp, err := s.readableSpace(ctx, tx, actor, in.Space)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Write {
		return nil, engine.ErrForbidden
	}
	title := strings.TrimSpace(in.Title)
	tplKey, text := "", ""
	if in.Template != "" {
		if tpl, err := templateFor(ctx, tx, sp.ID, in.Template); err == nil {
			tplKey, text = tpl.Key, tpl.Body
		} else if !isValidation(err) {
			return nil, err
		}
	}
	author, _ := knowledgesql.New(tx).MemberName(ctx, actor.MemberID)
	body := fillWith(text, title, author, time.Now(), nil)
	pairs := make([]string, 0, 2*len(in.Vars))
	for k, v := range in.Vars {
		pairs = append(pairs, "{{"+k+"}}", v)
	}
	if len(pairs) > 0 {
		body = strings.NewReplacer(pairs...).Replace(body)
	}
	body = restPlaceholder.ReplaceAllString(body, "")
	pv, err := s.CreatePage(ctx, tx, actor, sp.Key, CreateInput{Title: title, Template: tplKey, Body: body, Note: in.Note})
	if err != nil {
		return nil, err
	}
	if in.LinkTo != "" {
		return s.Link(ctx, tx, actor, pv.Page.Key, in.LinkTo)
	}
	return pv, nil
}

// RelaxControl riporta a pagina semplice un documento appena creato dal modello controllato (il piano non
// prevede approvatori): se non è mai stato in revisione né approvato, esce dal ciclo di approvazione.
func (s *Service) RelaxControl(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) error {
	_, err := s.SetControl(ctx, tx, actor, ref, ControlInput{Controlled: false})
	return err
}

// ControlWith rende il documento controllato (se non lo è già) senza indicare persone: revisori e approvatori li
// assegna il chiamante, anche a gruppi.
func (s *Service) ControlWith(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) error {
	_, err := s.SetControl(ctx, tx, actor, ref, ControlInput{Controlled: true})
	return err
}
