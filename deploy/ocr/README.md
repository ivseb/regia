# Lettore interno per Word, PDF e immagini

L'attivazione è facoltativa, per una sola organizzazione per istanza.
Il servizio usa la CPU. Non richiede chiavi cloud o un computer dell'utente sempre acceso.

## Uso

Nella nuova richiesta, nell'analisi degli impatti e nell'importazione di un progetto,
aprire il pannello del documento. Word, testo e Markdown continuano a essere letti
nel browser. Se si vogliono includere immagini di Word, spuntare l'opzione
prima di scegliere il file. Selezionare fino a sei PNG o JPEG e controllare le
miniature. Viene inviata al lettore l'immagine intera, anche se ritagliata nel file.
Possono comparire risorse nascoste. GIF, EMF e allegati incorporati restano esclusi.

Per un PDF o un'immagine, confermare con **Leggi il documento**. Il lettore estrae
il testo già disponibile nei PDF e usa PP-StructureV3 sui fogli scansionati.
Una pagina che contiene sia testo sia immagini può richiedere verifica.
Il numero di tabelle indica le strutture riconosciute con OCR. Le tabelle nei
PDF con testo selezionabile vengono lette come testo, senza garanzia sulle colonne.

Controllare le pagine, correggere importi e date e scegliere **Prepara gli estratti**.
I limiti di 68 estratti e 16.800 caratteri per il modello restano validi anche dopo
l'OCR. Il contenuto selezionato passa al fornitore AI solo tramite il consenso
separato nel pannello. Verificare sempre se il progetto esiste e usare
**Prova senza salvare** per la demo. Una generazione AI già eseguita resta a consumo.

## Installazione su Linux

1. Preparare una macchina dedicata con Python 3.11 aggiornato (almeno 3.11.5), 4 core e 4 GiB di RAM
   come punto di partenza. Installare libgomp1, libglib2.0-0 e libgl1. Creare un
   utente di servizio regia-ocr con home /var/lib/regia-ocr e una virtualenv in
   /opt/regia-ocr/venv. Copiare qui i file di questa cartella e installare
   le dipendenze con `venv/bin/pip install -r requirements.txt`.
2. Come utente del servizio, scaricare i pesi ufficiali una volta con
   `venv/bin/python -c 'from reader import build_model; build_model()'` e fare
   una prova completa su una scansione sintetica con tabella prima di isolare il
   nodo dalla rete esterna. Convalidare con `venv/bin/python -m unittest test_reader`.
3. Predisporre TLS reciproco. In /etc/regia-ocr sul lettore installare server.key,
   server.crt e client.crt. Sul server Regia installare client.key, client.crt e
   server.crt in una directory dedicata. Usare il nome DNS del lettore nel SAN
   del certificato server. Le chiavi private restano sui rispettivi nodi, leggibili
   solo dal servizio interessato e dall'amministratore. Pianificare il rinnovo
   prima della scadenza. Limitare la raggiungibilità della porta 8443 alla rete interna.
4. Installare regia-ocr.service in /etc/systemd/system e avviarlo. Configurare
   il processo Regia con REGIA_OCR_URL (origine HTTPS con porta, senza barra
   finale), REGIA_OCR_TENANT (UUID dell'organizzazione) e REGIA_OCR_DIR
   (directory dei certificati lato client). Riavviare Regia. Per disattivare
   togliere le tre variabili e riavviare. Non servono migrazioni.

## Verifica delle dipendenze

Il lettore ha un ambiente Python separato dall’immagine Docker di Regia. Dopo l’installazione verifica anche le dipendenze indirette effettivamente risolte per il nodo. Esegui `venv/bin/python -m pip check` e, da un ambiente con `pip-audit` disponibile, `pip-audit --path venv/lib/python3.11/site-packages`. Ripeti la verifica prima di isolare il nodo e a ogni aggiornamento.

## Gestione

Si accettano PDF, JPEG e PNG fino a 16 MiB. Il limite è 60 pagine PDF,
24 megapixel per immagine e 600.000 caratteri. Per le immagini Word si considerano
fino a 300 risorse PNG o JPEG e 32 MiB decompressi. I lavori sono in memoria,
uno attivo per persona e fino a sei contemporanei. Un solo processo alterna
le pagine tra i lavori. La chiusura del pannello interrompe le pagine successive,
la pagina in corso può terminare. Il browser chiede la cancellazione dopo la
lettura. I lavori abbandonati scadono dopo 10 minuti di inattività con pulizia
ogni 15 secondi. Il riavvio del servizio perde i lavori in corso.

I risultati letti con poca certezza vanno controllati anche se manca un avviso.
Non è previsto l'invio automatico a un servizio OCR esterno in caso di errore.
Se il lettore è indisponibile si può incollare testo o continuare con un DOCX.
Controllare stato e memoria con `systemctl status regia-ocr`, poi verificare una
lettura attraverso Regia con un PDF misto di prova.
