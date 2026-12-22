package ghapi

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Limiti di un archivio: oltre archiveBytes compressi si smette; i file più grandi di archiveFile si saltano.
const (
	archiveBytes = 400 << 20
	archiveFile  = 256 << 10
)

// Archive legge i file di un commit da un solo archivio, senza scriverli su disco. each riceve i percorsi dalla
// radice del repository; want sceglie quali leggere.
func (c *Client) Archive(ctx context.Context, repo, commit string, want func(string) bool, each func(string, []byte) error) error {
	p, err := repoPath(repo)
	if err != nil {
		return err
	}
	auth, err := c.authorization(ctx, false)
	if err != nil {
		return err
	}
	resp, err := c.sendWith(ctx, c.signedDownloads(), http.MethodGet, c.resolve(p+"/tarball/"+esc(commit), nil), auth, "application/vnd.github+json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return ReadArchive(resp.Body, want, each)
}

// ReadArchive legge un tar.gz di GitHub: ogni percorso comincia con una cartella che porta il nome del repository e
// del commit, che si toglie. Collegamenti e sottomoduli si saltano.
func ReadArchive(r io.Reader, want func(string) bool, each func(string, []byte) error) error {
	limited := &io.LimitedReader{R: r, N: archiveBytes}
	zr, err := gzip.NewReader(limited)
	if err != nil {
		return fmt.Errorf("archivio non leggibile: %w", err)
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			if limited.N <= 0 {
				return errors.New("archivio più grande del limite")
			}
			return fmt.Errorf("archivio interrotto: %w", err)
		}
		_, name, ok := strings.Cut(h.Name, "/")
		if !ok || h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > archiveFile || !want(name) {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return fmt.Errorf("archivio interrotto: %w", err)
		}
		if err := each(name, b); err != nil {
			return err
		}
	}
}
