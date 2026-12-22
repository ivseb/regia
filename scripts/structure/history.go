package main

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Se la base della richiesta precede il registro, usa il primo registro
// versionato nel ramo. La prima introduzione locale non ha predecessori.
func registryRef(base string) (string, error) {
	if base == "" {
		base = "HEAD"
	}
	names, err := exec.Command("git", "ls-tree", "--name-only", base, "--", listFile).Output()
	if err != nil {
		return "", fmt.Errorf("base %q non leggibile: %w", base, err)
	}
	if len(names) > 0 {
		return base, nil
	}
	commits, err := exec.Command("git", "log", "--reverse", "--diff-filter=A", "--format=%H", base+"..HEAD", "--", listFile).Output()
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(string(commits), "\n")
	return first, nil
}

func checkBase(base string, stored limits, current *report) ([]transfer, func(l, target limits) limits, error) {
	same := func(l, _ limits) limits { return l }
	ref, err := registryRef(base)
	if err != nil || ref == "" {
		return nil, same, err
	}
	data, err := exec.Command("git", "show", ref+":"+listFile).Output()
	if err != nil {
		return nil, same, err
	}
	var previous limits
	if err = json.Unmarshal(data, &previous); err != nil {
		return nil, same, err
	}
	old, err := sourceAt(ref)
	if err != nil {
		return nil, same, err
	}
	// Il registro della base può avere contato in altro modo gli import fra aree
	// (i file che importano, tipi compresi) e le mappe (anche nelle firme): il confronto usa i
	// sorgenti della base, ricontati come oggi.
	for _, group := range []string{"moduleImports", "maps"} {
		previous[group] = old.Limits[group]
	}
	split := splitFamily(old, current)
	if err = current.sqlInventory().rehomed(split).within(old.sqlInventory()); err != nil {
		return nil, same, err
	}
	// Un modulo diviso in sottopacchetti porta con sé i propri massimi.
	// Un modulo diviso in sottopacchetti porta con sé i propri massimi, nella
	// misura in cui il registro che si controlla li richiede.
	inherit := func(l, target limits) limits {
		return l.inherited(split, target, old.moduleUses, current.moduleUses)
	}
	if stored.within(previous) == nil && current.Limits.within(previous) == nil {
		return nil, inherit, nil
	}
	moves := old.api.transfers(current.api)
	for _, target := range []limits{stored, current.Limits} {
		if err = checkTransfers(inherit(previous, target), target, target, moves); err != nil {
			return nil, inherit, fmt.Errorf("rispetto a %s: %w", ref, err)
		}
	}
	return moves, inherit, nil
}

// Un aumento a mano nel registro non deve bastare, nemmeno con -update.
func checkTransfers(previous, stored, current limits, moves []transfer) error {
	for _, target := range []limits{stored, current} {
		if err := target.within(previous.adjusted(target, moves)); err != nil {
			return err
		}
	}
	return nil
}

// I nomi e le mappe di partenza provengono dai sorgenti della stessa revisione
// Git del registro, senza affidarsi alle euristiche di somiglianza dei diff.
func sourceAt(ref string) (*report, error) {
	data, err := exec.Command("git", "archive", "--format=tar", ref, "--", ":(glob)cmd/**/*.go", ":(glob)internal/**/*.go", ":(glob)migrations/**/*.go").Output()
	if err != nil {
		return nil, fmt.Errorf("lettura dei sorgenti di %s: %w", ref, err)
	}
	return readSourceArchive(bytes.NewReader(data))
}

func readSourceArchive(reader io.Reader) (*report, error) {
	tr := tar.NewReader(reader)
	r := newReport()
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return r, nil
		}
		if err != nil {
			return nil, err
		}
		// Le prove entrano per gli import fra aree: inspect non ne legge altro.
		if hdr.Typeflag != tar.TypeReg || !strings.HasSuffix(hdr.Name, ".go") {
			continue
		}
		src, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		if err := r.inspect(hdr.Name, src); err != nil {
			return nil, err
		}
	}
}
