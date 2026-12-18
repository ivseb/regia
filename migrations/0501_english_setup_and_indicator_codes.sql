-- Codici inglesi per i modelli di avvio e gli organi che portano («sdlc_regolato» diventa
-- «regulated_sdlc», «comitato_investimenti» diventa «investment_committee»), per il tipo di organo del
-- CAB ristretto («cab_emergenza» resta solo come «cab_emergency») e per le misure degli indicatori
-- definite nel nucleo con i loro parametri («vulnerabilita_aperte» con «gravita» diventa
-- «open_vulnerabilities» con «severity»).

create temporary table setup_key_map (it text primary key, en text not null) on commit drop;
insert into setup_key_map (it, en) values
  ('banca_assicurazione', 'bank_insurance'),
  ('persona_sola', 'solo_person'),
  ('demand_snello', 'lean_demand'),
  ('sdlc_regolato', 'regulated_sdlc'),
  ('demand_progetto', 'demand_to_project'),
  ('pmi', 'sme'),
  ('pa', 'public_sector'),
  ('consulente', 'consultant');

update setup_applied_models a set model = m.en from setup_key_map m where a.model = m.it;
update setup_applied_models a set key = m.en from setup_key_map m where a.kind = 'model' and a.key = m.it;

create temporary table setup_body_map (it text primary key, en text not null) on commit drop;
insert into setup_body_map (it, en) values
  ('rischi_ict', 'ict_risk'),
  ('sicurezza_info', 'info_security'),
  ('architetture', 'architecture'),
  ('modifiche_cab', 'change_cab'),
  ('comitato_investimenti', 'investment_committee'),
  ('cab_ristretto', 'emergency_cab'),
  ('comitato_rischi', 'risk_committee');

update setup_applied_models a set key = m.en from setup_body_map m
 where a.kind = 'body' and a.key = m.it
   and not exists (select 1 from setup_applied_models b where b.tenant_id = a.tenant_id and b.kind = 'body' and b.key = m.en);

update governance_bodies set kind = 'cab_emergency' where kind = 'cab_emergenza';

-- Misura e parametri di un riferimento {"measure": ..., "params": {...}} di un indicatore.
create function pg_temp.ind_ref(j jsonb) returns jsonb language plpgsql stable as $$
declare
  m text := j ->> 'measure';
  p jsonb := coalesce(j -> 'params', '{}');
  r record;
begin
  if j is null or jsonb_typeof(j) <> 'object' then
    return j;
  end if;
  if m = 'vulnerabilita_aperte' then
    m := 'open_vulnerabilities';
  elsif m = 'progetti_fuori_tolleranza' then
    m := 'projects_out_of_tolerance';
  elsif m = 'test_sicurezza_scaduti' then
    m := 'overdue_security_tests';
  else
    return j;
  end if;
  for r in select * from (values ('gravita', 'severity'), ('ambiti', 'areas'), ('tutti', 'all'), ('tipi', 'kinds'),
      ('richiedenti', 'requiring'), ('mai_fatti', 'never_done')) as t(it, en) loop
    if p ? r.it then
      p := (p - r.it) || jsonb_build_object(r.en, p -> r.it);
    end if;
  end loop;
  return j || jsonb_build_object('measure', m, 'params', p);
end
$$;

update indicators set numerator = pg_temp.ind_ref(numerator), denominator = pg_temp.ind_ref(denominator)
 where numerator <> pg_temp.ind_ref(numerator) or denominator is distinct from pg_temp.ind_ref(denominator);
