-- L'unità responsabile di un asset si indicava solo in Architettura: la scheda restava senza unità e chi la guida non
-- trovava l'asset tra le cose della sua unità. Da qui in poi le due cambiano insieme; questi sono gli asset già censiti.
update elements e set unit_id = a.owner_unit_id
from ext_logical_asset a
where a.tenant_id = e.tenant_id and a.element_id = e.id and e.unit_id is null and a.owner_unit_id is not null;
