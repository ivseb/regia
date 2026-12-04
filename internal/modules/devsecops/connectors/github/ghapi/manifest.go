package ghapi

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

// ManifestApp è la App creata con il manifest, come la restituisce lo scambio del codice: i
// segreti (chiave privata e segreto del webhook) arrivano solo qui, una volta.
type ManifestApp struct {
	ID            int64  `json:"id"`
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	HTMLURL       string `json:"html_url"`
	PEM           string `json:"pem"`
	WebhookSecret string `json:"webhook_secret"`
	Owner         struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"owner"`
	Permissions map[string]string `json:"permissions"`
}

// AppID è l'identificativo della App come testo.
func (a ManifestApp) AppID() string { return strconv.FormatInt(a.ID, 10) }

// ConvertManifest scambia il codice monouso che GitHub manda al redirect del manifest con la App
// appena creata (POST /app-manifests/{code}/conversions, senza credenziali; il codice vale un'ora).
func (c *Client) ConvertManifest(ctx context.Context, code string) (*ManifestApp, error) {
	if code == "" || len(code) > 200 {
		return nil, errors.New("codice del manifest non valido")
	}
	var out ManifestApp
	if err := c.write(ctx, "POST", "/app-manifests/"+url.PathEscape(code)+"/conversions", map[string]any{}, &out); err != nil {
		return nil, err
	}
	if out.ID == 0 || out.PEM == "" {
		return nil, errors.New("GitHub non ha restituito la App creata")
	}
	if _, err := ParsePrivateKey(out.PEM); err != nil {
		return nil, err
	}
	return &out, nil
}
