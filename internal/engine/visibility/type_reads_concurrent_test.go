package visibility

import (
	"slices"
	"sync"
	"testing"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
)

func TestConcurrentTypeRegistration(t *testing.T) {
	const key, perm = "test_registrazione_concorrente", "test.read"
	ProtectType(key, perm)
	t.Cleanup(func() {
		typeReadsMu.Lock()
		defer typeReadsMu.Unlock()
		delete(typeReads, key)
	})
	reader := core.Actor{Person: true}
	granted := core.Actor{Person: true, Permissions: []string{perm}}
	admin := core.Actor{Person: true, Permissions: []string{config.PermTenantAdminKey}}
	var wg sync.WaitGroup
	// Le dichiarazioni dei moduli si ripetono per ogni nuova organizzazione.
	for range 4 {
		wg.Go(func() {
			for range 300 {
				ProtectType(key, perm)
			}
		})
		wg.Go(func() {
			for range 300 {
				if ReadPermissionOf(key) != perm || !slices.Contains(ProtectedTypes(), key) {
					t.Error("tipo non registrato")
					return
				}
				for _, a := range []core.Actor{reader, granted, admin, {}} {
					wantHidden := a.Person && len(a.Permissions) == 0
					hidden := !CanReadType(a, key)
					if hidden != wantHidden || slices.Contains(HiddenTypes(a), key) != wantHidden {
						t.Errorf("lettura incoerente durante la registrazione, permessi %v", a.Permissions)
						return
					}
				}
			}
		})
	}
	wg.Wait()
}
