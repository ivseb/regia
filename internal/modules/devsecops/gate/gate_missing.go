package gate

import (
	"fmt"
	"regexp"
	"strings"

	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/requirements"
)

// missingRequirements dice quanti requisiti mancano e a che punto sono, senza codici: «Portale clienti: mancano 3
// requisiti (2 da accettare, 1 da verificare).». I nomi stanno in missingDetail.
func missingRequirements(im requirements.GateImpact) string {
	order, counts := []string{}, map[string]int{}
	for _, m := range im.Summary.Missing {
		label := strings.ToLower(m.StatusLabel)
		if counts[label] == 0 {
			order = append(order, label)
		}
		counts[label]++
	}
	parts := make([]string, len(order))
	for i, label := range order {
		parts[i] = fmt.Sprintf("%d %s", counts[label], label)
	}
	switch n := len(im.Summary.Missing); {
	case n == 1:
		return fmt.Sprintf("%s: manca un requisito %s.", im.RequestTtl, order[0])
	case len(order) == 1:
		return fmt.Sprintf("%s: mancano %d requisiti %s.", im.RequestTtl, n, order[0])
	default:
		return fmt.Sprintf("%s: mancano %d requisiti (%s).", im.RequestTtl, n, strings.Join(parts, ", "))
	}
}

// missingDetail elenca i requisiti che mancano con la richiesta e l'impatto da cui vengono.
func missingDetail(im requirements.GateImpact) string {
	return core.Clip(fmt.Sprintf("%s, impatto «%s» · %s: %s", im.Request, im.ImpactTtl, im.Impact, requirements.MissingMessage(im.Summary.Missing)), 1200)
}

// longReason riconosce il motivo dei requisiti com'era scritto prima: nome, codici ed elenco in una riga sola, tagliata.
var longReason = regexp.MustCompile(`^(.+?) · ([A-Z][A-Z0-9]*-\d+, impatto «.*: requisiti non verificati né in deroga: .*)$`)

// shorten divide i motivi già registrati nella frase e nel suo dettaglio. Quanti requisiti mancassero non si può
// contare: la riga registrata è tagliata.
func shorten(rs []GateReason) {
	for i := range rs {
		if rs[i].Kind != RuleRequirements || rs[i].Detail != "" {
			continue
		}
		if m := longReason.FindStringSubmatch(rs[i].Message); m != nil {
			rs[i].Message, rs[i].Detail = m[1]+": ci sono requisiti da completare.", m[2]
		}
	}
}
