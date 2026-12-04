package ghapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
)

// Operazioni (DevSecOps, passo 4): Regia legge lo SHA del file del workflow, per la lista
// consentita della sicurezza, e avvia il workflow con l'evento workflow_dispatch. L'avvio non è
// idempotente su GitHub: l'idempotenza la garantisce Regia prima di chiamare, e questa
// chiamata non si ripete da sola.

// FileSHA restituisce lo SHA del blob di un file a un ref, senza scaricarne il contenuto.
func (c *Client) FileSHA(ctx context.Context, full, file, ref string) (string, error) {
	p, err := repoPath(full)
	if err != nil {
		return "", err
	}
	var f Content
	if err := c.Get(ctx, p+"/contents/"+escPath(file), url.Values{"ref": {ref}}, &f); err != nil {
		return "", err
	}
	if f.Type != "file" || f.SHA == "" {
		return "", fmt.Errorf("%s non è un file", file)
	}
	return f.SHA, nil
}

// DispatchWorkflow avvia il workflow (il nome del file in .github/workflows) sul ref, con gli
// input indicati. GitHub risponde 204 senza l'identificativo dell'esecuzione.
func (c *Client) DispatchWorkflow(ctx context.Context, full, workflow, ref string, inputs map[string]string) error {
	p, err := repoPath(full)
	if err != nil {
		return err
	}
	if inputs == nil {
		inputs = map[string]string{}
	}
	return c.write(ctx, http.MethodPost, p+"/actions/workflows/"+esc(path.Base(workflow))+"/dispatches", map[string]any{"ref": ref, "inputs": inputs}, nil)
}
