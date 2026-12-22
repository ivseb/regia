package pipeline

import (
	"strings"

	"regia/internal/platform/i18n"
)

// ChangesIn mette nella lingua di chi legge l'elenco delle modifiche alle regole: si calcola ogni volta, non si conserva.
func ChangesIn(lang string, cs []Change) []Change {
	for i := range cs {
		cs[i].Text = i18n.Phrase(lang, cs[i].Text)
		if lang == i18n.En {
			cs[i].Text = strings.ReplaceAll(cs[i].Text, orSep, " or ")
		}
	}
	return cs
}

// in è la politica con i nomi di partenza nella lingua di chi legge; un nome scelto dall'organizzazione resta il suo.
func (d *PolicyDef) in(lang string) *PolicyDef {
	if d == nil || lang == i18n.Default {
		return d
	}
	c := clonePolicy(d)
	for i := range c.Controls {
		c.Controls[i].Name, c.Controls[i].Help = i18n.Name(lang, c.Controls[i].Name), i18n.Name(lang, c.Controls[i].Help)
	}
	for i := range c.Classes {
		c.Classes[i].Name = i18n.Name(lang, c.Classes[i].Name)
	}
	c.Fallback.Name = i18n.Name(lang, c.Fallback.Name)
	return &c
}
