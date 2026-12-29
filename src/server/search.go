package main

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// SearchParams 搜索请求参数（全部来自 URL query）
type SearchParams struct {
	Q        string
	Field    string // all/title/author/content/rhythmic
	Datasets []string
	Dynasty  string
	Tag      string
	Sort     string // relevance/id/length/length_asc
	Page     int
	Size     int
}

var validFieldCols = map[string]string{
	"all":      "{title_s author_s rhythmic_s content_s}",
	"title":    "title_s",
	"author":   "author_s",
	"content":  "content_s",
	"rhythmic": "rhythmic_s",
}

var validDatasets = map[string]bool{
	"tang": true, "song": true, "ci": true, "yuan": true, "yuding": true,
	"huajian": true, "nantang": true, "shijing": true, "chuci": true,
	"sishu": true, "ymy": true, "nalan": true, "caocao": true, "shuimo": true, "mengxue": true,
}

// buildFTS 把用户输入转为 FTS5 查询表达式。
// 规则：先整体转简体，再按空白拆成多个词（AND 关系），每个词内部去掉标点后逐字切分成短语。
// 以 - 开头的词表示排除（NOT）。返回的表达式为空串表示没有有效检索词。
func buildFTS(q string, field string) (expr string, terms []string, exclude []string) {
	col := validFieldCols[field]
	if col == "" {
		col = validFieldCols["all"]
	}
	q = t2s(strings.TrimSpace(q))
	if q == "" {
		return "", nil, nil
	}
	raw := strings.Fields(q)
	var pos, neg []string
	for _, tok := range raw {
		isNeg := false
		if strings.HasPrefix(tok, "-") && len([]rune(tok)) > 1 {
			isNeg = true
			tok = strings.TrimLeft(tok, "-")
		}
		s := seg(tok)
		if s == "" {
			continue
		}
		phrase := `"` + strings.ReplaceAll(s, `"`, ` `) + `"`
		if isNeg {
			neg = append(neg, col+" : "+phrase)
			exclude = append(exclude, s)
		} else {
			pos = append(pos, col+" : "+phrase)
			terms = append(terms, s)
		}
	}
	if len(pos) == 0 {
		return "", terms, exclude
	}
	expr = strings.Join(pos, " AND ")
	for _, n := range neg {
		expr += " NOT " + n
	}
	return expr, terms, exclude
}

type SearchResult struct {
	Total   int         `json:"total"`
	Page    int         `json:"page"`
	Size    int         `json:"size"`
	Q       string      `json:"q"`
	Terms   []string    `json:"terms"`
	Exclude []string    `json:"exclude,omitempty"`
	Field   string      `json:"field"`
	Sort    string      `json:"sort"`
	MS      float64     `json:"ms"`
	Items   []WorkBrief `json:"items"`
	Browse  bool        `json:"browse"` // 无关键词、仅按条件浏览
	Hint    string      `json:"hint,omitempty"`
}

// buildSearchWhere 组装 work_meta 别名 h 上的过滤条件（数据集/朝代）。
func buildSearchWhere(p *SearchParams, alias string) (string, []any) {
	var conds []string
	var args []any
	if len(p.Datasets) > 0 {
		ph := make([]string, 0, len(p.Datasets))
		for _, d := range p.Datasets {
			if validDatasets[d] {
				ph = append(ph, "?")
				args = append(args, d)
			}
		}
		if len(ph) > 0 {
			conds = append(conds, alias+".dataset IN ("+strings.Join(ph, ",")+")")
		}
	}
	if p.Dynasty != "" {
		conds = append(conds, alias+".dynasty = ?")
		args = append(args, p.Dynasty)
	}
	w := ""
	if len(conds) > 0 {
		w = " AND " + strings.Join(conds, " AND ")
	}
	return w, args
}

func doSearch(p *SearchParams) (*SearchResult, error) {
	start := time.Now()
	if p.Page < 1 {
		p.Page = 1
	}
	if p.Size < 1 || p.Size > 100 {
		p.Size = 20
	}
	if p.Field == "" {
		p.Field = "all"
	}
	if _, ok := validFieldCols[p.Field]; !ok {
		p.Field = "all"
	}
	switch p.Sort {
	case "id", "length", "length_asc", "relevance":
	default:
		p.Sort = "relevance"
	}
	p.Q = strings.TrimSpace(p.Q)
	res := &SearchResult{Page: p.Page, Size: p.Size, Q: p.Q, Field: p.Field, Sort: p.Sort, Items: []WorkBrief{}}
	expr, terms, exclude := buildFTS(p.Q, p.Field)
	res.Terms = terms
	res.Exclude = exclude
	phrases := termsToPhrases(terms)

	hasFilter := len(p.Datasets) > 0 || p.Dynasty != "" || p.Tag != ""
	if expr == "" {
		if len(exclude) > 0 && len(terms) == 0 {
			res.Hint = "排除词需要配合至少一个关键词使用，例如：明月 -李白"
		}
		if !hasFilter && p.Q != "" {
			// 有输入但无法解析出检索词（纯标点等）
			res.MS = float64(time.Since(start).Microseconds()) / 1000
			return res, nil
		}
		// 无关键词：按收录顺序浏览（默认只看完整作品）
		return browseFilter(p, res, start)
	}

	where, wargs := buildSearchWhere(p, "h")
	tagJoin := ""
	var targs []any
	if p.Tag != "" {
		tagJoin = " JOIN work_tag tg ON tg.work_id = work_fts.rowid AND tg.tag = ?"
		targs = append(targs, p.Tag)
	}

	// 无筛选条件时计数只需扫 FTS 索引，无需回表关联窄表
	countSQL := ""
	if tagJoin == "" && where == "" {
		countSQL = "SELECT count(*) FROM work_fts WHERE work_fts MATCH ?"
	} else {
		countSQL = "SELECT count(*) FROM work_fts" + tagJoin + " JOIN work_meta h ON h.id = work_fts.rowid WHERE work_fts MATCH ?" + where
	}
	cargs := append(append([]any{}, targs...), expr)
	cargs = append(cargs, wargs...)
	var total int
	if err := db.QueryRow(countSQL, cargs...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count: %w", err)
	}
	res.Total = total
	if total == 0 || (p.Page-1)*p.Size >= total {
		res.MS = float64(time.Since(start).Microseconds()) / 1000
		return res, nil
	}
	if (p.Page-1)*p.Size >= maxBrowseOffset {
		res.Hint = "翻页太深了：请用更精确的关键词、筛选条件或排序来缩小范围（最多翻到第 " + strconv.Itoa(maxBrowseOffset/p.Size+1) + " 页）"
		res.MS = float64(time.Since(start).Microseconds()) / 1000
		return res, nil
	}

	orderBy := " ORDER BY bm25(work_fts, 10, 4, 4, 1, 0), h.id"
	switch p.Sort {
	case "length":
		orderBy = " ORDER BY w.char_count DESC, h.id"
	case "length_asc":
		orderBy = " ORDER BY w.char_count ASC, h.id"
	}
	sqlText := "SELECT " + workBriefCols + " FROM work_fts" + tagJoin +
		" JOIN work_meta h ON h.id = work_fts.rowid JOIN work w ON w.id = work_fts.rowid" +
		" WHERE work_fts MATCH ?" + where + orderBy + " LIMIT ? OFFSET ?"
	args := append(append([]any{}, targs...), expr)
	args = append(args, wargs...)
	args = append(args, p.Size, (p.Page-1)*p.Size)
	rows, err := db.Query(sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		w, err := scanWorkBrief(rows)
		if err != nil {
			return nil, err
		}
		w.applyHighlight(phrases)
		w.clearContent()
		res.Items = append(res.Items, w)
	}
	res.MS = float64(time.Since(start).Microseconds()) / 1000
	return res, rows.Err()
}

// browseFilter 无关键词时按筛选条件分页浏览（默认只展示完整作品，按收录顺序排列）。
func browseFilter(p *SearchParams, res *SearchResult, start time.Time) (*SearchResult, error) {
	res.Browse = true
	if p.Sort == "relevance" {
		p.Sort = "id"
		res.Sort = "id"
	}
	if p.Sort == "id" {
		res.Sort = "id"
	}
	try := func(cleanOnly bool) (int, []WorkBrief, error) {
		// where 只含 h.* 条件（窄表可直接计数）；条目筛选额外需要 work 与 work_tag
		where := ""
		var wargs []any
		if cleanOnly {
			where += " AND h.clean=1"
		}
		if len(p.Datasets) > 0 {
			ph := []string{}
			for _, d := range p.Datasets {
				if validDatasets[d] {
					ph = append(ph, "?")
					wargs = append(wargs, d)
				}
			}
			if len(ph) > 0 {
				where += " AND h.dataset IN (" + strings.Join(ph, ",") + ")"
			}
		}
		if p.Dynasty != "" {
			where += " AND h.dynasty = ?"
			wargs = append(wargs, p.Dynasty)
		}
		// 计数只查窄表；标签条件才需要关联 work_tag
		var total int
		if p.Tag != "" {
			cond := " WHERE 1=1" + where
			var cargs []any
			cargs = append(cargs, p.Tag)
			cargs = append(cargs, wargs...)
			if err := db.QueryRow("SELECT count(*) FROM work_tag tg JOIN work_meta h ON h.id=tg.work_id AND tg.tag=?"+cond, cargs...).Scan(&total); err != nil {
				return 0, nil, fmt.Errorf("count: %w", err)
			}
		} else {
			if err := db.QueryRow("SELECT count(*) FROM work_meta h WHERE 1=1"+where, wargs...).Scan(&total); err != nil {
				return 0, nil, fmt.Errorf("count: %w", err)
			}
		}
		if total == 0 || (p.Page-1)*p.Size >= total || (p.Page-1)*p.Size >= maxBrowseOffset {
			return total, nil, nil
		}
		tagJoin := ""
		var args []any
		if p.Tag != "" {
			tagJoin = " JOIN work_tag tg ON tg.work_id = w.id AND tg.tag = ?"
			args = append(args, p.Tag)
		}
		args = append(args, wargs...)
		orderBy := " ORDER BY h.id"
		switch p.Sort {
		case "length":
			orderBy = " ORDER BY h.char_count DESC, h.id"
		case "length_asc":
			orderBy = " ORDER BY h.char_count ASC, h.id"
		}
		sqlText := "SELECT " + workBriefCols + " FROM work w JOIN work_meta h ON h.id=w.id" + tagJoin + where + orderBy + " LIMIT ? OFFSET ?"
		args2 := append(append([]any{}, args...), p.Size, (p.Page-1)*p.Size)
		rows, err := db.Query(sqlText, args2...)
		if err != nil {
			return 0, nil, fmt.Errorf("browse: %w", err)
		}
		defer rows.Close()
		items := []WorkBrief{}
		for rows.Next() {
			w, err := scanWorkBrief(rows)
			if err != nil {
				return 0, nil, err
			}
			w.clearContent()
			items = append(items, w)
		}
		return total, items, rows.Err()
	}
	total, items, err := try(true)
	if err != nil {
		return nil, err
	}
	if total == 0 {
		// 筛选条件命中的都是残缺条目时，回退展示全部
		total, items, err = try(false)
		if err != nil {
			return nil, err
		}
		if total > 0 {
			res.Hint = "当前筛选下暂无完整作品，已展示全部条目（含残句）"
		}
	}
	res.Total = total
	if items == nil {
		items = []WorkBrief{}
	}
	res.Items = items
	if len(items) == 0 && total > 0 && (p.Page-1)*p.Size >= maxBrowseOffset {
		res.Hint = "翻页太深了：请用关键词、筛选条件或切换排序来缩小范围（最多翻到第 " + strconv.Itoa(maxBrowseOffset/p.Size+1) + " 页）"
	}
	res.MS = float64(time.Since(start).Microseconds()) / 1000
	return res, nil
}

// maxBrowseOffset 深度翻页上限：OFFSET 过大会触发排序全量物化，超出后提示用户收窄条件。
const maxBrowseOffset = 20000

func atoiDef(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

var _ = sql.ErrNoRows
