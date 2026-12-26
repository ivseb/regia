package github

import (
	"strings"
	"testing"
)

func TestConfigOutlineKeepsNamesAndDropsValues(t *testing.T) {
	got := string(configOutline([]byte(`outbound:
  destination: SIN.PRATICA.VARIAZ.V2
  topic: claims.status.changed
  password: hunter2hunter2
  db-user: mario.rossi
  url: jdbc:oracle:thin:mario/Segreta99@db.example:1521/X
  gateway: https://claims-core:8080/internal/practices/v2
  login: https://mario:Segreta99@claims.example/api/items
  hook: https://hooks.example.com/services/T0ABCDEF/B0ABCDEF/x8Kq2LmNzR
  enum: ["APERTA", "IN_VALUTAZIONE"]
  note: Chiamare ROSSI
<from uri="jms:BUS.SCARTI"/>
<bean method="translate(tables/t-0417.csv)"/>`)))
	lines := strings.Split(got, "\n")
	want := map[int]string{
		1: "destination: SIN.PRATICA.VARIAZ.V2", 2: "topic: claims.status.changed", 6: "gateway: https://claims-core:8080/internal/practices/v2",
		8: "hook: hooks.example.com", 9: "enum: IN_VALUTAZIONE APERTA", 11: "from: BUS.SCARTI", 12: "bean: tables/t-0417.csv",
	}
	for i, line := range lines {
		if line != want[i] {
			t.Errorf("riga %d: %q, attesa %q", i+1, line, want[i])
		}
	}
	if configOutline([]byte("nome: Mario Rossi\neta: 40")) != nil {
		t.Error("un file senza nomi da tenere va scartato")
	}
}

func TestConfigFilesFollowTheRulesOfTheCode(t *testing.T) {
	for file, want := range map[string]bool{"config/liq-v1.yaml": true, "routes/r-0417.xml": true, "jobs/JSIN044.sh": true, "package-lock.json": false,
		"config/secrets.yml": false, ".env.yml": false, "src/i18n/it.json": false, "tables/t-0417.csv": true, "build/app.xml": false} {
		if configFile(file) != want {
			t.Errorf("%s: %v", file, !want)
		}
	}
}

func TestCodeTablesOnly(t *testing.T) {
	for table, keep := range map[string]bool{
		"in;out\n01;OPEN\n02;IN_REVIEW\n":             true,
		"id,cognome e nome\n01,ROSSI\n02,BIANCHI\n":   false,
		"id;value\n01;Mario Rossi\n02;Anna Bianchi\n": false,
		"id;value\n01;RSSMRA80A01H501U\n02;OPEN\n":    false,
		"id;value\n3331234567;OPEN\n02;CLOSED\n":      false,
	} {
		if got := codeTable([]byte(table)) != nil; got != keep {
			t.Errorf("%q: %v", table, got)
		}
	}
}
