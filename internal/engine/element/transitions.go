package element

// stakeholderOf è la condizione SQL "il membro ha un ruolo stakeholder sull'elemento"
// (direttamente o tramite un gruppo).
func stakeholderOf(elementParam, memberParam string) string {
	return `element_assigned(` + elementParam + `, ` + memberParam + `)`
}
