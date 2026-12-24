package metrics

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// doraByApp sono i dati di tutte le applicazioni, divisi per applicazione.
type doraByApp struct {
	all       *doraData
	deploys   map[string][]*DeployRow
	incidents map[string][]*IncidentRow
}

type sharedDora struct{}

// loadAppDora legge i dati di un'applicazione. Chi calcola i fatti di molte applicazioni di fila legge una volta
// i dati di tutte: letti per ognuna, gli incidenti e le applicazioni dell'organizzazione si rileggerebbero ogni volta.
func loadAppDora(ctx context.Context, tx pgx.Tx, from, to time.Time, appID string) (*doraData, error) {
	if !engine.HasSharedReads(ctx) {
		return loadDora(ctx, tx, from, to, appID)
	}
	all, err := engine.SharedRead(ctx, sharedDora{}, func() (*doraByApp, error) {
		d, err := loadDoraRows(ctx, tx, from, to, "")
		if err != nil {
			return nil, err
		}
		return splitDora(d), nil
	})
	if err != nil {
		return nil, err
	}
	return all.only(appID), nil
}

func splitDora(d *doraData) *doraByApp {
	out := &doraByApp{all: d, deploys: map[string][]*DeployRow{}, incidents: map[string][]*IncidentRow{}}
	for _, y := range d.deploys {
		if y.AppID != nil {
			out.deploys[*y.AppID] = append(out.deploys[*y.AppID], y)
		}
	}
	for _, in := range d.incidents {
		for _, app := range in.apps {
			out.incidents[app] = append(out.incidents[app], in)
		}
	}
	return out
}

// only dà i dati di un'applicazione, come li darebbe loadDora. I doppioni si tolgono qui, tra i soli deploy
// dell'applicazione.
func (b *doraByApp) only(appID string) *doraData {
	return &doraData{deploys: dedupeDeploys(b.deploys[appID]), incidents: b.incidents[appID], apps: b.all.apps, appNames: b.all.appNames}
}
