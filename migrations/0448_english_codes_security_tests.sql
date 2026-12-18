-- Codici inglesi per tipo ed esito dei test di sicurezza, anche dove compaiono nelle regole dei cancelli
-- e nella fonte dei rilievi registrati a mano.

alter table ext_security_test drop constraint ext_security_test_kind_check;
alter table ext_security_test drop constraint ext_security_test_outcome_check;
alter table sectest_cadence drop constraint sectest_cadence_kind_check;
alter table sectest_notices drop constraint sectest_notices_kind_check;

update ext_security_test set kind = 'code_review' where kind = 'revisione_codice';
update sectest_cadence set kind = 'code_review' where kind = 'revisione_codice';
update sectest_notices set kind = 'code_review' where kind = 'revisione_codice';
update ext_security_test set outcome = case outcome
    when 'superato' then 'passed' when 'superato_con_rilievi' then 'passed_with_findings' when 'non_superato' then 'failed' end
  where outcome in ('superato', 'superato_con_rilievi', 'non_superato');

alter table ext_security_test add constraint ext_security_test_kind_check check (kind in ('pentest', 'dast', 'code_review', 'audit'));
alter table sectest_cadence add constraint sectest_cadence_kind_check check (kind in ('pentest', 'dast', 'code_review', 'audit'));
alter table sectest_notices add constraint sectest_notices_kind_check check (kind in ('pentest', 'dast', 'code_review', 'audit'));
alter table ext_security_test add constraint ext_security_test_outcome_check
  check (outcome is null or outcome in ('passed', 'passed_with_findings', 'failed'));

update gate_policies set rules = replace(rules::text, '"revisione_codice"', '"code_review"')::jsonb
  where rules::text like '%"revisione_codice"%';
update gate_policy_versions set rules = replace(rules::text, '"revisione_codice"', '"code_review"')::jsonb
  where rules::text like '%"revisione_codice"%';
update findings set source = 'manual:code_review' where source = 'manual:revisione_codice';
