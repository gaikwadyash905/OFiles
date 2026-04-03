package ui

// Minimal stub for fzf popup
type FzfWindow struct {
	Visible bool
	Results []string
}

func (f *FzfWindow) Show() {
	f.Visible = true
}

func (f *FzfWindow) Hide() {
	f.Visible = false
}
