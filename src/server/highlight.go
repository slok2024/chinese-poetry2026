package main

import (
	"sort"
	"strings"
)

// Range 表示 [Start, End) 的字符（rune）区间，用于前端高亮。
type Range [2]int

// simplifyAligned 把文本转为简体，并尽量保持与原文完全相同的字符数，
// 这样在简体串上算出的位置可以直接套用到繁体原文上。
func simplifyAligned(s string) []rune {
	rs := []rune(s)
	ts := []rune(t2s(s))
	if len(ts) == len(rs) {
		return ts
	}
	// 逐字映射兜底，长度必然相等
	out := make([]rune, len(rs))
	for i, r := range rs {
		if v, ok := tsChars[r]; ok {
			out[i] = v
		} else {
			out[i] = r
		}
	}
	return out
}

func mergeRanges(in []Range) []Range {
	if len(in) <= 1 {
		return in
	}
	sort.Slice(in, func(i, j int) bool {
		if in[i][0] != in[j][0] {
			return in[i][0] < in[j][0]
		}
		return in[i][1] > in[j][1]
	})
	out := in[:1]
	for _, r := range in[1:] {
		last := &out[len(out)-1]
		if r[0] <= last[1] {
			if r[1] > last[1] {
				last[1] = r[1]
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

// termsToPhrases 把分词后的检索词（如 "明 月"）还原为连写短语（"明月"）。
func termsToPhrases(terms []string) []string {
	out := make([]string, 0, len(terms))
	seen := map[string]bool{}
	for _, t := range terms {
		p := strings.ReplaceAll(strings.TrimSpace(t), " ", "")
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// findRanges 在原文中查找所有短语出现的位置，返回字符区间（已合并重叠）。
func findRanges(text string, phrases []string) []Range {
	if text == "" || len(phrases) == 0 {
		return nil
	}
	rs := simplifyAligned(text)
	n := len(rs)
	var out []Range
	for _, ph := range phrases {
		pr := []rune(ph)
		m := len(pr)
		if m == 0 || m > n {
			continue
		}
		for i := 0; i+m <= n; i++ {
			if rs[i] != pr[0] {
				continue
			}
			ok := true
			for j := 1; j < m; j++ {
				if rs[i+j] != pr[j] {
					ok = false
					break
				}
			}
			if ok {
				out = append(out, Range{i, i + m})
			}
		}
	}
	return mergeRanges(out)
}

// makeSnippet 生成摘要：优先展示包含命中词的诗行，并在摘要上计算高亮区间。
// 返回的 ranges 相对于 snippet 的 rune 下标。
func makeSnippet(content string, phrases []string, width int) (string, []Range) {
	if content == "" {
		return "", nil
	}
	rs := []rune(content)
	if len(phrases) == 0 || len(rs) <= width {
		ex := makeExcerpt(content, width)
		return ex, findRanges(ex, phrases)
	}
	// 先找第一个命中位置
	pos := -1
	sim := simplifyAligned(content)
	for _, ph := range phrases {
		pr := []rune(ph)
		m := len(pr)
		if m == 0 || m > len(sim) {
			continue
		}
		for i := 0; i+m <= len(sim); i++ {
			if sim[i] != pr[0] {
				continue
			}
			ok := true
			for j := 1; j < m; j++ {
				if sim[i+j] != pr[j] {
					ok = false
					break
				}
			}
			if ok {
				pos = i
				break
			}
		}
		if pos >= 0 {
			break
		}
	}
	if pos < 0 {
		// 正文中没有命中（例如命中在标题/作者/词牌上）：退回开头摘要
		// 但要尽量保证摘要里不会出现未命中情况也不报错
		ex := makeExcerpt(content, width)
		return ex, findRanges(ex, phrases)
	}
	// 按行定位
	lines := strings.Split(content, "\n")
	lineStart := 0
	li := 0
	for i, ln := range lines {
		n := len([]rune(ln))
		if pos < lineStart+n || i == len(lines)-1 {
			li = i
			break
		}
		lineStart += n + 1
	}
	// 从命中行开始向后累积若干行，直到接近宽度上限
	sel := make([]string, 0, 4)
	total := 0
	for i := li; i < len(lines); i++ {
		ln := lines[i]
		n := len([]rune(ln))
		if len(sel) > 0 && total+n > width {
			break
		}
		if len(sel) == 0 && n > width {
			// 单行过长：以命中处为中心截窗
			lineRunes := []rune(ln)
			local := pos - lineStart
			start := local - width/3
			if start < 0 {
				start = 0
			}
			end := start + width
			if end > len(lineRunes) {
				end = len(lineRunes)
				start = end - width
				if start < 0 {
					start = 0
				}
			}
			s := string(lineRunes[start:end])
			if start > 0 {
				s = "…" + s
			}
			if end < len(lineRunes) {
				s = s + "…"
			}
			return s, findRanges(s, phrases)
		}
		sel = append(sel, ln)
		total += n
		if total >= width {
			break
		}
	}
	more := false
	if li+len(sel) < len(lines) {
		more = true
	}
	s := strings.Join(sel, "\n")
	if more {
		s += "…"
	}
	return s, findRanges(s, phrases)
}
