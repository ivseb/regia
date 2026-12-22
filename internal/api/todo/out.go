package todo

import "regia/internal/modules/projects"

// itemsOut è l'involucro «items» delle liste.
type itemsOut[T any] struct {
	Items []T `json:"items"`
}

func waitingOut(items []projects.Waiting) itemsOut[projects.Waiting] {
	return itemsOut[projects.Waiting]{Items: items}
}
