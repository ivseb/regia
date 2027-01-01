package main

// Il controllo sul documento copre anche gli schemi che non passano dagli
// scrittori JSON standard, come i file e i risultati delle funzioni generiche.
// Un campo libero dentro una struttura è ammesso, un intero corpo ignoto no.
func validateContent(r route, operation map[string]any, rep *report) {
	check := func(label string, entry any) {
		value, _ := entry.(map[string]any)
		content, _ := value["content"].(map[string]any)
		for mime, wire := range content {
			item, _ := wire.(map[string]any)
			if !definedSchema(item["schema"]) {
				rep.todo = append(rep.todo, todoItem{at: r.at, fn: r.method + " " + r.pattern, reason: label + " " + mime + " senza schema"})
			}
		}
	}
	check("richiesta", operation["requestBody"])
	responses, _ := operation["responses"].(map[string]any)
	for status, entry := range responses {
		check("risposta "+status, entry)
	}
}

func definedSchema(value any) bool {
	schema, _ := value.(map[string]any)
	if len(schema) == 0 {
		return false
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if alternatives, ok := schema[key].([]any); ok {
			if len(alternatives) == 0 {
				return false
			}
			for _, item := range alternatives {
				if !definedSchema(item) {
					return false
				}
			}
		}
	}
	if schema["type"] == "array" {
		return definedSchema(schema["items"])
	}
	return true
}
