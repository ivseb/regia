-- Portale: più bozze della stessa voce per la stessa persona.
--
-- «Nuova richiesta» riprendeva da sola la bozza già aperta della voce, e chi scriveva un bisogno
-- diverso la sovrascriveva. Ora il portale chiede se riprendere una bozza o iniziarne una nuova, e
-- la nuova è un'altra riga: il vincolo di una bozza per voce non serve più. Resta il tetto di 50
-- bozze per persona, controllato dal server.
drop index if exists portal_drafts_entry_uq;
