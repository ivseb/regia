-- Due regole facoltative di una campagna, spente finché chi la gestisce non le accende. Valgono solo mentre la campagna è
-- aperta; le richieste con un obbligo normativo restano libere.
alter table demand_campaigns
    add column hold_submissions boolean not null default false,
    add column hold_budgets boolean not null default false;
comment on column demand_campaigns.hold_submissions is 'Le richieste si inviano solo nelle date della fase di raccolta';
comment on column demand_campaigns.hold_budgets is 'I budget delle richieste dell''anno vanno in approvazione solo dopo la chiusura della campagna';
