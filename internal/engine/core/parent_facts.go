package core

// Fatti dell'elemento padre: le regole di un work package possono guardare i campi del suo progetto
// («progetto.dimensione», «progetto.metodologia»), per esempio per non aprire le stesse valutazioni di un
// progetto grande su una manutenzione correttiva. Il modulo registra quali campi di quale tipo offre con quale
// prefisso (DescribeParentFacts) e, quando calcola i fatti, usa PrefixedFieldFacts.

// ParentFacts dice che i tipi di chiave typeKey offrono i campi del tipo parentKey con il prefisso indicato.
type ParentFacts struct {
	ParentKey, Prefix, Label string
}
