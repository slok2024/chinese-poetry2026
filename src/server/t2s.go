package main

import (
	_ "embed"
	"net/http"
	"sort"
	"strings"
	"unicode"
)

//go:embed dict/TSCharacters.txt
var tsCharsRaw string

//go:embed dict/TSPhrases.txt
var tsPhrasesRaw string

var (
	tsChars   map[rune]rune
	tsPhrases []string // 按长度降序排列的短语
	tsPhraseM map[string]string
)

func initT2S() {
	tsChars = make(map[rune]rune, 4096)
	for _, line := range strings.Split(tsCharsRaw, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "\t")
		if !ok || k == "" || v == "" {
			continue
		}
		kr := []rune(k)
		vr := []rune(v)
		if len(kr) == 1 && len(vr) >= 1 {
			tsChars[kr[0]] = vr[0]
		}
	}
	tsPhraseM = make(map[string]string, 320)
	for _, line := range strings.Split(tsPhrasesRaw, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "\t")
		if !ok || k == "" || v == "" {
			continue
		}
		vr := strings.Fields(v)
		if len(vr) > 0 {
			tsPhraseM[k] = vr[0]
		}
	}
	tsPhrases = make([]string, 0, len(tsPhraseM))
	for k := range tsPhraseM {
		tsPhrases = append(tsPhrases, k)
	}
	sort.Slice(tsPhrases, func(i, j int) bool {
		li, lj := len([]rune(tsPhrases[i])), len([]rune(tsPhrases[j]))
		if li != lj {
			return li > lj
		}
		return tsPhrases[i] < tsPhrases[j]
	})
}

// t2s 将繁体转为简体，与建库脚本同口径：先整词替换，再逐字映射。
func t2s(s string) string {
	if s == "" {
		return ""
	}
	rs := []rune(s)
	// 整词替换（最长优先、从左到右单遍扫描，避免重复替换）
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(rs) {
		matched := false
		if len(tsPhrases) > 0 {
			// 逐长度尝试
			maxL := len(rs) - i
			// 短语最长不超过 20 个汉字，超过无意义
			for l := min(maxL, 20); l >= 2; l-- {
				seg := string(rs[i : i+l])
				if v, ok := tsPhraseM[seg]; ok {
					b.WriteString(v)
					i += l
					matched = true
					break
				}
			}
		}
		if matched {
			continue
		}
		if v, ok := tsChars[rs[i]]; ok {
			b.WriteRune(v)
		} else {
			b.WriteRune(rs[i])
		}
		i++
	}
	return b.String()
}

// isCJK 判断是否为汉字（与建库脚本 seg 的范围一致）。
func isCJK(r rune) bool {
	return (r >= 0x3400 && r <= 0x4dbf) ||
		(r >= 0x4e00 && r <= 0x9fff) ||
		(r >= 0xf900 && r <= 0xfaff) ||
		(r >= 0x20000 && r <= 0x2fa1f)
}

// isWordRune 判断 \w 类字符（字母、数字、下划线，含 Unicode 字母数字）。
func isWordRune(r rune) bool {
	if r == '_' {
		return true
	}
	if r >= '0' && r <= '9' {
		return true
	}
	if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
		return true
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// seg 与建库脚本 seg() 完全同口径：CJK 逐字用空格隔开；其他非 \w 非空白字符转为空格；转小写并压缩空白。
func seg(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s)*2)
	for _, r := range s {
		if isCJK(r) {
			b.WriteByte(' ')
			b.WriteRune(r)
			b.WriteByte(' ')
			continue
		}
		if isWordRune(r) {
			b.WriteRune(r)
			continue
		}
		b.WriteByte(' ')
	}
	fields := strings.Fields(strings.ToLower(b.String()))
	return strings.Join(fields, " ")
}

// hDict 返回内嵌的繁体 → 简体对照字典（逐字表 + 短语表），
// 前端用同一套字典把数据库中未存简体副本的展示字段（朝代、作者小传、典籍导读等）统一转为简体。
func hDict(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=86400")
	writeJSON(w, map[string]any{"chars": tsCharsRaw, "phrases": tsPhrasesRaw})
}
