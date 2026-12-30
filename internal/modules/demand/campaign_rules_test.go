package demand

import (
	"testing"
	"time"

	"regia/internal/modules/demand/internal/campaignsql"
)

func TestClosedCollection(t *testing.T) {
	d := func(s string) *time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return &v
	}
	held := func(title string, from, to *time.Time) campaignsql.OpenCollectionsRow {
		return campaignsql.OpenCollectionsRow{Title: title, HoldSubmissions: true, StartsOn: from, EndsOn: to}
	}
	today := *d("2027-02-10")
	past := held("Passata", d("2027-01-01"), d("2027-01-31"))
	next := held("Prossima", d("2027-03-01"), d("2027-03-31"))
	free := campaignsql.OpenCollectionsRow{Title: "Libera"}
	for name, c := range map[string]struct {
		open []campaignsql.OpenCollectionsRow
		want string // vuoto: si invia
	}{
		"nessuna campagna":               {nil, ""},
		"campagna senza la regola":       {[]campaignsql.OpenCollectionsRow{free}, ""},
		"dentro le date":                 {[]campaignsql.OpenCollectionsRow{held("Ora", d("2027-02-01"), d("2027-02-28"))}, ""},
		"primo giorno":                   {[]campaignsql.OpenCollectionsRow{held("Ora", &today, nil)}, ""},
		"ultimo giorno":                  {[]campaignsql.OpenCollectionsRow{held("Ora", nil, &today)}, ""},
		"non ancora cominciata":          {[]campaignsql.OpenCollectionsRow{next}, "Prossima"},
		"finita":                         {[]campaignsql.OpenCollectionsRow{past}, "Passata"},
		"finita, ma ne arriva un'altra":  {[]campaignsql.OpenCollectionsRow{past, next}, "Prossima"},
		"finita, ma un'altra è libera":   {[]campaignsql.OpenCollectionsRow{past, free}, ""},
		"finita, ma un'altra è in corso": {[]campaignsql.OpenCollectionsRow{past, held("Ora", nil, d("2027-02-28"))}, ""},
	} {
		got := ""
		if x := closedCollection(c.open, today); x != nil {
			got = x.Campaign
		}
		if got != c.want {
			t.Errorf("%s: %q, atteso %q", name, got, c.want)
		}
	}
}
