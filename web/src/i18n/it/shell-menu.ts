// Menu snello (shell.tsx, nav.ts): voci che riuniscono più pagine, sezioni richiudibili, schede
// di Portafoglio e Finanza, indice degli Elenchi (pages/elements/ListsIndex.tsx).
import type { Source } from "../types";

export default {
  "shell.menu.portfolio": "Portafoglio",
  "shell.menu.icons": "Solo icone",
  "shell.menu.names": "Mostra i nomi del menu",
  "shell.menu.account": "account e preferenze",
  "shell.menu.section": "Sezione {name}",
  "shell.menu.lists.path": "elenchi",
  "shell.menu.lists.title": "Elenchi",
  "shell.menu.lists.intro":
    "Gli elenchi hanno filtri, viste salvate e raggruppamento. Le viste messe tra i preferiti compaiono anche in cima al menu.",
  "shell.menu.lists.views": "Viste salvate",
  "shell.menu.lists.noViews":
    "Apri un elenco e scegli i filtri che ti servono: se li salvi come vista, la ritrovi qui.",
  "shell.menu.lists.none":
    "Qui compaiono gli elenchi delle parti di Regia che usi. Adesso non ce n'è nessuno che puoi aprire.",
  "shell.menu.lists.open": "Apri l'elenco",
  "shell.menu.lists.favorite": "preferita",
  "shell.menu.newProject": "Apre il modulo del nuovo progetto",
} satisfies Source;
