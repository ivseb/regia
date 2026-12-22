//go:build devtools

package bench

import (
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Result è l'esito di uno scenario.
type Result struct {
	Name     string
	Count    int
	Errors   int
	P50, P95 time.Duration
	P99, Max time.Duration
	First    time.Duration // prima chiamata, a freddo
	Budget   time.Duration
	FirstErr string
}

// OK dice se lo scenario passa: nessun errore e 95° percentile entro il budget dello scenario.
func (r Result) OK() bool { return r.Errors == 0 && r.P95 <= r.Budget }

// Report è l'esito della misura.
type Report struct {
	Results    []Result
	Throughput float64
	MaxRSSMB   float64
	Duration   time.Duration
}

// loadStats raccoglie le latenze, gli errori e la memoria massima del server durante il carico.
type loadStats struct {
	mu       sync.Mutex
	lat      map[string][]time.Duration
	errs     map[string]int
	firstErr map[string]string
	rss      float64
}

// record registra l'esito di una chiamata: la latenza se è riuscita, altrimenti l'errore.
func (st *loadStats) record(name string, d time.Duration, err error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if err != nil {
		st.errs[name]++
		if st.firstErr[name] == "" {
			st.firstErr[name] = err.Error()
		}
		return
	}
	st.lat[name] = append(st.lat[name], d)
}

// watchRSS legge ogni mezzo secondo la memoria del processo del server e tiene il massimo, fino a stop.
func (st *loadStats) watchRSS(pid int, stop <-chan struct{}) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
			if err == nil {
				if kb, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil && kb/1024 > st.rss {
					st.mu.Lock()
					st.rss = kb / 1024
					st.mu.Unlock()
				}
			}
		}
	}
}

// report calcola percentili e totali di ogni scenario dalle misure raccolte.
func (st *loadStats) report(scs []scenario, cold map[string]time.Duration, elapsed time.Duration) *Report {
	rep := &Report{Duration: elapsed, MaxRSSMB: st.rss}
	n := 0
	for _, s := range scs {
		d := st.lat[s.name]
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
		pct := func(p float64) time.Duration {
			if len(d) == 0 {
				return 0
			}
			return d[min(len(d)-1, int(float64(len(d))*p))]
		}
		res := Result{Name: s.name, Count: len(d), Errors: st.errs[s.name], Budget: s.budget, FirstErr: st.firstErr[s.name], First: cold[s.name],
			P50: pct(0.50), P95: pct(0.95), P99: pct(0.99)}
		if len(d) > 0 {
			res.Max = d[len(d)-1]
		}
		n += len(d)
		rep.Results = append(rep.Results, res)
	}
	rep.Throughput = float64(n) / elapsed.Seconds()
	return rep
}

// Print scrive il report in forma di tabella.
func (r *Report) Print(w io.Writer) bool {
	ok := true
	fmt.Fprintf(w, "%-32s %7s %6s %9s %9s %9s %9s %9s %8s  %s\n", "scenario", "n", "errori", "p50", "p95", "p99", "max", "primo", "budget", "esito")
	for _, x := range r.Results {
		esito := "OK"
		if !x.OK() {
			esito, ok = "FUORI BUDGET", false
		}
		fmt.Fprintf(w, "%-32s %7d %6d %9s %9s %9s %9s %9s %8s  %s\n", x.Name, x.Count, x.Errors,
			ms(x.P50), ms(x.P95), ms(x.P99), ms(x.Max), ms(x.First), ms(x.Budget), esito)
		if x.FirstErr != "" {
			fmt.Fprintf(w, "    primo errore: %.200s\n", x.FirstErr)
		}
	}
	fmt.Fprintf(w, "\nrichieste al secondo: %.0f in %s", r.Throughput, r.Duration.Round(time.Second))
	if r.MaxRSSMB > 0 {
		fmt.Fprintf(w, " · memoria massima del server: %.1f MB (budget 50 MB)", r.MaxRSSMB)
		if r.MaxRSSMB > 50 {
			ok = false
		}
	}
	fmt.Fprintln(w)
	return ok
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000) }
