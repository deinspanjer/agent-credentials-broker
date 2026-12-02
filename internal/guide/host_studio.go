//go:build studio

package guide

func (h *Host) studioOpenAddress() (string, bool) {
	return h.recipe.Open, h.noRelay && len(h.recipe.Routes) == 0
}

func (h *Host) studioEmptyStrip() (Strip, bool) {
	if !h.noRelay || len(h.recipe.Steps) != 0 || (h.place != placeElsewhere && h.place != placePage) {
		return Strip{}, false
	}
	status := "This guide has no steps yet."
	if h.recipe.Name == "" {
		status = "No guide yet."
	}
	return Strip{Title: h.recipe.Title, Status: status}, true
}
