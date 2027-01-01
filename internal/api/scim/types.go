package scim

// Le risposte SCIM hanno forma fissa (RFC 7643/7644). I campi sono dichiarati in ordine alfabetico
// della chiave JSON, lo stesso con cui una mappa verrebbe serializzata, così il testo prodotto non cambia.

// scimErrorBody è il corpo di errore SCIM; scimType compare solo quando c'è.
type scimErrorBody struct {
	Detail   string   `json:"detail"`
	Schemas  []string `json:"schemas"`
	ScimType string   `json:"scimType,omitempty"`
	Status   string   `json:"status"`
}

// scimListResponse è la ListResponse di SCIM: Resources resta una lista (mai null) perché chi la
// costruisce la crea sempre con make.
type scimListResponse[T any] struct {
	Resources    []T      `json:"Resources"`
	ItemsPerPage int      `json:"itemsPerPage"`
	Schemas      []string `json:"schemas"`
	StartIndex   int      `json:"startIndex"`
	TotalResults int      `json:"totalResults"`
}

type scimMeta struct {
	Location     string `json:"location"`
	ResourceType string `json:"resourceType"`
}

type scimSupported struct {
	Supported bool `json:"supported"`
}

type scimBulkConfig struct {
	MaxOperations  int  `json:"maxOperations"`
	MaxPayloadSize int  `json:"maxPayloadSize"`
	Supported      bool `json:"supported"`
}

type scimFilterConfig struct {
	MaxResults int  `json:"maxResults"`
	Supported  bool `json:"supported"`
}

type scimAuthScheme struct {
	Description string `json:"description"`
	Name        string `json:"name"`
	Primary     bool   `json:"primary"`
	Type        string `json:"type"`
}

type scimServiceProviderConfig struct {
	AuthenticationSchemes []scimAuthScheme `json:"authenticationSchemes"`
	Bulk                  scimBulkConfig   `json:"bulk"`
	ChangePassword        scimSupported    `json:"changePassword"`
	DocumentationURI      string           `json:"documentationUri"`
	Etag                  scimSupported    `json:"etag"`
	Filter                scimFilterConfig `json:"filter"`
	Meta                  scimMeta         `json:"meta"`
	Patch                 scimSupported    `json:"patch"`
	Schemas               []string         `json:"schemas"`
	Sort                  scimSupported    `json:"sort"`
}

type scimResourceType struct {
	Endpoint string   `json:"endpoint"`
	ID       string   `json:"id"`
	Meta     scimMeta `json:"meta"`
	Name     string   `json:"name"`
	Schema   string   `json:"schema"`
	Schemas  []string `json:"schemas"`
}

type scimSchemaAttribute struct {
	CaseExact   bool   `json:"caseExact"`
	Mutability  string `json:"mutability"`
	MultiValued bool   `json:"multiValued"`
	Name        string `json:"name"`
	Required    bool   `json:"required"`
	Returned    string `json:"returned"`
	Type        string `json:"type"`
	Uniqueness  string `json:"uniqueness"`
}

type scimSchemaDoc struct {
	Attributes []scimSchemaAttribute `json:"attributes"`
	ID         string                `json:"id"`
	Name       string                `json:"name"`
}

type scimUserName struct {
	Formatted string `json:"formatted"`
}

type scimUserEmail struct {
	Primary bool   `json:"primary"`
	Type    string `json:"type"`
	Value   string `json:"value"`
}

type scimUserMeta struct {
	Created      string `json:"created"`
	LastModified string `json:"lastModified"`
	Location     string `json:"location"`
	ResourceType string `json:"resourceType"`
}

type scimEnterpriseUser struct {
	Department string `json:"department"`
}

// scimUserDoc è la risorsa User; externalId e l'estensione enterprise compaiono solo se valorizzati.
type scimUserDoc struct {
	Active      bool                `json:"active"`
	DisplayName string              `json:"displayName"`
	Emails      []scimUserEmail     `json:"emails"`
	ExternalID  string              `json:"externalId,omitempty"`
	ID          string              `json:"id"`
	Meta        scimUserMeta        `json:"meta"`
	Name        scimUserName        `json:"name"`
	Schemas     []string            `json:"schemas"`
	Enterprise  *scimEnterpriseUser `json:"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User,omitempty"`
	UserName    string              `json:"userName"`
}

type scimGroupMember struct {
	Ref     string `json:"$ref"`
	Display string `json:"display"`
	Value   string `json:"value"`
}

// scimGroupDoc è la risorsa Group. Members è un puntatore a lista: assente quando il chiamante ha
// escluso i membri, `[]` quando il gruppo è vuoto (omitempty da solo toglierebbe anche la lista vuota).
type scimGroupDoc struct {
	DisplayName string             `json:"displayName"`
	ExternalID  string             `json:"externalId"`
	ID          string             `json:"id"`
	Members     *[]scimGroupMember `json:"members,omitempty"`
	Meta        scimUserMeta       `json:"meta"`
	Schemas     []string           `json:"schemas"`
}

// Il lettore SCIM tratta gli attributi senza distinguere maiuscole e
// minuscole e conserva le estensioni. Questi tipi descrivono gli ingressi
// standard senza imporre gli attributi generati dal server (id, meta).
type scimUserInput struct {
	Schemas     []string            `json:"schemas,omitempty"`
	UserName    string              `json:"userName,omitempty"`
	ExternalID  string              `json:"externalId,omitempty"`
	DisplayName string              `json:"displayName,omitempty"`
	Name        scimUserName        `json:"name,omitempty"`
	Active      bool                `json:"active,omitempty"`
	Emails      []scimEmailInput    `json:"emails,omitempty"`
	Enterprise  scimEnterpriseInput `json:"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User,omitempty"`
}

type scimEnterpriseInput struct {
	Department string `json:"department,omitempty"`
	CostCenter string `json:"costCenter,omitempty"`
}

type scimEmailInput struct {
	Value   string `json:"value"`
	Primary bool   `json:"primary,omitempty"`
	Type    string `json:"type,omitempty"`
}

type scimGroupInput struct {
	Schemas     []string `json:"schemas,omitempty"`
	DisplayName string   `json:"displayName,omitempty"`
	ExternalID  string   `json:"externalId,omitempty"`
	Members     []struct {
		Value string `json:"value"`
	} `json:"members,omitempty"`
}

type scimPatchInput struct {
	Schemas    []string `json:"schemas,omitempty"`
	Operations []scimOp `json:"Operations"`
}
