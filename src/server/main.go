package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed all:web
var webFS embed.FS

// Config 服务运行参数（命令行与图形界面共用）
type Config struct {
	DBPath   string // SQLite 数据库文件路径
	Addr     string // 监听地址，如 ":8080"（等价于 0.0.0.0:8080，局域网可访问）
	Conc     int    // 数据库最大并发连接数
	AutoOpen bool   // 启动成功后是否自动打开浏览器
}

// Service 运行中的 HTTP 服务句柄
type Service struct {
	srv  *http.Server
	Port int
}

// Close 停止 HTTP 服务并释放数据库连接，可安全重复调用。
func (s *Service) Close() {
	if s == nil || s.srv == nil {
		return
	}
	svcMu.Lock()
	defer svcMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
	_ = s.srv.Close()
	if db != nil {
		_ = db.Close()
		db = nil
	}
}

// svcMu 串行化服务的启停，避免两次启停交错操作全局数据库句柄
var svcMu sync.Mutex

// defaultDBPath 依次寻找：可执行文件同目录的 poetry.db → F:/中华诗歌/poetry.db → 当前目录的 poetry.db
func defaultDBPath() string {
	cands := []string{}
	if exe, err := os.Executable(); err == nil {
		cands = append(cands, filepath.Join(filepath.Dir(exe), "poetry.db"))
	}
	cands = append(cands, "F:/中华诗歌/poetry.db", "poetry.db")
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return "F:/中华诗歌/poetry.db"
}

// buildMux 组装全部接口与内嵌前端的路由表
func buildMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/stats", hStats)
	mux.HandleFunc("GET /api/facets", hFacets)
	mux.HandleFunc("GET /api/search", hSearch)
	mux.HandleFunc("GET /api/work/{id}", hWork)
	mux.HandleFunc("GET /api/author", hAuthor)
	mux.HandleFunc("GET /api/authors", hAuthors)
	mux.HandleFunc("GET /api/masterpiece", hMasterpiece)
	mux.HandleFunc("GET /api/masterpiece/tags", hMasterpieceTags)
	mux.HandleFunc("GET /api/books", hBooks)
	mux.HandleFunc("GET /api/book/{id}", hBook)
	mux.HandleFunc("GET /api/random", hRandom)
	mux.HandleFunc("GET /api/day", hDay)
	mux.HandleFunc("GET /api/suggest", hSuggest)
	mux.HandleFunc("GET /api/tags", hTags)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"status": "ok"})
	})

	// 静态前端：/ 开头全部交给嵌入文件系统的文件服务
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("内嵌前端目录读取失败: %v", err)
	}
	static := http.FileServerFS(sub)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, 404, "接口不存在")
			return
		}
		// 单页应用：无扩展名的路径回退到 index.html
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(sub, p); err != nil {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			static.ServeHTTP(w, r2)
			return
		}
		static.ServeHTTP(w, r)
	})
	return mux
}

// serve 打开数据库、预热缓存并在后台开始监听。成功后返回可停止的服务句柄。
func serve(cfg Config) (*Service, error) {
	svcMu.Lock()
	defer svcMu.Unlock()

	if strings.TrimSpace(cfg.Addr) == "" {
		cfg.Addr = ":8080"
	}
	if cfg.Conc < 1 {
		cfg.Conc = 16
	}
	if _, err := os.Stat(cfg.DBPath); err != nil {
		return nil, fmt.Errorf("找不到数据库文件：%s", cfg.DBPath)
	}
	initT2S()
	if db != nil {
		_ = db.Close()
		db = nil
	}
	if err := openDB(cfg.DBPath, cfg.Conc); err != nil {
		return nil, fmt.Errorf("打开数据库失败：%v", err)
	}
	if s, err := loadStats(); err != nil || s == nil {
		_ = db.Close()
		db = nil
		return nil, fmt.Errorf("数据库缺少统计信息，请重新运行建库脚本")
	}
	getStats()
	initCaches()

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		_ = db.Close()
		db = nil
		return nil, fmt.Errorf("端口监听失败（%s）：%v", cfg.Addr, err)
	}
	port := 0
	if ta, ok := ln.Addr().(*net.TCPAddr); ok {
		port = ta.Port
	}
	srv := &http.Server{
		Handler:           gzipMiddleware(buildMux()),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("服务异常退出: %v", err)
		}
	}()
	return &Service{srv: srv, Port: port}, nil
}

// runCLI 命令行模式：不显示窗口，按 Ctrl+C 退出
func runCLI(cfg Config) int {
	log.SetFlags(log.Ltime)
	log.Printf("中华诗歌 · 检索服务启动中…")
	svc, err := serve(cfg)
	if err != nil {
		log.Printf("启动失败: %v", err)
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer svc.Close()

	local, lans := accessURLs(svc.Port)
	fmt.Println("==============================================")
	fmt.Println("  中华诗歌 · 诗词检索服务已启动")
	fmt.Println("  本机访问: " + local)
	for _, u := range lans {
		fmt.Println("  局域网:   " + u)
	}
	fmt.Println("  数据库:   " + cfg.DBPath)
	fmt.Println("  并发连接: " + strconv.Itoa(cfg.Conc) + "    按 Ctrl+C 退出")
	fmt.Println("==============================================")

	if cfg.AutoOpen {
		go openURL(local)
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	return 0
}

func main() {
	flagDB := flag.String("db", defaultDBPath(), "SQLite 数据库文件路径")
	flagAddr := flag.String("addr", ":8080", "监听地址，默认 :8080（等价 0.0.0.0:8080，局域网可访问）")
	flagConc := flag.Int("concurrency", 16, "数据库最大并发连接数（1–256）")
	flagOpen := flag.Bool("open", true, "启动后自动打开浏览器（默认开启）")
	flagNoGUI := flag.Bool("nogui", false, "不显示图形界面，以命令行方式运行服务")
	flag.Parse()

	cfg := Config{DBPath: *flagDB, Addr: *flagAddr, Conc: *flagConc, AutoOpen: *flagOpen}
	if !*flagNoGUI && useGUI {
		os.Exit(runGUI(cfg))
	}
	os.Exit(runCLI(cfg))
}
