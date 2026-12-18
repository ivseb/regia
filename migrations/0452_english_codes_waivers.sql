-- Codici inglesi per il tipo di eccezione sulle vulnerabilità e per i tipi di richiesta delle classi di deroga,
-- anche nelle condizioni delle classi («tipo: piano_rimedio» diventa «tipo: remediation_plan»).

alter table vuln_exceptions drop constraint vuln_exceptions_kind_ck;
update vuln_exceptions set kind = case kind when 'eccezione' then 'exception' when 'piano_rimedio' then 'remediation_plan' else kind end;
alter table vuln_exceptions alter column kind set default 'exception';
alter table vuln_exceptions add constraint vuln_exceptions_kind_ck check (kind in ('exception', 'remediation_plan'));

alter table waiver_classes drop constraint waiver_classes_applies_to_set;
update waiver_classes set applies_to = array(select case x when 'requisito' then 'requirement' when 'vulnerabilita' then 'vulnerability'
    when 'piano_rimedio' then 'remediation_plan' else x end from unnest(applies_to) x);
update waiver_classes set condition = regexp_replace(regexp_replace(regexp_replace(condition,
    '\mpiano_rimedio\M', 'remediation_plan', 'g'), '\mvulnerabilita\M', 'vulnerability', 'g'), '\mrequisito\M', 'requirement', 'g')
  where condition ~ '\m(piano_rimedio|vulnerabilita|requisito)\M';
alter table waiver_classes add constraint waiver_classes_applies_to_set
  check (cardinality(applies_to) > 0 and applies_to <@ array['requirement', 'vulnerability', 'remediation_plan']);
