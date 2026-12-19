-- Quando è partito l'avviso di fine di un accesso d'emergenza ancora da riesaminare: una volta sola.
alter table emergency_accesses add column review_due_sent_at timestamptz;
