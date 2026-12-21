package discovery

import (
	"encoding/json"
	"regexp"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops"
	"regia/internal/platform/i18n"
)

// Un riscontro di configurazione si riferisce all'organizzazione corrente
// di Regia. Non descrive le impostazioni interne dei prodotti collegati.
var vulnerabilityTopic = regexp.MustCompile(`(?i)\b(?:cve|vulnerabil\w*|vuln\w*|defaultvulnpolicy|duecalc)\b`)

var gateTopic = regexp.MustCompile(`(?i)\b(?:cab|gate|gates|change|rilasc\w*|release\w*|deploy\w*|uat)\b`)

func (c *discoveryContext) settingsEvidence(e *discoveryEnv, tx pgx.Tx, materials []string, releaseVisible bool) error {
	text := strings.Join(materials, " ")
	snapshot, err := devsecops.ReadDiscoverySettings(e.ctx, tx, e.actor, vulnerabilityTopic.MatchString(text), releaseVisible && gateTopic.MatchString(text))
	if err != nil || snapshot == nil {
		return err
	}
	c.Company.Settings = snapshot
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	c.add(i18n.T(i18n.Lang(e.ctx), "discovery.settings.current"), string(raw))
	return nil
}

func (v *discoveryEvidence) observeProduction(e *discoveryEnv, tx pgx.Tx) error {
	if len(v.Targets) == 0 {
		return nil
	}
	live, _, err := e.analysisVisibility(tx)
	if err != nil {
		return err
	}
	if !live {
		return nil
	}
	for _, t := range v.Targets {
		if !t.ApplicationVersion || v.Production[t.Name] != "" {
			continue
		}
		sha, err := devsecops.AnalysisRevision(e.ctx, tx, t.Repository, "production", "", "")
		if err != nil {
			return err
		}
		if len(sha) != 40 {
			continue
		}
		if v.Production == nil {
			v.Production = map[string]string{}
		}
		v.Production[t.Name] = sha
	}
	return nil
}
