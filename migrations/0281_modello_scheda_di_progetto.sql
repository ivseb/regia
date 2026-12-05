-- Modello di pagina «Scheda di progetto» (simulazione Voltaria, G16): la documentazione di un progetto in
-- una pagina, che nasce dalla scheda «Documenti» del progetto. Si aggiunge ai modelli comuni a tutti gli
-- spazi delle organizzazioni che li hanno già (quelle nuove lo ricevono dalla creazione). Il testo è lo
-- stesso di ProjectSheetBody (internal/modules/knowledge/scheda_progetto.go).
insert into kb_templates (tenant_id, id, space_id, key, name, description, body, controlled, review_months, ordinal)
select t.tenant_id, gen_random_uuid(), null, 'scheda_progetto', 'Scheda di progetto',
       'La documentazione di un progetto in una pagina: obiettivo, perimetro, persone, piano, budget, rischi, decisioni e stato.',
       $body$> [!NOTA] La scheda è il punto di partenza di chi arriva sul progetto: tienila breve e aggiornala quando cambia qualcosa di importante.

## Obiettivo e benefici attesi
Perché si fa il progetto e quali benefici si misurano a fine lavori.

{{obiettivo}}

## Perimetro
### Dentro
-

### Fuori
-

## Persone e ruoli
{{persone}}

## Piano e milestone
{{milestone}}

## Budget
{{budget}}

## Rischi e dipendenze
-

## Decisioni
| data | decisione | chi ha deciso |
|---|---|---|
| | | |

## Stato
Dove siamo, che cosa blocca, che cosa serve da chi legge.
$body$, false, null,
       (select coalesce(max(x.ordinal), 0) + 10 from kb_templates x where x.tenant_id = t.tenant_id and x.space_id is null)
from (select distinct tenant_id from kb_templates where space_id is null) t
where not exists (select 1 from kb_templates k where k.tenant_id = t.tenant_id and k.space_id is null and k.key = 'scheda_progetto');
