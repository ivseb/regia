package element

// Row scrive f con le sottoquery annidate come predicati riga per riga: serve dentro exists,
// «or» e «not», dove una sottoquery non può diventare un join (inSQL).
func (b *Sqlb) Row(f func() string) string {
	if !b.Set {
		return f()
	}
	b.Set = false
	defer func() { b.Set = true }()
	return f()
}
