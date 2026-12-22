package wiki

// convertAll converte ogni riga letta dal database nel tipo da mostrare; la lista resta vuota, mai nil.
func convertAll[A, B any](list []A, f func(A) B) []B {
	out := make([]B, len(list))
	for i, v := range list {
		out[i] = f(v)
	}
	return out
}
