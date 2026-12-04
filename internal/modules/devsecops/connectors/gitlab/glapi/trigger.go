package glapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Operazioni (DevSecOps, passo 4): lo SHA del file della pipeline (blob_id) per la lista
// consentita della sicurezza, e l'avvio della pipeline con un token di trigger del progetto.
// L'avvio non si ripete da solo: l'idempotenza la garantisce Regia prima di chiamare.

// FileBlobID restituisce lo SHA del blob di un file a un ref.
func (c *Client) FileBlobID(ctx context.Context, project, file, ref string) (string, error) {
	var f struct {
		BlobID string `json:"blob_id"`
	}
	if err := c.Get(ctx, "/projects/"+esc(project)+"/repository/files/"+esc(file), url.Values{"ref": {ref}}, &f); err != nil {
		return "", err
	}
	if f.BlobID == "" {
		return "", fmt.Errorf("%s non è un file", file)
	}
	return f.BlobID, nil
}

// TriggeredPipeline è la pipeline avviata.
type TriggeredPipeline struct {
	ID     int64  `json:"id"`
	WebURL string `json:"web_url"`
	Status string `json:"status"`
}

// TriggerPipeline avvia la pipeline del progetto sul ref con il token di trigger e le variabili.
// Il token di trigger va nel corpo, non nelle intestazioni: il token di lettura non serve.
func (c *Client) TriggerPipeline(ctx context.Context, project, ref, triggerToken string, variables map[string]string) (*TriggeredPipeline, error) {
	form := url.Values{"token": {triggerToken}, "ref": {ref}}
	for k, v := range variables {
		form.Set("variables["+k+"]", v)
	}
	full := c.resolve("/projects/"+esc(project)+"/trigger/pipeline", nil)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, full, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "regia-connector")
	c.mu.Lock()
	c.requests++
	c.mu.Unlock()
	resp, err := c.o.HTTP.Do(req)
	if err != nil {
		return nil, networkError(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apiError(resp.StatusCode, pathOf(full), body)
	}
	var p TriggeredPipeline
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, fmt.Errorf("risposta di GitLab non leggibile (%s): %v", pathOf(full), err)
	}
	return &p, nil
}
