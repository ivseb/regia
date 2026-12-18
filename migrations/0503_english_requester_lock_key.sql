-- Chiave inglese del blocco «modifiche di chi ha aperto l'elemento»: «richiedente» diventa «requester»
-- nei blocchi per fase configurati.
update type_data_locks set data_key = 'requester' where data_key = 'richiedente';
