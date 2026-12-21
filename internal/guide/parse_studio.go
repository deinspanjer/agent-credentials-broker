//go:build studio

package guide

// ParseDraft decodes and checks a recipe that may be incomplete.
// ok is false for text that is not a recipe; then recipe is nil and
// failures say why.
func ParseDraft(data []byte) (recipe *Recipe, failures []Failure, ok bool) {
	recipe, problems, ok := decode(data)
	if !ok {
		return nil, problems, false
	}
	// A structural diagnostic already explains what's missing at its path.
	// Keep semantic failures elsewhere, where they can block other parts.
	missing := make(map[string]bool, len(problems))
	for _, problem := range problems {
		missing[problem.Path] = true
	}
	for _, problem := range check(recipe) {
		if !missing[problem.Path] {
			problems = append(problems, problem)
		}
	}
	return recipe, problems, true
}
