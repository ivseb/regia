package coverage

// ScopeTargets traduce un perimetro nell'elemento e nell'unità organizzativa a cui un'evidenza si lega.
func ScopeTargets(sc Scope) (el, ou *string) {
	switch sc.Kind {
	case "legal_entity":
		return nil, &sc.ID
	case "application", "process":
		return &sc.ID, nil
	}
	return nil, nil
}
