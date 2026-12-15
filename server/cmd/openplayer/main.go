// Command openplayer is the OpenPlayer server: it indexes OpenList media
// libraries (NFO + artwork) and serves the Android app.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/api"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/config"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/source/openlist"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/store"
)

var version = "dev"

const usage = `用法: openplayer [-data 目录] <命令>

命令:
  serve            启动服务（默认）
  token            显示 App 连接用的访问令牌
  token -rotate    生成新令牌（旧令牌立即失效）
  ls [路径]        列出 OpenList 目录，用来检查连接
  detect [-json] <路径>
                   只读识别：列出该目录下会被识别成哪些电影、剧集和合集（不写数据库）
  version          显示版本
`

func main() {
	dataDir := flag.String("data", "", "数据目录（默认 $OPENPLAYER_DATA_DIR 或 ./data）")
	debug := flag.Bool("debug", os.Getenv("OPENPLAYER_DEBUG") != "", "输出调试日志")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	cmd, args := "serve", flag.Args()
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(*dataDir, log)
	case "token":
		err = token(*dataDir, args)
	case "ls":
		err = ls(*dataDir, args)
	case "detect":
		err = detectCmd(*dataDir, args)
	case "version":
		fmt.Println(version)
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}
}

func loadConfig(dataDir string) (*config.Config, error) {
	cfg, err := config.Load(dataDir)
	if err != nil {
		return nil, err
	}
	return cfg, cfg.Validate()
}

func newOpenList(cfg *config.Config) (*openlist.Client, error) {
	return openlist.New(openlist.Config{
		URL: cfg.OpenList.URL, PublicURL: cfg.OpenList.PublicURL,
		Username: cfg.OpenList.Username, Password: cfg.OpenList.Password,
		Token: cfg.OpenList.Token, Concurrency: cfg.OpenList.Concurrency,
	})
}

func serve(dataDir string, log *slog.Logger) error {
	cfg, err := loadConfig(dataDir)
	if err != nil {
		return err
	}
	created, err := cfg.EnsureAPIToken(false)
	if err != nil {
		return fmt.Errorf("api token: %w", err)
	}
	if created {
		log.Info("已生成 App 访问令牌（之后用 \"openplayer token\" 查看）", "token", cfg.APIToken)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer st.Close()
	ol, err := newOpenList(cfg)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr: cfg.Listen,
		Handler: (&api.Server{
			Version: version, Token: cfg.APIToken, Store: st, OpenList: ol, Log: log,
		}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("OpenPlayer 已启动", "version", version, "listen", cfg.Listen, "data", cfg.DataDir, "openlist", cfg.OpenList.URL)

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("正在停止…")
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
	return nil
}

func token(dataDir string, args []string) error {
	fs := flag.NewFlagSet("token", flag.ExitOnError)
	rotate := fs.Bool("rotate", false, "生成新令牌")
	_ = fs.Parse(args)
	cfg, err := config.Load(dataDir)
	if err != nil {
		return err
	}
	if _, err := cfg.EnsureAPIToken(*rotate); err != nil {
		return err
	}
	fmt.Println(cfg.APIToken)
	if *rotate {
		fmt.Fprintln(os.Stderr, "已生成新令牌。重启服务后生效，App 里需要重新填写。")
	}
	return nil
}

func ls(dataDir string, args []string) error {
	cfg, err := loadConfig(dataDir)
	if err != nil {
		return err
	}
	ol, err := newOpenList(cfg)
	if err != nil {
		return err
	}
	p := "/"
	if len(args) > 0 {
		p = args[0]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	entries, err := ol.List(ctx, p)
	if err != nil {
		return err
	}
	for _, e := range entries {
		kind := "F"
		if e.IsDir {
			kind = "D"
		}
		fmt.Printf("%s %12d  %s  %s\n", kind, e.Size, e.Modified.Format("2006-01-02 15:04"), e.Name)
	}
	fmt.Fprintf(os.Stderr, "%d 项\n", len(entries))
	return nil
}
