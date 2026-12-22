package architecture

// itemsResponse è la risposta degli elenchi senza paginazione.
type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

// pageResponse è la risposta degli elenchi paginati: More dice se ce ne sono altri.
type pageResponse[T any] struct {
	Items []T  `json:"items"`
	More  bool `json:"more"`
}

type idResponse struct {
	ID string `json:"id"`
}

type teamCreatedResponse struct {
	ID              string `json:"id"`
	DeliverySpaceID string `json:"delivery_space_id"`
}

type addComponentInput struct {
	ApplicationID string `json:"application_id"`
	Relation      string `json:"relation"`
}

type importCSVInput struct {
	CSV string `json:"csv"`
}

type citeAssetInput struct {
	AssetID string `json:"asset_id"`
}

type reorderImpactsInput struct {
	IDs []string `json:"ids"`
}

type linkCapabilityInput struct {
	ElementID string `json:"element_id"`
}

type setTechnologiesInput struct {
	IDs []string `json:"technology_ids"`
}
type criticalityLabelsInput struct {
	Items []CriticalityLabel `json:"items"`
}

type archiveTeamInput struct {
	Archived bool `json:"archived"`
}

type teamNamePayload struct {
	Name string `json:"name"`
}
