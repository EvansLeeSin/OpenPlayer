package naming

import (
	"regexp"
	"strconv"
	"strings"
)

// Artwork roles.
const (
	RolePoster   = "poster"
	RoleFanart   = "fanart"
	RoleLogo     = "logo"
	RoleClearArt = "clearart"
	RoleBanner   = "banner"
	RoleThumb    = "thumb" // landscape still / episode thumb
	RoleCover    = "cover" // landscape package art (code-style releases)
	RoleDisc     = "disc"
	RoleSeason   = "season" // season poster, see ImageRef.Season
)

// ImageRef is an image file classified by role.
type ImageRef struct {
	Name     string
	Role     string
	Season   int    // RoleSeason only; 0 = specials
	Priority int    // lower wins within a role
	Owner    string // lower-case video base name it belongs to, "" = directory-wide
}

var seasonImgRe = regexp.MustCompile(`(?i)^season[ ._-]?(\d{1,3}|specials|all)-?(poster|fanart|banner|landscape|thumb)?$`)

// dirImageRoles: generic names that describe the whole directory.
var dirImageRoles = map[string]struct {
	role string
	pri  int
}{
	"poster": {RolePoster, 10}, "folder": {RolePoster, 11}, "cover": {RolePoster, 12}, "default": {RolePoster, 13}, "movie": {RolePoster, 14}, "show": {RolePoster, 14},
	"fanart": {RoleFanart, 10}, "backdrop": {RoleFanart, 11}, "background": {RoleFanart, 12}, "art": {RoleFanart, 13},
	"logo": {RoleLogo, 10}, "clearlogo": {RoleLogo, 9},
	"clearart":  {RoleClearArt, 10},
	"banner":    {RoleBanner, 10},
	"landscape": {RoleThumb, 10}, "thumb": {RoleThumb, 11},
	"disc": {RoleDisc, 10}, "discart": {RoleDisc, 10},
}

// suffixRoles: "<video>-poster.jpg" style, Kodi naming for per-file art.
var suffixRoles = map[string]string{
	"poster": RolePoster, "cover": RolePoster, "fanart": RoleFanart, "backdrop": RoleFanart,
	"logo": RoleLogo, "clearlogo": RoleLogo, "clearart": RoleClearArt, "banner": RoleBanner,
	"thumb": RoleThumb, "landscape": RoleThumb, "disc": RoleDisc, "discart": RoleDisc,
}

// ClassifyImage assigns a role to an image in a directory whose videos have
// the given lower-case base names. ok=false for unrelated images.
func ClassifyImage(name string, videoBases []string) (ImageRef, bool) {
	if !IsImage(name) {
		return ImageRef{}, false
	}
	b := strings.ToLower(Base(name))
	if m := seasonImgRe.FindStringSubmatch(b); m != nil {
		if m[2] != "" && m[2] != "poster" {
			return ImageRef{}, false
		}
		n := 0
		switch m[1] {
		case "specials":
			n = 0
		case "all":
			return ImageRef{}, false
		default:
			n, _ = strconv.Atoi(m[1])
		}
		return ImageRef{Name: name, Role: RoleSeason, Season: n, Priority: 10}, true
	}
	if r, ok := dirImageRoles[b]; ok {
		return ImageRef{Name: name, Role: r.role, Priority: r.pri}, true
	}
	// Longest matching video base wins ("a - 1080p" over "a").
	best := ""
	for _, vb := range videoBases {
		if strings.HasPrefix(b, vb) && len(vb) > len(best) {
			best = vb
		}
	}
	if best != "" {
		rest := strings.TrimLeft(b[len(best):], "-._ ")
		ext := ""
		if strings.HasPrefix(b[len(best):], ".") {
			// "movie.mkv.jpg" sidecar
			ext = rest
		}
		switch {
		case rest == "" || (ext != "" && IsVideo("x."+ext)):
			return ImageRef{Name: name, Role: RolePoster, Priority: 5, Owner: best}, true
		case rest == "pl":
			// DMM package large: landscape cover.
			return ImageRef{Name: name, Role: RoleCover, Priority: 5, Owner: best}, true
		case rest == "ps":
			return ImageRef{Name: name, Role: RolePoster, Priority: 4, Owner: best}, true
		}
		if role, ok := suffixRoles[rest]; ok {
			return ImageRef{Name: name, Role: role, Priority: 1, Owner: best}, true
		}
	}
	return ImageRef{}, false
}
