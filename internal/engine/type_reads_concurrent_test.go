package engine

import (
	"slices"
	"sync"
	"testing"
)

func TestRegistrazioneTipiConcorrente(t *testing.T) {
	const key, perm = "test_registrazione_concorrente", "test.read"
	ProtectType(key, perm)
	t.Cleanup(func() {
		typeReadsMu.Lock()
		defer typeReadsMu.Unlock()
		delete(typeReads, key)
	})
	reader := Actor{Person: true}
	granted := Actor{Person: true, Permissions: []string{perm}}
	admin := Actor{Person: true, Permissions: []string{permTenantAdminKey}}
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
				for _, a := range []Actor{reader, granted, admin, {}} {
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
