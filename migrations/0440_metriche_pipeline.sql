-- Le durate mancanti restano ignote. La causa di una riconsegna è un
-- riferimento dichiarato dalla fonte, distinto da un incidente causato.
alter table check_runs add column duration_ms bigint check(duration_ms>0);
alter table deployments add column rework_for text;
create index gate_decisions_stream on gate_decisions(tenant_id,service_id,environment,version,created_at desc);
