package giteaapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// Le uniche chiamate che scrivono su Gitea (DevSecOps, passi 4 e 5): l'avvio di un workflow di
// Gitea Actions (workflow_dispatch, Gitea ≥ 1.23) e la pull request di Renovate (un branch nuovo
// con un commit, Gitea ≥ 1.20, e la pull request). Servono token con il permesso di scrittura sul
// repository. Nessuna di queste chiamate si ripete da sola dopo un errore del server.

// ErrNoWrite dice che il token non ha il permesso di scrivere.
var ErrNoWrite = errors.New("il token di Gitea non permette di scrivere nel repository: gli serve il permesso di scrittura sul repository")

// IsNoWrite dice se l'errore è la mancanza del permesso di scrittura.
func IsNoWrite(err error) bool { return errors.Is(err, ErrNoWrite) }

// write manda una scrittura: un 403 diventa ErrNoWrite.
func (c *Client) write(ctx context.Context, method, p string, body, dst any) error {
	err := c.Send(ctx, method, p, nil, body, dst)
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusForbidden {
		return fmt.Errorf("%w (%s)", ErrNoWrite, e.Path)
	}
	return err
}

// escPath codifica un percorso di file segmento per segmento (le «/» restano).
func escPath(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// Content è un file letto con /contents.
type Content struct {
	Type     string `json:"type"`
	Path     string `json:"path"`
	SHA      string `json:"sha"`
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
}

func (c *Client) content(ctx context.Context, repo, file, ref string) (*Content, error) {
	q := url.Values{}
	if ref != "" {
		q.Set("ref", ref)
	}
	var raw json.RawMessage
	if err := c.Get(ctx, repoPath(repo)+"/contents/"+escPath(file), q, &raw); err != nil {
		return nil, err
	}
	// Una cartella torna come elenco.
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '[' {
		return nil, fmt.Errorf("%s non è un file", file)
	}
	var f Content
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("risposta di Gitea non leggibile (%s): %v", file, err)
	}
	if f.Type != "file" || f.SHA == "" {
		return nil, fmt.Errorf("%s non è un file", file)
	}
	return &f, nil
}

// FileSHA legge lo SHA del blob di un file al ref.
func (c *Client) FileSHA(ctx context.Context, repo, file, ref string) (string, error) {
	f, err := c.content(ctx, repo, file, ref)
	if err != nil {
		return "", err
	}
	return f.SHA, nil
}

// File legge il contenuto e lo SHA di un file al ref.
func (c *Client) File(ctx context.Context, repo, file, ref string) ([]byte, string, error) {
	f, err := c.content(ctx, repo, file, ref)
	if err != nil {
		return nil, "", err
	}
	if f.Encoding != "" && f.Encoding != "base64" {
		return nil, "", fmt.Errorf("%s: codifica %q non gestita", file, f.Encoding)
	}
	b, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "").Replace(f.Content))
	if err != nil {
		return nil, "", fmt.Errorf("%s: contenuto non leggibile: %v", file, err)
	}
	return b, f.SHA, nil
}

// FileOrNil è File, con nil (e nessun errore) se il file non c'è.
func (c *Client) FileOrNil(ctx context.Context, repo, file, ref string) ([]byte, string, error) {
	b, sha, err := c.File(ctx, repo, file, ref)
	if IsNotFound(err) {
		return nil, "", nil
	}
	return b, sha, err
}

// DispatchWorkflow avvia un workflow di Gitea Actions (il nome del file, per esempio
// regia-rescan.yml) sul ref, con gli input indicati. Gitea risponde 204 senza l'esecuzione.
func (c *Client) DispatchWorkflow(ctx context.Context, repo, workflow, ref string, inputs map[string]string) error {
	if inputs == nil {
		inputs = map[string]string{}
	}
	return c.write(ctx, http.MethodPost, repoPath(repo)+"/actions/workflows/"+esc(path.Base(workflow))+"/dispatches",
		map[string]any{"ref": ref, "inputs": inputs}, nil)
}

// FileChange è un file da scrivere con ChangeFiles: operation create o update (con lo sha del
// file sostituito), content in chiaro (lo codifica ChangeFiles).
type FileChange struct {
	Operation string
	Path      string
	Content   []byte
	SHA       string
}

// ChangeFiles crea newBranch da branch e vi scrive i file con un solo commit.
func (c *Client) ChangeFiles(ctx context.Context, repo, branch, newBranch, message string, files []FileChange) error {
	type file struct {
		Operation string `json:"operation"`
		Path      string `json:"path"`
		Content   string `json:"content"`
		SHA       string `json:"sha,omitempty"`
	}
	fs := make([]file, len(files))
	for i, f := range files {
		fs[i] = file{Operation: f.Operation, Path: f.Path, Content: base64.StdEncoding.EncodeToString(f.Content), SHA: f.SHA}
	}
	return c.write(ctx, http.MethodPost, repoPath(repo)+"/contents",
		map[string]any{"branch": branch, "new_branch": newBranch, "message": message, "files": fs}, nil)
}

// Pull è una pull request appena aperta.
type Pull struct {
	Number  int    `json:"number"`
	HTMLURL string `json:"html_url"`
}

// CreatePull apre una pull request da head verso base.
func (c *Client) CreatePull(ctx context.Context, repo, title, head, base, body string) (*Pull, error) {
	var p Pull
	if err := c.write(ctx, http.MethodPost, repoPath(repo)+"/pulls",
		map[string]any{"title": title, "head": head, "base": base, "body": body}, &p); err != nil {
		return nil, err
	}
	return &p, nil
}
