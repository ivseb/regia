package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Componenti condivisi: quando
// due progetti pianificano lavoro sulla stessa applicazione nello stesso periodo, il piano lo
// mostra sul work package («anche il progetto X modifica IDP fino al 30/04») e il team owner
// dell'applicazione riceve un avviso, una volta per coppia di work package finché il conflitto dura.
//
// Contano i work package aperti (né chiusi né annullati) con date, di progetti aperti.

// Conflict è un altro work package che tocca la stessa applicazione nello stesso periodo.
type Conflict struct {
	ItemID        string  `json:"item_id"` // il work package di questo progetto
	ApplicationID string  `json:"application_id"`
	Application   string  `json:"application"`
	Project       *Ref    `json:"project"`      // nil se l'attore non legge l'altro progetto
	WorkPackage   *Ref    `json:"work_package"` // nil se l'attore non legge l'altro work package
	Start         *string `json:"start"`        // periodo dell'altro work package
	End           *string `json:"end"`
	// Restricted: l'altro progetto non è leggibile («un altro progetto»).
	Restricted bool    `json:"restricted,omitempty"`
	OtherID    string  `json:"-"`
	OwnerTeam  *string `json:"-"`
}

// limitConflicts toglie dai conflitti ciò che l'attore non legge: l'altro progetto diventa «un
// altro progetto», l'altro work package perde il titolo. L'applicazione resta: il conflitto è suo.
func limitConflicts(ctx context.Context, tx pgx.Tx, r *Reader, cs []Conflict) error {
	for i := range cs {
		c := &cs[i]
		if c.Project != nil {
			ok, err := r.Can(ctx, tx, c.Project.ID)
			if err != nil {
				return err
			}
			if !ok {
				c.Project, c.WorkPackage, c.Restricted = nil, nil, true
				continue
			}
		}
		if c.WorkPackage != nil {
			ok, err := r.Can(ctx, tx, c.WorkPackage.ID)
			if err != nil {
				return err
			}
			if !ok {
				c.WorkPackage = nil
			}
		}
	}
	return nil
}
