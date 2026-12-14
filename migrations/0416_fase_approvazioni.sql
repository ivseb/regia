-- Il titolo è modificabile. Per scegliere la politica si conserva invece la
-- fase originale del modello o del piano, anche se la voce viene spostata.
alter table plan_phases add column gate_context text;
