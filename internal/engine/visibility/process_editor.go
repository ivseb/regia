package visibility

// NamedKey è una coppia chiave e nome (ruoli, gruppi, categorie).
type NamedKey struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}
