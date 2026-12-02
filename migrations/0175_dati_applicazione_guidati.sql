-- «Dati» dell'applicazione come scelta guidata (verifica di usabilità, G32).
--
-- Il campo era testo libero e la Vista DPO lo leggeva per parole chiave: «Anagrafica clienti», «PII»,
-- «biometrici» o «giudiziari» non contavano come dati personali. Ora si sceglie da un elenco
-- (personali, particolari, giudiziari, finanziari, credenziali, nessuno) e si salva come elenco delle
-- chiavi separate da ", ", nell'ordine qui sotto (internal/modules/architecture/datakinds.go).
--
-- Qui si traducono i valori di prima con le stesse parole chiave di ParseDataKinds. Un valore che
-- non si riconosce resta com'è: la scheda lo mostra «da rivedere» finché qualcuno non sceglie i tipi.

with src as (
  select tenant_id, element_id, lower(data_classification) as t
  from ext_application
  where data_classification is not null and btrim(data_classification) <> ''
), kw as (
  select tenant_id, element_id,
    t ~ '(nessun|senza|non|no|none|not)[a-z]*\s+(dato\s+|dati\s+)?(personal|pii)' as neg,
    t ~ 'personal|anagraf|(^|[^a-z])pii([^a-z]|$)' as personali,
    t ~ 'particolar|sanitar|salute|health|special|biometric|genetic' as particolari,
    t ~ 'giudiziar|penal|criminal|judicial' as giudiziari,
    t ~ 'finanziar|financial|pagament|payment|bancar|iban|(^|[^a-z])pci([^a-z]|$)' as finanziari,
    t ~ 'credenzial|credential|password|segret|secret' as credenziali,
    t ~ 'nessun|none|pubblic|public|aggregat|anonim|anonymous' as nessuno
  from src
), kinds as (
  select tenant_id, element_id, neg, nessuno,
    array_remove(array[
      case when personali and not neg then 'personali' end,
      case when particolari then 'particolari' end,
      case when giudiziari then 'giudiziari' end,
      case when finanziari then 'finanziari' end,
      case when credenziali then 'credenziali' end
    ], null) as arr
  from kw
)
update ext_application a
set data_classification = case when cardinality(k.arr) > 0 then array_to_string(k.arr, ', ') else 'nessuno' end
from kinds k
where a.tenant_id = k.tenant_id and a.element_id = k.element_id
  and (cardinality(k.arr) > 0 or k.neg or k.nessuno);
