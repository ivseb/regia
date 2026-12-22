package discovery

import (
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/db"
)

// editDocument salva o elimina una scelta o una cosa che serve; handled dice se l'azione era una di queste.
func editDocument(tx pgx.Tx, e *discoveryEnv, h discoveryHead, in *discoveryRequest, result *editResult) (handled, saved bool, err error) {
	d, n := &in.Notebook.Decision, &in.Notebook.Need
	switch in.Action {
	case "decision":
		saved, err = saveDecision(tx, e, h.ID, d)
		result.ID, in.ID, in.Version = d.ID, d.ID, d.Rev
	case "decision_delete":
		if !engine.IsUUID(d.ID) {
			return true, false, engine.ErrNotFound
		}
		in.ID = d.ID
		saved, err = dsc.DeleteDecision(e.ctx, tx, h.ID, d.ID, d.Rev)
	case "need":
		saved, err = saveNeed(tx, e, h.ID, n)
		result.ID, in.ID, in.Version = n.ID, n.ID, n.Rev
	case "need_delete":
		if !engine.IsUUID(n.ID) {
			return true, false, engine.ErrNotFound
		}
		in.ID = n.ID
		saved, err = dsc.DeleteNeed(e.ctx, tx, h.ID, n.ID, n.Rev)
	default:
		return false, false, nil
	}
	return true, saved, err
}

// entryIdentity assegna l'identificativo a una voce nuova o controlla quello di una esistente.
func entryIdentity(id *string, rev int) error {
	if *id == "" && rev == 0 {
		*id = db.NewID()
	} else if !engine.IsUUID(*id) || rev < 1 {
		return engine.ErrNotFound
	}
	return nil
}

func saveDecision(tx pgx.Tx, e *discoveryEnv, id string, d *dsc.Decision) (bool, error) {
	d.Question = strings.TrimSpace(d.Question)
	for i, o := range d.Options {
		d.Options[i].Text, d.Options[i].Who = strings.TrimSpace(o.Text), strings.TrimSpace(o.Who)
	}
	if !d.Valid() || d.Rev == 0 && d.Chosen != nil {
		return false, engine.InvalidValue("decision", "Indica che cosa va deciso e almeno due alternative.")
	}
	if err := entryIdentity(&d.ID, d.Rev); err != nil {
		return false, err
	}
	if err := checkTopic(tx, e, id, d.TopicID); err != nil {
		return false, err
	}
	for i := range d.Options {
		var err error
		if d.Options[i].Cites, err = dsc.SharedCites(e.ctx, tx, id, d.Options[i].Cites); err != nil {
			return false, err
		}
	}
	return dsc.SaveDecision(e.ctx, tx, id, *d)
}

func saveNeed(tx pgx.Tx, e *discoveryEnv, id string, n *dsc.Need) (bool, error) {
	n.Text, n.Note = strings.TrimSpace(n.Text), strings.TrimSpace(n.Note)
	if !n.Valid() {
		return false, engine.InvalidValue("need", "Indica che cosa serve, in 500 caratteri al massimo.")
	}
	if err := entryIdentity(&n.ID, n.Rev); err != nil {
		return false, err
	}
	if err := checkTopic(tx, e, id, n.TopicID); err != nil {
		return false, err
	}
	return dsc.SaveNeed(e.ctx, tx, id, *n)
}
