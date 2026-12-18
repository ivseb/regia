-- Codici inglesi per il tipo di assenza.

alter table member_absences drop constraint member_absences_kind_check;
update member_absences set kind = case kind
    when 'ferie' then 'vacation' when 'malattia' then 'sick' when 'permesso' then 'leave' else 'other' end;
alter table member_absences alter column kind set default 'vacation';
alter table member_absences add constraint member_absences_kind_check check (kind in ('vacation', 'sick', 'leave', 'other'));
