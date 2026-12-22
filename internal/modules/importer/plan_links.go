package importer

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/importer/internal/importsql"
)

// resolveParents: il genitore è nel file (per chiave o id) o un elemento già importato.
func (p *plan) resolveParents(ctx context.Context, tx pgx.Tx, byKey, byID map[string]int) error {
	var missing []string
	for _, pi := range p.issues {
		ref := strings.TrimSpace(pi.src.Parent)
		if ref == "" {
			continue
		}
		if j, ok := byKey[strings.ToUpper(ref)]; ok {
			pi.parent = j
		} else if j, ok := byID[ref]; ok {
			pi.parent = j
		} else {
			missing = append(missing, ref)
		}
	}
	existing := map[string]string{}
	if len(missing) > 0 {
		found, err := importsql.New(tx).ListLiveElementIDsByOrigin(ctx, importsql.ListLiveElementIDsByOriginParams{System: p.system, Keys: missing})
		if err != nil {
			return err
		}
		for _, f := range found {
			existing[strings.ToUpper(f.SourceKey)] = f.ID
		}
	}
	for i, pi := range p.issues {
		ref := strings.TrimSpace(pi.src.Parent)
		if ref == "" || pi.parent >= 0 {
			if pi.parent == i {
				pi.parent = -1
			}
			continue
		}
		if id, ok := existing[strings.ToUpper(ref)]; ok {
			pi.parentID = &id
			continue
		}
		p.addWarning(pi.src, "parent", "genitore %s non trovato: l'elemento resta senza genitore", ref)
	}
	// Cicli (dati incoerenti): si spezzano.
	for i, pi := range p.issues {
		seen := map[int]bool{i: true}
		j := pi.parent
		for j >= 0 {
			if seen[j] {
				p.addWarning(pi.src, "parent", "gerarchia circolare: l'elemento resta senza genitore")
				pi.parent = -1
				break
			}
			seen[j] = true
			j = p.issues[j].parent
		}
	}
	for _, pi := range p.issues {
		if pi.parent >= 0 {
			id := p.issues[pi.parent].id
			pi.parentID = &id
			if !standardParent(p.issues[pi.parent].typ, pi.typ) {
				p.addWarning(pi.src, "parent", "%s sotto %s: in Regia la gerarchia tipica è epic > story > task", pi.typ, p.issues[pi.parent].typ)
			}
		}
	}
	return nil
}

func standardParent(parent, child string) bool {
	switch child {
	case "story":
		return parent == "epic"
	case "task":
		return parent == "story" || parent == "bug"
	case "bug":
		return parent == "epic" || parent == "story"
	}
	return false
}

// resolveLinks: collegamenti tra issue → relazioni, senza doppioni.
func (p *plan) resolveLinks(ctx context.Context, tx pgx.Tx, byKey map[string]int) error {
	if !p.m.Include.Links {
		return nil
	}
	existing, err := p.existingLinkTargets(ctx, tx, p.externalLinkTargets(byKey))
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	missing := 0
	for i, pi := range p.issues {
		for _, l := range pi.src.Links {
			lk, ok, miss := p.linkOf(i, pi, l, byKey, existing)
			if miss {
				missing++
			}
			if !ok {
				continue
			}
			a, b := p.linkEnd(lk.source, lk.sourceID), p.linkEnd(lk.target, lk.target2)
			sig := lk.relType + "|" + a + "|" + b
			if lk.relType == "relates" && b < a {
				sig = lk.relType + "|" + b + "|" + a
			}
			if seen[sig] {
				continue
			}
			seen[sig] = true
			p.links = append(p.links, lk)
		}
	}
	if missing > 0 {
		p.warnings = append(p.warnings, fmt.Sprintf("%d collegamenti verso elementi che non sono nel file né già importati: si saltano", missing))
	}
	return nil
}

// externalLinkTargets elenca i bersagli dei collegamenti che non sono nel file.
func (p *plan) externalLinkTargets(byKey map[string]int) []string {
	var external []string
	for _, pi := range p.issues {
		for _, l := range pi.src.Links {
			if _, ok := byKey[strings.ToUpper(l.Target)]; !ok {
				external = append(external, l.Target)
			}
		}
	}
	return external
}

// existingLinkTargets cerca tra gli elementi già importati i bersagli esterni al file.
func (p *plan) existingLinkTargets(ctx context.Context, tx pgx.Tx, external []string) (map[string]string, error) {
	existing := map[string]string{}
	if len(external) > 0 {
		found, err := importsql.New(tx).ListLiveElementIDsByOrigin(ctx, importsql.ListLiveElementIDsByOriginParams{System: p.system, Keys: external})
		if err != nil {
			return nil, err
		}
		for _, f := range found {
			existing[strings.ToUpper(f.SourceKey)] = f.ID
		}
	}
	return existing, nil
}

// linkOf risolve un collegamento: ok dice se va tenuto, miss se il bersaglio non è né nel file né già importato.
func (p *plan) linkOf(i int, pi *pIssue, l Link, byKey map[string]int, existing map[string]string) (lk pLink, ok, miss bool) {
	rel, found := p.m.Links[l.Type]
	if !found {
		rel = defaultRelation(l.Type)
	}
	if rel == "" {
		return pLink{}, false, false
	}
	if _, known := p.relTypes[rel]; !known && !builtinRelation(rel) {
		p.addWarning(pi.src, "links", "tipo di relazione %q inesistente: il collegamento si salta", rel)
		return pLink{}, false, false
	}
	other := -1
	otherID := ""
	if j, found := byKey[strings.ToUpper(l.Target)]; found {
		other = j
	} else if id, found := existing[strings.ToUpper(l.Target)]; found {
		otherID = id
	} else {
		return pLink{}, false, true
	}
	if other == i {
		return pLink{}, false, false
	}
	lk = pLink{relType: rel, source: i, target: other, target2: otherID}
	if !l.Out {
		lk = pLink{relType: rel, source: other, sourceID: otherID, target: i}
	}
	return lk, true, false
}

func (p *plan) linkEnd(idx int, id string) string {
	if idx >= 0 {
		return p.issues[idx].id
	}
	return id
}
