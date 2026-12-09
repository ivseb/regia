-- Le regole di derivazione dei questionari e le prescrizioni che generano possono contenere il
-- testo intero di una voce di catalogo: il limite passa da 2000 a 10000 caratteri, come per il
-- testo del requisito e della voce di catalogo (requirements/catalog.go, requirement.go).
alter table review_prescriptions drop constraint review_prescriptions_text_check;
alter table review_prescriptions add constraint review_prescriptions_text_check check (length(text) between 1 and 10000);
alter table review_requirement_proposals drop constraint review_requirement_proposals_text_check;
alter table review_requirement_proposals add constraint review_requirement_proposals_text_check check (length(text) between 1 and 10000);
