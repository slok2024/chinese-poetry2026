package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

var db *sql.DB

// Stats 与 meta.stats 的 JSON 对应
type DatasetStat struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Chars int64  `json:"chars"`
}

type NameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type AuthorStat struct {
	Name    string `json:"name"`
	WorkCnt int    `json:"work_count"`
}

type Stats struct {
	TotalWorks   int           `json:"total_works"`
	TotalChars   int64         `json:"total_chars"`
	TotalAuthors int           `json:"total_authors"`
	Datasets     []DatasetStat `json:"datasets"`
	Dynasties    []NameCount   `json:"dynasties"`
	TopAuthors   []AuthorStat  `json:"top_authors"`
	TopRhythmic  []NameCount   `json:"top_rhythmic"`
	Stars        struct {
		Tang300 int `json:"tang300"`
		Song300 int `json:"song300"`
	} `json:"stars"`
	BuiltAt string `json:"built_at"`
	Source  string `json:"source"`
}

var (
	statsCache *Stats
	statsOnce  sync.Once
)

// checkDBFile 快速校验用户手动选择的文件是否为可用的诗词数据库。
// 只读打开，检查核心数据表与统计信息是否存在，不修改文件内容。
func checkDBFile(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("无法读取所选文件：%v", err)
	}
	if st.IsDir() {
		return fmt.Errorf("所选路径是文件夹，请选择 .db 数据库文件")
	}
	if st.Size() < 1024 {
		return fmt.Errorf("所选文件过小，不像是诗词数据库")
	}
	dsn := "file:" + path + "?mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(1)"
	tdb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("无法打开所选文件：不是有效的 SQLite 数据库")
	}
	defer tdb.Close()
	var n int
	err = tdb.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('work','work_fts','work_tag','author','book','strain','meta')").Scan(&n)
	if err != nil || n < 7 {
		return fmt.Errorf("所选数据库缺少诗词数据表，不是本程序使用的数据库")
	}
	var raw string
	if err := tdb.QueryRow("SELECT v FROM meta WHERE k='stats'").Scan(&raw); err != nil || raw == "" {
		return fmt.Errorf("所选数据库缺少统计信息，无法使用")
	}
	return nil
}

func openDB(path string, maxConns int) error {
	dsn := "file:" + path + "?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)"
	if maxConns < 1 {
		maxConns = 16
	}
	var err error
	db, err = sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxConns)
	if err := db.Ping(); err != nil {
		return err
	}
	return nil
}

func loadStats() (*Stats, error) {
	var s Stats
	var raw string
	err := db.QueryRow("SELECT v FROM meta WHERE k='stats'").Scan(&raw)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func getStats() *Stats {
	statsOnce.Do(func() {
		s, err := loadStats()
		if err == nil {
			statsCache = s
		}
	})
	return statsCache
}

// resetCaches 清空所有由数据库内容生成的进程内缓存（统计、选集目录、分面），
// 在打开新数据库（含运行中切换数据库）后调用，避免继续沿用上一个库的数据。
func resetCaches() {
	statsOnce = sync.Once{}
	statsCache = nil
	dayOnce = sync.Once{}
	dayTang, dayCi = nil, nil
	tagCnt = 0
	masterpieceOnce = sync.Once{}
	masterpieceTags = nil
	facetCache.Lock()
	facetCache.m = map[string]*FacetData{}
	facetCache.Unlock()
}

// WorkBrief 列表用的精简作品信息
type WorkBrief struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	TitleS    string `json:"title_s"`
	Rhythmic  string `json:"rhythmic"`
	RhythmS   string `json:"rhythmic_s"`
	Author    string `json:"author"`
	AuthorS   string `json:"author_s"`
	Dynasty   string `json:"dynasty"`
	Dataset   string `json:"dataset"`
	Collection string `json:"collection"`
	Tags      string `json:"tags"`
	Excerpt   string `json:"excerpt"`
	CharCount int    `json:"char_count"`
	LineCount int    `json:"line_count"`

	TitleHL   []Range `json:"title_hl,omitempty"`
	AuthorHL  []Range `json:"author_hl,omitempty"`
	RhythmHL  []Range `json:"rhythm_hl,omitempty"`
	ExcerptHL []Range `json:"excerpt_hl,omitempty"`
	content   string
}

// excerpt 生成正文摘要：取前 n 行/字。
func makeExcerpt(content string, maxRunes int) string {
	rs := []rune(content)
	if len(rs) <= maxRunes {
		return content
	}
	// 截到完整行
	cut := string(rs[:maxRunes])
	if i := strings.LastIndex(cut, "\n"); i > maxRunes/2 {
		return cut[:i] + "…"
	}
	return cut + "…"
}

const workBriefCols = `w.id, w.title, w.title_s, w.rhythmic, w.rhythmic_s, w.author, w.author_s,
 w.dynasty, w.dataset, w.collection, w.tags, w.content, w.char_count, w.line_count`

func scanWorkBrief(sc interface{ Scan(...any) error }) (WorkBrief, error) {
	var w WorkBrief
	var content string
	err := sc.Scan(&w.ID, &w.Title, &w.TitleS, &w.Rhythmic, &w.RhythmS, &w.Author, &w.AuthorS,
		&w.Dynasty, &w.Dataset, &w.Collection, &w.Tags, &content, &w.CharCount, &w.LineCount)
	if err != nil {
		return w, err
	}
	w.content = content
	w.Excerpt = makeExcerpt(content, 96)
	return w, nil
}

// applyHighlight 根据检索词生成标题/作者/词牌/摘要的高亮区间与命中摘要。
func (w *WorkBrief) applyHighlight(phrases []string) {
	if len(phrases) == 0 {
		return
	}
	w.TitleHL = findRanges(w.Title, phrases)
	w.AuthorHL = findRanges(w.Author, phrases)
	w.RhythmHL = findRanges(w.Rhythmic, phrases)
	w.Excerpt, w.ExcerptHL = makeSnippet(w.content, phrases, 96)
}

func (w *WorkBrief) clearContent() {
	w.content = ""
}

var (
	datasetNames = map[string]string{
		"tang": "全唐诗", "song": "全宋诗", "ci": "全宋词", "yuan": "元曲",
		"yuding": "御定全唐诗", "huajian": "花间集", "nantang": "南唐二主词",
		"shijing": "诗经", "chuci": "楚辞", "sishu": "四书", "ymy": "幽梦影",
		"nalan": "纳兰词", "caocao": "曹操诗集", "shuimo": "水墨唐诗", "mengxue": "蒙学",
	}
)

func datasetName(k string) string {
	if n, ok := datasetNames[k]; ok {
		return n
	}
	return k
}

func jsonErr(err error) map[string]any {
	return map[string]any{"error": err.Error()}
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat("?,", n-1) + "?"
}

func itoa(n int64) string { return fmt.Sprintf("%d", n) }
