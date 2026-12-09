-- Responsabile dei requisiti: «element» (come sempre: il responsabile del progetto o del work package) oppure
-- «catalog_team» (il responsabile del team verificatore della voce del catalogo, come il verificatore).
alter table requirement_settings add column owner_from text not null default 'element'
  check (owner_from in ('element', 'catalog_team'));
