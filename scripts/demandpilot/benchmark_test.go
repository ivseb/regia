package pilot_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Una sola transazione, gli stessi parametri e una prima lettura fuori misura
// evitano che una variante paghi da sola l'apertura della connessione.
func BenchmarkQueries(b *testing.B) {
	f := prepare(b, pgx.ReadOnly)
	ctx := b.Context()
	for _, m := range methods {
		b.Run(m.name+"/Estimate", func(b *testing.B) {
			measure(b, func() error { _, err := m.estimate(ctx, f.tx, f.id); return err })
		})
		b.Run(m.name+"/Search", func(b *testing.B) {
			measure(b, func() error { _, err := m.search(ctx, f.tx, "a", 2, nil); return err })
		})
		b.Run(m.name+"/Visible", func(b *testing.B) {
			measure(b, func() error { _, err := m.visible(ctx, f.tx, f.ref); return err })
		})
	}
}

func measure(b *testing.B, read func() error) {
	if err := read(); err != nil {
		b.Fatal(err)
	}
	times := make([]time.Duration, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range times {
		start := time.Now()
		if err := read(); err != nil {
			b.Fatal(err)
		}
		times[i] = time.Since(start)
	}
	b.StopTimer()
	slices.Sort(times)
	b.ReportMetric(float64(times[(95*b.N-1)/100].Nanoseconds())/1000, "µs/p95")
}
