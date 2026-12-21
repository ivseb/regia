package devsecops

import (
	"net/http"
	"strconv"
	"strings"

	"regia/internal/modules/devsecops"
)

func historyPage(r *http.Request) *devsecops.HistoryPage {
	q := r.URL.Query()
	if !q.Has("limit") && !q.Has("offset") {
		return nil
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	return &devsecops.HistoryPage{Limit: limit, Offset: offset, Search: strings.TrimSpace(q.Get("search"))}
}

func historyResult(items any, p *devsecops.HistoryPage) map[string]any {
	result := map[string]any{"items": items}
	if p != nil {
		result["page"] = p
	}
	return result
}
