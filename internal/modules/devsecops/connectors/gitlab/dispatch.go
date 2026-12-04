package gitlab

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

// Operazioni (DevSecOps, passo 4; internal/modules/devsecops/ops.go): lo SHA del file della
// pipeline si legge con il token di lettura dell'integrazione; l'avvio usa solo il token di
// trigger dell'azione (la credenziale di avvio), mai quello di lettura. Il ref e il file vengono
// dal catalogo di Regia; le variabili portano i dati presi da Regia (REGIA_OPERATION, CVE…).

func (s *Service) opsIntegration(ctx context.Context, tenantID, integrationID string) (*Integration, secrets, error) {
	var it *Integration
	var sec secrets
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, sec, err = s.load(ctx, tx, integrationID)
		return err
	})
	if err != nil {
		return nil, secrets{}, err
	}
	if !it.Active {
		return nil, secrets{}, &Error{Status: 409, Code: "integration.inactive", Msg: "l'integrazione GitLab è spenta"}
	}
	return it, sec, nil
}

// PipelineFileSHA legge lo SHA del blob del file della pipeline nel progetto, al ref.
func (s *Service) PipelineFileSHA(ctx context.Context, tenantID, integrationID, project, file, ref string) (string, error) {
	it, sec, err := s.opsIntegration(ctx, tenantID, integrationID)
	if err != nil {
		return "", err
	}
	cl, err := s.client(it.Config, sec)
	if err != nil {
		return "", err
	}
	return cl.FileBlobID(ctx, project, file, ref)
}

// TriggerPipeline avvia la pipeline con il token di trigger: restituisce identificativo e link.
func (s *Service) TriggerPipeline(ctx context.Context, tenantID, integrationID, project, ref, token string, inputs map[string]string) (string, string, error) {
	if strings.TrimSpace(token) == "" {
		return "", "", errors.New("manca la credenziale di avvio")
	}
	it, _, err := s.opsIntegration(ctx, tenantID, integrationID)
	if err != nil {
		return "", "", err
	}
	// Il client porta il token di trigger solo per costruirsi: TriggerPipeline lo manda nel corpo.
	cl, err := s.client(it.Config, secrets{Token: token})
	if err != nil {
		return "", "", err
	}
	vars := map[string]string{}
	for k, v := range inputs {
		name := strings.ToUpper(k)
		if !strings.HasPrefix(name, "REGIA_") {
			name = "REGIA_" + name
		}
		vars[name] = v
	}
	p, err := cl.TriggerPipeline(ctx, project, ref, token, vars)
	if err != nil {
		return "", "", err
	}
	id := ""
	if p.ID > 0 {
		id = strconv.FormatInt(p.ID, 10)
	}
	return id, p.WebURL, nil
}
