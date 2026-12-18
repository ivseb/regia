-- Codici inglesi per la confidenza delle proposte dell'assistente. Le proposte di story sono immutabili:
-- il trigger si sospende solo per questo aggiornamento.

alter table impact_ai_proposals drop constraint impact_ai_proposals_confidence_check;
alter table story_ai_proposals drop constraint story_ai_proposals_confidence_check;
alter table test_case_ai_proposals drop constraint test_case_ai_proposals_confidence_check;
alter table questionnaire_ai_proposals drop constraint questionnaire_ai_proposals_confidence_check;

alter table story_ai_proposals disable trigger story_ai_proposals_immutable;
update impact_ai_proposals set confidence = case confidence when 'alta' then 'high' when 'media' then 'medium' else 'low' end;
update story_ai_proposals set confidence = case confidence when 'alta' then 'high' when 'media' then 'medium' else 'low' end;
update test_case_ai_proposals set confidence = case confidence when 'alta' then 'high' when 'media' then 'medium' else 'low' end;
update questionnaire_ai_proposals set confidence = case confidence
    when 'alta' then 'high' when 'media' then 'medium' when 'bassa' then 'low' else 'none' end;
alter table story_ai_proposals enable trigger story_ai_proposals_immutable;

alter table impact_ai_proposals add constraint impact_ai_proposals_confidence_check check (confidence in ('high', 'medium', 'low'));
alter table story_ai_proposals add constraint story_ai_proposals_confidence_check check (confidence in ('high', 'medium', 'low'));
alter table test_case_ai_proposals add constraint test_case_ai_proposals_confidence_check check (confidence in ('high', 'medium', 'low'));
alter table questionnaire_ai_proposals add constraint questionnaire_ai_proposals_confidence_check
  check (confidence in ('high', 'medium', 'low', 'none'));
