// Package i18n è il piccolo catalogo dei testi del server:
// notifiche ed email, nomi leggibili dei fatti e delle azioni dei processi, dati dei tenant
// nuovi. Niente dipendenze esterne. Le lingue sono quelle del client (it, en); l'italiano è la
// lingua di riserva, quindi un testo senza traduzione resta leggibile.
//
// Un testo ha una chiave (notify.mention), le due lingue e segnaposto {nome}. Un plurale ha la
// forma del singolare (OneIt, OneEn) e quella degli altri casi, scelte dal parametro count. La
// lingua di una persona è la sua scelta, poi la predefinita del tenant, poi l'italiano
// (Resolve, MemberLang).
//
// Non contiene i testi dell'interfaccia web, che stanno in web/src/i18n, né regole di dominio.
package i18n
