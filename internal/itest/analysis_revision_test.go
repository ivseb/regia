//go:build devtools

package itest

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/db"
)

func TestAnalysisRevisionFromDelivery(t *testing.T) {
	e := newGHEnv(t)
	i, _ := e.setup()
	repo := e.repos(i)["esempio/ordini-api"]["id"].(string)
	ctx := context.Background()
	d := needDB(t)
	err := d.InTenant(ctx, e.ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		const setup = `with service as (
 insert into services(tenant_id,name,application_element_id,repository,provider)
 select tenant_id,service_name,application_element_id,full_name,'github' from connector_repositories where id=$1 returning id
 ), env as (
 insert into environments(tenant_id,name,is_production) values(app_tenant(),'TestPrimary',true) returning id
 ), rel as (
 insert into releases(tenant_id,service_id,environment_id,version,commit,released_at,payload_sha256)
 select app_tenant(),s.id,e.id,'v1',repeat('a',40),now(),'example' from service s,env e returning *
 ), branch as (
 insert into branches(tenant_id,service_id,ref,last_at,commit)
 select app_tenant(),id,'feature/PRJ-42-abc',now(),repeat('b',40) from service
 ), report as (
 insert into vuln_reports(tenant_id,service_id,version,scanner,scanned_at,counts)
 select app_tenant(),id,'v1','scanner',now(),'{}' from service returning id
 ), finding as (
 insert into findings(tenant_id,service_id,fingerprint,source,severity,cve)
 select app_tenant(),id,'example','scanner','high','CVE-2000-0001' from service returning id
 ), link as (
 insert into vuln_report_findings(tenant_id,report_id,finding_id)
 select app_tenant(),report.id,finding.id from report,finding
 )
 insert into deployments(tenant_id,environment_id,service_id,release_id,version,status,started_at)
 select app_tenant(),environment_id,service_id,id,version,'succeeded',now() from rel`
		if _, err := tx.Exec(ctx, setup, repo); err != nil {
			return err
		}
		for _, test := range []struct{ mode, value, env, want string }{
			{"release", "v1", "", "a"}, {"release", "v1", "other", ""}, {"production", "", "TestPrimary", "a"},
			{"vulnerability", "CVE-2000-0001", "", "a"}, {"vulnerability", "CVE-2000-0002", "", ""},
			{"project", "PRJ-42", "", "b"}, {"project", "PRJ-4", "", ""},
		} {
			sha, err := devsecops.AnalysisRevision(ctx, tx, repo, test.mode, test.value, test.env)
			if err != nil || sha != strings.Repeat(test.want, 40) {
				return fmt.Errorf("case %v: %s %v", test, sha, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
