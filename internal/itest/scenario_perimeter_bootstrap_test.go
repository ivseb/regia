//go:build devtools

package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

// S10: un'organizzazione nuova senza struttura configurata ha una sola unità (la società) e ogni persona
// vi appartiene con il ruolo d'appartenenza «Collaboratore», così si lavora senza configurare nulla.
func TestScenarioNewTenantHasSingleCompanyUnit(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("boot-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Company: true, Slug: slug, Name: "Organizzazione nuova", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"anna", "bruno"} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword}); err != nil {
			t.Fatal(err)
		}
	}
	// Le persone dei fornitori restano fuori dalla società: il loro perimetro sono le applicazioni affidate.
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "acme@" + slug + ".test", Name: "Acme", Password: testPassword, MemberType: "supplier"}); err != nil {
		t.Fatal(err)
	}
	var units, companies int
	if err := d.Owner.QueryRow(ctx, `select count(*), count(*) filter (where kind = 'company' and parent_id is null) from org_units where tenant_id = $1`, ten.TenantID).Scan(&units, &companies); err != nil {
		t.Fatal(err)
	}
	if units != 1 || companies != 1 {
		t.Fatalf("l'organizzazione nuova deve avere solo la società in cima: %d unità, di cui %d società", units, companies)
	}
	var memberRole string
	var inside, members int
	if err := d.Owner.QueryRow(ctx, `select coalesce((select r.key from roles r where r.id = u.member_role_id), ''),
		(select count(*) from unit_members x where x.tenant_id = u.tenant_id and x.unit_id = u.id),
		(select count(*) from members m where m.tenant_id = u.tenant_id and m.status = 'active' and m.member_type = 'standard')
		from org_units u where u.tenant_id = $1`, ten.TenantID).Scan(&memberRole, &inside, &members); err != nil {
		t.Fatal(err)
	}
	if memberRole != "company_member" || inside != members || members != 3 {
		t.Fatalf("ruolo d'appartenenza %q; %d persone nella società su %d attive", memberRole, inside, members)
	}
}
