package app

import (
	"bytes"
	"embed"
	"encoding/json"
	"image/jpeg"
	"image/png"

	"cctools/internal/store"
)

// The production tool list of the creation center, with a picture of each tool,
// taken from docs/工具リスト.pdf.
var (
	//go:embed center_tools.json
	centerJSON []byte
	//go:embed center_photos/*.jpg
	centerPhotos embed.FS
)

type centerTool struct {
	store.Seed
	Photo string `json:"photo"` // file name in center_photos
}

func center() ([]centerTool, []store.Seed, error) {
	var tools []centerTool
	if err := json.Unmarshal(centerJSON, &tools); err != nil {
		return nil, nil, err
	}
	seeds := make([]store.Seed, len(tools))
	for i, t := range tools {
		seeds[i] = t.Seed
	}
	return tools, seeds, nil
}

// centerPicture is the picture of a tool as the PNG that the photo folder keeps.
func centerPicture(name string) ([]byte, error) {
	file, err := centerPhotos.Open("center_photos/" + name)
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

// CenterPending says how many tools of the production list ImportCenter would
// still register, fill in or give a picture.
func (a *App) CenterPending() (int, error) {
	return staff(a, func() (int, error) {
		_, seeds, err := center()
		if err != nil {
			return 0, err
		}
		count, err := a.st.Unimported(seeds)
		if err != nil {
			return 0, err
		}
		_, without, err := a.unitPictures()
		if err != nil {
			return 0, err
		}
		for _, seed := range seeds {
			if len(without[seed.Name]) == 0 {
				continue
			}
			// One that is also not filled in is counted already.
			pending, err := a.st.Unimported([]store.Seed{seed})
			if err != nil {
				return 0, err
			}
			count += 1 - pending
		}
		return count, nil
	})
}

// ImportCenter registers the tools of the production list, gives the units
// without a picture theirs, and returns how many tools were new.
func (a *App) ImportCenter() (int, error) {
	return staff(a, func() (int, error) {
		tools, seeds, err := center()
		if err != nil {
			return 0, err
		}
		added, err := a.st.ImportTools(seeds)
		if err != nil {
			return 0, err
		}
		with, without, err := a.unitPictures()
		if err != nil {
			return added, err
		}
		for _, t := range tools {
			missing := without[t.Name]
			if len(missing) == 0 {
				continue
			}
			// A picture the tool already has stays and is shared with the rest.
			var picture []byte
			if len(with[t.Name]) == 0 {
				if picture, err = centerPicture(t.Photo); err != nil {
					return added, err
				}
			}
			if err := a.photos().Give(picture, missing, with[t.Name]); err != nil {
				return added, err
			}
		}
		return added, nil
	})
}
