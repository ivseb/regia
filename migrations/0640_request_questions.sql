-- Le cose da decidere su una richiesta, ciascuna con chi risponde. Restano aperte finché qualcuno risponde: nascono dal
-- documento di una Discovery o si aggiungono a mano. who è chi risponde a parole («Finanza»); member_id quando è una persona
-- dell'organizzazione, che allora riceve l'avviso.
create table request_questions (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    element_id uuid not null,
    question text not null check (length(question) between 1 and 600),
    who text not null default '' check (length(who) <= 200),
    member_id uuid,
    asked_by uuid,
    asked_at timestamptz not null default now(),
    answer text check (length(answer) between 1 and 2000),
    answered_by uuid,
    answered_at timestamptz,
    check ((answer is null) = (answered_at is null)),
    primary key (tenant_id, id),
    foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, member_id) references members(tenant_id, id),
    foreign key (tenant_id, asked_by) references members(tenant_id, id),
    foreign key (tenant_id, answered_by) references members(tenant_id, id)
);
create index request_questions_element on request_questions (tenant_id, element_id, asked_at);
create index request_questions_member on request_questions (tenant_id, member_id) where member_id is not null;
create index request_questions_asked on request_questions (tenant_id, asked_by) where asked_by is not null;
create index request_questions_answered on request_questions (tenant_id, answered_by) where answered_by is not null;
select enable_tenant_rls('request_questions');
grant select, insert, update, delete on request_questions to mytrack_app;
