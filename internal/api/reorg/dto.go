package reorg

import "regia/internal/modules/reorg"

type reorgList struct {
	Items []reorg.Reorg `json:"items"`
}

type savedReorg struct {
	ID string `json:"id"`
}

type scheduledReorg struct {
	Status string `json:"status"`
}
