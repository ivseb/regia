-- Sopra la soglia uno spostamento di budget lo può decidere anche la finanza, non solo un organo: le organizzazioni senza
-- comitati non avevano chi indicare.
alter table finance_settings drop constraint finance_settings_transfer_body_kind_check;
alter table finance_settings add constraint finance_settings_transfer_body_kind_check
    check (transfer_body_kind in ('investment_committee', 'steering', 'architecture_board', 'cab', 'other', 'finance'));
