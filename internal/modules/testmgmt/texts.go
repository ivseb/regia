package testmgmt

import "regia/internal/platform/i18n"

// Testi del server: titolo e descrizione del bug aperto da un passo. Si scrivono nella lingua di
// chi agisce.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"testing.bug.title":    {It: "{case}: passo {n} non superato", En: "{case}: step {n} failed"},
		"testing.bug.case":     {It: "Caso di test: {key} {title}", En: "Test case: {key} {title}"},
		"testing.bug.cycle":    {It: "Ciclo: {name} (versione {version}, ambiente {env})", En: "Cycle: {name} (version {version}, environment {env})"},
		"testing.bug.change":   {It: "Change: {n}", En: "Change: {n}"},
		"testing.bug.step":     {It: "Passo {n}: {action}", En: "Step {n}: {action}"},
		"testing.bug.data":     {It: "Dati: {data}", En: "Data: {data}"},
		"testing.bug.expected": {It: "Risultato atteso: {text}", En: "Expected result: {text}"},
		"testing.bug.actual":   {It: "Risultato effettivo: {text}", En: "Actual result: {text}"},
		"testing.junit.cycle":  {It: "Automatici", En: "Automated"},
		"testing.junit.folder": {It: "Automatici", En: "Automated"},
	})
}
