package layout

// bakedFilter is the CSS filter layout applies to an element's own images. A
// host that filters groups (Options.HostFilters) gets those images unfiltered,
// so nothing is filtered twice. Table cells and rows open no group, so their
// backgrounds are always filtered here.
func (e *engine) bakedFilter(sty *ResolvedStyle) string {
	filter := sty.effects().Filter
	if filter == "" || !e.opts.HostFilters {
		return filter
	}

	switch sty.Display {
	case displayTableCell, displayTableRow, "table-row-group", "table-header-group", "table-footer-group":
		return filter
	}

	return ""
}
