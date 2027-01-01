-- Perché una riorganizzazione programmata non si è potuta applicare alla sua data: resta programmata e si riprova,
-- ma il motivo si legge nell'elenco e chi l'ha programmata riceve un avviso solo.
alter table org_reorgs
    add column failed_at timestamp with time zone,
    add column failure_code text,
    add column failure_detail text,
    add constraint org_reorgs_failure_check check ((failed_at is null) = (failure_code is null) and (failed_at is null) = (failure_detail is null));
