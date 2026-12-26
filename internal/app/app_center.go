package app

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"cctools/internal/jan"
	"cctools/internal/store"
)

// center_tools.json of the data folder records every tool. It starts as the
// production tool list of the creation center, taken from docs/工具リスト.pdf,
// which is built into the program with a picture of each tool.
const listName = "center_tools.json"

var (
	//go:embed center_tools.json
	centerJSON []byte
	//go:embed center_photos/*.jpg
	centerPhotos embed.FS
)

type centerTool struct {
	store.Seed
	// Photo is a file name: of a picture built in, or else of the photo folder.
	Photo    string   `json:"photo"`
	Codeless bool     `json:"codeless,omitempty"` // it carries no label
	Codes    []string `json:"codes,omitempty"`    // of its units; none until registered
}

func (a *App) listPath() string { return filepath.Join(a.dataDir, listName) }

// toolList reads the list of the data folder, or the built-in one while there is none.
func (a *App) toolList() ([]centerTool, error) {
	data, err := os.ReadFile(a.listPath())
	if errors.Is(err, os.ErrNotExist) {
		data, err = centerJSON, nil
	}
	var tools []centerTool
	if err == nil {
		err = json.Unmarshal(data, &tools)
	}
	if err != nil {
		return nil, fmt.Errorf("%s を読めません: %w", a.listPath(), err)
	}
	return tools, nil
}

// reserveNumbers is called before anything new is registered: the numbers on the
// labels of tools that are yet to be restored stay theirs. It also fails while
// the list cannot be read, before anything is changed. Call it with mu held.
func (a *App) reserveNumbers() error {
	tools, err := a.toolList()
	if err != nil {
		return err
	}
	highest := 0
	for _, t := range tools {
		for _, code := range t.Codes {
			if n, _, ok := jan.Split(code); ok {
				highest = max(highest, n)
			}
		}
	}
	return a.st.ReserveTypes(highest)
}

// changeTool runs a change to a tool and records it in center_tools.json.
func (a *App) changeTool(f func() error) error {
	return a.staffDo(func() error {
		if err := f(); err != nil {
			return err
		}
		return a.saveList()
	})
}

// saveList writes every tool into center_tools.json. Call it with mu held.
func (a *App) saveList() error { return a.saveNamed(nil) }

// saveNamed is saveList with a new picture name for some of the tools.
func (a *App) saveNamed(pictures map[string]string) error {
	before, err := a.toolList()
	if err == nil {
		err = a.writeList(pictures)
	}
	if err != nil {
		return fmt.Errorf("%s に書き出せませんでした（データベースには保存しています）: %w", listName, err)
	}
	if err := a.removeUnused(before); err != nil {
		return fmt.Errorf("使わなくなった写真を center_photos から消せませんでした: %w", err)
	}
	return nil
}

// writeList records the registered tools as they are now. A listed tool that has
// just been registered first takes what the list says about it, so that its
// lending class is not lost. A tool that was never registered stays as it is
// listed; a deleted one is taken off. pictures names, by tool, the picture of
// the list that the tool has just been given.
func (a *App) writeList(pictures map[string]string) error {
	list, err := a.toolList()
	if err != nil {
		return err
	}
	registered, err := a.st.Registered()
	if err != nil {
		return err
	}
	var fresh []centerTool
	for _, t := range list {
		if t.Codes == nil && registered[t.Name] {
			fresh = append(fresh, t)
		}
	}
	if len(fresh) > 0 {
		if _, err := a.st.ImportTools(seeds(fresh)); err != nil {
			return err
		}
		if err := a.givePictures(fresh); err != nil {
			return err
		}
	}
	now, err := a.registeredTools()
	if err != nil {
		return err
	}

	out := []centerTool{}
	for _, old := range list {
		if t, ok := now[old.Name]; ok {
			if a.listPicture(old.Photo) {
				t.Photo = old.Photo // still of use where the photo folder is not
			}
			out = append(out, t)
			delete(now, old.Name)
		} else if _, known := registered[old.Name]; !known {
			old.Count = max(old.Count, 1) // not registered: one, unless the list says more
			out = append(out, old)
		}
	}
	// New names go after the others, in the order of their numbers.
	out = append(out, slices.SortedFunc(maps.Values(now), func(a, b centerTool) int {
		return strings.Compare(a.Codes[0], b.Codes[0])
	})...)
	for i := range out {
		if name := pictures[out[i].Name]; name != "" {
			out[i].Photo = name
		}
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return err
	}
	// In one step, so that a stop halfway leaves the old file whole.
	if err := os.WriteFile(a.listPath()+".tmp", buf.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(a.listPath()+".tmp", a.listPath())
}

// registeredTools is every tool on the tool list, by name, as the file records it.
func (a *App) registeredTools() (map[string]centerTool, error) {
	tools, err := a.st.Tools()
	if err != nil {
		return nil, err
	}
	items, err := a.st.Items()
	if err != nil {
		return nil, err
	}
	codes := map[int64][]string{}
	for _, it := range items {
		codes[it.ToolID] = append(codes[it.ToolID], it.JAN)
	}
	folder := a.photos()
	out := map[string]centerTool{}
	for _, t := range tools {
		c := centerTool{
			Seed:     store.Seed{Name: t.Name, Location: t.Location, Count: len(codes[t.ID]), Details: t.Details},
			Codeless: !t.HasCode,
			Codes:    codes[t.ID],
		}
		if i := slices.IndexFunc(c.Codes, func(code string) bool { return folder.URL(code) != "" }); i >= 0 {
			c.Photo = c.Codes[i] + ".png"
		}
		out[t.Name] = c
	}
	return out, nil
}

func seeds(tools []centerTool) []store.Seed {
	out := make([]store.Seed, len(tools))
	for i, t := range tools {
		out[i] = t.Seed
	}
	return out
}

// builtIn reports whether name is a picture built into the program.
func builtIn(name string) bool {
	_, err := fs.Stat(centerPhotos, "center_photos/"+name)
	return err == nil
}

// centerPicture is a picture of the list as the PNG that the photo folder keeps.
func (a *App) centerPicture(name string) ([]byte, error) {
	file, err := centerPhotos.Open("center_photos/" + name)
	if path, ok := a.sourcePhoto(name); ok && err != nil {
		file, err = os.Open(path) // not built in yet
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	picture, err := jpeg.Decode(file)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// unitPictures splits the units of each tool name by whether they have a
// picture. Call it with mu held.
func (a *App) unitPictures() (with, without map[string][]string, err error) {
	items, err := a.st.Items()
	if err != nil {
		return nil, nil, err
	}
	folder := a.photos()
	with, without = map[string][]string{}, map[string][]string{}
	for _, it := range items {
		if folder.URL(it.JAN) == "" {
			without[it.Name] = append(without[it.Name], it.JAN)
		} else {
			with[it.Name] = append(with[it.Name], it.JAN)
		}
	}
	return with, without, nil
}

// givePictures gives the units of the listed tools that have no picture the one
// another unit of the tool has, or else the built-in one. Call it with mu held.
func (a *App) givePictures(tools []centerTool) error {
	with, without, err := a.unitPictures()
	if err != nil {
		return err
	}
	for _, t := range tools {
		missing := without[t.Name]
		if len(missing) == 0 {
			continue
		}
		// A picture the tool already has stays and is shared with the rest.
		var picture []byte
		if len(with[t.Name]) == 0 {
			if !a.listPicture(t.Photo) {
				continue
			}
			if picture, err = a.centerPicture(t.Photo); err != nil {
				return err
			}
		}
		if err := a.photos().Give(picture, missing, with[t.Name]); err != nil {
			return err
		}
	}
	return nil
}

// CenterPending says how many tools of the list are not registered yet.
func (a *App) CenterPending() (int, error) {
	return staff(a, func() (int, error) {
		tools, err := a.toolList()
		if err != nil {
			return 0, err
		}
		registered, err := a.st.Registered()
		count := 0
		for _, t := range tools {
			if _, known := registered[t.Name]; !known {
				count++
			}
		}
		return count, err
	})
}

// ImportCenter registers the listed tools that are not registered yet, those
// with codes under the same codes, and returns how many there were.
func (a *App) ImportCenter() (int, error) {
	return staff(a, func() (int, error) {
		if err := a.reserveNumbers(); err != nil {
			return 0, err
		}
		tools, err := a.toolList()
		if err != nil {
			return 0, err
		}
		registered, err := a.st.Registered()
		if err != nil {
			return 0, err
		}
		var coded []store.Restored
		var plain []centerTool
		for _, t := range tools {
			if _, known := registered[t.Name]; known {
				continue
			}
			if t.Codes == nil {
				plain = append(plain, t)
			} else {
				coded = append(coded, store.Restored{Seed: t.Seed, HasCode: !t.Codeless, Codes: t.Codes})
			}
		}
		restored, taken, err := a.st.RestoreTools(coded)
		if err != nil {
			return 0, err
		}
		added, err := a.st.ImportTools(seeds(plain))
		added += restored
		if err != nil {
			return added, err
		}
		if err := a.givePictures(tools); err != nil {
			return added, err
		}
		if err := a.saveList(); err != nil {
			return added, err
		}
		if len(taken) > 0 {
			return added, fmt.Errorf("番号が別の工具に使われているため、取り込めませんでした: %s", strings.Join(taken, "、"))
		}
		return added, nil
	})
}
