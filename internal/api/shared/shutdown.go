package shared

// CloseImports ferma le esecuzioni in background (restano interrotte e si riprendono).
func (s *State) CloseImports() {
	if s.Importer != nil {
		s.Importer.Close()
	}
}
