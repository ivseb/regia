package scim

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"regia/internal/api/shared"
	"regia/internal/platform/admin"
)

func testServer() *Server {
	st := &shared.State{}
	st.Administration.BaseURL = "https://r.test"
	return &Server{State: st}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func checkJSON(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("JSON diverso\n got: %s\nwant: %s", got, want)
	}
}

func handlerBody(t *testing.T, h func(http.ResponseWriter, *http.Request, admin.SCIMActor)) string {
	t.Helper()
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodGet, "/", nil), admin.SCIMActor{})
	return strings.TrimSpace(w.Body.String())
}

func TestScimErrorJSON(t *testing.T) {
	w := httptest.NewRecorder()
	scimFail(w, http.StatusNotFound, "", "x")
	checkJSON(t, strings.TrimSpace(w.Body.String()),
		`{"detail":"x","schemas":["urn:ietf:params:scim:api:messages:2.0:Error"],"status":"404"}`)
	w = httptest.NewRecorder()
	scimFail(w, http.StatusBadRequest, "invalidFilter", "y")
	checkJSON(t, strings.TrimSpace(w.Body.String()),
		`{"detail":"y","schemas":["urn:ietf:params:scim:api:messages:2.0:Error"],"scimType":"invalidFilter","status":"400"}`)
}

func TestScimListJSON(t *testing.T) {
	w := httptest.NewRecorder()
	scimList(w, 0, 1, make([]scimUserDoc, 0))
	checkJSON(t, strings.TrimSpace(w.Body.String()),
		`{"Resources":[],"itemsPerPage":0,"schemas":["urn:ietf:params:scim:api:messages:2.0:ListResponse"],"startIndex":1,"totalResults":0}`)
}

func TestScimUserJSON(t *testing.T) {
	s := testServer()
	created := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	u := &admin.SCIMUser{ID: "u1", UserName: "ada", DisplayName: "Ada L", Email: "a@x.test", Active: true, Created: created, Modified: created.Add(24 * time.Hour)}
	meta := `"meta":{"created":"2024-01-02T03:04:05Z","lastModified":"2024-01-03T03:04:05Z","location":"https://r.test/scim/v2/Users/u1","resourceType":"User"}`
	head := `{"active":true,"displayName":"Ada L","emails":[{"primary":true,"type":"work","value":"a@x.test"}],`
	checkJSON(t, mustJSON(t, s.scimUserJSON(u)),
		head+`"id":"u1",`+meta+`,"name":{"formatted":"Ada L"},"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"userName":"ada"}`)
	u.ExternalID, u.Department = "e1", "IT"
	checkJSON(t, mustJSON(t, s.scimUserJSON(u)),
		head+`"externalId":"e1","id":"u1",`+meta+`,"name":{"formatted":"Ada L"},"schemas":["urn:ietf:params:scim:schemas:core:2.0:User","urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"],`+
			`"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User":{"department":"IT"},"userName":"ada"}`)
}

func TestScimGroupJSON(t *testing.T) {
	s := testServer()
	created := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	g := &admin.SCIMGroup{ID: "g1", DisplayName: "G", Created: created, Modified: created}
	meta := `"meta":{"created":"2024-01-02T03:04:05Z","lastModified":"2024-01-02T03:04:05Z","location":"https://r.test/scim/v2/Groups/g1","resourceType":"Group"},"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"]}`
	checkJSON(t, mustJSON(t, s.scimGroupJSON(g, false)), `{"displayName":"G","externalId":"","id":"g1",`+meta)
	checkJSON(t, mustJSON(t, s.scimGroupJSON(g, true)), `{"displayName":"G","externalId":"","id":"g1","members":[],`+meta)
	g.Members = []admin.SCIMRef{{Value: "u1", Display: "Ada"}}
	checkJSON(t, mustJSON(t, s.scimGroupJSON(g, true)),
		`{"displayName":"G","externalId":"","id":"g1","members":[{"$ref":"https://r.test/scim/v2/Users/u1","display":"Ada","value":"u1"}],`+meta)
}

func TestScimDiscoveryJSON(t *testing.T) {
	s := testServer()
	checkJSON(t, handlerBody(t, s.scimConfig),
		`{"authenticationSchemes":[{"description":"Authorization: Bearer scim_… creato in Configurazione → Persone e accessi → Identità aziendale","name":"Token SCIM","primary":true,"type":"oauthbearertoken"}],`+
			`"bulk":{"maxOperations":0,"maxPayloadSize":0,"supported":false},"changePassword":{"supported":false},`+
			`"documentationUri":"https://github.com/ivseb/regia/blob/main/docs/corporate-identity.md","etag":{"supported":false},`+
			`"filter":{"maxResults":200,"supported":true},"meta":{"location":"https://r.test/scim/v2/ServiceProviderConfig","resourceType":"ServiceProviderConfig"},`+
			`"patch":{"supported":true},"schemas":["urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"],"sort":{"supported":false}}`)
	rt := func(name, endpoint, schema string) string {
		return `{"endpoint":"` + endpoint + `","id":"` + name + `","meta":{"location":"https://r.test/scim/v2/ResourceTypes/` + name + `","resourceType":"ResourceType"},` +
			`"name":"` + name + `","schema":"` + schema + `","schemas":["urn:ietf:params:scim:schemas:core:2.0:ResourceType"]}`
	}
	list := func(items ...string) string {
		return `{"Resources":[` + strings.Join(items, ",") + `],"itemsPerPage":2,"schemas":["urn:ietf:params:scim:api:messages:2.0:ListResponse"],"startIndex":1,"totalResults":2}`
	}
	checkJSON(t, handlerBody(t, s.scimResourceTypes),
		list(rt("User", "/Users", scimUserSchema), rt("Group", "/Groups", scimGroupSchema)))
	attr := func(name, typ, multi, required string) string {
		return `{"caseExact":false,"mutability":"readWrite","multiValued":` + multi + `,"name":"` + name + `","required":` + required +
			`,"returned":"default","type":"` + typ + `","uniqueness":"none"}`
	}
	user := `{"attributes":[` + strings.Join([]string{attr("userName", "string", "false", "true"), attr("displayName", "string", "false", "false"),
		attr("externalId", "string", "false", "false"), attr("active", "boolean", "false", "false"), attr("emails", "complex", "true", "false"),
		attr("name", "complex", "false", "false")}, ",") + `],"id":"` + scimUserSchema + `","name":"User"}`
	group := `{"attributes":[` + strings.Join([]string{attr("displayName", "string", "false", "true"), attr("externalId", "string", "false", "false"),
		attr("members", "complex", "true", "false")}, ",") + `],"id":"` + scimGroupSchema + `","name":"Group"}`
	checkJSON(t, handlerBody(t, s.scimSchemas), list(user, group))
}
