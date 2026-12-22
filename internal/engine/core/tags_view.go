package core

// Tag è un'etichetta (tag) di un elemento, in forma compatta per le liste.
type Tag struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
}
