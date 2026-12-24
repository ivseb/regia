-- Di un segreto trovato nel codice conta soprattutto se funziona ancora: valido (il fornitore lo accetta), non valido, o
-- non si sa. valid_since: da quando si sa che funziona; valid_told_at: quando si è avvisato chi risponde dell'applicazione.
alter table findings
    add column validity text check (validity in ('valid', 'invalid', 'unknown')),
    add column valid_since timestamptz,
    add column valid_told_at timestamptz,
    -- L'immagine di base (nome:versione) che porta il problema: si corregge cambiando quella, non una libreria nostra.
    add column base_image text check (length(base_image) between 1 and 300);

create function findings_valid_since() returns trigger language plpgsql as $$
begin
    if new.validity = 'valid' then
        if tg_op = 'INSERT' or old.validity is distinct from 'valid' then
            new.valid_since := coalesce(new.valid_since, now());
            new.valid_told_at := null;
        end if;
    else
        new.valid_since := null;
        new.valid_told_at := null;
    end if;
    return new;
end $$;
create trigger findings_valid_since before insert or update of validity on findings for each row execute function findings_valid_since();
create index findings_valid_secrets on findings (tenant_id, application_element_id) where validity = 'valid';

alter table vuln_policy
    -- Giorni per revocare un segreto ancora valido, qualunque sia la sua casella nella tabella.
    add column secret_days int check (secret_days between 1 and 90),
    -- Un segreto ancora valido si può accettare come rischio, invece di revocarlo.
    add column valid_secret_waivers boolean not null default false;

-- La scadenza con anche i giorni dei segreti validi. La versione con sette parametri resta per chi non è ancora aggiornato.
create function vuln_deadlines(p_matrix jsonb, p_dora_percent integer, p_exposed_percent integer, p_exposure_field text, p_exposure_values text[],
    p_exploited_days integer, p_secret_days integer, p_service uuid)
returns table(finding_id uuid, vuln_key bigint, severity text, criticality text, owner_team_id uuid, due_at timestamptz, days integer)
language sql stable as $$
    select d.finding_id, d.vuln_key, d.severity, d.criticality, d.owner_team_id,
        case when s.due_at < d.due_at or d.due_at is null then coalesce(s.due_at, d.due_at) else d.due_at end,
        case when s.due_at < d.due_at or d.due_at is null then coalesce(s.days, d.days) else d.days end
    from vuln_deadlines(p_matrix, p_dora_percent, p_exposed_percent, p_exposure_field, p_exposure_values, p_exploited_days, p_service) d
    join findings f on f.id = d.finding_id
    left join lateral (select f.valid_since + p_secret_days * interval '1 day' as due_at, p_secret_days as days
        where f.validity = 'valid' and p_secret_days is not null) s on true
$$;
