// Le parole delle condizioni per i driver della richiesta: sono quelle del server (demand.driverNames), non le
// etichette tradotte. Il costruttore delle condizioni suggerisce queste, quindi il modulo del portale le deve
// mettere fra i fatti accanto alla chiave (K23). Non sono testi per l'utente: non passano dal catalogo.
// i18n-ok: parole delle condizioni, uguali in ogni lingua (le riconosce il server)
export const DRIVER_FACT: Record<string, string> = {
  strategic: "strategico",
  regulatory: "normativo",
  operational: "operativo",
  efficiency: "efficienza",
  risk: "rischio",
};
