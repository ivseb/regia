package audit

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/catalog"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/coverage"
	"regia/internal/modules/grc/evidence"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Pacchetto per l'audit: uno zip con
//   - LEGGIMI.txt: cosa contiene, quando è stato prodotto e lo SHA-256 di ogni file;
//   - copertura.json: cruscotto e copertura voce per voce, perimetro per perimetro;
//   - mappature.csv: requisito → perimetro → controllo → evidenza, una riga per legame;
//   - evidenze.csv: le evidenze con stato, validità, chi le ha validate e la firma;
//   - evidenze/<CHIAVE>/<file>: gli allegati delle evidenze (fino a 200 MB in tutto).

// FileSource apre un allegato per SHA-256 (collab.FileStore).
type FileSource interface {
	Open(sha string) (*os.File, error)
}

const maxPackFiles = 200 << 20

type hashedZip struct {
	z     *zip.Writer
	sums  []string
	stamp time.Time
}

func (h *hashedZip) create(name string) (io.Writer, func(), error) {
	w, err := h.z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: h.stamp})
	if err != nil {
		return nil, nil, err
	}
	sum := sha256.New()
	return io.MultiWriter(w, sum), func() { h.sums = append(h.sums, hex.EncodeToString(sum.Sum(nil))+"  "+name) }, nil
}

func (h *hashedZip) file(name string, body []byte) error {
	w, done, err := h.create(name)
	if err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	done()
	return nil
}

// packFilter restringe il pacchetto al perimetro e al periodo di un incarico di audit e aggiunge
// i suoi file (campioni, richieste, rilievi).
type packFilter struct {
	Controls map[string]bool
	From, To *time.Time
	Extra    map[string][]byte
	Header   string
}

func (f *packFilter) keepEvidence(ev *coverage.EvModel) bool {
	if f == nil || f.From == nil || f.To == nil {
		return true
	}
	return !ev.ValidFrom.After(f.To.AddDate(0, 0, 1)) && (ev.ValidUntil == nil || !ev.ValidUntil.Before(*f.From))
}

// WriteAuditPack scrive il pacchetto per l'audit (framework vuoto = tutte le normative abilitate).
func (s *Service) WriteAuditPack(ctx context.Context, tx pgx.Tx, actor engine.Actor, w io.Writer, framework string, files FileSource) error {
	return s.writeAuditPack(ctx, tx, actor, w, framework, files, nil)
}

// writeAuditPack compone lo zip passo per passo: copertura, mappature, evidenze, file dell'incarico, allegati, LEGGIMI.
func (s *Service) writeAuditPack(ctx context.Context, tx pgx.Tx, actor engine.Actor, w io.Writer, framework string, files FileSource, flt *packFilter) error {
	if err := core.RequireRead(actor); err != nil {
		return err
	}
	m, err := s.LoadModel(ctx, tx)
	if err != nil {
		return err
	}
	if framework != "" && !containsFw(m.Fws, framework) {
		return engine.InvalidParams("validation.grc.framework_disabled", "framework", map[string]any{"framework": framework}, "normativa %q non abilitata", framework)
	}
	d := m.DashboardFor(framework)
	covs, err := s.packCoverages(ctx, tx, actor, m, framework)
	if err != nil {
		return err
	}
	hz := &hashedZip{z: zip.NewWriter(w), stamp: m.Now}
	body, err := json.MarshalIndent(map[string]any{"generated_at": m.Now, "framework": framework, "dashboard": d, "coverage": covs}, "", "  ")
	if err != nil {
		return err
	}
	if err := hz.file("copertura.json", body); err != nil {
		return err
	}
	evs, evControls, err := writePackMappings(hz, m, framework, flt)
	if err != nil {
		return err
	}
	ids, manual, err := writePackEvidence(hz, m, evs, evControls)
	if err != nil {
		return err
	}
	if err := writePackExtra(hz, flt); err != nil {
		return err
	}
	skipped, err := writePackAttachments(ctx, tx, hz, files, manual)
	if err != nil {
		return err
	}
	if err := hz.file("LEGGIMI.txt", []byte(packReadme(m, d, framework, flt, hz.sums, skipped))); err != nil {
		return err
	}
	if err := hz.z.Close(); err != nil {
		return err
	}
	return core.Audited(ctx, tx, actor, "grc.audit_pack.export", "grc", "", map[string]any{"framework": framework, "evidence": len(ids)})
}

// packCoverages raccoglie la copertura voce per voce delle normative richieste, senza il cruscotto.
func (s *Service) packCoverages(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *coverage.Model, framework string) ([]*coverage.FrameworkCoverage, error) {
	covs := []*coverage.FrameworkCoverage{}
	for _, f := range m.Fws {
		if framework != "" && f.Key != framework {
			continue
		}
		fc, err := s.FrameworkCoverage(ctx, tx, actor, f.Key)
		if err != nil {
			return nil, err
		}
		fc.Dashboard = nil
		covs = append(covs, fc)
	}
	return covs, nil
}

// writePackMappings scrive mappature.csv e restituisce le evidenze incontrate con i controlli che le citano.
func writePackMappings(hz *hashedZip, m *coverage.Model, framework string, flt *packFilter) (map[string]*coverage.EvModel, map[string][]string, error) {
	evs := map[string]*coverage.EvModel{}
	evControls := map[string][]string{}
	mw, done, err := hz.create("mappature.csv")
	if err != nil {
		return nil, nil, err
	}
	_, _ = io.WriteString(mw, catalog.Bom)
	cw := csv.NewWriter(mw)
	cw.Comma = ';'
	_ = cw.Write([]string{"normativa", "riferimento", "titolo", "perimetro", "stato", "controllo", "titolo del controllo", "responsabile",
		"copertura", "efficacia", "evidenza", "tipo di evidenza", "valida fino al", "validata da", "firma"})
	for _, f := range m.Fws {
		if framework != "" && f.Key != framework {
			continue
		}
		for _, r := range f.Reqs {
			for _, p := range m.Pairs(r) {
				writePackPairRows(cw, m, f, r, p, flt, evs, evControls)
			}
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return nil, nil, err
	}
	done()
	return evs, evControls, nil
}

// writePackPairRows scrive le righe di un legame requisito-perimetro e annota le evidenze che passano il filtro.
func writePackPairRows(cw *csv.Writer, m *coverage.Model, f *coverage.FwModel, r *coverage.ReqModel, p *coverage.Pair, flt *packFilter, evs map[string]*coverage.EvModel, evControls map[string][]string) {
	sc := m.Scopes[p.Scope]
	scope := sc.Name
	if sc.Key != "" {
		scope = sc.Key + " " + sc.Name
	}
	base := []string{f.Key, r.Ref, r.Title, scope, coverage.StatusNames[p.Status]}
	if flt != nil && len(p.Controls) == 0 {
		return
	}
	if len(p.Controls) == 0 {
		_ = cw.Write(append(base, "", "", "", "", "", "", "", "", "", ""))
		return
	}
	for _, pc := range p.Controls {
		if flt != nil && !flt.Controls[pc.C.ID] {
			continue
		}
		cb := append(append([]string{}, base...), pc.C.Key, pc.C.Title, pc.C.Owner, pc.Coverage, core.EffectivenessNames[pc.C.Effectiveness])
		if len(pc.Evidence) == 0 {
			_ = cw.Write(append(cb, "", "", "", "", ""))
			continue
		}
		for _, ev := range pc.Evidence {
			if !flt.keepEvidence(ev) {
				continue
			}
			evs[ev.ID] = ev
			if !coverage.ContainsStr(evControls[ev.ID], pc.C.Key) {
				evControls[ev.ID] = append(evControls[ev.ID], pc.C.Key)
			}
			until := ""
			if ev.ValidUntil != nil {
				until = ev.ValidUntil.Format(time.DateOnly)
			}
			_ = cw.Write(append(cb, ev.Key, evidence.KindNamesEvidence[ev.Kind], until, ev.ValidatedBy, ev.Signature))
		}
	}
}

// writePackEvidence scrive evidenze.csv e restituisce gli id in ordine di chiave e quelli delle evidenze manuali.
func writePackEvidence(hz *hashedZip, m *coverage.Model, evs map[string]*coverage.EvModel, evControls map[string][]string) ([]string, []string, error) {
	ids := make([]string, 0, len(evs))
	for id := range evs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return evs[ids[i]].Key < evs[ids[j]].Key })
	ew, done, err := hz.create("evidenze.csv")
	if err != nil {
		return nil, nil, err
	}
	_, _ = io.WriteString(ew, catalog.Bom)
	cw := csv.NewWriter(ew)
	cw.Comma = ';'
	_ = cw.Write([]string{"evidenza", "titolo", "tipo", "perimetro", "stato", "valida dal", "valida fino al", "validata da", "validata il", "firma", "controlli"})
	manual := []string{}
	for _, id := range ids {
		ev := evs[id]
		ref := m.EvRef(ev)
		until, at := "", ""
		if ev.ValidUntil != nil {
			until = ev.ValidUntil.Format(time.DateOnly)
		}
		if ev.ValidatedAt != nil {
			at = ev.ValidatedAt.UTC().Format(time.RFC3339)
		}
		scope := ref.Scope.Name
		if ref.Scope.Key != "" {
			scope = ref.Scope.Key + " " + ref.Scope.Name
		}
		_ = cw.Write([]string{ev.Key, ev.Title, evidence.KindNamesEvidence[ev.Kind], scope, ref.Status, ev.ValidFrom.Format(time.DateOnly), until,
			ev.ValidatedBy, at, ev.Signature, strings.Join(evControls[id], ", ")})
		if !ev.Derived {
			manual = append(manual, id)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return nil, nil, err
	}
	done()
	return ids, manual, nil
}

// writePackExtra aggiunge allo zip i file propri dell'incarico, in ordine di nome.
func writePackExtra(hz *hashedZip, flt *packFilter) error {
	if flt == nil {
		return nil
	}
	names := make([]string, 0, len(flt.Extra))
	for n := range flt.Extra {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := hz.file(n, flt.Extra[n]); err != nil {
			return err
		}
	}
	return nil
}

// writePackAttachments copia gli allegati delle evidenze manuali e conta quelli saltati (troppo grandi o non disponibili).
func writePackAttachments(ctx context.Context, tx pgx.Tx, hz *hashedZip, files FileSource, manual []string) (int, error) {
	skipped := 0
	if files == nil || len(manual) == 0 {
		return skipped, nil
	}
	rows, err := grcsql.New(tx).PackAttachments(ctx, manual)
	if err != nil {
		return skipped, err
	}
	type att struct {
		key, name, sha string
		size           int64
	}
	list := make([]att, len(rows))
	for i, r := range rows {
		list[i] = att{key: sqlval.Deref(r.Ref), name: r.Name, sha: r.Sha, size: r.SizeBytes}
	}
	var total int64
	used := map[string]bool{}
	for _, a := range list {
		if total+a.size > maxPackFiles {
			skipped++
			continue
		}
		f, err := files.Open(a.sha)
		if err != nil {
			skipped++
			continue
		}
		name := path.Join("evidenze", a.key, safeName(a.name))
		for i := 2; used[name]; i++ {
			name = path.Join("evidenze", a.key, fmt.Sprintf("%d-%s", i, safeName(a.name)))
		}
		used[name] = true
		fw, done, err := hz.create(name)
		if err != nil {
			f.Close()
			return skipped, err
		}
		_, err = io.Copy(fw, f)
		f.Close()
		if err != nil {
			return skipped, err
		}
		done()
		total += a.size
	}
	return skipped, nil
}

// packReadme compone il LEGGIMI con il contenuto del pacchetto e gli SHA-256 dei file già scritti.
func packReadme(m *coverage.Model, d *coverage.Dashboard, framework string, flt *packFilter, sums []string, skipped int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Pacchetto per l'audit della conformità (Regia)\n\nProdotto il: %s\n", m.Now.UTC().Format(time.RFC3339))
	if framework != "" {
		fmt.Fprintf(&b, "Normativa: %s\n", framework)
	} else {
		b.WriteString("Normative: tutte quelle abilitate\n")
	}
	if flt != nil {
		b.WriteString(flt.Header)
	}
	for _, f := range d.Frameworks {
		fmt.Fprintf(&b, "- %s (%s), versione %s: copertura %d%% (%d su %d), senza controllo %d, controlli senza evidenza valida %d\n",
			f.Name, f.Key, f.Version, f.Percent, f.Covered, f.Applicable, f.WithoutControl, f.ControlsWithoutEvidence)
	}
	if flt != nil {
		b.WriteString("\nFile dell'incarico: campioni.csv (campioni con seme ed esiti), richieste.csv (richieste di evidenza), rilievi.csv\n")
	}
	b.WriteString("\nContenuto:\n- copertura.json: cruscotto e copertura voce per voce e perimetro per perimetro\n" +
		"- mappature.csv: requisito, perimetro, controllo ed evidenza, una riga per legame\n" +
		"- evidenze.csv: evidenze con stato, validità, chi le ha validate e firma (SHA-256 del contenuto, di chi firma e di quando)\n" +
		"- evidenze/<chiave>/: allegati delle evidenze\n")
	if skipped > 0 {
		fmt.Fprintf(&b, "\nAllegati non inclusi (oltre 200 MB o non disponibili): %d\n", skipped)
	}
	b.WriteString("\nSHA-256 dei file:\n")
	for _, s := range sums {
		b.WriteString(s + "\n")
	}
	return b.String()
}

func containsFw(fws []*coverage.FwModel, key string) bool {
	for _, f := range fws {
		if f.Key == key {
			return true
		}
	}
	return false
}

func safeName(n string) string {
	n = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < 32 {
			return '_'
		}
		return r
	}, n)
	n = strings.TrimLeft(n, ".")
	if n == "" {
		n = "file"
	}
	return n
}
