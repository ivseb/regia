package governance

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Il formato iCalendar (RFC 5545) delle sedute: quello che leggono Outlook, Google e Apple. Le ore sono in UTC, così
// ogni programma le mostra nel fuso di chi guarda.

// defaultMeetingMinutes è la durata mostrata per una seduta che non l'ha indicata.
const defaultMeetingMinutes = 60

type icsEvent struct {
	id, body, title, location, link, url string
	at, created                          time.Time
	minutes                              *int32
	cancelled                            bool
}

// icsText protegge i caratteri che nel formato hanno un significato.
var icsText = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", "")

// writeICS compone il calendario. name è il nome che il programma mostra per l'intero calendario.
func writeICS(name string, now time.Time, events []icsEvent) []byte {
	var b strings.Builder
	line := func(s string) { foldICS(&b, s) }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Regia//Organi e sedute//IT")
	line("CALSCALE:GREGORIAN")
	line("METHOD:PUBLISH")
	line("X-WR-CALNAME:" + icsText.Replace(name))
	line("REFRESH-INTERVAL;VALUE=DURATION:PT1H")
	line("X-PUBLISHED-TTL:PT1H")
	for _, e := range events {
		e.write(line, now)
	}
	line("END:VCALENDAR")
	return []byte(b.String())
}

func (e icsEvent) write(line func(string), now time.Time) {
	const stamp = "20060102T150405Z"
	minutes := defaultMeetingMinutes
	if e.minutes != nil {
		minutes = int(*e.minutes)
	}
	place := e.location
	if place == "" {
		place = e.link
	}
	line("BEGIN:VEVENT")
	line("UID:" + e.id + "@regia")
	line("DTSTAMP:" + now.UTC().Format(stamp))
	line("CREATED:" + e.created.UTC().Format(stamp))
	line("DTSTART:" + e.at.UTC().Format(stamp))
	line("DTEND:" + e.at.Add(time.Duration(minutes)*time.Minute).UTC().Format(stamp))
	line("SUMMARY:" + icsText.Replace(e.summary()))
	if place != "" {
		line("LOCATION:" + icsText.Replace(place))
	}
	line("DESCRIPTION:" + icsText.Replace(strings.TrimSpace(e.body+"\n"+strings.TrimSpace(e.link+"\n"+e.url))))
	line("URL:" + e.url)
	if e.cancelled {
		line("STATUS:CANCELLED")
	} else {
		line("STATUS:CONFIRMED")
	}
	line("END:VEVENT")
}

// summary è il titolo della seduta, con il nome dell'organo se il titolo non lo dice già.
func (e icsEvent) summary() string {
	if e.title == "" {
		return e.body
	}
	if strings.Contains(strings.ToLower(e.title), strings.ToLower(e.body)) {
		return e.title
	}
	return e.body + " · " + e.title
}

// foldICS scrive una riga, spezzata ogni 75 byte senza tagliare un carattere a metà.
func foldICS(b *strings.Builder, s string) {
	const limit = 75
	width := 0
	for _, r := range s {
		n := utf8.RuneLen(r)
		if width+n > limit {
			b.WriteString("\r\n ")
			width = 1
		}
		b.WriteRune(r)
		width += n
	}
	b.WriteString("\r\n")
}
