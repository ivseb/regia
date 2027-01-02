-- Un tipo di valutazione può non avere nessuno che decide: vale l'esito che il questionario calcola dalle risposte.
-- I tipi che ci sono già restano com'erano.
alter table review_types drop constraint review_types_deciders_check;
alter table review_types add constraint review_types_deciders_check check (deciders in ('team', 'lead', 'answers'));

-- Com'è andata la chiusura dalle risposte di questa valutazione. Vuoto = la decide una persona. 'pending' dura quanto
-- l'invio; 'closed' = si è chiusa da sola; gli altri valori dicono perché la esamina lo stesso il team. Sta sulla
-- valutazione e non si ricava dal tipo, perché chi decide si può cambiare dopo.
alter table ext_review add column answers_close text
    check (answers_close in ('pending', 'closed', 'missing', 'no_score', 'no_outcome', 'directives', 'no_directives', 'blocked'));
