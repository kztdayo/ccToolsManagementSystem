package app

import (
	_ "embed"
	"encoding/json"

	"cctools/internal/store"
)

// The tools of the machining floor, taken from docs/kougu7.html.
//
//go:embed floor1_tools.json
var floor1JSON []byte

func floor1() ([]store.Seed, error) {
	var seeds []store.Seed
	err := json.Unmarshal(floor1JSON, &seeds)
	return seeds, err
}

// Floor1Pending says how many of those tools ImportFloor1 would still register
// or fill in.
func (a *App) Floor1Pending() (int, error) {
	return staff(a, func() (int, error) {
		seeds, err := floor1()
		if err != nil {
			return 0, err
		}
		return a.st.Unimported(seeds)
	})
}

// ImportFloor1 registers the tools of the machining floor and returns how many
// were new.
func (a *App) ImportFloor1() (int, error) {
	return staff(a, func() (int, error) {
		seeds, err := floor1()
		if err != nil {
			return 0, err
		}
		if err := a.reserveNumbers(); err != nil {
			return 0, err
		}
		added, err := a.st.ImportTools(seeds)
		if err != nil {
			return 0, err
		}
		return added, a.saveList()
	})
}

// SetToolDetails records a tool's category, shelf and the like.
func (a *App) SetToolDetails(toolID int64, details store.Details) error {
	return a.changeTool(func() error { return a.st.SetToolDetails(toolID, details) })
}
