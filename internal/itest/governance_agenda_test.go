package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance"
	"regia/internal/platform/db"
)

// Agenda prenotabile degli organi (ondata 5, C10): l'organo pubblica finestre, chi porta un'iniziativa ne
// prenota una, il punto compare nella seduta, dopo l'incontro l'organo promette e consegna l'esito.

// agendaEnv: il comitato del banco di prova reso prenotabile.
type agendaEnv struct {
	*comitatiEnv
	windows []string // le finestre pubblicate (id delle sedute)
}

func newAgendaEnv(t *testing.T, prefix string) *agendaEnv {
	a := &agendaEnv{comitatiEnv: newComitatiEnv(t, prefix)}
	a.admin.do("PATCH", "/api/v1/governance/bodies/"+a.bodyID, map[string]any{"name": "Design Authority", "kind": "architecture_board",
		"chair_id": a.chair, "secretary_id": a.seg.member, "quorum": 1, "bookable": true, "slot_minutes": 20, "outcome_days": 7,
		"members": []any{map[string]any{"member_id": a.mem.member}, map[string]any{"member_id": a.seg.member, "voting": false}}}, http.StatusOK)
	return a
}

func (a *agendaEnv) setBookable(on bool) {
	a.admin.do("PATCH", "/api/v1/governance/bodies/"+a.bodyID, map[string]any{"name": "Design Authority", "kind": "architecture_board",
		"chair_id": a.chair, "secretary_id": a.seg.member, "quorum": 1, "bookable": on,
		"members": []any{map[string]any{"member_id": a.mem.member}, map[string]any{"member_id": a.seg.member, "voting": false}}}, http.StatusOK)
}

func (a *agendaEnv) body() map[string]any {
	for _, b := range a.list(a.admin.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"]) {
		if a.obj(b)["id"] == a.bodyID {
			return a.obj(b)
		}
	}
	return nil
}

// request apre una richiesta di demand (chi la apre ne è il segnalatore e la può portare all'organo).
func (a *agendaEnv) request(title string) (id, key string) {
	r := a.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": a.spo.member,
		"estimate_low_cents": 8_000_000, "estimate_high_cents": 10_000_000}, http.StatusCreated)
	return r["id"].(string), r["key"].(string)
}

func (a *agendaEnv) publish() []string {
	res := a.seg.do("POST", "/api/v1/governance/bodies/"+a.bodyID+"/slots", map[string]any{"from": "2027-01-01", "weeks": 3, "weekday": 2,
		"time": "10:00", "duration": 120, "capacity": 2, "location": "Sala Torino"}, http.StatusCreated)
	var ids []string
	for _, s := range a.list(res["created"]) {
		ids = append(ids, a.obj(s)["meeting_id"].(string))
	}
	return ids
}

// uploadAttachment scrive direttamente la riga di un allegato dell'elemento: il banco di prova non ha l'archivio
// dei file; la prenotazione ne usa solo l'identificativo.
func (a *agendaEnv) uploadAttachment(elementID, name, _ string) string {
	var id string
	if err := testDB.Owner.QueryRow(context.Background(), `insert into attachments (tenant_id, element_id, name, mime_type, size_bytes, sha256, storage_key)
		values ($1, $2, $3, 'text/plain', 21, '\x00'::bytea, 'prova/'||gen_random_uuid()) returning id::text`, a.e.tenantID, elementID, name).Scan(&id); err != nil {
		a.e.t.Fatal(err)
	}
	return id
}

func (a *agendaEnv) today() string {
	var d string
	if err := testDB.Owner.QueryRow(context.Background(), `select to_char((now() at time zone 'Europe/Rome')::date + 10, 'YYYY-MM-DD')`).Scan(&d); err != nil {
		a.e.t.Fatal(err)
	}
	return d
}

func (a *agendaEnv) events(event string) int {
	var n int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from notifications where tenant_id = $1 and kind = 'meeting' and payload->>'event' = $2`,
		a.e.tenantID, event).Scan(&n); err != nil {
		a.e.t.Fatal(err)
	}
	return n
}

func (a *agendaEnv) itemKeys(mid string) []string {
	var keys []string
	for _, it := range a.list(a.seg.do("GET", "/api/v1/governance/meetings/"+mid, nil, http.StatusOK)["items"]) {
		keys = append(keys, a.obj(it)["key"].(string))
	}
	return keys
}

func TestAgendaPubblicazioneEPrenotazione(t *testing.T) {
	a := newAgendaEnv(t, "agpren")
	if b := a.body(); b["bookable"] != true || b["slot_minutes"] != float64(20) || b["outcome_days"] != float64(7) {
		t.Fatalf("organo prenotabile: %v", b)
	}
	// Pubblicare: presidente, segretario o governo; il PM no. Le finestre passate e i dati sbagliati danno 422.
	slots := "/api/v1/governance/bodies/" + a.bodyID + "/slots"
	in := map[string]any{"from": "2027-01-01", "weeks": 3, "weekday": 2, "time": "10:00", "duration": 120, "capacity": 2, "location": "Sala Torino"}
	a.dm.do("POST", slots, in, http.StatusForbidden)
	past := map[string]any{"from": "2020-01-01", "weeks": 1, "weekday": 2, "time": "10:00", "duration": 120, "capacity": 2}
	if p := a.seg.do("POST", slots, past, http.StatusUnprocessableEntity); p["code"] != "validation.agenda.window_past" {
		t.Fatalf("finestra passata: %v", p)
	}
	a.seg.do("POST", slots, map[string]any{"from": "2027-01-01", "weeks": 3, "weekday": 2, "time": "25:00", "duration": 120, "capacity": 2}, http.StatusUnprocessableEntity)
	a.seg.do("POST", slots, map[string]any{"from": "2027-01-01", "weeks": 3, "weekday": 9, "time": "10:00", "duration": 120, "capacity": 2}, http.StatusUnprocessableEntity)
	res := a.seg.do("POST", slots, in, http.StatusCreated)
	if len(a.list(res["created"])) != 3 || res["existing"] != float64(0) {
		t.Fatalf("finestre pubblicate: %v", res)
	}
	first := a.obj(a.list(res["created"])[0])
	if !strings.HasPrefix(first["scheduled_at"].(string), "2027-01-05T10:00") || first["capacity"] != float64(2) || first["free"] != float64(2) || first["open"] != true {
		t.Fatalf("prima finestra: %v", first)
	}
	// Idempotente sulle stesse date.
	again := a.seg.do("POST", slots, in, http.StatusCreated)
	if len(a.list(again["created"])) != 0 || again["existing"] != float64(3) {
		t.Fatalf("ripubblicazione: %v", again)
	}
	// Un organo che non è prenotabile non pubblica finestre.
	a.setBookable(false)
	if p := a.seg.do("POST", slots, in, http.StatusUnprocessableEntity); p["code"] != "validation.agenda.not_bookable" {
		t.Fatalf("organo non prenotabile: %v", p)
	}
	a.setBookable(true)

	// L'elenco delle finestre libere, per chi deve prenotare.
	list := a.dm.do("GET", "/api/v1/governance/slots?open=1&from=2027-01-01", nil, http.StatusOK)
	if len(a.list(list["items"])) != 3 || len(a.list(list["bodies"])) != 1 || a.obj(a.list(list["bodies"])[0])["outcome_days"] != float64(7) {
		t.Fatalf("finestre libere: %v", list)
	}
	w1 := a.obj(a.list(list["items"])[0])["meeting_id"].(string)

	// Prenotare: chi non può modificare l'elemento no; il PM sì, con un allegato dell'elemento.
	idA, keyA := a.request("Piattaforma casse")
	_, keyB := a.request("Portale clienti")
	_, keyC := a.request("Archivio contratti")
	book := "/api/v1/governance/meetings/" + w1 + "/bookings"
	a.mem.do("POST", book, map[string]any{"element": keyA}, http.StatusForbidden)
	a.dm.do("POST", book, map[string]any{"element": "NON-ESISTE-1"}, http.StatusUnprocessableEntity)
	a.dm.do("POST", book, map[string]any{"element": keyA, "attachment_ids": []string{"00000000-0000-4000-8000-000000000001"}}, http.StatusUnprocessableEntity)
	att := a.uploadAttachment(idA, "architettura.txt", "schema dei componenti")
	bk := a.dm.do("POST", book, map[string]any{"element": keyA, "note": "Serve il parere sull'architettura", "attachment_ids": []string{att}}, http.StatusCreated)
	if bk["status"] != "booked" || bk["key"] != keyA || bk["note"] != "Serve il parere sull'architettura" || bk["body"] != "Design Authority" || len(a.list(bk["attachments"])) != 1 ||
		a.obj(a.list(bk["attachments"])[0])["name"] != "architettura.txt" || bk["can_cancel"] != true {
		t.Fatalf("prenotazione: %v", bk)
	}
	// Il punto è all'ordine del giorno, con scopo «decisione», non proposto dal sistema.
	m := a.seg.do("GET", "/api/v1/governance/meetings/"+w1, nil, http.StatusOK)
	items := a.list(m["items"])
	if len(items) != 1 || a.obj(items[0])["key"] != keyA || a.obj(items[0])["purpose"] != "decisione" || a.obj(items[0])["proposed"] != false {
		t.Fatalf("ordine del giorno: %v", m["items"])
	}
	// Due volte la stessa: 422; un secondo elemento ci sta; il terzo trova la finestra piena.
	if p := a.dm.do("POST", book, map[string]any{"element": keyA}, http.StatusUnprocessableEntity); p["code"] != "validation.agenda.already_booked" {
		t.Fatalf("doppia prenotazione: %v", p)
	}
	b2 := a.dm.do("POST", book, map[string]any{"element": keyB}, http.StatusCreated)
	if p := a.dm.do("POST", book, map[string]any{"element": keyC}, http.StatusUnprocessableEntity); p["code"] != "validation.agenda.window_full" {
		t.Fatalf("finestra piena: %v", p)
	}
	bl := a.dm.do("GET", book, nil, http.StatusOK)
	if w := a.obj(bl["window"]); w["capacity"] != float64(2) || w["booked"] != float64(2) || w["free"] != float64(0) || len(a.list(bl["items"])) != 2 {
		t.Fatalf("prenotazioni della seduta: %v", bl)
	}
	if n := a.events("booked"); n == 0 {
		t.Fatal("il presidente o il segretario non sono stati avvisati della prenotazione")
	}
	// La finestra piena non è più tra quelle libere; chi ha prenotato la ritrova sul suo elemento.
	if open := a.dm.do("GET", "/api/v1/governance/slots?open=1&from=2027-01-01", nil, http.StatusOK); len(a.list(open["items"])) != 2 {
		t.Fatalf("finestre libere dopo la prenotazione: %v", open)
	}
	if el := a.dm.do("GET", "/api/v1/governance/bookings?element="+keyA, nil, http.StatusOK); len(a.list(el["items"])) != 1 {
		t.Fatalf("prenotazioni dell'elemento: %v", el)
	}
	// Annullare libera il posto e toglie il punto; lo può fare chi ha prenotato, non chi non c'entra.
	cancel := book + "/" + b2["id"].(string) + "/cancel"
	a.mem.do("POST", cancel, map[string]any{}, http.StatusForbidden)
	gone := a.dm.do("POST", cancel, map[string]any{"reason": "Rimandiamo a febbraio"}, http.StatusOK)
	if gone["status"] != "cancelled" {
		t.Fatalf("annullata: %v", gone)
	}
	if keys := a.itemKeys(w1); len(keys) != 1 || keys[0] != keyA {
		t.Fatalf("punti dopo l'annullamento: %v", keys)
	}
	a.dm.do("POST", book, map[string]any{"element": keyC}, http.StatusCreated) // il posto è tornato libero
	// Una finestra passata non si prenota: la prima è nel 2027, ne forziamo una nel passato.
	w3 := a.windowAt(2)
	if _, err := testDB.Owner.Exec(context.Background(), `update meetings set scheduled_at = now() - interval '1 day' where id = $1`, w3); err != nil {
		t.Fatal(err)
	}
	if p := a.dm.do("POST", "/api/v1/governance/meetings/"+w3+"/bookings", map[string]any{"element": keyB}, http.StatusUnprocessableEntity); p["code"] != "validation.agenda.window_past" {
		t.Fatalf("finestra passata: %v", p)
	}
}

// windowAt: l'id della n-esima finestra (0 = la prima) dell'organo.
func (a *agendaEnv) windowAt(n int) string {
	var id string
	if err := testDB.Owner.QueryRow(context.Background(), `select id::text from meetings where tenant_id = $1 and body_id = $2 and capacity is not null
		order by scheduled_at offset $3 limit 1`, a.e.tenantID, a.bodyID, n).Scan(&id); err != nil {
		a.e.t.Fatal(err)
	}
	return id
}

// L'elemento già iscritto all'ordine del giorno (dal segretario o da Regia) non ha un secondo punto; togliere
// un punto prenotato o annullare la finestra annulla la prenotazione e lo dice a chi l'aveva fatta.
func TestAgendaPuntoGiaIscrittoEAnnullamenti(t *testing.T) {
	a := newAgendaEnv(t, "agiscr")
	ws := a.publish()
	_, keyA := a.request("Piattaforma casse")
	_, keyB := a.request("Portale clienti")
	w0 := "/api/v1/governance/meetings/" + ws[0]
	// Il segretario ha già iscritto A: la prenotazione si aggancia, senza un secondo punto.
	a.seg.do("POST", w0+"/items", map[string]any{"element": keyA}, http.StatusOK)
	a.dm.do("POST", w0+"/bookings", map[string]any{"element": keyA, "note": "A"}, http.StatusCreated)
	if keys := a.itemKeys(ws[0]); len(keys) != 1 {
		t.Fatalf("doppione all'ordine del giorno: %v", keys)
	}
	// Togliere il punto prenotato dalla seduta annulla la prenotazione e avvisa chi l'aveva fatta.
	before := a.events("booking_removed")
	a.seg.do("DELETE", w0+"/items/"+keyA, nil, http.StatusOK)
	el := a.dm.do("GET", "/api/v1/governance/bookings?element="+keyA, nil, http.StatusOK)
	if b := a.obj(a.list(el["items"])[0]); b["status"] != "cancelled" {
		t.Fatalf("prenotazione dopo la rimozione del punto: %v", b)
	}
	if a.events("booking_removed") != before+1 {
		t.Fatal("chi aveva prenotato non è stato avvisato")
	}
	// Si può prenotare di nuovo la stessa finestra (la riga si riattiva).
	a.dm.do("POST", w0+"/bookings", map[string]any{"element": keyA}, http.StatusCreated)
	// Annullare la finestra: le prenotazioni cadono e chi le aveva fatte lo sa.
	a.dm.do("POST", w0+"/bookings", map[string]any{"element": keyB}, http.StatusCreated)
	a.dm.do("POST", w0+"/slot/cancel", map[string]any{"reason": "x"}, http.StatusForbidden)
	a.seg.do("POST", w0+"/slot/cancel", map[string]any{"reason": "  "}, http.StatusUnprocessableEntity)
	a.seg.do("POST", w0+"/slot/cancel", map[string]any{"reason": "Il presidente è assente"}, http.StatusOK)
	for _, k := range []string{keyA, keyB} {
		l := a.dm.do("GET", "/api/v1/governance/bookings?element="+k, nil, http.StatusOK)
		if b := a.obj(a.list(l["items"])[0]); b["status"] != "cancelled" {
			t.Fatalf("%s dopo l'annullamento della finestra: %v", k, b)
		}
	}
	if a.events("window_cancelled") != 2 {
		t.Fatalf("avvisi di finestra annullata: %d", a.events("window_cancelled"))
	}
	// La finestra annullata non si prenota e non compare tra le libere.
	a.dm.do("POST", w0+"/bookings", map[string]any{"element": keyA}, http.StatusUnprocessableEntity)
	if open := a.dm.do("GET", "/api/v1/governance/slots?open=1&from=2027-01-01", nil, http.StatusOK); len(a.list(open["items"])) != 2 {
		t.Fatalf("finestre libere: %v", open)
	}
}

// Dopo l'incontro l'organo promette entro quando darà l'esito: la data è un fatto dell'elemento, una voce di
// «Da fare» del presidente e del segretario; il sollecito parte il giorno prima e il giorno dopo, una volta;
// un esito consegnato in ritardo resta segnato come tale.
func TestAgendaDataPromessaEConsegna(t *testing.T) {
	a := newAgendaEnv(t, "agprom")
	ctx := context.Background()
	ws := a.publish()
	id, key := a.request("Piattaforma casse")
	w0 := "/api/v1/governance/meetings/" + ws[0]
	bk := a.dm.do("POST", w0+"/bookings", map[string]any{"element": key, "note": "Parere sull'architettura"}, http.StatusCreated)
	bid := bk["id"].(string)
	pro := w0 + "/bookings/" + bid + "/promise"
	// Prima della seduta non c'è niente da promettere.
	a.seg.do("POST", pro, map[string]any{"promised_at": a.today()}, http.StatusUnprocessableEntity)
	a.seg.do("POST", w0+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	a.seg.do("POST", w0+"/status", map[string]any{"status": "held"}, http.StatusOK)

	// La proposta: sette giorni lavorativi dalla seduta (l'organo ne ha scelti sette).
	got := a.seg.do("GET", w0+"/bookings", nil, http.StatusOK)
	b := a.obj(a.list(got["items"])[0])
	if b["status"] != "held" || b["can_promise"] != true || b["promised_at"] != nil || b["proposed_promise"] == nil {
		t.Fatalf("prenotazione a seduta svolta: %v", b)
	}
	// Nelle voci di «Da fare» del segretario: la data da promettere.
	if td := a.seg.do("GET", "/api/v1/todo", nil, http.StatusOK); len(a.list(td["agenda"])) != 1 || a.obj(a.list(td["agenda"])[0])["kind"] != "promise" ||
		a.obj(td["counts"])["agenda"] != float64(1) {
		t.Fatalf("Da fare prima della promessa: %v", td["agenda"])
	}
	if td := a.dm.do("GET", "/api/v1/todo", nil, http.StatusOK); len(a.list(td["agenda"])) != 0 {
		t.Fatalf("Da fare di chi non presiede: %v", td["agenda"])
	}
	// Promettere: non chi ha prenotato, non una data prima della seduta, non una data scritta male.
	due := a.today()
	a.dm.do("POST", pro, map[string]any{"promised_at": due}, http.StatusForbidden)
	a.seg.do("POST", pro, map[string]any{"promised_at": "2020-01-01"}, http.StatusUnprocessableEntity)
	a.seg.do("POST", pro, map[string]any{"promised_at": "20/1"}, http.StatusUnprocessableEntity)
	p := a.seg.do("POST", pro, map[string]any{"promised_at": due, "note": "Linee guida sui componenti"}, http.StatusOK)
	if p["promised_at"] != due || p["promised_by"] != "segretario" || p["promise_note"] != "Linee guida sui componenti" {
		t.Fatalf("promessa: %v", p)
	}
	if a.events("promised") == 0 {
		t.Fatal("chi ha prenotato non è stato avvisato della data promessa")
	}
	// Il fatto sull'elemento e la voce di «Da fare» da consegnare.
	a.assertFacts(t, id, due, false)
	if td := a.seg.do("GET", "/api/v1/todo", nil, http.StatusOK); len(a.list(td["agenda"])) != 1 || a.obj(a.list(td["agenda"])[0])["kind"] != "deliver" || a.obj(a.list(td["agenda"])[0])["due"] != due {
		t.Fatalf("Da fare dopo la promessa: %v", td["agenda"])
	}

	// Il sollecito: il giorno prima (la data promessa è domani) una volta sola, il giorno dopo una volta sola.
	gov := governance.New(nil, nil)
	exec := func(q string) {
		if _, err := testDB.Owner.Exec(ctx, q, bid); err != nil {
			t.Fatal(err)
		}
	}
	exec(`update meeting_bookings set promised_at = (now() at time zone 'Europe/Rome')::date + 1, remind_before_at = null, remind_after_at = null where id = $1`)
	if n, err := gov.CheckBookingReminders(ctx, testDB); err != nil || n != 1 {
		t.Fatalf("sollecito del giorno prima: %d %v", n, err)
	}
	if n, err := gov.CheckBookingReminders(ctx, testDB); err != nil || n != 0 {
		t.Fatalf("il sollecito si ripete: %d %v", n, err)
	}
	exec(`update meeting_bookings set promised_at = (now() at time zone 'Europe/Rome')::date - 1 where id = $1`)
	if n, err := gov.CheckBookingReminders(ctx, testDB); err != nil || n != 1 {
		t.Fatalf("sollecito del giorno dopo: %d %v", n, err)
	}
	if n, err := gov.CheckBookingReminders(ctx, testDB); err != nil || n != 0 {
		t.Fatalf("il sollecito del giorno dopo si ripete: %d %v", n, err)
	}
	if a.events("remind_before") == 0 || a.events("remind_after") == 0 {
		t.Fatalf("avvisi: prima %d dopo %d", a.events("remind_before"), a.events("remind_after"))
	}
	a.assertFacts(t, id, "", true)
	if td := a.seg.do("GET", "/api/v1/todo", nil, http.StatusOK); a.obj(a.list(td["agenda"])[0])["late"] != true {
		t.Fatalf("la voce in ritardo non è segnata: %v", td["agenda"])
	}

	// Consegnare: non chi ha prenotato; chi presiede sì, e se la data era passata l'esito è in ritardo.
	del := w0 + "/bookings/" + bid + "/deliver"
	a.dm.do("POST", del, map[string]any{"note": "x"}, http.StatusForbidden)
	d := a.seg.do("POST", del, map[string]any{"note": "Usate il bus eventi per i flussi asincroni"}, http.StatusOK)
	if d["delivered_at"] == nil || d["delivered_late"] != true || d["outcome_note"] != "Usate il bus eventi per i flussi asincroni" || d["can_deliver"] != false {
		t.Fatalf("consegna: %v", d)
	}
	a.seg.do("POST", del, map[string]any{"note": "x"}, http.StatusUnprocessableEntity) // già consegnato
	if a.events("delivered_late") == 0 {
		t.Fatal("chi ha prenotato non sa che l'esito è arrivato in ritardo")
	}
	a.assertFacts(t, id, "", false)
	if td := a.seg.do("GET", "/api/v1/todo", nil, http.StatusOK); len(a.list(td["agenda"])) != 0 {
		t.Fatalf("Da fare dopo la consegna: %v", td["agenda"])
	}
	// Il registro lo ricorda.
	for _, act := range []string{"governance.slot.publish", "governance.booking.create", "governance.booking.promise", "governance.booking.deliver"} {
		var n int
		if err := testDB.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = $2`, a.e.tenantID, act).Scan(&n); err != nil || n == 0 {
			t.Fatalf("manca l'audit %s: %d %v", act, n, err)
		}
	}
}

// assertFacts legge i fatti dell'elemento come le regole: la data promessa (vuota = nessuna) e il ritardo.
func (a *agendaEnv) assertFacts(t *testing.T, elementID, due string, late bool) {
	t.Helper()
	eng := engine.New()
	governance.New(eng, nil)
	var facts engine.Facts
	err := testDB.InTenant(context.Background(), a.e.tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		el, err := eng.Get(context.Background(), tx, engine.Actor{Permissions: []string{"*"}}, elementID)
		if err != nil {
			return err
		}
		facts, err = eng.ElementFacts(context.Background(), tx, el)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	gotLate, _ := facts[governance.FactOutcomeLate]
	if len(gotLate) != 1 || gotLate[0] != late {
		t.Fatalf("fatto %s: %v (atteso %v)", governance.FactOutcomeLate, gotLate, late)
	}
	gotDue := facts[governance.FactOutcomeDue]
	if due != "" && (len(gotDue) != 1 || gotDue[0] != due) {
		t.Fatalf("fatto %s: %v (atteso %s)", governance.FactOutcomeDue, gotDue, due)
	}
	if due == "" && !late && len(gotDue) != 0 {
		t.Fatalf("fatto %s dopo la consegna: %v", governance.FactOutcomeDue, gotDue)
	}
}
