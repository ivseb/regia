-- Il ramo da cui viene un'analisi (develop, release/*, una pull request): le analisi dei rami
-- dicono cosa sta arrivando, senza pesare sui numeri degli ambienti. Vuoto = non detto.
alter table vuln_reports add column branch text not null default '';
create index vuln_reports_branch_idx on vuln_reports (tenant_id, service_id, branch, scanned_at desc) where branch <> '';
