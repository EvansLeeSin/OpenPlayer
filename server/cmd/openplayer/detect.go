package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/detect"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/naming"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/source/openlist"
)

func detectCmd(dataDir string, args []string) error {
	fs := flag.NewFlagSet("detect", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "输出 JSON")
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("用法: openplayer detect [-json] <OpenList 路径>")
	}
	cfg, err := loadConfig(dataDir)
	if err != nil {
		return err
	}
	ol, err := newOpenList(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	start := time.Now()
	tree, err := detect.Walk(ctx, listFunc(ol), fs.Arg(0), 6)
	if err != nil {
		return err
	}
	walked := time.Since(start)
	nfos := prefetchNFOs(ctx, ol, tree)
	load := func(_ context.Context, p string) ([]byte, error) {
		if r, ok := nfos[p]; ok {
			return r.data, r.err
		}
		return ol.Fetch(ctx, p, 2<<20)
	}
	rep := detect.Detect(ctx, tree, load)
	fmt.Fprintf(os.Stderr, "列目录 %s，读取 NFO %d 个，用时 %s\n", walked.Round(time.Millisecond), len(nfos), time.Since(start).Round(time.Millisecond))
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	printReport(rep, tree.Path)
	return nil
}

func listFunc(ol *openlist.Client) detect.ListFunc {
	return func(ctx context.Context, dir string) ([]detect.Entry, error) {
		es, err := ol.List(ctx, dir)
		if err != nil {
			return nil, err
		}
		out := make([]detect.Entry, len(es))
		for i, e := range es {
			out[i] = detect.Entry{Name: e.Name, IsDir: e.IsDir, Size: e.Size, Modified: e.Modified}
		}
		return out, nil
	}
}

type fetched struct {
	data []byte
	err  error
}

func prefetchNFOs(ctx context.Context, ol *openlist.Client, root *detect.Dir) map[string]fetched {
	var paths []string
	var walk func(d *detect.Dir)
	walk = func(d *detect.Dir) {
		for _, f := range d.Files {
			if naming.IsNFO(f.Name) && f.Size < 2<<20 {
				p := d.Path + "/" + f.Name
				if d.Path == "/" {
					p = "/" + f.Name
				}
				paths = append(paths, p)
			}
		}
		for _, s := range d.Dirs {
			walk(s)
		}
	}
	walk(root)
	out := make(map[string]fetched, len(paths))
	var mu sync.Mutex
	var wg sync.WaitGroup
	ch := make(chan string)
	for w := 0; w < 6; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range ch {
				b, err := ol.Fetch(ctx, p, 2<<20)
				mu.Lock()
				out[p] = fetched{b, err}
				mu.Unlock()
			}
		}()
	}
	for _, p := range paths {
		ch <- p
	}
	close(ch)
	wg.Wait()
	return out
}

func printReport(rep *detect.Report, root string) {
	var movies, shows, episodes, fromNFO, fromName, unplayable int
	colls := map[string]map[string]int{}
	for _, it := range rep.Items {
		if it.Kind == detect.KindTVShow {
			shows++
			for _, s := range it.Seasons {
				episodes += len(s.Episodes)
			}
		} else {
			movies++
		}
		if it.MetaOrigin == detect.OriginNFO {
			fromNFO++
		} else {
			fromName++
		}
		if it.Unplayable {
			unplayable++
		}
		if c := it.Collection; c != nil {
			if colls[c.Kind] == nil {
				colls[c.Kind] = map[string]int{}
			}
			colls[c.Kind][c.Dir+"|"+c.Name]++
		}
	}
	fmt.Printf("== 汇总 %s\n", root)
	fmt.Printf("条目 %d：电影 %d，剧集 %d（共 %d 集）；来自 NFO %d，来自文件名 %d；无法播放 %d\n",
		len(rep.Items), movies, shows, episodes, fromNFO, fromName, unplayable)
	fmt.Printf("合集：发布包 %d，<set> %d，<series> %d\n", len(colls["pack"]), len(colls["set"]), len(colls["series"]))
	fmt.Printf("跳过目录 %d，无效 NFO %d，错误 %d\n", len(rep.SkippedDirs), len(rep.JunkNFO), len(rep.Errors))

	fmt.Println("== 发布包")
	var packs []string
	for k, n := range colls["pack"] {
		packs = append(packs, fmt.Sprintf("%4d  %s", n, k))
	}
	sort.Strings(packs)
	for _, p := range packs {
		fmt.Println(p)
	}
	fmt.Println("== 条目")
	for _, it := range rep.Items {
		rel := strings.TrimPrefix(it.Key, root)
		var b strings.Builder
		fmt.Fprintf(&b, "[%s][%s] %s", it.Kind[:2], it.MetaOrigin[:3], it.Title)
		if it.Year > 0 {
			fmt.Fprintf(&b, " (%d)", it.Year)
		}
		if it.Code != "" {
			fmt.Fprintf(&b, " #%s", it.Code)
		}
		if it.Kind == detect.KindTVShow {
			for _, s := range it.Seasons {
				fmt.Fprintf(&b, " S%d:%d集", s.Number, len(s.Episodes))
			}
		} else {
			parts := 0
			subs := 0
			for _, v := range it.Versions {
				if len(v.Parts) > parts {
					parts = len(v.Parts)
				}
				for _, p := range v.Parts {
					subs += len(p.Subtitles)
				}
			}
			fmt.Fprintf(&b, " v%d", len(it.Versions))
			if parts > 1 {
				fmt.Fprintf(&b, " 分段%d", parts)
			}
			if subs > 0 {
				fmt.Fprintf(&b, " 字幕%d", subs)
			}
		}
		var roles []string
		for role, refs := range it.Art {
			local := 0
			for _, r := range refs {
				if !r.Remote {
					local++
				}
			}
			roles = append(roles, fmt.Sprintf("%s%d/%d", role, local, len(refs)))
		}
		sort.Strings(roles)
		if len(roles) == 0 {
			roles = []string{"无图"}
		}
		fmt.Fprintf(&b, "  [%s]", strings.Join(roles, " "))
		if c := it.Collection; c != nil && c.Kind != "pack" {
			fmt.Fprintf(&b, "  {%s:%s}", c.Kind, c.Name)
		}
		if it.Unplayable {
			b.WriteString("  不可播放")
		}
		fmt.Fprintf(&b, "  <%s>", rel)
		fmt.Println(b.String())
	}
	for _, title := range []struct {
		name string
		list []string
	}{{"跳过目录", rep.SkippedDirs}, {"无效 NFO", rep.JunkNFO}, {"错误", rep.Errors}} {
		if len(title.list) == 0 {
			continue
		}
		fmt.Printf("== %s\n", title.name)
		for _, s := range title.list {
			fmt.Println(strings.TrimPrefix(s, root))
		}
	}
}
