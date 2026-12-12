package filesystem

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// CheckBundle refuses partial merges, including unexpected files and changed execute bits.
// A missing directory is acceptable only for a new installation.
func (p *Plan) CheckBundle(dir string, files []models.File, required bool) error {
	if !models.ValidPath(dir) {
		return errors.New("invalid bundle directory")
	}
	root, err := os.OpenRoot(p.root)
	if !required && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New("cannot read bundle destination")
	}
	defer root.Close()
	info, err := root.Lstat(dir)
	if !required && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return errors.New("missing or unsafe bundle directory")
	}
	expected := map[string]models.File{}
	for _, file := range files {
		expected[path.Join(dir, file.Path)] = file
	}
	err = fs.WalkDir(root.FS(), dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.New("cannot enumerate existing bundle")
		}
		if d.IsDir() {
			return nil
		}
		file, ok := expected[name]
		if !ok {
			return errors.New("unexpected existing skill asset, review both bundles")
		}
		delete(expected, name)
		return checkAsset(root, name, file)
	})
	if err != nil {
		return err
	}
	if len(expected) != 0 {
		return errors.New("incomplete existing bundle, review both copies")
	}
	return nil
}

func checkAsset(root *os.Root, name string, file models.File) error {
	const executable = 0o111
	data, found, err := read(root, name)
	if err != nil || !found || !bytes.Equal(data, file.Data) {
		return errors.New("skill content differs, review before transfer")
	}
	info, err := root.Lstat(name)
	if err != nil || (info.Mode()&executable != 0) != file.Executable {
		return errors.New("skill executable mode differs")
	}
	return nil
}

// CheckSkills compares rendered bundles with complete destinations before staging.
func (p *Plan) CheckSkills(files []models.File) error {
	for _, file := range files {
		if path.Base(file.Path) != "SKILL.md" {
			continue
		}
		dir := path.Dir(file.Path)
		if path.Base(path.Dir(dir)) != "skills" {
			continue
		}
		var assets []models.File
		for _, candidate := range files {
			relative, ok := strings.CutPrefix(candidate.Path, dir+"/")
			if ok {
				candidate.Path = relative
				assets = append(assets, candidate)
			}
		}
		if err := p.CheckBundle(dir, assets, false); err != nil {
			return err
		}
	}
	return nil
}
