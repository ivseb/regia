package posture

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/modules/devsecops/internal/posturesql"
)

// coverage dice, per ogni applicazione in uso, quali controlli la guardano. Un'applicazione è coperta solo se lo è
// ogni suo componente: il più vecchio decide la data.
func (b *builder) coverage(ctx context.Context) error {
	services, err := b.q.ServiceControls(ctx, b.sc.ids)
	if err != nil {
		return err
	}
	tests, err := b.q.SecurityTests(ctx, b.sc.ids)
	if err != nil {
		return err
	}
	byApp := map[string][]posturesql.ServiceControlsRow{}
	for _, r := range services {
		byApp[r.ApplicationID] = append(byApp[r.ApplicationID], r)
	}
	test := map[string]posturesql.SecurityTestsRow{}
	for _, r := range tests {
		test[r.ApplicationID] = r
	}
	b.out.Coverage = []Coverage{}
	for _, a := range b.sc.apps {
		if !a.inUse {
			continue
		}
		c := Coverage{Application: a, Ask: b.byKey[askKey{AskControl, a.ID}], Controls: b.automatic(a, byApp[a.ID]), Complete: true}
		if t, ok := test[a.ID]; ok {
			c.Controls = append(c.Controls, b.manualTest(t))
		} else {
			c.Controls = append(c.Controls, Control{Kind: "test", Status: ControlExempt, Services: []string{}})
		}
		for _, x := range c.Controls {
			if x.Status == ControlNever || x.Status == ControlStale {
				c.Complete = false
			}
		}
		b.out.Coverage = append(b.out.Coverage, c)
	}
	return nil
}

func (b *builder) automatic(a Application, services []posturesql.ServiceControlsRow) []Control {
	return []Control{
		b.oldest("libraries", false, services, func(r posturesql.ServiceControlsRow) pgtype.Timestamptz { return r.LibrariesAt }),
		b.oldest("code", a.thirdParty, services, func(r posturesql.ServiceControlsRow) pgtype.Timestamptz { return r.CodeAt }),
		b.oldest("secrets", a.thirdParty, services, func(r posturesql.ServiceControlsRow) pgtype.Timestamptz { return r.SecretsAt }),
		// Non tutte le applicazioni hanno file di configurazione da guardare: conta solo per chi lo manda.
		b.oldest("config", true, services, func(r posturesql.ServiceControlsRow) pgtype.Timestamptz { return r.ConfigAt }),
	}
}

// oldest valuta un controllo su tutti i componenti. noSource: il codice è del fornitore, quindi il controllo non si
// può chiedere, ma se arriva conta.
func (b *builder) oldest(kind string, noSource bool, services []posturesql.ServiceControlsRow, at func(posturesql.ServiceControlsRow) pgtype.Timestamptz) Control {
	c := Control{Kind: kind, Status: ControlOK, Services: []string{}}
	limit, never := b.now.AddDate(0, 0, -staleDays), 0
	for _, r := range services {
		t := moment(at(r))
		if t == nil {
			never++
			c.Services = append(c.Services, r.Name)
			continue
		}
		if t.Before(limit) {
			c.Services = append(c.Services, r.Name)
		}
		if c.At == nil || t.Before(*c.At) {
			c.At = t
		}
	}
	switch {
	case never == len(services) && noSource:
		c.Status, c.Services = ControlExempt, []string{}
	case never > 0 || len(services) == 0:
		c.Status = ControlNever
	case c.At.Before(limit):
		c.Status = ControlStale
	}
	return c
}

func (b *builder) manualTest(t posturesql.SecurityTestsRow) Control {
	c := Control{Kind: "test", Status: ControlOK, At: moment(t.LastAt), Booked: t.Booked, Services: []string{}}
	switch {
	case c.At == nil:
		c.Status = ControlNever
	case c.At.AddDate(0, int(t.Months), 0).Before(b.now.Truncate(24 * time.Hour)):
		c.Status = ControlStale
	}
	return c
}
