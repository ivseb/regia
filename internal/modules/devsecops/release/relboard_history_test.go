package release

import (
	"testing"

	"regia/internal/modules/devsecops/devboard"
)

func TestReleaseBoardReplacement(t *testing.T) {
	b := devboard.BoardService{ID: "gateway", Name: "Gateway", Running: []devboard.BoardRun{
		{Env: "prod", Production: true, Version: "3.9.0", ReleaseID: "new", Digest: "new"},
		{Env: "QA", Version: "3.10.0", Digest: "old"},
	}}
	v := devboard.BoardVersion{ID: "old", Version: "3.10.0", State: "published", Digest: "old"}
	if got := ComponentOf(&b, v, false); len(got.Replaced) != 0 || len(got.Installed) != 0 {
		t.Fatalf("nessun arrivo precedente %+v", got)
	}
	v.RecordedEnvs = []string{"prod"}
	got := ComponentOf(&b, v, false)
	if len(got.Installed) != 0 || len(got.Elsewhere) != 1 || got.Elsewhere[0] != "QA" || len(got.Replaced) != 1 || got.Replaced[0].ReleaseID != "new" || got.Replaced[0].Version != "3.9.0" {
		t.Fatalf("arrivo riuscito e sostituito %+v", got)
	}
	b.Running[0].Version = v.Version
	if got = ComponentOf(&b, v, false); len(got.Replaced) != 1 || len(got.Installed) > 0 {
		t.Fatalf("tag riutilizzato con digest differente %+v", got)
	}
	b.Running[0].Digest = v.Digest
	if got = ComponentOf(&b, v, false); len(got.Replaced) != 0 || len(got.Installed) != 1 {
		t.Fatalf("versione corrente %+v", got)
	}
}
