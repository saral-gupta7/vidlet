package tui

import (
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func (t *transcriptTab) updateSearch(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		t.searching = false
		t.search.Blur()
		if t.query == "" {
			t.search.Reset()
		} else {
			t.search.SetValue(t.query)
		}
		return nil
	case "enter":
		t.searching = false
		t.search.Blur()
		t.query = strings.TrimSpace(t.search.Value())
		t.applySearch()
		return nil
	}
	var cmd tea.Cmd
	t.search, cmd = t.search.Update(msg)
	t.query = strings.TrimSpace(t.search.Value())
	t.applySearch()
	return cmd
}

func (t *transcriptTab) applySearch() {
	t.vp.ClearHighlights()
	t.matches = 0
	if t.query == "" {
		return
	}
	re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(t.query))
	if err != nil {
		return
	}
	m := re.FindAllStringIndex(t.vp.GetContent(), -1)
	t.matches = len(m)
	t.vp.SetHighlights(m)
}
