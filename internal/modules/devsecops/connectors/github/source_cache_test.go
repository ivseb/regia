package github

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/secretbox"
)

func TestSourceCacheRestartIsolationAndExpiry(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	opts := Options{IndexDir: dir, Box: secretbox.Random(), Now: func() time.Time { return now }}
	const file = "internal/billing/invoice.go"
	const body = "func RecalculatePremium() {}"
	target := SourceTarget{Repository: "billing", Name: "example/billing", Revision: "first"}
	query := func(s *Service, tenant, blob string) *discoverySource {
		src := &discoverySource{sha: "one", blobs: map[string]string{file: blob}, paths: []string{file}, read: func(string) ([]byte, error) { return []byte(body), nil }}
		s.prepareIndex(src, tenant, target, []string{"premium"})
		return src
	}
	svc := New(opts)
	src := query(svc, "tenant-a", "blob")
	if _, err := src.read(file); err != nil {
		t.Fatal(err)
	}
	svc.index.flush()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	name := entries[0].Name()
	path := filepath.Join(dir, name)
	sealed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := opts.Box.Open(sealed, name)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"tenant-a", "billing", "invoice.go", "premium", "recalculate", body, "blob"} {
		if bytes.Contains(bytes.ToLower(raw), []byte(strings.ToLower(s))) {
			t.Fatal("text in numeric index")
		}
	}
	t.Logf("partition: %d bytes for one file", len(sealed))
	after := New(opts)
	if len(query(after, "tenant-a", "blob").hints) != 1 {
		t.Fatal("lost unchanged file")
	}
	if len(query(after, "tenant-b", "blob").hints) != 0 || len(query(after, "tenant-a", "next").hints) != 0 {
		t.Fatal("incorrect scope")
	}
	target.Revision = "second"
	if len(query(after, "tenant-a", "blob").hints) != 0 {
		t.Fatal("previous authorization reused")
	}
	now = now.Add(indexLifetime + time.Minute)
	after.index.flush()
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expired partition")
	}
}

func TestSourceCacheSpaceAndCorruption(t *testing.T) {
	dir := t.TempDir()
	opts := Options{IndexDir: dir, Box: secretbox.Random()}
	svc := New(opts)
	ix := &svc.index
	vector := make(map[uint64]float32)
	for i := range maxSymbols {
		vector[uint64(i)] = 1
	}
	for i := range partitionCount {
		for n := range partitionSize + 1 {
			ix.set([32]byte{byte(i), byte(n)}, symbolEntry{vector, time.Now().Add(indexLifetime)})
		}
		if len(ix.symbols[i]) != partitionSize {
			t.Fatal("eviction failed")
		}
	}
	ix.flush()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != partitionCount {
		t.Fatal(err, len(entries))
	}
	var size int64
	for _, f := range entries {
		info, err := f.Info()
		if err != nil || info.Size() > maxPartitionBytes || info.Mode().Perm()&0077 != 0 {
			t.Fatal(f.Name())
		}
		size += info.Size()
	}
	t.Logf("full cache: %d bytes, %d files", size, len(entries))
	if err := os.WriteFile(ix.disk.name(0), []byte("incomplete"), 0600); err != nil {
		t.Fatal(err)
	}
	fresh := New(opts)
	if len(fresh.index.symbols[0]) != 0 || len(fresh.index.symbols[1]) != partitionSize {
		t.Fatal("corrupt partition not isolated")
	}
}

func TestSourceCacheMemoryOnly(t *testing.T) {
	s := New(Options{})
	s.index.remember("isolated", [32]byte{1}, []byte("func Sum(){}"))
	s.index.flush()
	if s.index.disk.dir != "" || len(s.index.symbols[1]) != 1 {
		t.Fatal("unexpected state")
	}
}
