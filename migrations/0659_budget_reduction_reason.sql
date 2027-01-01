-- Perché chi ha dato l'ultima firma ha approvato meno di quanto presentato: lo leggono chi ha preparato il budget, chi ha
-- chiesto il lavoro e chi lo guida. Le riduzioni già fatte restano senza motivo.
alter table budgets add column reduction_reason text;
