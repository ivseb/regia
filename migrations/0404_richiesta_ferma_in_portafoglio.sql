-- La richiesta si ferma dopo l'ingresso in portafoglio, tranne il budget.
--
-- È una scelta dell'organizzazione (impostazioni del demand): quando è accesa, da quando la richiesta è in
-- portafoglio titolo, descrizione, campi, dati della domanda e aree toccate non si cambiano più; il perimetro lo
-- cambia una change request del progetto. Restano il budget, i commenti, gli allegati, gli osservatori e i ruoli.
-- Vuota = mai impostata (vale come spenta): così un modello di avvio la accende solo se nessuno ha già scelto.
alter table demand_settings add column freeze_after_portfolio boolean;
