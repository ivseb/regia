-- Correggere le ore di una settimana approvata senza passare dall'amministrazione (terza ondata di
-- correzioni di usabilità, G2).
--
-- Chi ha registrato le ore chiede la correzione con un motivo: la richiesta resta sulla settimana
-- approvata finché chi l'ha approvata (o il referente del team, o chi amministra il tempo) la
-- riapre o la lascia chiusa. Riaperta, la settimana torna in bozza: la persona corregge e la
-- reinvia, e la correzione passa da una nuova approvazione. Tutto finisce nel registro.

alter table timesheets
  add column correction_reason text,
  add column correction_requested_at timestamptz;
