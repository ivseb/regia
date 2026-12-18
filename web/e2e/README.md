# Collaudi dell’interfaccia

Le prove funzionali sono raggruppate per area. Cerca il percorso con `pnpm exec playwright test --list` dalla cartella `web`. Per eseguire un solo percorso, ad esempio Discovery, usa `pnpm e2e e2e/discovery/discovery.spec.ts` con il binario del progetto aggiornato. Vedi la [guida ai test](../../docs/sviluppo/test.md).

| Dove cercare                         | Percorsi coperti                                                  |
| ------------------------------------ | ----------------------------------------------------------------- |
| `avvio`, `accessi`, `configurazione` | Installazione da zero, adozione modulare, profili, ruoli e regole |
| `discovery`, `ai`, `demand`          | Interviste e documenti di partenza, bozze, portale e approvazioni |
| `architettura`, `conoscenza`         | Catalogo, diagrammi e documenti                                   |
| `governance`, `progetti`, `lavoro`   | Rischi, budget, piano e operatività                               |
| `devsecops`, `delivery`              | Pipeline, vulnerabilità, test, Change, CAB e rilasci              |
| `interfaccia`                        | Accessibilità, tastiera, navigazione e lingue                     |

La cartella principale contiene l’avvio del server, i dati di prova condivisi e le verifiche trasversali. La pipeline esegue le prove funzionali in quattro parti, `pnpm e2e:readability` per la leggibilità e `e2e/volumi.spec.ts` per gli archivi grandi. La raccolta estesa di immagini con `controllo-visivo.spec.ts` è facoltativa.

Usa un database temporaneo. Le prove creano organizzazioni e cambiano configurazioni. Per aggiungere una regressione, estendi la suite del flusso interessato. Tieni fuori dal repository credenziali, tracce, schermate e dati generati.
