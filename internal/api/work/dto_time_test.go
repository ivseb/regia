package work

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/work"
)

// Il JSON atteso è quello che producevano le mappe: stesse chiavi, liste vuote come [] e valori assenti come null.
func TestTimeResponsesJSON(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"copy", timesheetCopyResponse{Copied: 0}, `{"copied":0,"timesheet":null}`},
		{"pending", pendingWeeksResponse{Items: []work.PendingWeek{}}, `{"items":[]}`},
		{"last", lastBulkResponse{}, `{"last":null}`},
		{"teams", teamsResponse{Items: []work.TeamView{}}, `{"items":[]}`},
		{"absences", absencesResponse{Items: []work.Absence{}}, `{"items":[]}`},
		{"spaces", spacesResponse{Items: []work.TeamSpace{}, TeamsWithoutSpace: []work.TeamWithoutSpace{}}, `{"items":[],"teams_without_space":[]}`},
		{"logged", loggedTimeResponse{ID: "a", Costed: true}, `{"id":"a","costed":true,"time":null}`},
		{"mine", myWorkResponse{Items: []work.MyItem{}, Plan: []work.PlanItem{}}, `{"items":[],"plan":[]}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}
