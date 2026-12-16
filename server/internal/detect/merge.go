package detect

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/naming"
)

// MergeByCode folds movies that share a product code (ABC-123) but sit in
// different folders into one item: a multi-part release split over two
// folders ("MIRD-281/MIRD-281.mp4" + "MIRD-281/mird00281_2…6.mp4"), or the
// same title kept twice. The item with an NFO wins; its key (and so its
// playback progress) is kept. Tiny files that only carry the code in their
// folder name - advertisements, samples - are dropped.
//
// Parts are joined into one version when their part numbers do not clash;
// otherwise each folder becomes a version of the merged item.
func MergeByCode(items []*Item) (out []*Item, merged []string) {
	groups := map[string][]*Item{}
	var order []string
	for _, it := range items {
		if it.Kind != KindMovie || it.Code == "" || it.Unplayable {
			continue
		}
		k := strings.ToUpper(it.Code)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], it)
	}
	drop := map[*Item]bool{}
	for _, k := range order {
		g := groups[k]
		if len(g) < 2 {
			continue
		}
		sort.SliceStable(g, func(i, j int) bool {
			ni, nj := g[i].MetaOrigin == OriginNFO, g[j].MetaOrigin == OriginNFO
			if ni != nj {
				return ni
			}
			return totalSize(g[i]) > totalSize(g[j])
		})
		primary := g[0]
		var biggest int64
		for _, it := range g {
			for _, v := range it.Versions {
				for _, p := range v.Parts {
					biggest = max(biggest, p.Size)
				}
			}
		}
		var others []*Item
		for _, it := range g[1:] {
			drop[it] = true
			merged = append(merged, it.Key)
			if isJunk(it, k, biggest) {
				continue
			}
			others = append(others, it)
		}
		if len(others) > 0 {
			joinVersions(primary, others)
			for _, o := range others {
				for role, refs := range o.Art {
					if len(primary.Art[role]) == 0 {
						if primary.Art == nil {
							primary.Art = map[string][]ArtRef{}
						}
						primary.Art[role] = refs
					}
				}
				if len(primary.Extrafanart) == 0 {
					primary.Extrafanart = o.Extrafanart
				}
			}
		}
		// A junk-only primary (no NFO, tiny) next to nothing better stays.
	}
	for _, it := range items {
		if !drop[it] {
			out = append(out, it)
		}
	}
	return out, merged
}

func totalSize(it *Item) int64 {
	var n int64
	for _, v := range it.Versions {
		for _, p := range v.Parts {
			n += p.Size
		}
	}
	return n
}

// isJunk: an advertisement or sample that only shares the code through its
// folder name, or a file far smaller than the real release.
func isJunk(it *Item, code string, biggest int64) bool {
	total := totalSize(it)
	if IsCompanion(total, biggest) {
		return true
	}
	if total >= 100<<20 {
		return false
	}
	for _, v := range it.Versions {
		for _, p := range v.Parts {
			if naming.ParseCode(path.Base(p.Path)) == code {
				return false
			}
		}
	}
	return true
}

type numbered struct {
	no   int
	part Part
}

func joinVersions(primary *Item, others []*Item) {
	all := append([]*Item{primary}, others...)
	// One version each and no clashing part numbers: one long release.
	single := true
	used := map[int]bool{}
	var parts []numbered
	for _, it := range all {
		if len(it.Versions) != 1 {
			single = false
			break
		}
		for i, p := range it.Versions[0].Parts {
			no := naming.PartNumber(naming.Base(path.Base(p.Path)))
			if no == 0 {
				no = i + 1
				if len(it.Versions[0].Parts) == 1 {
					no = 1
				}
			}
			if used[no] {
				single = false
			}
			used[no] = true
			parts = append(parts, numbered{no, p})
		}
	}
	if single {
		sort.SliceStable(parts, func(i, j int) bool { return parts[i].no < parts[j].no })
		v := Version{Label: primary.Versions[0].Label}
		for _, p := range parts {
			v.Parts = append(v.Parts, p.part)
		}
		primary.Versions = []Version{v}
		return
	}
	label := func(v Version) string {
		if v.Label != "" {
			return v.Label
		}
		if len(v.Parts) > 1 {
			return fmt.Sprintf("%d 段", len(v.Parts))
		}
		return ""
	}
	for i := range primary.Versions {
		primary.Versions[i].Label = label(primary.Versions[i])
	}
	for _, o := range others {
		for _, v := range o.Versions {
			v.Label = label(v)
			if v.Label == "" {
				v.Label = naming.CleanFolderTitle(path.Base(path.Dir(v.Parts[0].Path)))
			}
			primary.Versions = append(primary.Versions, v)
		}
	}
}
