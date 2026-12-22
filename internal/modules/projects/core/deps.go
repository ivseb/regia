package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Dipendenze tra progetti: un progetto,
// o una sua voce, ha bisogno di una milestone di un altro progetto entro una data, dentro un
// programma o fuori. La data che serve è quella impostata (need_by) oppure, senza, l'inizio della
// voce che dipende. Se la milestone è prevista oltre quella data, o la data è passata e la
// milestone non è raggiunta, la dipendenza è in ritardo: il progetto che dipende diventa giallo
// («external_late») e i suoi PM ricevono un avviso, una volta per slittamento (alerted_end).
//
// La dipendenza si vede da tutte e due le parti: nel piano del progetto che dipende (External) e
// in quello del progetto della milestone (Dependents). Le parti che l'attore non legge restano
// senza titolo, come nei conflitti.

// CrossDep è una dipendenza tra progetti.
type CrossDep struct {
	ID string `json:"id"`
	// Il progetto che dipende e la sua voce (nil = il progetto intero); nil se non leggibili.
	Project *Ref    `json:"project"`
	ItemID  *string `json:"item_id"`
	Item    *Ref    `json:"item"`
	// La milestone di cui ha bisogno e il suo progetto; nil se non leggibili.
	MilestoneID    string  `json:"milestone_id"`
	Milestone      *Ref    `json:"milestone"`
	MilestoneOf    *Ref    `json:"milestone_project"`
	MilestoneDate  *string `json:"milestone_date"`
	MilestoneBase  *string `json:"milestone_baseline"`
	MilestoneState string  `json:"milestone_state_category"`
	// NeedBy è la data che serve (impostata o, senza, l'inizio della voce); NeedBySet quella impostata.
	NeedBy    *string `json:"need_by"`
	NeedBySet *string `json:"need_by_set"`
	Note      string  `json:"note"`
	// LateDays: di quanti giorni lavorativi la milestone va oltre la data che serve (0 = in tempo).
	LateDays int `json:"late_days"`
	// Restricted: una delle due parti non è leggibile («un altro progetto»).
	Restricted bool    `json:"restricted,omitempty"`
	ProjectID  string  `json:"-"`
	ProviderID string  `json:"-"`
	Alerted    *string `json:"-"`
}

// limitDeps applica i limiti di visibilità del singolo elemento alle dipendenze.
func limitDeps(ctx context.Context, tx pgx.Tx, r *Reader, ds []CrossDep) error {
	for i := range ds {
		d := &ds[i]
		for _, side := range []struct {
			proj, item **Ref
		}{{&d.Project, &d.Item}, {&d.MilestoneOf, &d.Milestone}} {
			if *side.proj != nil {
				ok, err := r.Can(ctx, tx, (*side.proj).ID)
				if err != nil {
					return err
				}
				if !ok {
					*side.proj, *side.item, d.Restricted = nil, nil, true
					continue
				}
			}
			if *side.item != nil {
				ok, err := r.Can(ctx, tx, (*side.item).ID)
				if err != nil {
					return err
				}
				if !ok {
					*side.item = nil
				}
			}
		}
	}
	return nil
}
