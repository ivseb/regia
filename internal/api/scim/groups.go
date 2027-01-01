package scim

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"regia/internal/platform/admin"
)

func (s *Server) scimGroupJSON(g *admin.SCIMGroup, members bool) scimGroupDoc {
	out := scimGroupDoc{
		Schemas: []string{scimGroupSchema}, ID: g.ID, DisplayName: g.DisplayName, ExternalID: g.ExternalID,
		Meta: scimUserMeta{ResourceType: "Group", Created: g.Created.UTC().Format(time.RFC3339),
			LastModified: g.Modified.UTC().Format(time.RFC3339), Location: s.scimLocation("Groups", g.ID)},
	}
	if members {
		ms := make([]scimGroupMember, len(g.Members))
		for i, m := range g.Members {
			ms[i] = scimGroupMember{Value: m.Value, Display: m.Display, Ref: s.scimLocation("Users", m.Value)}
		}
		out.Members = &ms
	}
	return out
}

func wantMembers(r *http.Request) bool {
	ex := strings.ToLower(r.URL.Query().Get("excludedAttributes"))
	return !strings.Contains(ex, "members")
}

func memberRefs(v any) []admin.SCIMRef {
	list, _ := v.([]any)
	if m, ok := v.(map[string]any); ok {
		list = []any{m}
	}
	out := []admin.SCIMRef{}
	for _, x := range list {
		m, _ := x.(map[string]any)
		if id := str(m["value"]); id != "" {
			out = append(out, admin.SCIMRef{Value: strings.ToLower(id)})
		}
	}
	return out
}

func applyGroupObject(g *admin.SCIMGroup, m map[string]any, add bool) {
	for k, v := range m {
		switch strings.ToLower(k) {
		case "displayname":
			g.DisplayName = str(v)
		case "externalid":
			g.ExternalID = str(v)
		case "members":
			if add {
				g.Members = mergeRefs(g.Members, memberRefs(v))
			} else {
				g.Members = memberRefs(v)
			}
		}
	}
}

func mergeRefs(cur, more []admin.SCIMRef) []admin.SCIMRef {
	seen := map[string]bool{}
	out := []admin.SCIMRef{}
	for _, r := range append(append([]admin.SCIMRef{}, cur...), more...) {
		k := strings.ToLower(r.Value)
		if !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}

func dropRefs(cur []admin.SCIMRef, ids map[string]bool) []admin.SCIMRef {
	out := []admin.SCIMRef{}
	for _, r := range cur {
		if !ids[strings.ToLower(r.Value)] {
			out = append(out, r)
		}
	}
	return out
}

var scimMemberPathRe = regexp.MustCompile(`(?i)^members\[\s*value\s+eq\s+"([^"]+)"\s*\]$`)

// scimListGroups elenca i gruppi arrivati da SCIM, a pagine (`startIndex`, `count`); `filter` restringe l'elenco; i membri sono inclusi salvo `excludedAttributes=members`.
func (s *Server) scimListGroups(w http.ResponseWriter, r *http.Request, a admin.SCIMActor) {
	f, err := scimParseFilter(r.URL.Query().Get("filter"))
	if err != nil {
		s.scimError(w, r, err)
		return
	}
	start, count := scimPage(r)
	members := wantMembers(r)
	groups, total, err := s.Administration.Admin.SCIMListGroups(r.Context(), a, f, start, count, members)
	if err != nil {
		s.scimError(w, r, err)
		return
	}
	items := make([]scimGroupDoc, len(groups))
	for i := range groups {
		items[i] = s.scimGroupJSON(&groups[i], members)
	}
	scimList(w, total, start, items)
}

// scimGetGroup restituisce un gruppo SCIM; i membri sono inclusi salvo `excludedAttributes=members`.
func (s *Server) scimGetGroup(w http.ResponseWriter, r *http.Request, a admin.SCIMActor) {
	members := wantMembers(r)
	g, err := s.Administration.Admin.SCIMGetGroup(r.Context(), a, r.PathValue("id"), members)
	if err != nil {
		s.scimError(w, r, err)
		return
	}
	scimWrite(w, http.StatusOK, s.scimGroupJSON(g, members))
}

// scimCreateGroup crea un gruppo dell'IdP. Se lo stesso identificativo era già stato scritto a mano o visto nel claim, il gruppo si adotta.
func (s *Server) scimCreateGroup(w http.ResponseWriter, r *http.Request, a admin.SCIMActor) {
	m, ok := scimBody[scimGroupInput](w, r)
	if !ok {
		return
	}
	var g admin.SCIMGroup
	applyGroupObject(&g, m, false)
	out, err := s.Administration.Admin.SCIMCreateGroup(r.Context(), a, g)
	if err != nil {
		s.scimError(w, r, err)
		return
	}
	w.Header().Set("Location", s.scimLocation("Groups", out.ID))
	scimWrite(w, http.StatusCreated, s.scimGroupJSON(out, true))
}

// scimPutGroup sostituisce nome e membri di un gruppo SCIM. L'identificativo esterno resta com'è: le mappature lo usano.
func (s *Server) scimPutGroup(w http.ResponseWriter, r *http.Request, a admin.SCIMActor) {
	m, ok := scimBody[scimGroupInput](w, r)
	if !ok {
		return
	}
	cur, err := s.Administration.Admin.SCIMGetGroup(r.Context(), a, r.PathValue("id"), true)
	if err != nil {
		s.scimError(w, r, err)
		return
	}
	g := *cur
	g.Members = []admin.SCIMRef{}
	applyGroupObject(&g, m, false)
	out, err := s.Administration.Admin.SCIMReplaceGroup(r.Context(), a, cur.ID, g)
	if err != nil {
		s.scimError(w, r, err)
		return
	}
	scimWrite(w, http.StatusOK, s.scimGroupJSON(out, true))
}

// scimPatchGroup modifica nome e membri di un gruppo SCIM con le operazioni `add`, `replace` e `remove` di una PatchOp. L'identificativo esterno non cambia.
func (s *Server) scimPatchGroup(w http.ResponseWriter, r *http.Request, a admin.SCIMActor) {
	m, ok := scimBody[scimPatchInput](w, r)
	if !ok {
		return
	}
	ops, err := scimOps(m)
	if err != nil {
		s.scimError(w, r, err)
		return
	}
	cur, err := s.Administration.Admin.SCIMGetGroup(r.Context(), a, r.PathValue("id"), true)
	if err != nil {
		s.scimError(w, r, err)
		return
	}
	g := *cur
	for _, o := range ops {
		path := strings.TrimPrefix(o.Path, scimGroupSchema+":")
		lp := strings.ToLower(path)
		switch {
		case path == "":
			obj, ok := o.Value.(map[string]any)
			if !ok {
				s.scimError(w, r, &admin.SCIMError{Status: 400, SCIMType: "invalidValue", Detail: "senza path il valore deve essere un oggetto"})
				return
			}
			applyGroupObject(&g, obj, o.Op == "add")
		case lp == "displayname":
			if o.Op != "remove" {
				g.DisplayName = str(o.Value)
			}
		case lp == "externalid":
			// L'identificativo esterno non cambia: le mappature lo usano.
		case lp == "members":
			switch o.Op {
			case "add":
				g.Members = mergeRefs(g.Members, memberRefs(o.Value))
			case "replace":
				g.Members = memberRefs(o.Value)
			case "remove":
				if o.Value == nil {
					g.Members = []admin.SCIMRef{}
				} else {
					ids := map[string]bool{}
					for _, ref := range memberRefs(o.Value) {
						ids[ref.Value] = true
					}
					g.Members = dropRefs(g.Members, ids)
				}
			}
		case scimMemberPathRe.MatchString(path):
			id := strings.ToLower(scimMemberPathRe.FindStringSubmatch(path)[1])
			if o.Op == "remove" {
				g.Members = dropRefs(g.Members, map[string]bool{id: true})
			} else {
				g.Members = mergeRefs(g.Members, []admin.SCIMRef{{Value: id}})
			}
		default:
			s.scimError(w, r, &admin.SCIMError{Status: 400, SCIMType: "invalidPath", Detail: "percorso non supportato: " + o.Path})
			return
		}
	}
	out, err := s.Administration.Admin.SCIMReplaceGroup(r.Context(), a, cur.ID, g)
	if err != nil {
		s.scimError(w, r, err)
		return
	}
	scimWrite(w, http.StatusOK, s.scimGroupJSON(out, true))
}

// scimDeleteGroup cancella un gruppo dell'IdP con le sue mappature e riallinea i membri.
func (s *Server) scimDeleteGroup(w http.ResponseWriter, r *http.Request, a admin.SCIMActor) {
	if err := s.Administration.Admin.SCIMDeleteGroup(r.Context(), a, r.PathValue("id")); err != nil {
		s.scimError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
