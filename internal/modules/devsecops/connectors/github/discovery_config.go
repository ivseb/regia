package github

import (
	"path"
	"regexp"
	"strings"
)

// Nei file di configurazione ci sono i nomi con cui le applicazioni si parlano, ma anche password e gettoni scritti
// senza virgolette, che nessun controllo riconosce con certezza. Perciò non si manda il testo: si tengono solo le
// parole di una forma nota.
var (
	configSecret = regexp.MustCompile(`(?i)passw|pwd|secret|token|credential|passphrase|private|api.?key|access.?key|authorization|bearer|cookie|signature|://[^/\s]*@`)
	configKey    = regexp.MustCompile(`^\s*(?:- )?["']?([A-Za-z][A-Za-z_.-]{1,60})["']?\s*[:=]`)
	configTag    = regexp.MustCompile(`<([A-Za-z][A-Za-z:.-]{1,40})`)
	configName   = regexp.MustCompile(`https?://[a-z][a-z0-9.-]{1,80}(?::\d{2,5})?(?:/[A-Za-z_{}*.-]{1,40}|/v\d{1,2})*(?:[\s"'<,;?)]|$)` +
		`|(?:/(?:[A-Za-z_{}*.-]{1,40}|v\d{1,2})){2,}(?:[\s"'<,;?)]|$)` +
		`|\b[A-Z][A-Z0-9]{1,20}(?:[._][A-Z0-9]{1,20}){1,6}\b` +
		`|\b[a-z][a-z-]{1,30}(?:\.[a-z][a-z-]{1,30}){2,6}\b` +
		`|\b(?:[\w-]{1,40}/){0,4}[\w-]{1,60}\.(?:csv|xslt?|xsd|properties|sql|jar)\b`)
	configChoice = regexp.MustCompile(`\b[A-Z]{3,30}\b`)
	configEnum   = regexp.MustCompile(`(?i)enum|allowed|values|status|state|stat[oi]|outcome|unknown|default`)
	tablePerson  = regexp.MustCompile(`(?i)nom[ei]|name|mail|phone|telefono|client[ei]|customer|user|utent|person|address|indirizzo|fiscal|iban`)
	tableCode    = regexp.MustCompile(`^[A-Z]{0,4}\d{1,4}$`)
	tableCell    = regexp.MustCompile(`^(?:[A-Z]{0,4}\d{1,4}|[A-Z]+(?:_[A-Z]+)*|)$`)
)

// maxTableRows distingue una tabella di conversione, fatta di pochi codici, da un elenco di dati.
const maxTableRows = 200

func configFile(file string) bool {
	lower := strings.ToLower(file)
	if strings.Contains(lower, "lock") || strings.Contains(lower, "i18n") || strings.Contains(lower, "locale") {
		return false
	}
	switch path.Ext(lower) {
	case ".yml", ".yaml", ".xml", ".json", ".properties", ".conf", ".xsd", ".wsdl", ".proto", ".graphql", ".sh", ".csv":
		// Il resto del percorso segue le stesse regole del codice.
		return safeDiscoveryPath(strings.TrimSuffix(file, path.Ext(file)) + ".txt")
	}
	return false
}

// configOutline tiene di ogni riga la chiave e i nomi di code, percorsi, indirizzi e valori ammessi, allo stesso
// numero di riga dell'originale. Una riga che parla di un segreto si toglie tutta.
func configOutline(raw []byte) []byte {
	lines := strings.Split(string(raw), "\n")
	found := false
	for i, line := range lines {
		lines[i] = ""
		if len(line) > 2000 || configSecret.MatchString(line) {
			continue
		}
		names := configName.FindAllString(line, -1)
		if configEnum.MatchString(line) {
			names = append(names, configChoice.FindAllString(line, -1)...)
		}
		if len(names) == 0 {
			continue
		}
		var words []string
		if m := configKey.FindStringSubmatch(line); m != nil {
			words = append(words, m[1]+":")
		} else if m := configTag.FindStringSubmatch(line); m != nil {
			words = append(words, m[1]+":")
		}
		for _, n := range names {
			words = append(words, strings.Trim(n, " \t\"'<,;?)"))
		}
		lines[i], found = strings.Join(words, " "), true
	}
	if !found {
		return nil
	}
	return []byte(strings.Join(lines, "\n"))
}

// codeTable tiene intera una tabella che traduce codici in altri codici, e scarta ogni altro foglio: lì ci possono
// essere dati di persone.
func codeTable(raw []byte) []byte {
	rows := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(raw), "\r", "")), "\n")
	if len(rows) < 3 || len(rows) > maxTableRows || len(rows[0]) > 200 || tablePerson.MatchString(rows[0]) {
		return nil
	}
	for _, row := range rows[1:] {
		cells := strings.FieldsFunc(row, func(r rune) bool { return strings.ContainsRune(";,\t|", r) })
		if len(cells) < 2 || len(cells) > 5 || !tableCode.MatchString(cells[0]) {
			return nil
		}
		for _, c := range cells {
			if !tableCell.MatchString(c) {
				return nil
			}
		}
	}
	return []byte(strings.Join(rows, "\n"))
}
