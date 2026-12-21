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

func checkBase(base string, stored limits, current *report) ([]transfer, error) {
	ref, err := registryRef(base)
	if err != nil || ref == "" {
		return nil, err
	}
	data, err := exec.Command("git", "show", ref+":"+listFile).Output()
	if err != nil {
		return nil, err
	}
	var previous limits
	if err = json.Unmarshal(data, &previous); err != nil {
		return nil, err
	}
	if stored.within(previous) == nil && current.Limits.within(previous) == nil {
		return nil, nil
	}
	old, err := apiAt(ref)
	if err != nil {
		return nil, err
	}
	moves := old.transfers(current.api)
	if err = checkTransfers(previous, stored, current.Limits, moves); err != nil {
		return nil, fmt.Errorf("rispetto a %s: %w", ref, err)
	}
	return moves, nil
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
func apiAt(ref string) (inventory, error) {
	data, err := exec.Command("git", "archive", "--format=tar", ref, "--", apiRoot).Output()
	if err != nil {
		return inventory{}, fmt.Errorf("lettura dei sorgenti di %s: %w", ref, err)
	}
	return readAPIArchive(bytes.NewReader(data))
}

func readAPIArchive(reader io.Reader) (inventory, error) {
	tr := tar.NewReader(reader)
	r := report{Packages: map[string]size{}, Limits: limits{}}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return r.api, nil
		}
		if err != nil {
			return inventory{}, err
		}
		if hdr.Typeflag != tar.TypeReg || !strings.HasSuffix(hdr.Name, ".go") || strings.HasSuffix(hdr.Name, "_test.go") {
			continue
		}
		src, err := io.ReadAll(tr)
		if err != nil {
			return inventory{}, err
		}
		if err := r.inspect(hdr.Name, src); err != nil {
			return inventory{}, err
		}
	}
}
