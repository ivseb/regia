//go:build devtools

package itest

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const calendarPath = "/api/v1/governance/calendar"

// moments sono le sedute non annullate dell'organo, come data e ora italiane.
func (a *agendaEnv) moments(u *user) []string {
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		a.e.t.Fatal(err)
	}
	var out []string
	for _, m := range a.list(u.do("GET", "/api/v1/governance/meetings?from=2027-01-01&body="+a.bodyID, nil, http.StatusOK)["items"]) {
		if m := a.obj(m); m["status"] != "cancelled" {
			at, err := time.Parse(time.RFC3339, m["scheduled_at"].(string))
			if err != nil {
				a.e.t.Fatal(err)
			}
			out = append(out, at.In(rome).Format("2006-01-02T15:04"))
		}
	}
	return out
}

func (a *agendaEnv) schedule(u *user, start string, more map[string]any) []string {
	in := map[string]any{"body_id": a.bodyID, "start": start, "duration": 60}
	for k, v := range more {
		in[k] = v
	}
	var ids []string
	for _, id := range a.list(u.do("POST", calendarPath, in, http.StatusOK)["meetings"]) {
		ids = append(ids, id.(string))
	}
	return ids
}

// Un membro che non è né presidente né segretario crea, sposta e annulla le sedute del suo organo; ordine del giorno,
// convocazione e verbale restano a presidente e segretario. L'organo può tenere il calendario ai soli due.
func TestBodyCalendarManagedByMembers(t *testing.T) {
	a := newAgendaEnv(t, "calmembri")
	id := a.schedule(a.mem, "2027-01-12T10:00:00+01:00", map[string]any{"location": "Sala Verdi"})[0]
	at := calendarPath + "/" + id
	m := a.mem.do("GET", "/api/v1/governance/meetings/"+id, nil, http.StatusOK)
	if m["can_schedule"] != true || m["can_manage"] != false || m["duration_minutes"] != float64(60) || m["location"] != "Sala Verdi" {
		t.Fatalf("la seduta vista dal membro: %v", m)
	}
	a.mem.do("POST", at+"/change", map[string]any{"scope": "one", "start": "2027-01-13T15:30:00+01:00", "duration": 90}, http.StatusOK)
	a.mem.do("PATCH", "/api/v1/governance/meetings/"+id, map[string]any{"scheduled_at": "2027-01-14T15:30:00+01:00"}, http.StatusOK)
	if got := strings.Join(a.moments(a.mem), " "); got != "2027-01-14T15:30" {
		t.Fatalf("dopo lo spostamento: %s", got)
	}
	// Ciò che non è calendario resta fuori.
	a.mem.do("POST", "/api/v1/governance/meetings/"+id+"/status", map[string]any{"status": "convened"}, http.StatusForbidden)
	a.mem.do("PUT", "/api/v1/governance/meetings/"+id+"/minutes", map[string]any{"text": "x"}, http.StatusForbidden)
	_, key := a.request("Punto da non mettere")
	a.mem.do("POST", "/api/v1/governance/meetings/"+id+"/items", map[string]any{"element": key}, http.StatusForbidden)
	// Chi non siede nell'organo non tocca niente.
	a.dm.do("POST", calendarPath, map[string]any{"body_id": a.bodyID, "start": "2027-02-01T10:00:00+01:00", "duration": 60}, http.StatusForbidden)
	a.dm.do("POST", at+"/change", map[string]any{"scope": "one", "duration": 30}, http.StatusForbidden)
	a.dm.do("POST", at+"/cancel", map[string]any{"scope": "one", "reason": "x"}, http.StatusForbidden)
	// Riservato a presidente e segretario: il membro torna a guardare e basta, il segretario no.
	a.admin.do("PATCH", "/api/v1/governance/bodies/"+a.bodyID, map[string]any{"calendar_by": "officers"}, http.StatusOK)
	a.mem.do("POST", at+"/change", map[string]any{"scope": "one", "duration": 30}, http.StatusForbidden)
	a.mem.do("POST", "/api/v1/governance/meetings/"+id+"/status", map[string]any{"status": "cancelled", "reason": "x"}, http.StatusForbidden)
	a.seg.do("POST", at+"/change", map[string]any{"scope": "one", "duration": 30}, http.StatusOK)
	a.admin.do("PATCH", "/api/v1/governance/bodies/"+a.bodyID, map[string]any{"calendar_by": "everyone"}, http.StatusUnprocessableEntity)
	a.admin.do("PATCH", "/api/v1/governance/bodies/"+a.bodyID, map[string]any{"calendar_by": "members"}, http.StatusOK)
	a.mem.do("POST", at+"/cancel", map[string]any{"scope": "one", "reason": "Non serve più"}, http.StatusOK)
	if got := a.moments(a.mem); len(got) != 0 {
		t.Fatalf("la seduta è ancora in calendario: %v", got)
	}
}

// Chi siede nell'organo tramite un gruppo ne gestisce il calendario come gli altri membri.
func TestBodyCalendarManagedThroughGroup(t *testing.T) {
	a := newAgendaEnv(t, "calgruppo")
	var group string
	if err := testDB.Owner.QueryRow(context.Background(), `select id from groups where tenant_id=$1 and name='Demand management'`, a.e.tenantID).Scan(&group); err != nil {
		t.Fatal(err)
	}
	a.admin.do("PATCH", "/api/v1/governance/bodies/"+a.bodyID, map[string]any{"groups": []any{map[string]any{"group_id": group}}}, http.StatusOK)
	if ids := a.schedule(a.dm, "2027-01-12T10:00:00+01:00", nil); len(ids) != 1 {
		t.Fatalf("sedute create: %v", ids)
	}
}

// Una serie resta alla stessa ora dopo il cambio dell'ora legale, si sposta tutta insieme e avvisa una volta sola.
func TestBodyCalendarSeries(t *testing.T) {
	a := newAgendaEnv(t, "calserie")
	in := map[string]any{"body_id": a.bodyID, "start": "2027-03-16T10:00:00+01:00", "duration": 60, "preview": true,
		"repeat": map[string]any{"every": "week", "until": "2027-04-06"}}
	var pv map[string]any
	silent(t, a.mem, "anteprima della serie", func() { pv = a.mem.do("POST", calendarPath, in, http.StatusOK) })
	if len(a.list(pv["dates"])) != 4 || len(a.moments(a.mem)) != 0 {
		t.Fatalf("anteprima: %v", pv)
	}
	ids := a.schedule(a.mem, "2027-03-16T10:00:00+01:00", map[string]any{"repeat": map[string]any{"every": "week", "until": "2027-04-06"}})
	// Gli altri membri lo sanno, una volta per tutta la serie e quanti ne annunciava l'anteprima.
	if n := a.events("series_scheduled"); n < 1 || n != int(pv["notified"].(float64)) {
		t.Fatalf("avvisi della serie nuova: %d, annunciati %v", n, pv["notified"])
	}
	if got := strings.Join(a.moments(a.mem), " "); got != "2027-03-16T10:00 2027-03-23T10:00 2027-03-30T10:00 2027-04-06T10:00" {
		t.Fatalf("serie: %s", got)
	}
	// Una sola: le altre restano dove sono.
	a.mem.do("POST", calendarPath+"/"+ids[1]+"/change", map[string]any{"scope": "one", "start": "2027-03-24T10:00:00+01:00"}, http.StatusOK)
	// Tutta la serie avanti di una settimana e alle 11: ogni seduta prende il posto liberato dalla successiva.
	before := a.events("series_moved")
	res := a.mem.do("POST", calendarPath+"/"+ids[0]+"/change", map[string]any{"scope": "series", "start": "2027-03-23T11:00:00+01:00"}, http.StatusOK)
	if len(a.list(res["moves"])) != 4 {
		t.Fatalf("spostate: %v", res)
	}
	if got := strings.Join(a.moments(a.mem), " "); got != "2027-03-23T11:00 2027-03-31T11:00 2027-04-06T11:00 2027-04-13T11:00" {
		t.Fatalf("serie spostata: %s", got)
	}
	if n := a.events("series_moved") - before; n != int(res["notified"].(float64)) || n < 1 {
		t.Fatalf("avvisi %d, annunciati %v: ne serve uno a persona per tutta la serie", n, res["notified"])
	}
	if a.events("moved") != int(res["notified"].(float64)) { // quelli della seduta spostata da sola
		t.Fatalf("avvisi per seduta: %d", a.events("moved"))
	}
	// Annullare la serie: cadono tutte quelle ancora da tenere.
	out := a.mem.do("POST", calendarPath+"/"+ids[2]+"/cancel", map[string]any{"scope": "series", "reason": "Il comitato si scioglie"}, http.StatusOK)
	if out["meetings"] != float64(4) || len(a.moments(a.mem)) != 0 {
		t.Fatalf("serie annullata: %v, restano %v", out, a.moments(a.mem))
	}
}

// Feste, date occupate e posti prenotabili si controllano prima di scrivere.
func TestBodyCalendarChecks(t *testing.T) {
	a := newAgendaEnv(t, "calcontrolli")
	id := a.schedule(a.mem, "2027-01-05T10:00:00+01:00", map[string]any{"capacity": 2})[0]
	// Registrare una seduta già tenuta non avvisa nessuno.
	told := a.events("scheduled")
	a.schedule(a.mem, "2020-01-07T10:00:00+01:00", nil)
	if n := a.events("scheduled"); n != told || told == 0 {
		t.Fatalf("avvisi: %d prima, %d dopo la seduta passata", told, n)
	}
	create := func(more map[string]any, want string) {
		t.Helper()
		in := map[string]any{"body_id": a.bodyID, "start": "2027-02-02T10:00:00+01:00", "duration": 60}
		for k, v := range more {
			in[k] = v
		}
		if p := a.mem.do("POST", calendarPath, in, http.StatusUnprocessableEntity); p["code"] != want {
			t.Errorf("%v: %v, atteso %s", more, p["code"], want)
		}
	}
	create(map[string]any{"start": "2027-01-05T10:00:00+01:00"}, "validation.calendar.nothing_to_create")
	create(map[string]any{"start": "2020-01-05T10:00:00+01:00", "capacity": 1}, "validation.calendar.past")
	create(map[string]any{"repeat": map[string]any{"every": "week", "until": "2030-01-01"}}, "validation.calendar.series_too_long")
	create(map[string]any{"repeat": map[string]any{"every": "week", "until": "2027-01-01"}}, "validation.calendar.until_before_start")
	// Il 6 gennaio è festa: si vede in anteprima e si può saltare.
	in := map[string]any{"body_id": a.bodyID, "start": "2027-01-06T15:00:00+01:00", "duration": 60, "skip_holidays": true,
		"repeat": map[string]any{"every": "week", "until": "2027-01-20"}}
	res := a.mem.do("POST", calendarPath, in, http.StatusOK)
	if d := a.obj(a.list(res["dates"])[0]); d["is_holiday"] != true || res["skipped"] != float64(1) || len(a.list(res["meetings"])) != 2 {
		t.Fatalf("festa saltata: %v", res)
	}
	// I posti non scendono sotto le prenotazioni; una seduta occupata non si sovrappone.
	_, key := a.request("Da prenotare")
	a.dm.do("POST", "/api/v1/governance/meetings/"+id+"/bookings", map[string]any{"element": key}, http.StatusCreated)
	at := calendarPath + "/" + id + "/change"
	if p := a.mem.do("POST", at, map[string]any{"scope": "one", "capacity": 0}, http.StatusUnprocessableEntity); p["code"] != "validation.calendar.seats_booked" {
		t.Fatalf("posti sotto le prenotazioni: %v", p)
	}
	if p := a.mem.do("POST", at, map[string]any{"scope": "one", "start": "2027-01-13T15:00:00+01:00"}, http.StatusUnprocessableEntity); p["code"] != "validation.calendar.taken" {
		t.Fatalf("data occupata: %v", p)
	}
	a.mem.do("POST", at, map[string]any{"scope": "one", "start": "2027-01-07T10:00:00+01:00", "capacity": 3}, http.StatusOK)
	if a.events("window_moved") != 1 {
		t.Fatalf("chi ha prenotato non sa dello spostamento: %d", a.events("window_moved"))
	}
}

// Chi entra nell'organo dopo che la seduta è nata riceve l'avviso quando la seduta si sposta.
func TestBodyCalendarTellsNewMembers(t *testing.T) {
	a := newAgendaEnv(t, "calnuovi")
	id := a.schedule(a.seg, "2027-01-12T10:00:00+01:00", nil)[0]
	a.admin.do("PATCH", "/api/v1/governance/bodies/"+a.bodyID, map[string]any{"members": []any{map[string]any{"member_id": a.spo.member}}}, http.StatusOK)
	a.seg.do("POST", calendarPath+"/"+id+"/change", map[string]any{"scope": "one", "start": "2027-01-13T10:00:00+01:00"}, http.StatusOK)
	var told int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from notifications where tenant_id=$1 and member_id=$2 and payload->>'event'='moved'`,
		a.e.tenantID, a.spo.member).Scan(&told); err != nil {
		t.Fatal(err)
	}
	if told != 1 {
		t.Fatalf("avvisi al membro nuovo: %d", told)
	}
}

// L'indirizzo personale mostra solo le sedute dei propri organi, non serve una sessione e si può spegnere.
func TestCalendarFeed(t *testing.T) {
	a := newAgendaEnv(t, "calfeed")
	id := a.schedule(a.mem, "2027-01-12T10:00:00+01:00", map[string]any{"title": "Riservata, prima"})[0]
	const feed = "/api/v1/governance/calendar-feed"
	if st := a.mem.do("GET", feed, nil, http.StatusOK); st["active"] != false {
		t.Fatalf("indirizzo mai chiesto: %v", st)
	}
	read := func(url string) (int, string) {
		t.Helper()
		res, err := http.Get(a.e.srv.URL + url[strings.Index(url, "/api/"):])
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	url := a.mem.do("POST", feed, nil, http.StatusCreated)["url"].(string)
	code, body := read(url)
	if code != 200 || !strings.Contains(body, "UID:"+id+"@regia") || !strings.Contains(body, "DTSTART:20270112T090000Z") {
		t.Fatalf("calendario: %d\n%s", code, body)
	}
	if st := a.mem.do("GET", feed, nil, http.StatusOK); st["active"] != true || st["last_used_at"] == nil {
		t.Fatalf("lettura non segnata: %v", st)
	}
	// Chi non siede nell'organo non vede la seduta.
	if code, other := read(a.dm.do("POST", feed, nil, http.StatusCreated)["url"].(string)); code != 200 || strings.Contains(other, "BEGIN:VEVENT") {
		t.Fatalf("calendario di chi non è nell'organo: %d\n%s", code, other)
	}
	// Nel database resta solo l'impronta.
	token := url[strings.LastIndex(url, "/")+1 : len(url)-len(".ics")]
	var plain int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from calendar_feeds f where strpos(f::text, $1) > 0`, token).Scan(&plain); err != nil || plain != 0 {
		t.Fatalf("indirizzo in chiaro: %d %v", plain, err)
	}
	// Un indirizzo nuovo spegne quello di prima; una persona sospesa non dà più niente.
	next := a.mem.do("POST", feed, nil, http.StatusCreated)["url"].(string)
	if code, _ := read(url); code != 404 {
		t.Fatalf("indirizzo sostituito: %d", code)
	}
	if _, err := testDB.Owner.Exec(context.Background(), `update members set status='suspended', suspended_source='admin' where id=$1`, a.mem.member); err != nil {
		t.Fatal(err)
	}
	if code, _ := read(next); code != 404 {
		t.Fatalf("persona sospesa: %d", code)
	}
	a.dm.do("DELETE", feed, nil, http.StatusOK)
	if st := a.dm.do("GET", feed, nil, http.StatusOK); st["active"] != false {
		t.Fatalf("indirizzo spento: %v", st)
	}
	// Una seduta sola si scarica.
	if ics := a.seg.raw("/api/v1/governance/meetings/"+id+"/calendar.ics", 200); !strings.Contains(ics, "BEGIN:VEVENT") {
		t.Fatalf("seduta scaricata: %s", ics)
	}
}
