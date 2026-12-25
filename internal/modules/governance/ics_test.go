package governance

import (
	"strings"
	"testing"
	"time"
)

func TestICSCalendar(t *testing.T) {
	at, minutes := time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC), int32(90)
	out := string(writeICS("Regia", at, []icsEvent{
		{id: "m1", body: "Comitato rischi", title: "Rischi; costi, tempi\nBEGIN:VEVENT", location: "Sala Nera", url: "https://regia.example/m1", at: at, created: at, minutes: &minutes},
		{id: "m2", body: "Design Authority", title: "Seduta del Design Authority", link: "https://meet.example/x", at: at, created: at, cancelled: true},
	}))
	for _, want := range []string{
		"UID:m1@regia\r\n", "DTSTART:20270105T090000Z\r\n", "DTEND:20270105T103000Z\r\n",
		"SUMMARY:Comitato rischi · Rischi\\; costi\\, tempi\\nBEGIN:VEVENT\r\n", "LOCATION:Sala Nera\r\n",
		"SUMMARY:Seduta del Design Authority\r\n", "LOCATION:https://meet.example/x\r\n", "DTEND:20270105T100000Z\r\n", "STATUS:CANCELLED\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if n := strings.Count(out, "\r\nBEGIN:VEVENT\r\n"); n != 2 {
		t.Errorf("a title added an event: %d", n)
	}
}

func TestICSFoldsLongLines(t *testing.T) {
	long := strings.Repeat("perché ", 60)
	out := string(writeICS("Regia", time.Now(), []icsEvent{{id: "m", body: long, title: ""}}))
	for _, l := range strings.Split(out, "\r\n") {
		if len(l) > 75 {
			t.Errorf("%d bytes: %s", len(l), l)
		}
	}
	if !strings.Contains(strings.ReplaceAll(out, "\r\n ", ""), "SUMMARY:"+long) {
		t.Error("the text changed when folded")
	}
}
