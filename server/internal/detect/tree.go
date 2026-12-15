// Package detect turns a directory tree (from OpenList) into library items:
// movies, TV shows with seasons and episodes, versions, multi-part files,
// subtitles, artwork candidates and collections. It is pure: listing and
// NFO loading are injected, so it is tested with synthetic trees.
package detect

import (
	"context"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/naming"
)

type File struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type Dir struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Modified time.Time `json:"modified"`
	Files    []File    `json:"files,omitempty"`
	Dirs     []*Dir    `json:"dirs,omitempty"`
	Err      string    `json:"err,omitempty"`
}

func (d *Dir) file(name string) (File, bool) {
	l := strings.ToLower(name)
	for _, f := range d.Files {
		if strings.ToLower(f.Name) == l {
			return f, true
		}
	}
	return File{}, false
}

func (d *Dir) sub(name string) *Dir {
	l := strings.ToLower(name)
	for _, s := range d.Dirs {
		if strings.ToLower(s.Name) == l {
			return s
		}
	}
	return nil
}

func (d *Dir) join(name string) string {
	if d.Path == "/" {
		return "/" + name
	}
	return d.Path + "/" + name
}

// Entry is one listing row.
type Entry struct {
	Name     string
	IsDir    bool
	Size     int64
	Modified time.Time
}

// ListFunc lists one directory.
type ListFunc func(ctx context.Context, dir string) ([]Entry, error)

// SkipWalk: directories not even listed (system folders, release leftovers).
func SkipWalk(name string) bool {
	l := strings.ToLower(name)
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") || strings.HasPrefix(name, "#") ||
		l == "原种附件" || l == "$recycle.bin" || l == "lost+found"
}

// Walk lists root recursively with the given parallelism.
func Walk(ctx context.Context, list ListFunc, root string, workers int) (*Dir, error) {
	if workers <= 0 {
		workers = 4
	}
	root = path.Clean("/" + root)
	top := &Dir{Path: root, Name: path.Base(root)}
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	var visit func(d *Dir)
	visit = func(d *Dir) {
		defer wg.Done()
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			d.Err = ctx.Err().Error()
			return
		}
		entries, err := list(ctx, d.Path)
		<-sem
		if err != nil {
			d.Err = err.Error()
			return
		}
		for _, e := range entries {
			if e.IsDir {
				if SkipWalk(e.Name) {
					continue
				}
				d.Dirs = append(d.Dirs, &Dir{Path: d.join(e.Name), Name: e.Name, Modified: e.Modified})
			} else {
				d.Files = append(d.Files, File{Name: e.Name, Size: e.Size, Modified: e.Modified})
			}
		}
		sort.Slice(d.Files, func(i, j int) bool { return naming.NaturalLess(d.Files[i].Name, d.Files[j].Name) })
		sort.Slice(d.Dirs, func(i, j int) bool { return naming.NaturalLess(d.Dirs[i].Name, d.Dirs[j].Name) })
		for _, s := range d.Dirs {
			wg.Add(1)
			go visit(s)
		}
	}
	wg.Add(1)
	visit(top)
	wg.Wait()
	if top.Err != "" && len(top.Files) == 0 && len(top.Dirs) == 0 {
		return nil, &WalkError{Path: root, Msg: top.Err}
	}
	return top, ctx.Err()
}

type WalkError struct{ Path, Msg string }

func (e *WalkError) Error() string { return "list " + e.Path + ": " + e.Msg }

// TreeFromPaths builds a tree from slash paths (tests, fixtures). Paths
// ending in "/" are directories.
func TreeFromPaths(root string, paths []string) *Dir {
	root = path.Clean("/" + root)
	top := &Dir{Path: root, Name: path.Base(root)}
	dirs := map[string]*Dir{root: top}
	var ensure func(p string) *Dir
	ensure = func(p string) *Dir {
		if d, ok := dirs[p]; ok {
			return d
		}
		parent := ensure(path.Dir(p))
		d := &Dir{Path: p, Name: path.Base(p)}
		parent.Dirs = append(parent.Dirs, d)
		dirs[p] = d
		return d
	}
	for _, p := range paths {
		isDir := strings.HasSuffix(p, "/")
		full := path.Clean(root + "/" + p)
		if isDir {
			ensure(full)
			continue
		}
		d := ensure(path.Dir(full))
		d.Files = append(d.Files, File{Name: path.Base(full), Size: 1})
	}
	return top
}
