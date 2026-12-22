//go:build devtools

package itest

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/db"
	"regia/internal/platform/embeddedpg"
	"regia/migrations"
)

func TestDiscoveryDocument(t *testing.T) {
	e := newNotebookEnv(t, "document")
	topic := e.entry(e.owner, "topic", "topic", map[string]any{"title": "Chi scrive la richiesta"}, 200)["id"].(string)
	state := func() string { return e.list(e.reader, "topics")[0].(map[string]any)["state"].(string) }
	source := func(title string, private bool) string {
		return e.send(e.owner, 1, "source", map[string]any{"kind": "note", "title": title, "text": title, "private": private, "consent": !private,
			"notebook": map[string]any{"material": map[string]any{"area": "Sinistri"}}}, 200)["id"].(string)
	}
	shared, private := source("Il modulo ha ventisei voci", false), source("Un dubbio mio", true)

	// Il testo cita solo fonti che il gruppo può leggere, e la versione precedente resta.
	known := map[string]any{"id": topic, "rev": 1, "title": "Chi scrive la richiesta", "known": "Chi propone si blocca sul modulo", "cites": []string{shared + ":1", private + ":1", shared + ":1"}}
	e.entry(e.owner, "topic", "topic", known, 200)
	if v := e.list(e.reader, "topics")[0].(map[string]any); len(v["cites"].([]any)) != 1 || v["cites"].([]any)[0] != shared+":1" {
		t.Fatalf("fonti citate: %v", v["cites"])
	}
	known["rev"], known["known"], known["cites"] = 2, "Chi propone conosce il problema", []string{"non-un-riferimento"}
	e.entry(e.editor, "topic", "topic", known, 422)
	delete(known, "cites")
	e.entry(e.editor, "topic", "topic", known, 200)
	old := e.reader.do("GET", e.url+"/history/"+topic, nil, 200)["topics"].([]any)
	if len(old) != 2 || old[0].(map[string]any)["known"] != "Chi propone si blocca sul modulo" || old[0].(map[string]any)["name"] != "anna" {
		t.Fatalf("versioni del testo: %v", old)
	}
	e.stranger.do("GET", e.url+"/history/"+topic, nil, 404)
	if m := e.list(e.reader, "materials")[0].(map[string]any); m["area"] != "Sinistri" {
		t.Fatalf("area della fonte: %v", m)
	}

	options := []map[string]any{{"text": "Chi la propone, con un aiuto", "who": "Sinistri", "cites": []string{shared + ":1"}}, {"text": "Il Portafoglio", "who": "Portafoglio IT"}}
	decision := func(v map[string]any, u *user, status int) string {
		t.Helper()
		base := map[string]any{"topic_id": topic, "question": "Chi completa la richiesta?", "options": options}
		for k, x := range v {
			base[k] = x
		}
		id, _ := e.entry(u, "decision", "decision", base, status)["id"].(string)
		return id
	}
	decision(map[string]any{"options": options[:1]}, e.owner, 422)
	decision(map[string]any{"chosen": 0}, e.owner, 422)
	decision(nil, e.reader, 403)
	choice := decision(nil, e.owner, 200)
	if state() != "undecided" {
		t.Fatalf("una scelta aperta deve segnare l'argomento: %s", state())
	}
	decision(map[string]any{"id": choice, "rev": 1, "chosen": 2}, e.editor, 422)
	decision(map[string]any{"id": choice, "rev": 1, "chosen": 1}, e.editor, 200)
	decision(map[string]any{"id": choice, "rev": 1, "chosen": 0}, e.owner, 409)
	if v := e.list(e.reader, "decisions")[0].(map[string]any); v["decided_by"] != "bruno" || v["chosen"] != 1.0 || state() != "clear" {
		t.Fatalf("scelta presa: %v, argomento %s", v, state())
	}
	// Correggere una scelta già presa non cambia chi l'ha presa; riaprirla sì.
	decision(map[string]any{"id": choice, "rev": 2, "chosen": 1, "question": "Chi la completa?"}, e.owner, 200)
	if v := e.list(e.reader, "decisions")[0].(map[string]any); v["decided_by"] != "bruno" {
		t.Fatalf("chi ha deciso è cambiato: %v", v)
	}
	decision(map[string]any{"id": choice, "rev": 3}, e.owner, 200)
	if v := e.list(e.reader, "decisions")[0].(map[string]any); v["decided_by"] != "" || v["decided_at"] != nil || state() != "undecided" {
		t.Fatalf("scelta riaperta: %v, argomento %s", v, state())
	}
	e.entry(e.owner, "decision_delete", "decision", map[string]any{"id": choice, "rev": 4}, 200)
	if state() != "open" {
		t.Fatalf("senza scelte aperte: %s", state())
	}

	need := e.entry(e.editor, "need", "need", map[string]any{"topic_id": topic, "text": "Una guida a domande"}, 200)["id"].(string)
	e.entry(e.editor, "need", "need", map[string]any{"topic_id": topic, "text": strings.Repeat("a", 501)}, 422)
	e.entry(e.reader, "need", "need", map[string]any{"topic_id": topic, "text": "Non posso"}, 403)
	e.entry(e.editor, "need", "need", map[string]any{"topic_id": need, "text": "Argomento che non c'è"}, 404)
	e.entry(e.owner, "need", "need", map[string]any{"id": need, "rev": 1, "topic_id": topic, "text": "Una guida al posto del modulo", "note": "C'è in parte"}, 200)
	e.entry(e.owner, "need_delete", "need", map[string]any{"id": need, "rev": 1}, 409)
	e.stranger.do("GET", e.url, nil, 404)
	e.entry(e.owner, "need_delete", "need", map[string]any{"id": need, "rev": 2}, 200)
	// Con la cosa da capire se ne vanno anche il testo, le scelte e le versioni.
	e.entry(e.owner, "topic_delete", "topic", map[string]any{"id": topic, "rev": 3}, 200)
	e.reader.do("GET", e.url+"/history/"+topic, nil, 404)
}

// upTo nasconde le migrazioni dalla versione indicata in poi.
type upTo struct {
	fs.FS
	first string
}

func (u upTo) ReadDir(name string) ([]fs.DirEntry, error) {
	all, err := fs.ReadDir(u.FS, name)
	out := []fs.DirEntry{}
	for _, f := range all {
		if f.Name() < u.first || !strings.HasSuffix(f.Name(), ".sql") {
			out = append(out, f)
		}
	}
	return out, err
}

func TestDiscoveryTransferKeepsEverything(t *testing.T) {
	ctx := t.Context()
	pg, err := embeddedpg.New(t.TempDir(), os.Getenv("REGIA_PG_BIN"), quietLog)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pg.Stop(10 * time.Second) }()
	d, err := db.Open(ctx, pg.OwnerURL(), pg.AppURL())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := db.Migrate(ctx, d.Owner, upTo{migrations.FS, "0585"}, quietLog); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `
with o as (insert into tenants(slug,name) values('prima','Prima') returning id),
 m as (insert into members(tenant_id,display_name) select id,'Anna' from o returning tenant_id,id),
 s as (insert into discoveries(tenant_id,owner_id,title,goal) select tenant_id,id,'Acquisti','Semplificare' from m returning tenant_id,id,owner_id),
 f as (insert into discovery_sources(tenant_id,discovery_id,id,version,author_id,title,kind,body,digest,private)
  select tenant_id,id,'11111111-1111-4111-8111-111111111111',1,owner_id,'Verbale','minutes','Testo','x',false from s)
insert into discovery_notes(tenant_id,discovery_id,id,version,author_id,kind,content)
select s.tenant_id,s.id,v.id::uuid,v.version,s.owner_id,v.kind,v.content::jsonb from s, (values
 ('00000000-0000-4000-8000-000000000001',1,'vision','{"title":"Vision","body":"Prima stesura"}'),
 ('00000000-0000-4000-8000-000000000001',2,'vision','{"title":"Vision","body":"Seconda stesura","confirmed":true,"evidence":["11111111-1111-4111-8111-111111111111:1"]}'),
 ('00000000-0000-4000-8000-000000000002',1,'question','{"title":"Chi approva?","body":"Oltre la soglia","answer":"Il responsabile"}'),
 ('00000000-0000-4000-8000-000000000003',1,'decision','{"title":"Una soglia sola","body":"Cinquemila euro"}'),
 ('00000000-0000-4000-8000-000000000004',1,'analysis','{"title":"Impatti","body":"Tre applicazioni","requirements":["Soglia","Avviso"],"criteria":"Esito leggibile","impacts":"Portale","estimate":"Dieci giorni","evidence":["11111111-1111-4111-8111-111111111111:1"],"tasks":[{"title":"Verifica","app":"APP-1","start":"2027-01-11","end":"2027-01-15","days":3},{"title":"Prova"}]}'),
 ('00000000-0000-4000-8000-000000000005',1,'candidate','{"title":"Soglia unica","body":"BR"}')) v(id,version,kind,content)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Migrate(ctx, d.Owner, migrations.FS, quietLog); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := d.Owner.QueryRow(ctx, `select concat_ws(E'\n',
 (select string_agg(concat_ws('|',title,known,state,rev,cardinality(cites)),E'\n' order by position) from discovery_topics),
 (select string_agg(concat_ws('|',version,title,known),E'\n') from discovery_topic_versions),
 (select string_agg(concat_ws('|',title,kind,body),E'\n') from discovery_sources where kind='note'),
 (select string_agg(kind,',') from discovery_notes))`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	want := `Vision|Seconda stesura|clear|2|1
Chi approva?|Oltre la soglia

Il responsabile|open|1|0
Una soglia sola|Cinquemila euro|undecided|1|0
1|Vision|Prima stesura
Impatti|note|Tre applicazioni

- Soglia
- Avviso

Esito leggibile

Portale

Dieci giorni

- Verifica · APP-1 · 2027-01-11 – 2027-01-15 · 3 gg
- Prova

[Verbale · v1]
candidate`
	if got != want {
		t.Fatalf("trasferimento:\n%s\n--- atteso ---\n%s", got, want)
	}
}
