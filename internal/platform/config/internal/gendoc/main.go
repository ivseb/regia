// Genera la guida partendo dagli stessi campi usati dal server e dalla CLI di CI.
package main

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"

	"regia/internal/platform/config"
	"regia/internal/platform/config/env"
)

func main() {
	if err := os.WriteFile("../../../docs/configuration.md", []byte(manual()), 0644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func manual() string {
	var out strings.Builder
	out.WriteString("# Configurazione di Regia\n\n")
	out.WriteString("Questa guida si genera con `go generate ./internal/platform/config`. Modifica i campi in quel pacchetto per aggiornarla.\n\n")
	out.WriteString("## Controllo e precedenza\n\n")
	out.WriteString("Usa `regia config check` per raccogliere gli errori senza avviare servizi né aprire connessioni. Con `regia config print` leggi i valori effettivi e la loro origine. I segreti impostati compaiono come `***`.\n\n")
	out.WriteString("Il server applica nell’ordine i valori predefiniti, il file TOML facoltativo, le variabili d’ambiente e infine i flag. Una variabile vuota lascia il valore del TOML o il predefinito. Il file si legge solo se lo indichi con `--config` o `REGIA_CONFIG_FILE`. I percorsi relativi partono dalla cartella di avvio.\n\n")
	out.WriteString("Usa le stesse chiavi delle tabelle, senza sezioni. Le durate richiedono un’unità come `s`, `m` o `h`. Per gli elenchi puoi usare anche un array di stringhe.\n\n")
	out.WriteString("```toml\nREGIA_HTTP_ADDR = \"127.0.0.1:8080\"\nREGIA_LOG_FORMAT = \"json\"\nREGIA_TRUSTED_PROXIES = [\"127.0.0.1\", \"::1\"]\nREGIA_SESSION_TTL = \"8h\"\nREGIA_BACKUP_KEEP = 7\nREGIA_BACKUP_BEFORE_MIGRATE = true\n```\n\n")
	out.WriteString("```sh\nregia config check --config ./regia.toml\nREGIA_LOG_FORMAT=text regia config print --config ./regia.toml\nregia serve --config ./regia.toml\n```\n\n")
	out.WriteString("## Segreti\n\nPer ogni segreto puoi indicare un file, per esempio `REGIA_SMTP_PASSWORD_FILE=/run/secrets/smtp`. Il processo deve poter leggere il file. Conserva file e configurazione fuori dal repository e limitali all’utente del servizio. Sono rimossi soltanto gli a capo finali. Un file vuoto o non leggibile blocca l’avvio.\n\n")
	out.WriteString("Non impostare sia il valore sia la variante `_FILE` nella stessa fonte. La variabile d’ambiente sostituisce entrambe le forme nel TOML. Gli URL PostgreSQL e del proxy sono segreti perché possono includere credenziali.\n")
	fields := append(env.Fields(&config.Config{}), env.Fields(&env.CI{})...)
	var areas []string
	for _, f := range fields {
		if !slices.Contains(areas, f.Area) {
			areas = append(areas, f.Area)
		}
	}
	for _, area := range areas {
		fmt.Fprintf(&out, "\n## %s\n\n", area)
		if area == "CI" {
			out.WriteString("Queste variabili riguardano il comando `regia-ci`. Il client legge il proprio ambiente e i flag, indipendentemente dal TOML del server. I metadati del job provengono dal fornitore della pipeline.\n\n")
		}
		if area == "AI" {
			out.WriteString("Le stringhe `REGIA_DISCOVERY_1`, `REGIA_GUIDED_DRAFT_1` e `REGIA_PLAN_V1` identificano formati di prompt interni. Non sono variabili di configurazione.\n\n")
		}
		out.WriteString("| Variabile | Predefinito | Obbligatoria | Segreto | Uso |\n|---|---|---|---|---|\n")
		for _, f := range fields {
			if f.Area == area {
				writeRow(&out, f)
			}
		}
	}
	return out.String()
}

func writeRow(out *strings.Builder, f env.Field) {
	name := "`" + f.Name + "`"
	if f.Flag != "" {
		name += " (`--" + f.Flag + "`)"
	}
	secret := "no"
	if f.Secret {
		secret = "sì, `" + f.Name + "_FILE`"
	}
	defaultValue := f.Default
	if defaultValue == "" {
		if f.Value.Kind() == reflect.String || f.Value.Kind() == reflect.Slice {
			defaultValue = "—"
		} else {
			defaultValue = fmt.Sprint(f.Value.Interface())
		}
	}
	if f.Required == "" {
		f.Required = "no"
	}
	fmt.Fprintf(out, "| %s | `%s` | %s | %s | %s |\n", name, defaultValue, f.Required, secret, f.Description)
}
