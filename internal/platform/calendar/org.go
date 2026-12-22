package calendar

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Calendario aziendale (docs/development/company-calendar.md).
//
// Un Calendar dice quali giorni sono lavorativi: i giorni della settimana, le festività del
// paese (oggi solo l'Italia), e i giorni speciali aggiunti da chi configura: festività, santo
// patrono, chiusure aziendali (non lavorativi) e giorni lavorati in via eccezionale (lavorativi,
// anche di sabato). Senza configurazione vale Default, che si comporta come le funzioni del
// pacchetto: lunedì-venerdì, festività nazionali italiane.

// Tipi di giorno speciale.
const (
	KindHoliday = "holiday" // festività aggiunta (non lavorativa)
	KindPatron  = "patron"  // santo patrono (non lavorativo)
	KindClosure = "closure" // chiusura aziendale (non lavorativa)
	KindWorking = "working" // giorno lavorato in via eccezionale (lavorativo anche se la settimana lo esclude)
)

// Kinds: i tipi ammessi.
var Kinds = []string{KindHoliday, KindPatron, KindClosure, KindWorking}

// Limiti di validazione.
const (
	MaxDays    = 500
	MaxNameLen = 100
	maxSpan    = 366
)

// Special è un giorno o un periodo speciale. From e To sono inclusi. Con Yearly vale ogni anno
// (si usano mese e giorno di From e To; un periodo può scavalcare la fine dell'anno).
type Special struct {
	ID     string `json:"id,omitempty"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	From   string `json:"from"` // AAAA-MM-GG
	To     string `json:"to"`   // AAAA-MM-GG, vuoto = solo il giorno From
	Yearly bool   `json:"yearly"`

	from, to time.Time
}

// Calendar è un calendario lavorativo.
type Calendar struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Country: paese delle festività nazionali (codice a due lettere; oggi solo «IT»). Vuoto o
	// sconosciuto = nessuna festività nazionale: si aggiungono come giorni speciali.
	Country string `json:"country"`
	// National: usa le festività nazionali del paese.
	National bool `json:"national"`
	// Week: i giorni lavorativi della settimana, 1 = lunedì ... 7 = domenica.
	Week      []int     `json:"week"`
	IsDefault bool      `json:"is_default"`
	Days      []Special `json:"days"`
	UpdatedAt time.Time `json:"updated_at"`

	wd      [7]bool // per time.Weekday
	nominal int     // quanti giorni a settimana si lavora
	mu      sync.Mutex
	years   map[int]map[int]dayInfo // anno -> mese*100+giorno -> informazione
}

type dayInfo struct {
	kind, name string
}

// Default è il calendario di chi non configura niente: Italia, lunedì-venerdì, festività nazionali.
var Default = mustNew(&Calendar{Name: "Calendario aziendale", Country: "IT", National: true, Week: []int{1, 2, 3, 4, 5}, IsDefault: true})

func mustNew(c *Calendar) *Calendar {
	if err := c.Prepare(); err != nil {
		panic(err)
	}
	return c
}

// Validazione: gli errori hanno un campo e un messaggio in italiano; l'API li traduce.
type Problem struct {
	Field string
	Code  string
	Msg   string
}

// Error restituisce il messaggio, già in italiano; campo e codice servono all'API per tradurlo.
func (p *Problem) Error() string { return p.Msg }

func bad(field, code, format string, a ...any) error {
	return &Problem{Field: field, Code: code, Msg: fmt.Sprintf(format, a...)}
}

// Prepare valida il calendario, lo normalizza (giorni della settimana ordinati e senza doppioni,
// nomi puliti) e prepara le tabelle di consultazione. Va chiamato dopo aver riempito i campi.
func (c *Calendar) Prepare() error {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		return bad("name", "validation.calendar.name", "il calendario ha bisogno di un nome")
	}
	if utf8.RuneCountInString(c.Name) > MaxNameLen {
		return bad("name", "validation.calendar.name_long", "il nome è lungo al massimo %d caratteri", MaxNameLen)
	}
	c.Country = strings.ToUpper(strings.TrimSpace(c.Country))
	if len(c.Country) != 0 && len(c.Country) != 2 {
		return bad("country", "validation.calendar.country", "il paese è un codice di due lettere (per esempio IT)")
	}
	wd, err := c.normalizeWeek()
	if err != nil {
		return err
	}
	if len(c.Days) > MaxDays {
		return bad("days", "validation.calendar.days_many", "al massimo %d giorni speciali per calendario", MaxDays)
	}
	for i := range c.Days {
		if err := c.Days[i].normalize(); err != nil {
			return err
		}
	}
	c.wd = [7]bool{}
	c.nominal = 0
	for d, on := range wd {
		c.wd[d] = on
		if on {
			c.nominal++
		}
	}
	c.years = nil
	return nil
}

// normalizeWeek convalida i giorni lavorativi, li riordina senza doppioni e restituisce la tabella per giorno.
func (c *Calendar) normalizeWeek() ([7]bool, error) {
	var wd [7]bool
	n := 0
	for _, d := range c.Week {
		if d < 1 || d > 7 {
			return wd, bad("week", "validation.calendar.week", "i giorni della settimana vanno da 1 (lunedì) a 7 (domenica)")
		}
		i := d % 7 // 7 = domenica = time.Sunday (0)
		if !wd[i] {
			wd[i] = true
			n++
		}
	}
	if n == 0 {
		return wd, bad("week", "validation.calendar.week_empty", "scegli almeno un giorno lavorativo della settimana")
	}
	c.Week = c.Week[:0:0]
	for d := 1; d <= 7; d++ {
		if wd[d%7] {
			c.Week = append(c.Week, d)
		}
	}
	return wd, nil
}

// normalize convalida un giorno speciale e ne prepara le date interne.
func (s *Special) normalize() error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		return bad("days", "validation.calendar.day_name", "ogni giorno speciale ha bisogno di un nome")
	}
	if utf8.RuneCountInString(s.Name) > MaxNameLen {
		return bad("days", "validation.calendar.name_long", "il nome è lungo al massimo %d caratteri", MaxNameLen)
	}
	ok := false
	for _, k := range Kinds {
		ok = ok || s.Kind == k
	}
	if !ok {
		return bad("days", "validation.calendar.day_kind", "tipo di giorno non valido")
	}
	var err error
	if s.from, err = Parse(s.From); err != nil {
		return bad("days", "validation.calendar.day_date", "data non valida (AAAA-MM-GG)")
	}
	if strings.TrimSpace(s.To) == "" {
		s.To = s.From
	}
	if s.to, err = Parse(s.To); err != nil {
		return bad("days", "validation.calendar.day_date", "data non valida (AAAA-MM-GG)")
	}
	if s.to.Before(s.from) {
		return bad("days", "validation.calendar.day_order", "la data finale è prima di quella iniziale")
	}
	if s.from.Year() < 2000 || s.to.Year() > 2100 {
		return bad("days", "validation.calendar.day_year", "usa date tra il 2000 e il 2100")
	}
	if s.to.Sub(s.from) >= maxSpan*24*time.Hour || (s.Yearly && s.to.Sub(s.from) >= 365*24*time.Hour) {
		return bad("days", "validation.calendar.day_span", "un periodo dura al massimo un anno")
	}
	return nil
}

// Nominal: quanti giorni a settimana si lavora (5 con lunedì-venerdì). Le ore settimanali di una
// persona si dividono per questo numero per avere le ore di un giorno.
func (c *Calendar) Nominal() int {
	if c == nil {
		return Default.nominal
	}
	return c.nominal
}

// WeekDay dice se il giorno della settimana è lavorativo, a prescindere da festività e chiusure.
func (c *Calendar) WeekDay(t time.Time) bool {
	if c == nil {
		c = Default
	}
	return c.wd[t.Weekday()]
}

// special cerca il giorno speciale: un giorno lavorato in via eccezionale vince su tutto,
// poi chiusura, patrono, festività.
func (c *Calendar) special(t time.Time) (dayInfo, bool) {
	y, mo, d := t.UTC().Date()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.years == nil {
		c.years = map[int]map[int]dayInfo{}
	}
	m, ok := c.years[y]
	if !ok {
		m = c.expand(y)
		c.years[y] = m
	}
	v, ok := m[int(mo)*100+d]
	return v, ok
}

func rank(kind string) int {
	switch kind {
	case KindWorking:
		return 4
	case KindClosure:
		return 3
	case KindPatron:
		return 2
	}
	return 1
}

// expand mette in una tabella i giorni speciali di un anno.
func (c *Calendar) expand(y int) map[int]dayInfo {
	m := map[int]dayInfo{}
	put := func(day time.Time, s *Special) {
		if day.Year() != y {
			return
		}
		k := int(day.Month())*100 + day.Day()
		if old, ok := m[k]; !ok || rank(s.Kind) > rank(old.kind) {
			m[k] = dayInfo{kind: s.Kind, name: s.Name}
		}
	}
	for i := range c.Days {
		s := &c.Days[i]
		span := int(s.to.Sub(s.from).Hours()/24 + 0.5)
		if !s.Yearly {
			for j := 0; j <= span; j++ {
				put(s.from.AddDate(0, 0, j), s)
			}
			continue
		}
		// Ogni anno: il periodo che comincia l'anno prima può finire in questo.
		for _, sy := range []int{y - 1, y} {
			st := time.Date(sy, s.from.Month(), s.from.Day(), 0, 0, 0, 0, time.UTC)
			for j := 0; j <= span; j++ {
				put(st.AddDate(0, 0, j), s)
			}
		}
	}
	return m
}

func (c *Calendar) national(t time.Time) bool {
	if !c.National {
		return false
	}
	switch c.Country {
	case "IT":
		return nationalIT(t)
	}
	return false
}

// Why dice perché il giorno non è lavorativo, o se lo è: kind è «» (lavorativo), «weekend»
// (non è un giorno della settimana lavorativo), «national» (festività nazionale), oppure il tipo
// del giorno speciale (holiday, patron, closure); working per un giorno lavorato in via
// eccezionale. name è il nome del giorno speciale.
func (c *Calendar) Why(t time.Time) (kind, name string) {
	if c == nil {
		c = Default
	}
	if len(c.Days) > 0 {
		if s, ok := c.special(t); ok {
			if s.kind == KindWorking {
				return KindWorking, s.name
			}
			return s.kind, s.name
		}
	}
	if c.national(t) {
		return "national", ""
	}
	if !c.wd[t.Weekday()] {
		return "weekend", ""
	}
	return "", ""
}

// Holiday dice se il giorno è una festività o una chiusura (non lavorativo per il calendario,
// anche se cade fuori dalla settimana lavorativa).
func (c *Calendar) Holiday(t time.Time) bool {
	k, _ := c.Why(t)
	return k != "" && k != "weekend" && k != KindWorking
}

// Workday dice se il giorno è lavorativo.
func (c *Calendar) Workday(t time.Time) bool {
	if c == nil {
		c = Default
	}
	if len(c.Days) == 0 {
		return c.wd[t.Weekday()] && !c.national(t)
	}
	k, _ := c.Why(t)
	return k == "" || k == KindWorking
}

// NextWorkday restituisce il giorno stesso se lavorativo, altrimenti il primo lavorativo successivo.
func (c *Calendar) NextWorkday(t time.Time) time.Time {
	t = Day(t)
	for i := 0; !c.Workday(t) && i < 4000; i++ {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// EndAfter: ultimo giorno di un'attività che inizia il giorno start (portato al primo lavorativo)
// e dura n giorni lavorativi (almeno 1).
func (c *Calendar) EndAfter(start time.Time, n int) time.Time {
	if n < 1 {
		n = 1
	}
	t := c.NextWorkday(start)
	for n > 1 {
		t = t.AddDate(0, 0, 1)
		if c.Workday(t) {
			n--
		}
	}
	return t
}

// Workdays conta i giorni lavorativi da a a b inclusi (0 se b è prima di a).
func (c *Calendar) Workdays(a, b time.Time) int {
	a, b = Day(a), Day(b)
	n := 0
	for t := a; !t.After(b); t = t.AddDate(0, 0, 1) {
		if c.Workday(t) {
			n++
		}
	}
	return n
}

// AfterEnd è il primo giorno lavorativo dopo la fine di un'attività.
func (c *Calendar) AfterEnd(end time.Time) time.Time { return c.NextWorkday(Day(end).AddDate(0, 0, 1)) }

// AddWorkdays: il giorno lavorativo che cade n giorni lavorativi dopo t (t escluso). Con n <= 0
// restituisce t se è lavorativo, altrimenti il primo lavorativo successivo.
func (c *Calendar) AddWorkdays(t time.Time, n int) time.Time {
	t = Day(t)
	if n <= 0 {
		return c.NextWorkday(t)
	}
	for n > 0 {
		t = t.AddDate(0, 0, 1)
		if c.Workday(t) {
			n--
		}
	}
	return t
}

// Late conta i giorni lavorativi di ritardo di oggi rispetto alla scadenza (0 se non è scaduta).
func (c *Calendar) Late(due, today time.Time) int {
	due, today = Day(due), Day(today)
	if !today.After(due) {
		return 0
	}
	return c.Workdays(due.AddDate(0, 0, 1), today)
}

// Month: i giorni di un mese (anteprima) con il motivo per cui non sono lavorativi.
type MonthDay struct {
	Date    string `json:"date"`
	Weekday int    `json:"weekday"` // 1 = lunedì ... 7 = domenica
	Workday bool   `json:"workday"`
	Kind    string `json:"kind"` // vedi Why
	Name    string `json:"name"`
}

// Month dà i giorni del mese che contiene t.
func (c *Calendar) Month(t time.Time) []MonthDay {
	t = Day(t)
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	var out []MonthDay
	for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
		k, n := c.Why(d)
		wd := int(d.Weekday())
		if wd == 0 {
			wd = 7
		}
		out = append(out, MonthDay{Date: d.Format(time.DateOnly), Weekday: wd, Workday: c.Workday(d), Kind: k, Name: n})
	}
	return out
}

// ErrNoCalendar: il calendario non esiste.
var ErrNoCalendar = errors.New("calendario inesistente")
