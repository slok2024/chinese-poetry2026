package main

import (
	"database/sql"
	"encoding/json"
	"io/fs"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- 通用响应 ----------

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{"ok": true, "data": v})
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{"ok": false, "error": msg})
}

func pageParams(r *http.Request) (page, size int) {
	q := r.URL.Query()
	page = atoiDef(q.Get("page"), 1)
	if page < 1 {
		page = 1
	}
	size = atoiDef(q.Get("size"), 20)
	if size < 1 || size > 100 {
		size = 20
	}
	return
}

func splitMulti(vals []string) []string {
	var out []string
	for _, v := range vals {
		for _, p := range strings.Split(v, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// ---------- 统计与缓存 ----------

var (
	facetCache = struct {
		sync.Mutex
		m map[string]*FacetData
	}{m: map[string]*FacetData{}}
	dayOnce sync.Once
	dayTang []int64
	dayCi   []int64
	tagCnt  int
	// 选集（唐诗三百首 / 宋词三百首）目录，首次访问时加载
	masterpieceOnce sync.Once
	masterpieceTags []NameCount
)

type FacetData struct {
	Total     int         `json:"total"`
	Dynasties []NameCount `json:"dynasties"`
	Tags      []NameCount `json:"tags"`
}

func initCaches() {
	dayOnce.Do(func() {
		loadIDs := func(tag string) []int64 {
			rows, err := db.Query("SELECT o.work_id FROM work_tag_ord o JOIN work w ON w.id=o.work_id WHERE o.tag=? ORDER BY o.ord", tag)
			if err != nil {
				return nil
			}
			defer rows.Close()
			var ids []int64
			for rows.Next() {
				var id int64
				if rows.Scan(&id) == nil {
					ids = append(ids, id)
				}
			}
			return ids
		}
		dayTang = loadIDs("唐诗三百首")
		dayCi = loadIDs("宋词三百首")
		_ = db.QueryRow("SELECT count(DISTINCT tag) FROM work_tag").Scan(&tagCnt)
	})
}

func loadMasterpieceTags() []NameCount {
	masterpieceOnce.Do(func() {
		rows, err := db.Query("SELECT o.tag, count(*) c FROM work_tag_ord o JOIN work w ON w.id=o.work_id GROUP BY o.tag ORDER BY c DESC")
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var it NameCount
			if rows.Scan(&it.Name, &it.Count) == nil {
				masterpieceTags = append(masterpieceTags, it)
			}
		}
	})
	return masterpieceTags
}

// hStats 全局统计
func hStats(w http.ResponseWriter, r *http.Request) {
	s := getStats()
	if s == nil {
		writeErr(w, 500, "统计数据不可用")
		return
	}
	var bookCnt int
	_ = db.QueryRow("SELECT count(*) FROM book").Scan(&bookCnt)
	writeJSON(w, map[string]any{
		"stats":      s,
		"book_count": bookCnt,
		"tag_count":  tagCnt,
	})
}

// hFacets 检索筛选面板所需的分面数据（可按数据集缓存）
func hFacets(w http.ResponseWriter, r *http.Request) {
	ds := r.URL.Query().Get("ds")
	if ds != "" && !validDatasets[ds] {
		ds = ""
	}
	if ds != "" {
		facetCache.Lock()
		fd := facetCache.m[ds]
		facetCache.Unlock()
		if fd != nil {
			writeJSON(w, fd)
			return
		}
	}
	fd := &FacetData{}
	where := ""
	and := ""
	var args []any
	if ds != "" {
		where = " WHERE dataset=?"
		and = " AND dynasty<>''"
		args = append(args, ds)
	} else {
		where = " WHERE dynasty<>''"
	}
	_ = db.QueryRow("SELECT count(*) FROM work_meta h"+where, args...).Scan(&fd.Total)

	rows, err := db.Query("SELECT dynasty, count(*) c FROM work_meta"+where+and+" GROUP BY dynasty ORDER BY c DESC", args...)
	if err == nil {
		for rows.Next() {
			var n string
			var c int
			if rows.Scan(&n, &c) == nil {
				fd.Dynasties = append(fd.Dynasties, NameCount{Name: n, Count: c})
			}
		}
		rows.Close()
	}
	if fd.Dynasties == nil {
		fd.Dynasties = []NameCount{}
	}

	var trows *sql.Rows
	if ds != "" {
		trows, err = db.Query("SELECT tg.tag, count(*) c FROM work_tag tg JOIN work_meta h ON h.id=tg.work_id WHERE h.dataset=? GROUP BY tg.tag ORDER BY c DESC LIMIT 48", ds)
	} else {
		trows, err = db.Query("SELECT tag, count(*) c FROM work_tag GROUP BY tag ORDER BY c DESC LIMIT 48")
	}
	if err == nil {
		for trows.Next() {
			var n string
			var c int
			if trows.Scan(&n, &c) == nil {
				fd.Tags = append(fd.Tags, NameCount{Name: n, Count: c})
			}
		}
		trows.Close()
	}
	if fd.Tags == nil {
		fd.Tags = []NameCount{}
	}
	if ds != "" {
		facetCache.Lock()
		facetCache.m[ds] = fd
		facetCache.Unlock()
	}
	writeJSON(w, fd)
}

// ---------- 检索 ----------

func hSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := pageParams(r)
	p := &SearchParams{
		Q:        q.Get("q"),
		Field:    q.Get("field"),
		Datasets: splitMulti(q["dataset"]),
		Dynasty:  q.Get("dynasty"),
		Tag:      q.Get("tag"),
		Sort:     q.Get("sort"),
		Page:     page,
		Size:     size,
	}
	res, err := doSearch(p)
	if err != nil {
		writeErr(w, 500, "检索失败: "+err.Error())
		return
	}
	writeJSON(w, res)
}

// ---------- 名篇（唐诗三百首 / 宋词三百首 按原书顺序） ----------

type MasterpieceResp struct {
	Tag    string      `json:"tag"`
	Total  int         `json:"total"`
	Page   int         `json:"page"`
	Size   int         `json:"size"`
	MS     float64     `json:"ms"`
	Items  []WorkBrief `json:"items"`
	Ord    []int       `json:"ord"` // 与 Items 对应的原书序号
	Exists bool        `json:"-"`
}

func hMasterpiece(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := pageParams(r)
	if size < 1 || size > 100 {
		size = 20
	}
	tags := loadMasterpieceTags()
	if len(tags) == 0 {
		writeErr(w, 500, "选集顺序数据不可用")
		return
	}
	tag := q.Get("tag")
	valid := false
	for _, t := range tags {
		if t.Name == tag {
			valid = true
			break
		}
	}
	if tag == "" || !valid {
		tag = tags[0].Name
	}
	start := time.Now()
	var total int
	if err := db.QueryRow("SELECT count(*) FROM work_tag_ord o JOIN work w ON w.id=o.work_id WHERE o.tag=?", tag).Scan(&total); err != nil {
		writeErr(w, 500, "查询失败: "+err.Error())
		return
	}
	resp := MasterpieceResp{Tag: tag, Total: total, Page: page, Size: size, Items: []WorkBrief{}, Ord: []int{}}
	if (page-1)*size >= total {
		resp.MS = float64(time.Since(start).Microseconds()) / 1000
		writeJSON(w, resp)
		return
	}
	rows, err := db.Query("SELECT o.ord, "+workBriefCols+" FROM work_tag_ord o JOIN work w ON w.id=o.work_id WHERE o.tag=? ORDER BY o.ord LIMIT ? OFFSET ?", tag, size, (page-1)*size)
	if err != nil {
		writeErr(w, 500, "查询失败: "+err.Error())
		return
	}
	defer rows.Close()
	for rows.Next() {
		var ord int
		var wb WorkBrief
		var content string
		err := rows.Scan(&ord, &wb.ID, &wb.Title, &wb.TitleS, &wb.Rhythmic, &wb.RhythmS, &wb.Author, &wb.AuthorS,
			&wb.Dynasty, &wb.Dataset, &wb.Collection, &wb.Tags, &content, &wb.CharCount, &wb.LineCount)
		if err != nil {
			writeErr(w, 500, "读取失败: "+err.Error())
			return
		}
		wb.Excerpt = makeExcerpt(content, 96)
		resp.Items = append(resp.Items, wb)
		resp.Ord = append(resp.Ord, ord)
	}
	resp.MS = float64(time.Since(start).Microseconds()) / 1000
	writeJSON(w, resp)
}

// hMasterpieceTags 返回全部选集及篇数
func hMasterpieceTags(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"items": loadMasterpieceTags()})
}

// ---------- 作品详情 ----------

type AuthorBrief struct {
	Name      string        `json:"name"`
	NameS     string        `json:"name_s"`
	Dynasty   string        `json:"dynasty"`
	Bio       string        `json:"bio"`
	WorkCount int           `json:"work_count"`
	Datasets  []DatasetStat `json:"datasets"`
}

type NavRef struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type BookRef struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Category string `json:"category"`
}

type WorkDetail struct {
	ID         int64        `json:"id"`
	UID        string       `json:"uid"`
	Dataset    string       `json:"dataset"`
	Collection string       `json:"collection"`
	Title      string       `json:"title"`
	TitleS     string       `json:"title_s"`
	Rhythmic   string       `json:"rhythmic"`
	RhythmicS  string       `json:"rhythmic_s"`
	Author     string       `json:"author"`
	AuthorS    string       `json:"author_s"`
	Dynasty    string       `json:"dynasty"`
	Volume     string       `json:"volume"`
	Section    string       `json:"section"`
	Chapter    string       `json:"chapter"`
	BookID     int64        `json:"book_id,omitempty"`
	Tags       []string     `json:"tags"`
	Content    string       `json:"content"`
	ContentS   string       `json:"content_s"`
	Notes      string       `json:"notes"`
	Bio        string       `json:"bio"`
	Meta       string       `json:"meta,omitempty"`
	LineCount  int          `json:"line_count"`
	CharCount  int          `json:"char_count"`
	HasStrain  bool         `json:"has_strain"`
	Strain     []string     `json:"strain_lines,omitempty"`
	AuthorInfo *AuthorBrief `json:"author_info,omitempty"`
	Book       *BookRef     `json:"book,omitempty"`
	Prev       *NavRef      `json:"prev,omitempty"`
	Next       *NavRef      `json:"next,omitempty"`
	SameAuthor []WorkBrief  `json:"same_author,omitempty"`
	SameRhythm []WorkBrief  `json:"same_rhythm,omitempty"`
}

func hWork(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "无效的作品编号")
		return
	}
	var d WorkDetail
	var bookID sql.NullInt64
	var hasStrain int
	var tagsRaw string
	err = db.QueryRow(`SELECT id, uid, dataset, collection, title, title_s, rhythmic, rhythmic_s,
		author, author_s, dynasty, volume, section, chapter, book_id, tags, content, content_s,
		coalesce(notes,''), coalesce(bio,''), coalesce(meta,''), line_count, char_count, has_strain
		FROM work WHERE id=?`, id).Scan(
		&d.ID, &d.UID, &d.Dataset, &d.Collection, &d.Title, &d.TitleS, &d.Rhythmic, &d.RhythmicS,
		&d.Author, &d.AuthorS, &d.Dynasty, &d.Volume, &d.Section, &d.Chapter, &bookID, &tagsRaw,
		&d.Content, &d.ContentS, &d.Notes, &d.Bio, &d.Meta, &d.LineCount, &d.CharCount, &hasStrain)
	if err == sql.ErrNoRows {
		writeErr(w, 404, "作品不存在")
		return
	}
	if err != nil {
		writeErr(w, 500, "查询失败: "+err.Error())
		return
	}
	if bookID.Valid {
		d.BookID = bookID.Int64
	}
	d.HasStrain = hasStrain == 1
	d.Tags = splitTags(tagsRaw)

	// 平仄：逐行对齐正文
	if d.HasStrain {
		var st sql.NullString
		if err := db.QueryRow("SELECT strains FROM strain WHERE work_id=?", id).Scan(&st); err == nil && st.Valid {
			cl := strings.Split(d.Content, "\n")
			sl := strings.Split(st.String, "\n")
			// 去掉正文末尾空行带来的空元素
			for len(cl) > 0 && cl[len(cl)-1] == "" {
				cl = cl[:len(cl)-1]
			}
			aligned := make([]string, len(cl))
			for i := range cl {
				if i < len(sl) {
					aligned[i] = sl[i]
				}
			}
			d.Strain = aligned
		}
	}

	// 作者信息
	ab := &AuthorBrief{Name: d.Author, NameS: d.AuthorS, Dynasty: d.Dynasty}
	var dsStr string
	err = db.QueryRow("SELECT name, name_s, dynasty, coalesce(bio,''), work_count, coalesce(datasets,'') FROM author WHERE name_s=?", d.AuthorS).
		Scan(&ab.Name, &ab.NameS, &ab.Dynasty, &ab.Bio, &ab.WorkCount, &dsStr)
	if err == sql.ErrNoRows {
		_ = db.QueryRow("SELECT count(*) FROM work WHERE author_s=?", d.AuthorS).Scan(&ab.WorkCount)
	} else if err != nil {
		ab = nil
	}
	if ab != nil {
		for _, k := range strings.Split(dsStr, ",") {
			if k == "" {
				continue
			}
			var c int
			if db.QueryRow("SELECT count(*) FROM work WHERE author_s=? AND dataset=?", d.AuthorS, k).Scan(&c) == nil {
				ab.Datasets = append(ab.Datasets, DatasetStat{Key: k, Name: datasetName(k), Count: c})
			}
		}
		d.AuthorInfo = ab
	}

	// 所属典籍
	if d.BookID > 0 {
		var b BookRef
		if db.QueryRow("SELECT id, title, category FROM book WHERE id=?", d.BookID).Scan(&b.ID, &b.Title, &b.Category) == nil {
			d.Book = &b
		}
	}

	// 上一篇 / 下一篇
	navQuery := func(prev bool) *NavRef {
		var n NavRef
		var row *sql.Row
		if d.BookID > 0 {
			if prev {
				row = db.QueryRow("SELECT id, title FROM work WHERE book_id=? AND id<? ORDER BY id DESC LIMIT 1", d.BookID, d.ID)
			} else {
				row = db.QueryRow("SELECT id, title FROM work WHERE book_id=? AND id>? ORDER BY id ASC LIMIT 1", d.BookID, d.ID)
			}
		} else if d.AuthorS != "" {
			if prev {
				row = db.QueryRow("SELECT id, title FROM work WHERE author_s=? AND id<? ORDER BY id DESC LIMIT 1", d.AuthorS, d.ID)
			} else {
				row = db.QueryRow("SELECT id, title FROM work WHERE author_s=? AND id>? ORDER BY id ASC LIMIT 1", d.AuthorS, d.ID)
			}
		}
		if row == nil {
			return nil
		}
		var title sql.NullString
		if err := row.Scan(&n.ID, &title); err != nil {
			return nil
		}
		n.Title = title.String
		if n.Title == "" {
			n.Title = "无题"
		}
		return &n
	}
	d.Prev = navQuery(true)
	d.Next = navQuery(false)

	// 同作者其他作品（按收录顺序前 8）
	if d.AuthorS != "" {
		if rows, err := db.Query("SELECT "+workBriefCols+" FROM work w JOIN work_meta h ON h.id=w.id WHERE w.author_s=? AND w.id<>? AND h.clean=1 ORDER BY w.id LIMIT 8", d.AuthorS, d.ID); err == nil {
			for rows.Next() {
				if wb, err := scanWorkBrief(rows); err == nil {
					wb.clearContent()
					d.SameAuthor = append(d.SameAuthor, wb)
				}
			}
			rows.Close()
		}
	}

	// 同词牌名作（仅词牌作品）
	if d.RhythmicS != "" {
		if rows, err := db.Query("SELECT "+workBriefCols+" FROM work w JOIN work_meta h ON h.id=w.id WHERE w.rhythmic_s=? AND w.id<>? AND h.clean=1 ORDER BY w.id LIMIT 8", d.RhythmicS, d.ID); err == nil {
			for rows.Next() {
				if wb, err := scanWorkBrief(rows); err == nil {
					wb.clearContent()
					d.SameRhythm = append(d.SameRhythm, wb)
				}
			}
			rows.Close()
		}
	}

	writeJSON(w, d)
}

func splitTags(s string) []string {
	out := []string{}
	if s == "" {
		return out
	}
	for _, t := range strings.Split(s, ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ---------- 作者 ----------

type AuthorResp struct {
	Author AuthorBrief `json:"author"`
	Total  int         `json:"total"`
	Page   int         `json:"page"`
	Size   int         `json:"size"`
	Sort   string      `json:"sort"`
	Items  []WorkBrief `json:"items"`
}

func hAuthor(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	name := strings.TrimSpace(q.Get("name"))
	if name == "" {
		writeErr(w, 400, "缺少作者名")
		return
	}
	page, size := pageParams(r)
	sort := q.Get("sort")
	if sort != "id" && sort != "length" {
		sort = "id"
	}
	var a AuthorBrief
	var dsStr string
	err := db.QueryRow("SELECT name, name_s, dynasty, coalesce(bio,''), work_count, coalesce(datasets,'') FROM author WHERE name_s=?", name).
		Scan(&a.Name, &a.NameS, &a.Dynasty, &a.Bio, &a.WorkCount, &dsStr)
	if err == sql.ErrNoRows {
		writeErr(w, 404, "未找到该作者")
		return
	}
	if err != nil {
		writeErr(w, 500, "查询失败: "+err.Error())
		return
	}
	for _, k := range strings.Split(dsStr, ",") {
		if k == "" {
			continue
		}
		var c int
		if db.QueryRow("SELECT count(*) FROM work WHERE author_s=? AND dataset=?", a.NameS, k).Scan(&c) == nil {
			a.Datasets = append(a.Datasets, DatasetStat{Key: k, Name: datasetName(k), Count: c})
		}
	}
	var total int
	_ = db.QueryRow("SELECT count(*) FROM work WHERE author_s=?", name).Scan(&total)
	resp := AuthorResp{Author: a, Total: total, Page: page, Size: size, Sort: sort, Items: []WorkBrief{}}
	fetch := func(clean int) (int, []WorkBrief, error) {
		cond := " WHERE w.author_s=?"
		if clean == 1 {
			cond += " AND h.clean=1"
		}
		order := " ORDER BY w.id"
		if sort == "length" {
			order = " ORDER BY w.char_count DESC, w.id"
		}
		var n int
		if err := db.QueryRow("SELECT count(*) FROM work w JOIN work_meta h ON h.id=w.id"+cond, name).Scan(&n); err != nil {
			return 0, nil, err
		}
		items := []WorkBrief{}
		if n == 0 || (page-1)*size >= n {
			return n, items, nil
		}
		rows, err := db.Query("SELECT "+workBriefCols+" FROM work w JOIN work_meta h ON h.id=w.id"+cond+order+" LIMIT ? OFFSET ?", name, size, (page-1)*size)
		if err != nil {
			return 0, nil, err
		}
		defer rows.Close()
		for rows.Next() {
			if wb, err := scanWorkBrief(rows); err == nil {
				wb.clearContent()
				items = append(items, wb)
			}
		}
		return n, items, rows.Err()
	}
	// 优先只展示完整作品，作者名下全是残句时再回退展示全部
	n, items, err := fetch(1)
	if err != nil {
		writeErr(w, 500, "查询作品失败: "+err.Error())
		return
	}
	if n == 0 && total > 0 {
		n, items, err = fetch(0)
		if err != nil {
			writeErr(w, 500, "查询作品失败: "+err.Error())
			return
		}
	}
	resp.Total = n
	if items != nil {
		resp.Items = items
	}
	writeJSON(w, resp)
}

// ---------- 作者列表 ----------

type AuthorItem struct {
	Name      string `json:"name"`
	NameS     string `json:"name_s"`
	Dynasty   string `json:"dynasty"`
	WorkCount int    `json:"work_count"`
	CharCount int64  `json:"char_count"`
	Bio       string `json:"bio"`
}

type AuthorsResp struct {
	Total int          `json:"total"`
	Page  int          `json:"page"`
	Size  int          `json:"size"`
	Sort  string       `json:"sort"`
	Items []AuthorItem `json:"items"`
}

func hAuthors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := pageParams(r)
	sort := q.Get("sort")
	kw := strings.TrimSpace(q.Get("q"))

	where := []string{"1=1"}
	args := []any{}
	if kw != "" {
		s := t2s(kw)
		where = append(where, "name_s>=? AND name_s<?")
		args = append(args, s, s+"\U0010FFFF")
	} else if sort != "name" {
		where = append(where, "work_count>0")
	}
	order := " ORDER BY work_count DESC, id"
	switch sort {
	case "name":
		order = " ORDER BY name_s"
	case "chars":
		order = " ORDER BY char_count DESC, id"
	case "work_count":
	default:
		sort = "work_count"
	}
	cond := strings.Join(where, " AND ")
	resp := AuthorsResp{Page: page, Size: size, Sort: sort, Items: []AuthorItem{}}
	_ = db.QueryRow("SELECT count(*) FROM author WHERE "+cond, args...).Scan(&resp.Total)
	if (page-1)*size >= resp.Total {
		writeJSON(w, resp)
		return
	}
	rows, err := db.Query("SELECT name, name_s, dynasty, work_count, char_count, substr(coalesce(bio,''),1,120) FROM author WHERE "+cond+order+" LIMIT ? OFFSET ?", append(args, size, (page-1)*size)...)
	if err != nil {
		writeErr(w, 500, "查询失败: "+err.Error())
		return
	}
	defer rows.Close()
	for rows.Next() {
		var a AuthorItem
		if rows.Scan(&a.Name, &a.NameS, &a.Dynasty, &a.WorkCount, &a.CharCount, &a.Bio) == nil {
			resp.Items = append(resp.Items, a)
		}
	}
	writeJSON(w, resp)
}

// ---------- 典籍 ----------

type BookGroup struct {
	Volume  string      `json:"volume"`
	Section string      `json:"section"`
	Count   int         `json:"count"`
	Works   []WorkBrief `json:"works"`
}

func hBooks(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, key, title, title_s, author, dynasty, category, abstract, work_count, char_count, length(intro) FROM book ORDER BY id")
	if err != nil {
		writeErr(w, 500, "查询失败: "+err.Error())
		return
	}
	defer rows.Close()
	type bookItem struct {
		ID        int64  `json:"id"`
		Key       string `json:"key"`
		Title     string `json:"title"`
		TitleS    string `json:"title_s"`
		Author    string `json:"author"`
		Dynasty   string `json:"dynasty"`
		Category  string `json:"category"`
		Abstract  string `json:"abstract"`
		WorkCount int    `json:"work_count"`
		CharCount int    `json:"char_count"`
		IntroLen  int    `json:"intro_len"`
	}
	items := []bookItem{}
	for rows.Next() {
		var b bookItem
		if rows.Scan(&b.ID, &b.Key, &b.Title, &b.TitleS, &b.Author, &b.Dynasty, &b.Category, &b.Abstract, &b.WorkCount, &b.CharCount, &b.IntroLen) == nil {
			items = append(items, b)
		}
	}
	writeJSON(w, map[string]any{"items": items})
}

type BookDetail struct {
	ID        int64       `json:"id"`
	Key       string      `json:"key"`
	Title     string      `json:"title"`
	Author    string      `json:"author"`
	Category  string      `json:"category"`
	Abstract  string      `json:"abstract"`
	Intro     string      `json:"intro"`
	WorkCount int         `json:"work_count"`
	CharCount int         `json:"char_count"`
	Groups    []BookGroup `json:"groups"`
}

func hBook(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "无效的典籍编号")
		return
	}
	var b BookDetail
	err = db.QueryRow("SELECT id, key, title, author, coalesce(abstract,''), coalesce(intro,''), work_count, char_count FROM book WHERE id=?", id).
		Scan(&b.ID, &b.Key, &b.Title, &b.Author, &b.Abstract, &b.Intro, &b.WorkCount, &b.CharCount)
	if err == sql.ErrNoRows {
		writeErr(w, 404, "典籍不存在")
		return
	}
	if err != nil {
		writeErr(w, 500, "查询失败: "+err.Error())
		return
	}
	rows, err := db.Query("SELECT "+workBriefCols+", w.volume, w.section, w.chapter FROM work w WHERE w.book_id=? ORDER BY w.id", id)
	if err != nil {
		writeErr(w, 500, "查询作品失败: "+err.Error())
		return
	}
	defer rows.Close()
	idx := map[string]int{}
	for rows.Next() {
		var wb WorkBrief
		var content, vol, sec, chap string
		if err := rows.Scan(&wb.ID, &wb.Title, &wb.TitleS, &wb.Rhythmic, &wb.RhythmS, &wb.Author, &wb.AuthorS,
			&wb.Dynasty, &wb.Dataset, &wb.Collection, &wb.Tags, &content, &wb.CharCount, &wb.LineCount, &vol, &sec, &chap); err != nil {
			continue
		}
		wb.Excerpt = makeExcerpt(content, 90)
		key := vol + "\x00" + sec
		gi, ok := idx[key]
		if !ok {
			gi = len(b.Groups)
			idx[key] = gi
			b.Groups = append(b.Groups, BookGroup{Volume: vol, Section: sec})
		}
		// 章节名不同时把章节标注到标题前的副标题
		if chap != "" && chap != wb.Title {
			wb.Rhythmic = chap // 借用展示位显示篇名（仅当标题为空时更有用）
			if wb.Title != "" {
				wb.Rhythmic = ""
			}
		}
		b.Groups[gi].Works = append(b.Groups[gi].Works, wb)
		b.Groups[gi].Count++
	}
	if b.Groups == nil {
		b.Groups = []BookGroup{}
	}
	writeJSON(w, b)
}

// ---------- 随机与每日一首 ----------

func hRandom(w http.ResponseWriter, r *http.Request) {
	ds := r.URL.Query().Get("ds")
	if ds != "" && !validDatasets[ds] {
		ds = ""
	}
	// 从完整作品（clean=1）的编号区间里随机取，命中概率高
	var minID, maxID int64
	var cnt int
	if ds != "" {
		_ = db.QueryRow("SELECT min(id), max(id), count(*) FROM work_meta WHERE clean=1 AND dataset=?", ds).Scan(&minID, &maxID, &cnt)
	}
	if ds == "" || cnt == 0 {
		ds = ""
		_ = db.QueryRow("SELECT min(id), max(id), count(*) FROM work_meta WHERE clean=1").Scan(&minID, &maxID, &cnt)
	}
	if cnt == 0 || maxID <= minID {
		writeErr(w, 500, "数据库中没有可用作品")
		return
	}
	span := maxID - minID + 1
	randN := rand.New(rand.NewSource(time.Now().UnixNano()))
	for i := 0; i < 24; i++ {
		start := minID + randN.Int63n(span)
		var id int64
		var wds string
		var clean int
		err := db.QueryRow("SELECT id, dataset, clean FROM work_meta WHERE id>=? ORDER BY id LIMIT 1", start).Scan(&id, &wds, &clean)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			break
		}
		if clean == 1 && (ds == "" || wds == ds) {
			writeJSON(w, map[string]any{"id": id})
			return
		}
	}
	// 兜底：在完整作品集合中按序号偏移挑选
	var q string
	var args []any
	if ds != "" {
		q = "SELECT id FROM work_meta WHERE clean=1 AND dataset=? ORDER BY id LIMIT 1 OFFSET ?"
		args = []any{ds, randN.Intn(cnt)}
	} else {
		q = "SELECT id FROM work_meta WHERE clean=1 ORDER BY id LIMIT 1 OFFSET ?"
		args = []any{randN.Intn(cnt)}
	}
	var id int64
	if err := db.QueryRow(q, args...).Scan(&id); err != nil {
		writeErr(w, 500, "随机选取失败")
		return
	}
	writeJSON(w, map[string]any{"id": id})
}

type DayPoem struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Dynasty  string `json:"dynasty"`
	Rhythmic string `json:"rhythmic"`
	Content  string `json:"content"`
}

func dayPoem(ids []int64, idx int) *DayPoem {
	if len(ids) == 0 {
		return nil
	}
	id := ids[idx%len(ids)]
	var p DayPoem
	err := db.QueryRow("SELECT id, title, author, dynasty, rhythmic, content FROM work WHERE id=?", id).
		Scan(&p.ID, &p.Title, &p.Author, &p.Dynasty, &p.Rhythmic, &p.Content)
	if err != nil {
		return nil
	}
	return &p
}

func hDay(w http.ResponseWriter, r *http.Request) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	now := time.Now().In(loc)
	doy := now.YearDay()
	writeJSON(w, map[string]any{
		"date":  now.Format("2006-01-02"),
		"tang":  dayPoem(dayTang, doy),
		"ci":    dayPoem(dayCi, doy),
		"count": len(dayTang),
	})
}

// ---------- 联想 ----------

type SugTitle struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Author string `json:"author"`
}

func hSuggest(w http.ResponseWriter, r *http.Request) {
	kw := strings.TrimSpace(r.URL.Query().Get("q"))
	typ := r.URL.Query().Get("type")
	res := map[string]any{}
	if kw == "" {
		writeJSON(w, res)
		return
	}
	s := t2s(kw)
	hi := s + "\U0010FFFF"
	if typ == "" || typ == "author" {
		items := []NameCount{}
		if rows, err := db.Query("SELECT name, work_count FROM author WHERE name_s>=? AND name_s<? ORDER BY work_count DESC LIMIT 6", s, hi); err == nil {
			for rows.Next() {
				var it NameCount
				if rows.Scan(&it.Name, &it.Count) == nil {
					items = append(items, it)
				}
			}
			rows.Close()
		}
		res["authors"] = items
	}
	if typ == "" || typ == "title" {
		items := []SugTitle{}
		if rows, err := db.Query("SELECT id, title, author FROM work w WHERE w.title_s<>'' AND w.title_s>=? AND w.title_s<? ORDER BY w.id LIMIT 8", s, hi); err == nil {
			for rows.Next() {
				var it SugTitle
				if rows.Scan(&it.ID, &it.Title, &it.Author) == nil {
					items = append(items, it)
				}
			}
			rows.Close()
		}
		res["titles"] = items
	}
	if typ == "" || typ == "rhythmic" {
		items := []NameCount{}
		if rows, err := db.Query("SELECT rhythmic_s, count(*) c FROM work WHERE rhythmic_s<>'' AND rhythmic_s>=? AND rhythmic_s<? GROUP BY 1 ORDER BY c DESC LIMIT 8", s, hi); err == nil {
			for rows.Next() {
				var it NameCount
				if rows.Scan(&it.Name, &it.Count) == nil {
					items = append(items, it)
				}
			}
			rows.Close()
		}
		res["rhythmic"] = items
	}
	writeJSON(w, res)
}

// ---------- 标签列表 ----------

func hTags(w http.ResponseWriter, r *http.Request) {
	ds := r.URL.Query().Get("ds")
	if ds != "" && !validDatasets[ds] {
		ds = ""
	}
	items := []NameCount{}
	var rows *sql.Rows
	var err error
	if ds != "" {
		rows, err = db.Query("SELECT tg.tag, count(*) c FROM work_tag tg JOIN work_meta h ON h.id=tg.work_id WHERE h.dataset=? GROUP BY tg.tag ORDER BY c DESC", ds)
	} else {
		rows, err = db.Query("SELECT tag, count(*) c FROM work_tag GROUP BY tag ORDER BY c DESC")
	}
	if err != nil {
		writeErr(w, 500, "查询失败: "+err.Error())
		return
	}
	defer rows.Close()
	for rows.Next() {
		var it NameCount
		if rows.Scan(&it.Name, &it.Count) == nil {
			items = append(items, it)
		}
	}
	writeJSON(w, map[string]any{"items": items})
}

// ---------- 静态页面 ----------

func staticHandler(webFS fs.FS) http.Handler {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		sub = webFS
	}
	fileServer := http.FileServerFS(sub)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// API 路径不落到静态资源
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, 404, "接口不存在")
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
