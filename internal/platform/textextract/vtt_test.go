package textextract

import (
	"strings"
	"testing"
)

func TestVTTJoinsTurnsOfTheSameSpeaker(t *testing.T) {
	src := "WEBVTT\r\n\r\n1\r\n00:00:01.000 --> 00:00:03.000\r\n<v Luca Ferri>Il criterio</v>\r\n\r\n2\r\n00:00:03.000 --> 00:00:05.000\r\n<v Luca Ferri>non &egrave; scritto.</v>\r\n\r\n" +
		"NOTE commento\r\n\r\n01:02:05.000 --> 01:02:06.000 align:start\r\n<v Marta>Chi decide?</v>\r\n\r\n02:10.500 --> 02:11.000\r\nSenza nome\r\n"
	want := "[00:00:01] Luca Ferri: Il criterio non è scritto.\n[01:02:05] Marta: Chi decide?\n[02:10] Senza nome"
	if got := Extract(strings.NewReader(src), "call.vtt", "text/vtt", 0); got != want {
		t.Fatalf("ottenuto:\n%s\natteso:\n%s", got, want)
	}
}
