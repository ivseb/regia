-- Il grafo delle dipendenze dello SBOM, per dire se un pacchetto vulnerabile è diretto o
-- transitivo e chi lo porta. Prima si tenevano solo i componenti: il grafo (CycloneDX
-- «dependencies», SPDX «relationships») si scartava. Non si inventa nulla: le SBOM già ricevute
-- restano senza grafo (has_graph falso) finché la pipeline non le rimanda.
--
-- sbom_edges: «from dipende da to». from_component_id nullo è la radice, cioè il servizio stesso:
-- i componenti che hanno la radice come origine sono le dipendenze dirette.
-- sbom_components.scope: l'ambito dichiarato dallo SBOM (required, optional, excluded, oppure
-- development se il generatore lo segna come dipendenza di sviluppo). Vuoto se non lo dice.
alter table sboms add column has_graph boolean not null default false;
alter table sbom_components add column scope text;

create table sbom_edges (
  tenant_id uuid not null,
  sbom_id uuid not null,
  from_component_id uuid,
  to_component_id uuid not null,
  foreign key (tenant_id, sbom_id) references sboms (tenant_id, id) on delete cascade,
  foreign key (tenant_id, from_component_id) references components (tenant_id, id) on delete cascade,
  foreign key (tenant_id, to_component_id) references components (tenant_id, id) on delete cascade
);
create unique index sbom_edges_uq on sbom_edges (tenant_id, sbom_id, coalesce(from_component_id, '00000000-0000-0000-0000-000000000000'::uuid), to_component_id);
create index on sbom_edges (tenant_id, to_component_id);
select enable_tenant_rls('sbom_edges');
