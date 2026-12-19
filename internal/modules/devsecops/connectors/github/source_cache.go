package github

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"regia/internal/platform/secretbox"
)

// Ogni partizione è sostituibile. Il limite complessivo dei file finali è 8 MiB.
// Le parole originali, i percorsi e i corpi dei file non fanno parte del formato.
const (
	partitionCount    = 64
	partitionSize     = 32
	maxPartitionBytes = 128 << 10
	maxSymbols        = 256
	indexLifetime     = 24 * time.Hour
)

type sourceCache struct {
	dir string
	box *secretbox.Box
	now func() time.Time
	mu  sync.Mutex
}
type fingerprint struct {
	Key   [32]byte
	Until int64
	Size  uint16
}
type symbolWeight struct {
	ID    uint64
	Score float32
}

func partitionOf(key [32]byte) int { return int(key[0]) % partitionCount }

func (ix *sourceIndex) set(key [32]byte, entry symbolEntry) {
	i := partitionOf(key)
	bucket := ix.symbols[i]
	if bucket == nil {
		bucket = make(map[[32]byte]symbolEntry)
		ix.symbols[i] = bucket
	}
	if _, exists := bucket[key]; !exists && len(bucket) >= partitionSize {
		var oldest [32]byte
		var expiry time.Time
		for k, v := range bucket {
			if expiry.IsZero() || v.until.Before(expiry) {
				oldest = k
				expiry = v.until
			}
		}
		delete(bucket, oldest)
	}
	bucket[key] = entry
	ix.dirty[i] = true
}

func (ix *sourceIndex) initCache(o Options) {
	ix.disk = &sourceCache{dir: o.IndexDir, box: o.Box, now: o.Now}
	if o.IndexDir == "" {
		return
	}
	for i := range ix.symbols {
		name := ix.disk.name(i)
		_ = os.Remove(name + ".tmp")
		raw, err := readPartition(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			continue
		}
		data, err := o.Box.Open(raw, filepath.Base(name))
		if err != nil || !ix.restore(i, data) {
			_ = os.Remove(name)
			continue
		}
		ix.dirty[i] = false
	}
	ix.flush()
}

func readPartition(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxPartitionBytes+1))
}

func (ix *sourceIndex) restore(i int, data []byte) bool {
	in := bytes.NewReader(data)
	var entries []struct {
		f fingerprint
		v map[uint64]float32
	}
	for in.Len() > 0 {
		var f fingerprint
		if len(entries) >= partitionSize || binary.Read(in, binary.BigEndian, &f) != nil || f.Size > maxSymbols || partitionOf(f.Key) != i {
			return false
		}
		weights := make([]symbolWeight, int(f.Size))
		if binary.Read(in, binary.BigEndian, weights) != nil {
			return false
		}
		v := make(map[uint64]float32, len(weights))
		for _, w := range weights {
			v[w.ID] = w.Score
		}
		entries = append(entries, struct {
			f fingerprint
			v map[uint64]float32
		}{f, v})
	}
	for _, e := range entries {
		ix.set(e.f.Key, symbolEntry{e.v, time.Unix(e.f.Until, 0)})
	}
	return true
}

func (c *sourceCache) name(i int) string {
	return filepath.Join(c.dir, fmt.Sprintf("symbols-v1-%02d.bin", i))
}

// Il salvataggio avviene fuori dal percorso della risposta e non richiede il database.
// Una scrittura fallita si riprova al prossimo ciclo e non impedisce la lettura del codice.
func (ix *sourceIndex) flush() {
	d := ix.disk
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	for i := range ix.symbols {
		data, write := ix.snapshot(i, now)
		if write && d.dir != "" && d.store(i, data) != nil {
			ix.mu.Lock()
			ix.dirty[i] = true
			ix.mu.Unlock()
		}
	}
}

func (ix *sourceIndex) snapshot(i int, now time.Time) ([]byte, bool) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	bucket := ix.symbols[i]
	for k, v := range bucket {
		if !now.Before(v.until) {
			delete(bucket, k)
			ix.dirty[i] = true
		}
	}
	if !ix.dirty[i] {
		return nil, false
	}
	ix.dirty[i] = false
	if ix.disk.dir == "" {
		return nil, false
	}
	var out bytes.Buffer
	for k, v := range bucket {
		weights := make([]symbolWeight, 0, len(v.vector))
		for n, s := range v.vector {
			weights = append(weights, symbolWeight{n, s})
		}
		_ = binary.Write(&out, binary.BigEndian, fingerprint{k, v.until.Unix(), uint16(len(weights))})
		_ = binary.Write(&out, binary.BigEndian, weights)
	}
	return out.Bytes(), true
}

func (c *sourceCache) store(i int, data []byte) error {
	name := c.name(i)
	if len(data) == 0 {
		err := os.Remove(name)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(c.dir, 0700); err != nil {
		return err
	}
	sealed, err := c.box.Seal(data, filepath.Base(name))
	if err != nil {
		return err
	}
	if len(sealed) > maxPartitionBytes {
		return io.ErrShortBuffer
	}
	tmp := name + ".tmp"
	_ = os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	_, err = f.Write(sealed)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, name)
}

// Le impronte hanno senso soltanto nella stessa organizzazione e con la stessa delega.
func (ix *sourceIndex) numbers(scope string, words []string) map[uint64]float32 {
	vector := symbolVector(words)
	ids := make(map[uint64]float32, len(vector))
	for word, score := range vector {
		id := ix.disk.box.MAC("discovery.symbol.v1", []byte(scope+"\x00"+word))
		ids[binary.BigEndian.Uint64(id)] = float32(score)
	}
	return ids
}
