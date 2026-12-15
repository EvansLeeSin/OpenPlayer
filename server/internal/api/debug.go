package api

import (
	"database/sql"
	"html/template"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// debugScan starts a scan from the debug page's button.
func (s *Server) debugScan(w http.ResponseWriter, r *http.Request) {
	_ = s.Scanner.Start(0) // already running is fine
	http.Redirect(w, r, "/debug", http.StatusSeeOther)
}

// debugPage is a quick server-rendered poster wall to check scan results
// in a browser before the app exists: /debug?token=…
func (s *Server) debugPage(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID         int64
		Title      string
		Year       int
		Kind       string
		Origin     string
		Poster     int64
		Color      string
		Collection string
		Missing    bool
		Landscape  bool
	}
	type lib struct {
		Name    string
		Private bool
		Shape   string
		Items   []item
	}
	db := s.Store.DB
	rows, err := db.QueryContext(r.Context(), `SELECT l.name, l.private, l.card_shape, m.id, m.title, COALESCE(m.year,0), m.kind, m.meta_origin,
		COALESCE(m.poster_artwork_id,0), COALESCE(a.dominant_color,''), COALESCE(c.name,''), m.status='missing',
		COALESCE(a.width,0) > COALESCE(a.height,0)
		FROM media_item m JOIN library l ON l.id=m.library_id
		LEFT JOIN artwork a ON a.id=m.poster_artwork_id AND a.status='ok'
		LEFT JOIN collection c ON c.id=m.collection_id
		ORDER BY l.sort_order, COALESCE(c.name,''), m.sort_pinyin`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var libs []*lib
	byName := map[string]*lib{}
	for rows.Next() {
		var name, shape string
		var private bool
		var it item
		if err := rows.Scan(&name, &private, &shape, &it.ID, &it.Title, &it.Year, &it.Kind, &it.Origin, &it.Poster, &it.Color, &it.Collection, &it.Missing, &it.Landscape); err != nil {
			rows.Close()
			http.Error(w, err.Error(), 500)
			return
		}
		l := byName[name]
		if l == nil {
			l = &lib{Name: name, Private: private, Shape: shape}
			byName[name] = l
			libs = append(libs, l)
		}
		l.Items = append(l.Items, it)
	}
	rows.Close()
	type failure struct{ Type, Kind, Name, Error string }
	var fails []failure
	frows, err := db.QueryContext(r.Context(), `SELECT type, origin_kind, origin_locator, COALESCE(error,'') FROM artwork
		WHERE status='failed' ORDER BY updated_at DESC LIMIT 100`)
	if err == nil {
		for frows.Next() {
			var f failure
			if frows.Scan(&f.Type, &f.Kind, &f.Name, &f.Error) == nil {
				if i := strings.Index(f.Name, "#crop="); i >= 0 {
					f.Name = f.Name[:i]
				}
				if f.Kind != "remote" {
					f.Name = path.Base(f.Name)
				}
				fails = append(fails, f)
			}
		}
		frows.Close()
	}
	var pending int
	var lastFinished sql.NullString
	db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM media_item WHERE art_status='pending' AND status='ok'").Scan(&pending)
	db.QueryRowContext(r.Context(), "SELECT finished_at FROM scan_job WHERE status='done' ORDER BY id DESC LIMIT 1").Scan(&lastFinished)
	data := map[string]any{
		"Libs": libs, "Token": url.QueryEscape(r.URL.Query().Get("token")), "Pending": pending,
		"Scan": s.Scanner.Status(), "Last": fmtTime(lastFinished.String), "Fails": fails,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := debugTmpl.Execute(w, data); err != nil {
		s.Log.Warn("debug page", "err", err)
	}
}

var debugTmpl = template.Must(template.New("debug").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>OpenPlayer 扫描结果</title>
<style>
body{background:#000;color:#ECE6DA;font:14px/1.5 "Noto Sans SC",sans-serif;margin:0;padding:24px}
h1{font:700 22px "Noto Serif SC",serif;margin:0 0 4px} h2{font:700 18px "Noto Serif SC",serif;margin:32px 0 12px}
.meta{color:#8C867B} .seal{color:#A33A50}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(120px,1fr));gap:16px 10px}
.grid.landscape{grid-template-columns:repeat(auto-fill,minmax(200px,1fr))}
.card img,.card .ph{width:100%;aspect-ratio:2/3;object-fit:cover;border-radius:3px;display:block;background:#16140F}
.landscape .card img,.landscape .card .ph{aspect-ratio:16/9}
.card .ph{display:flex;align-items:flex-end;padding:8px;box-sizing:border-box;color:#8C867B;font-size:12px}
.t{font-weight:600;font-size:13px;margin-top:6px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.s{color:#8C867B;font-size:11.5px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.missing{opacity:.35}
.grid:not(.landscape) .card.wide{grid-column:span 2}
.card.wide img,.card.wide .ph{aspect-ratio:16/9}
table{border-collapse:collapse;font-size:12.5px;margin-top:8px} td{border-top:1px solid #2B2822;padding:6px 12px 6px 0;vertical-align:top}
td.e{color:#E5806B;word-break:break-all}
</style></head><body>
<h1>扫描结果</h1>
<div class="meta">{{if .Scan.Running}}正在扫描：{{.Scan.Phase}}{{else}}上次扫描完成于 {{.Last}}{{end}}{{if .Pending}}；还有 {{.Pending}} 个条目在准备海报{{end}}
<form method="post" action="/debug/scan" style="display:inline;margin-left:12px"><button style="background:none;border:1px solid #2B2822;color:#ECE6DA;border-radius:999px;padding:3px 12px;font:inherit;cursor:pointer">重新扫描</button></form>（扫描和补图在后台进行，过几分钟刷新页面）</div>
{{range .Libs}}<h2>{{.Name}} {{if .Private}}<span class="seal">私密</span>{{end}} <span class="meta">{{len .Items}} 个</span></h2>
<div class="grid {{if eq .Shape "landscape"}}landscape{{end}}">{{$shape := .Shape}}{{range .Items}}<div class="card{{if .Missing}} missing{{end}}{{if and (eq $shape "auto") .Landscape}} wide{{end}}">
{{if .Poster}}<img loading="lazy" src="/api/image/{{.Poster}}?w=320{{if $.Token}}&token={{$.Token}}{{end}}" style="background:{{.Color}}">{{else}}<div class="ph">没有海报</div>{{end}}
<div class="t">{{.Title}}</div><div class="s">{{if .Year}}{{.Year}} {{end}}{{if eq .Kind "tvshow"}}剧集 {{end}}{{if eq .Origin "filename"}}未刮削 {{end}}{{.Collection}}</div></div>{{end}}</div>
{{end}}
{{if .Fails}}<h2>没取到的图片 <span class="meta">{{len .Fails}} 个（最近 100 个）</span></h2>
<div class="meta">下次扫描会重试；连续失败 3 次后，一天内不再尝试。</div>
<table>{{range .Fails}}<tr><td>{{.Type}}</td><td>{{.Kind}}</td><td>{{.Name}}</td><td class="e">{{.Error}}</td></tr>{{end}}</table>{{end}}
</body></html>`))
