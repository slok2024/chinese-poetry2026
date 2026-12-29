#!/usr/bin/env python3
# -*- coding: utf-8 -*-
r"""
中华诗词 SQLite 数据库构建脚本
数据源: chinese-poetry (https://github.com/chinese-poetry/chinese-poetry)
输出:   F:\中华诗歌\poetry.db

用法: python build_db.py
"""
from __future__ import annotations

import glob
import json
import re
import sqlite3
import sys
import time
from collections import Counter, defaultdict, deque
from pathlib import Path

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8")

HERE = Path(__file__).resolve().parent
SRC = Path(r"F:\中华诗歌\chinese-poetry")
OUT_DB = Path(r"F:\中华诗歌\poetry.db")
DICT = HERE / "dict"
T0 = time.time()


def log(*a):
    print("[%6.1fs]" % (time.time() - T0), *a, flush=True)


# --------------------------------------------------------------------------
# 繁简转换 (T -> S)  :  TSCharacters.txt + TSPhrases.txt
# --------------------------------------------------------------------------
def _load_dict():
    chars, phrases = {}, {}
    for line in (DICT / "TSCharacters.txt").read_text(encoding="utf-8").splitlines():
        if not line:
            continue
        k, _, v = line.partition("\t")
        if k and v:
            chars[k] = v.split(" ")[0]
    for line in (DICT / "TSPhrases.txt").read_text(encoding="utf-8").splitlines():
        if not line:
            continue
        k, _, v = line.partition("\t")
        if k and v:
            phrases[k] = v.split(" ")[0]
    return chars, phrases


_CHARS, _PHRASES = _load_dict()
_PH_RE = re.compile("|".join(re.escape(k) for k in sorted(_PHRASES, key=len, reverse=True)))
_TRANS = str.maketrans(_CHARS)


def t2s(s: str) -> str:
    if not s:
        return ""
    if _PH_RE.search(s):
        s = _PH_RE.sub(lambda m: _PHRASES[m.group(0)], s)
    return s.translate(_TRANS)


# --------------------------------------------------------------------------
# 单字切分 (给 FTS5 用)  —— 每个汉字单独成 token
# --------------------------------------------------------------------------
_CJK_RE = re.compile(r"[\u3400-\u4dbf\u4e00-\u9fff\uf900-\ufaff\U00020000-\U0002fa1f]")
_NONWORD_RE = re.compile(r"[^\w\s]+")


def seg(s: str) -> str:
    if not s:
        return ""
    s = _CJK_RE.sub(r" \g<0> ", s)
    s = _NONWORD_RE.sub(" ", s)
    return " ".join(s.lower().split())


# --------------------------------------------------------------------------
# 常量
# --------------------------------------------------------------------------
COLL = {
    "tang": "全唐诗",
    "song": "全宋诗",
    "ci": "全宋词",
    "yuan": "元曲",
    "yuding": "御定全唐诗",
    "huajian": "花间集",
    "nantang": "南唐二主词",
    "shijing": "诗经",
    "chuci": "楚辞",
    "sishu": "四书",
    "ymy": "幽梦影",
    "nalan": "纳兰词",
    "caocao": "曹操诗集",
    "shuimo": "水墨唐诗",
    "mengxue": "蒙学",
}
DY = {
    "tang": "唐",
    "song": "宋",
    "ci": "宋",
    "yuan": "元",
    "yuding": "唐",
    "huajian": "五代",
    "nantang": "五代",
    "shijing": "先秦",
    "chuci": "先秦",
    "sishu": "先秦",
    "ymy": "清",
    "nalan": "清",
    "caocao": "东汉",
    "shuimo": "唐",
    "mengxue": "",
}

# --------------------------------------------------------------------------
# 通用
# --------------------------------------------------------------------------
def load(p):
    with open(p, "r", encoding="utf-8-sig") as f:
        return json.load(f)


def _lines(x) -> str:
    if not x:
        return ""
    if isinstance(x, str):
        return x.strip()
    out = []
    for v in x:
        if v is None:
            continue
        s = str(v).strip()
        if s:
            out.append(s)
    return "\n".join(out)


def _paras(x):
    if not x:
        return []
    if isinstance(x, str):
        return [x]
    return [str(v) for v in x if v is not None and str(v).strip() != ""]


def _num(fname: str) -> int:
    m = re.search(r"\.(\d+)\.json$", fname)
    return int(m.group(1)) if m else 0


def norm_author(a: str) -> str:
    return re.sub(r"[（(].*?[）)]|\s+", "", a or "")


def norm_content(paras) -> str:
    return re.sub(r"\W+", "", "".join(paras or []))


# --------------------------------------------------------------------------
# 全局容器
# --------------------------------------------------------------------------
WORK_COLS = [
    "uid", "dataset", "collection", "title", "title_s", "rhythmic", "rhythmic_s",
    "author", "author_s", "dynasty", "volume", "section", "chapter", "book_id",
    "tags", "content", "content_s", "notes", "bio", "meta",
    "line_count", "char_count", "has_strain",
]

WORKS = []      # list[tuple]
FTS_ROWS = []   # list[tuple]  (id, title_seg, author_seg, rhythmic_seg, content_seg)
BOOKS = []      # list[dict]
BIO = {}        # author_s -> bio
BOOK_INDEX = {}
TAG_ORD = {}    # work id -> 选集序号（唐诗三百首 / 宋词三百首 按原书顺序）


def book(key, title, author="", dynasty="", category="", abstract="", intro=""):
    if key in BOOK_INDEX:
        return BOOK_INDEX[key]
    if not isinstance(abstract, str):
        abstract = _lines(abstract)
    if not isinstance(intro, str):
        intro = _lines(intro)
    BOOKS.append(dict(key=key, title=title, author=author, dynasty=dynasty,
                      category=category, abstract=abstract, intro=intro))
    BOOK_INDEX[key] = len(BOOKS)
    return len(BOOKS)


def add_work(uid, dataset, *, title="", author="", dynasty="", rhythmic="", paras=(),
             notes=None, bio="", volume="", section="", chapter="", book_id=None,
             tags="", meta=""):
    content = "\n".join(_paras(paras))
    t = (title or "").strip()
    a = (author or "").strip()
    r = (rhythmic or "").strip()
    if isinstance(tags, (list, tuple)):
        tags = ",".join(x for x in tags if x)
    t_s = t2s(t)
    a_s = t2s(a)
    r_s = t2s(r)
    c_s = t2s(content)
    n = _lines(notes)
    if bio:
        s_bio = t2s(bio) if len(bio) < 4000 else t2s(bio[:4000])
    else:
        s_bio = ""
    char_count = sum(len(p) for p in _paras(paras))
    WORKS.append((
        uid, dataset, COLL.get(dataset, dataset), t, t_s, r, r_s,
        a, a_s, dynasty or "", volume or "", section or "", chapter or "",
        book_id, tags or "", content, c_s, n, s_bio, meta or "",
        len(_paras(paras)), char_count, 0,
    ))
    FTS_ROWS.append((len(WORKS), seg(t_s), seg(a_s), seg(r_s), seg(c_s), dataset))
    if a_s and bio and len(bio) > len(BIO.get(a_s, "")):
        BIO[a_s] = bio
    return len(WORKS)


# --------------------------------------------------------------------------
# 各数据集
# --------------------------------------------------------------------------
TANG300 = {}          # uuid -> tags string
TANG300_ORD = {}      # uuid -> 唐诗三百首 原书序号(1 起)
CI300_TAGS = {}       # (author, rhythmic) -> deque of (norm_content, tags, ord)


def prep_tang300():
    t3 = load(SRC / "全唐诗" / "唐诗三百首.json")
    for i, x in enumerate(t3):
        uid = x.get("id")
        if not uid:
            continue
        tags = [t for t in (x.get("tags") or []) if t]
        if "唐诗三百首" not in tags:
            tags.insert(0, "唐诗三百首")
        TANG300[uid] = ",".join(dict.fromkeys(tags))
        TANG300_ORD[uid] = i + 1


def prep_song300():
    c3 = load(SRC / "宋词" / "宋词三百首.json")
    for i, x in enumerate(c3):
        tags = [t for t in (x.get("tags") or []) if t]
        if "宋词三百首" not in tags:
            tags.insert(0, "宋词三百首")
        key = (x.get("author", ""), x.get("rhythmic", ""))
        CI300_TAGS.setdefault(key, deque()).append(
            (norm_content(x.get("paragraphs")), ",".join(dict.fromkeys(tags)), i + 1))


def ingest_tangsong():
    seen = set()
    tang_seen = set()
    for kind in ("tang", "song"):
        n0 = len(WORKS)
        files = sorted(glob.glob(str(SRC / "全唐诗" / f"poet.{kind}.[0-9]*.json")), key=_num)
        for fp in files:
            idx = _num(fp)
            poems = load(fp)
            for i, p in enumerate(poems):
                uid = p.get("id") or f"{kind}-{idx}-{i}"
                seen.add(uid)
                if kind == "tang":
                    tang_seen.add(uid)
                # 唐诗三百首标签只认唐诗主库条目（宋诗里有少量编号与唐诗三百首重复，不能误打标签）
                tags = TANG300.get(uid, "") if kind == "tang" else ""
                wid = add_work(uid, kind, title=p.get("title", ""), author=p.get("author", ""),
                               dynasty=DY[kind], paras=p.get("paragraphs") or [], tags=tags)
                if kind == "tang" and uid in TANG300_ORD:
                    TAG_ORD[wid] = TANG300_ORD[uid]
        log(f"{kind} 完成: {len(WORKS) - n0} 首")

    # 唐诗三百首中未在唐诗主库找到的条目 -> 单独入库（编号可能被宋诗占用，改用独立编号）
    t3 = load(SRC / "全唐诗" / "唐诗三百首.json")
    extra = 0
    for x in t3:
        uid = x.get("id")
        if uid and uid in tang_seen:
            continue
        orig = uid
        if not uid:
            uid = "tang300-%d" % extra
        elif uid in seen:
            uid = "tang300:" + uid
        tags = [t for t in (x.get("tags") or []) if t]
        if "唐诗三百首" not in tags:
            tags.insert(0, "唐诗三百首")
        wid = add_work(uid, "tang", title=x.get("title", ""), author=x.get("author", ""),
                       dynasty="唐", paras=x.get("paragraphs") or [], tags=tags)
        if orig in TANG300_ORD:
            TAG_ORD[wid] = TANG300_ORD[orig]
        extra += 1
    log("唐诗三百首 补录:", extra)

    # 唐诗补录
    fl = load(SRC / "全唐诗" / "唐诗补录.json")
    for i, x in enumerate(fl):
        add_work(f"fulu-{i}", "tang", title=x.get("title", ""), author=x.get("author", ""),
                 dynasty="唐", paras=x.get("paragraphs") or [], notes=x.get("notes"),
                 tags="唐诗补录")


def ingest_ci():
    n0 = len(WORKS)
    files = sorted(glob.glob(str(SRC / "宋词" / "ci.song.[0-9]*.json")), key=_num)
    items = []
    for fp in files:
        if "2019y" in fp:
            continue
        idx = _num(fp)
        poems = load(fp)
        for i, p in enumerate(poems):
            items.append([p, "", 0])

    # 宋词三百首 -> 打标签（同时记录原书顺序）
    #  1) (author, rhythmic, 全文) 精确匹配
    #  2) 作者名被源数据截断时，按 (rhythmic, 正文前 5 字) 匹配
    #  3) 仍不行则顺序消耗同一 (author, rhythmic) 的未标注条目
    by_key = defaultdict(dict)  # (author,rhythmic) -> {normcontent: idx in items}
    by_rh = defaultdict(list)   # (rhythmic, normcontent[:5]) -> [idx...]
    for k, it in enumerate(items):
        p = it[0]
        nc = norm_content(p.get("paragraphs"))
        by_key[(p.get("author", ""), p.get("rhythmic", ""))][nc] = k
        by_rh[(p.get("rhythmic", ""), nc[:5])].append(k)

    hit = 0
    miss = 0
    for key, dq in CI300_TAGS.items():
        cands = by_key.get(key, {})
        for nc, tags, ord_ in dq:
            if nc in cands:
                k = cands[nc]
                items[k][1] = tags
                items[k][2] = ord_
                hit += 1
                continue
            c2 = [k for k in by_rh.get((key[1], nc[:5]), []) if not items[k][1]]
            if c2:
                items[c2[0]][1] = tags
                items[c2[0]][2] = ord_
                hit += 1
                continue
            for k, it in enumerate(items):
                p = it[0]
                if not it[1] and p.get("author", "") == key[0] and p.get("rhythmic", "") == key[1]:
                    it[1] = tags
                    it[2] = ord_
                    hit += 1
                    break
            else:
                miss += 1
                log("  [ci300 未匹配]", key[0], key[1], nc[:12])

    for i, (p, tags, ord_) in enumerate(items):
        wid = add_work(f"ci:{i}", "ci", rhythmic=p.get("rhythmic", ""), author=p.get("author", ""),
                       dynasty="宋", paras=p.get("paragraphs") or [], tags=tags)
        if ord_:
            TAG_ORD[wid] = ord_

    # 宋词补遗 (ci.song.2019y.json, 3 首, 与全宋词正文不重复)
    y2019 = load(SRC / "宋词" / "ci.song.2019y.json")
    for i, x in enumerate(y2019):
        add_work(f"ci2019:{i}", "ci", rhythmic=x.get("rhythmic", ""), author=x.get("author", ""),
                 dynasty="宋", paras=x.get("paragraphs") or [], tags="宋词补遗")
    log(f"ci 完成: {len(WORKS) - n0} 首  (三百首标签命中 {hit}, 未命中 {miss})")


def ingest_yuan():
    yq = load(SRC / "元曲" / "yuanqu.json")
    for i, x in enumerate(yq):
        add_work(f"yq:{i}", "yuan", title=x.get("title", ""), author=x.get("author", ""),
                 dynasty="元", paras=x.get("paragraphs") or [])
    log("yuan 完成:", len(yq))


def ingest_yuding():
    files = sorted(glob.glob(str(SRC / "御定全唐詩" / "json" / "*.json")))
    n = 0
    for fp in files:
        arr = load(fp)
        for x in arr:
            uid = "yd:%s:%s" % (x.get("volume", ""), x.get("no#", n))
            add_work(uid, "yuding", title=x.get("title", ""), author=x.get("author", ""),
                     dynasty="唐", paras=x.get("paragraphs") or [], notes=x.get("notes"),
                     bio=x.get("biography", ""), volume=x.get("volume", ""))
            n += 1
    log("yuding 完成:", n)


def ingest_huajian():
    base = SRC / "五代诗词" / "huajianji"
    pref = load(base / "huajianji-0-preface.json")
    p0 = pref[0] if isinstance(pref, list) else pref
    bid = book("huajianji", "花间集", "赵崇祚 编", "五代", "词集",
               abstract="", intro=_lines(p0.get("paragraphs")) + "\n\n" + _lines(p0.get("notes")))
    n = 0
    files = sorted(glob.glob(str(base / "huajianji-*.json")))
    for fi, fp in enumerate(files):
        if "preface" in fp:
            continue
        arr = load(fp)
        for i, x in enumerate(arr):
            add_work(f"hj:{fi}:{i}", "huajian", title=x.get("title", ""),
                     rhythmic=x.get("rhythmic", ""), author=x.get("author", ""),
                     dynasty="五代", paras=x.get("paragraphs") or [], notes=x.get("notes"),
                     book_id=bid)
            n += 1
    log("huajian 完成:", n)


def ingest_nantang():
    base = SRC / "五代诗词" / "nantang"
    intro = load(base / "intro.json")
    bid = book("nantang", intro.get("title", "南唐二主词"), "李璟、李煜", "五代", "词集",
               abstract="", intro=_lines(intro.get("desc")))
    arr = load(base / "poetrys.json")
    for i, x in enumerate(arr):
        add_work(f"nt:{i}", "nantang", title=x.get("title", ""), rhythmic=x.get("rhythmic", ""),
                 author=x.get("author", ""), dynasty="五代", paras=x.get("paragraphs") or [],
                 notes=x.get("notes"), book_id=bid)
    for a in load(base / "authors.json"):
        if a.get("desc"):
            BIO[t2s(a.get("name", ""))] = a["desc"]
    log("nantang 完成:", len(arr))


def ingest_shijing():
    arr = load(SRC / "诗经" / "shijing.json")
    bid = book("shijing", "诗经", "", "先秦", "经")
    for i, x in enumerate(arr):
        add_work(f"sj:{i}", "shijing", title=x.get("title", ""), author="佚名", dynasty="先秦",
                 paras=x.get("content") or [], volume=x.get("chapter", ""),
                 section=x.get("section", ""), book_id=bid)
    log("shijing 完成:", len(arr))


def ingest_chuci():
    arr = load(SRC / "楚辞" / "chuci.json")
    bid = book("chuci", "楚辞", "刘向 辑", "先秦", "集")
    for i, x in enumerate(arr):
        add_work(f"cc:{i}", "chuci", title=x.get("title", ""), author=x.get("author", ""),
                 dynasty="先秦", paras=x.get("content") or [], section=x.get("section", ""),
                 book_id=bid)
    log("chuci 完成:", len(arr))


def ingest_sishu():
    # 论语
    arr = load(SRC / "论语" / "lunyu.json")
    bid = book("sishu:lunyu", "论语", "孔子弟子及再传弟子", "先秦", "四书")
    for i, x in enumerate(arr):
        add_work(f"ly:{i}", "sishu", title=x.get("chapter", ""), author="", dynasty="先秦",
                 paras=x.get("paragraphs") or [], book_id=bid)
    # 大学 / 中庸
    for fn in ("daxue", "zhongyong"):
        d = load(SRC / "四书五经" / f"{fn}.json")
        bid = book(f"sishu:{fn}", d.get("chapter", fn), "", "先秦", "四书")
        add_work(f"ss:{fn}:0", "sishu", title=d.get("chapter", ""), dynasty="先秦",
                 paras=d.get("paragraphs") or [], book_id=bid)
    # 孟子
    arr = load(SRC / "四书五经" / "mengzi.json")
    bid = book("sishu:mengzi", "孟子", "孟子及其弟子", "先秦", "四书")
    for i, x in enumerate(arr):
        add_work(f"ss:mengzi:{i}", "sishu", title=x.get("chapter", ""), author="", dynasty="先秦",
                 paras=x.get("paragraphs") or [], book_id=bid)
    log("sishu 完成")


def ingest_other_books():
    # 幽梦影
    arr = load(SRC / "幽梦影" / "youmengying.json")
    bid = book("ymy", "幽梦影", "张潮", "清", "小品")
    for i, x in enumerate(arr):
        add_work(f"ymy:{i}", "ymy", title="幽梦影 第%d则" % (i + 1), author="张潮", dynasty="清",
                 paras=[x.get("content", "")], notes=x.get("comment"), book_id=bid)
    log("ymy 完成:", len(arr))

    # 纳兰性德
    arr = load(SRC / "纳兰性德" / "纳兰性德诗集.json")
    for i, x in enumerate(arr):
        add_work(f"nl:{i}", "nalan", title=x.get("title", ""), author="纳兰性德", dynasty="清",
                 paras=x.get("para") or [])
    log("nalan 完成:", len(arr))

    # 曹操
    arr = load(SRC / "曹操诗集" / "caocao.json")
    for i, x in enumerate(arr):
        add_work(f"caocao:{i}", "caocao", title=x.get("title", ""), author="曹操", dynasty="东汉",
                 paras=x.get("paragraphs") or [])
    log("caocao 完成:", len(arr))

    # 水墨唐诗
    arr = load(SRC / "水墨唐诗" / "shuimotangshi.json")
    for i, x in enumerate(arr):
        add_work(f"sm:{i}", "shuimo", title=x.get("title", ""), author=x.get("author", ""),
                 dynasty="唐", paras=x.get("paragraphs") or [],
                 notes=[x["prologue"]] if x.get("prologue") else None)
    log("shuimo 完成:", len(arr))


def ingest_mengxue():
    base = SRC / "蒙学"

    # 百家姓
    b = load(base / "baijiaxing.json")
    bid = book("mx:baijiaxing", b["title"], b.get("author", ""), "北宋", "蒙学")
    add_work("mx:baijiaxing:0", "mengxue", title=b["title"], author=b.get("author", ""),
             dynasty="北宋", paras=b.get("paragraphs") or [], book_id=bid,
             meta=json.dumps({"origin": b.get("origin", [])}, ensure_ascii=False))

    # 千字文
    b = load(base / "qianziwen.json")
    bid = book("mx:qianziwen", b["title"], b.get("author", ""), "南北朝", "蒙学")
    add_work("mx:qianziwen:0", "mengxue", title=b["title"], author=b.get("author", ""),
             dynasty="南北朝", paras=b.get("paragraphs") or [], book_id=bid,
             meta=json.dumps({"spells": b.get("spells", [])}, ensure_ascii=False))

    # 三字经 新/传统 (两版正文不同, 分别命名)
    for fn, key, suffix in (("sanzijing-new", "mx:sanzijing-new", "新版"),
                            ("sanzijing-traditional", "mx:sanzijing-traditional", "傳統版")):
        b = load(base / (fn + ".json"))
        nm = b["title"] + "（" + suffix + "）"
        bid = book(key, nm, b.get("author", ""), "宋", "蒙学")
        add_work(key + ":0", "mengxue", title=nm, author=b.get("author", ""),
                 dynasty="宋", paras=b.get("paragraphs") or [], book_id=bid)

    # 朱子家训
    b = load(base / "zhuzijiaxun.json")
    bid = book("mx:zhuzijiaxun", b["title"], b.get("author", ""), "清", "蒙学")
    add_work("mx:zhuzijiaxun:0", "mengxue", title=b["title"], author=b.get("author", ""),
             dynasty="清", paras=b.get("paragraphs") or [], book_id=bid)

    # 弟子规
    b = load(base / "dizigui.json")
    bid = book("mx:dizigui", b["title"], b.get("author", ""), "清", "蒙学")
    for i, ch in enumerate(b["content"]):
        add_work("mx:dizigui:%d" % i, "mengxue", title=ch["chapter"], author=b.get("author", ""),
                 dynasty="清", paras=ch.get("paragraphs") or [], book_id=bid, chapter=ch["chapter"])

    # 增广贤文
    b = load(base / "zengguangxianwen.json")
    bid = book("mx:zengguangxianwen", b["title"], b.get("author", ""), "明", "蒙学",
               abstract=b.get("abstract", ""))
    for i, ch in enumerate(b["content"]):
        add_work("mx:zengguangxianwen:%d" % i, "mengxue", title=ch["chapter"],
                 author=b.get("author", ""), dynasty="明", paras=ch.get("paragraphs") or [],
                 book_id=bid, chapter=ch["chapter"])

    # 声律启蒙
    b = load(base / "shenglvqimeng.json")
    bid = book("mx:shenglvqimeng", b["title"], b.get("author", ""), "清", "蒙学",
               abstract=b.get("abstract", ""))
    for vi, vol in enumerate(b["content"]):
        for ci, ch in enumerate(vol["content"]):
            add_work("mx:shenglvqimeng:%d:%d" % (vi, ci), "mengxue", title=ch["chapter"],
                     author=b.get("author", ""), dynasty="清", paras=ch.get("paragraphs") or [],
                     book_id=bid, volume=vol["title"], chapter=ch["chapter"])

    # 幼学琼林
    b = load(base / "youxueqionglin.json")
    bid = book("mx:youxueqionglin", b["title"], b.get("author", ""), "明", "蒙学",
               abstract=b.get("abstract", ""))
    for vi, vol in enumerate(b["content"]):
        for ci, ch in enumerate(vol["content"]):
            add_work("mx:youxueqionglin:%d:%d" % (vi, ci), "mengxue", title=ch["chapter"],
                     author=b.get("author", ""), dynasty="明", paras=ch.get("paragraphs") or [],
                     book_id=bid, volume=vol["title"], chapter=ch["chapter"])

    # 古文观止
    b = load(base / "guwenguanzhi.json")
    bid = book("mx:guwenguanzhi", b["title"], "吴楚材、吴调侯 编", "清", "蒙学",
               abstract=b.get("abstract", ""))
    n = 0
    for vi, vol in enumerate(b["content"]):
        for ci, ch in enumerate(vol["content"]):
            au = (ch.get("author") or "").strip()
            dyn = ""
            if "：" in au or ":" in au:
                parts = re.split(r"[：:]", au, maxsplit=1)
                dyn, au = parts[0].strip(), parts[1].strip()
            add_work("mx:guwenguanzhi:%d:%d" % (vi, ci), "mengxue", title=ch.get("chapter", ""),
                     author=au, dynasty=dyn, paras=ch.get("paragraphs") or [], book_id=bid,
                     volume=vol.get("title", ""), chapter=ch.get("chapter", ""),
                     section=ch.get("source", ""))
            n += 1
    log("guwenguanzhi:", n)

    # 千家诗
    b = load(base / "qianjiashi.json")
    bid = book("mx:qianjiashi", b["title"], b.get("author", ""), "宋", "蒙学")
    dl = {"唐": "唐", "宋": "宋", "明": "明", "清": "清", "漢": "汉", "汉": "汉", "魏": "魏", "晉": "晋", "晋": "晋"}
    n = 0
    for si, sec in enumerate(b["content"]):
        for ci, ch in enumerate(sec["content"]):
            au = (ch.get("author") or "").strip()
            dyn = ""
            m = re.match(r"^[（(]\s*([^）)]+)\s*[）)]\s*(.*)$", au)
            if m:
                dyn = dl.get(m.group(1).strip(), m.group(1).strip())
                au = m.group(2).strip()
            add_work("mx:qianjiashi:%d:%d" % (si, ci), "mengxue", title=ch.get("chapter", ""),
                     author=au, dynasty=dyn, paras=ch.get("paragraphs") or [], book_id=bid,
                     section=sec.get("type", ""), chapter=ch.get("chapter", ""))
            n += 1
    log("qianjiashi:", n)

    # 唐诗三百首(蒙学)
    b = load(base / "tangshisanbaishou.json")
    bid = book("mx:tangshisanbaishou", b["title"], "蘅塘退士 编", "唐", "蒙学")
    n = 0
    for si, sec in enumerate(b["content"]):
        for ci, ch in enumerate(sec["content"]):
            add_work("mx:tangshisanbaishou:%d:%d" % (si, ci), "mengxue",
                     title=ch.get("chapter", ""), author=ch.get("author", ""), dynasty="唐",
                     paras=ch.get("paragraphs") or [], book_id=bid, section=sec.get("type", ""),
                     chapter=ch.get("chapter", ""))
            n += 1
    log("tangshisanbaishou:", n)

    # 文字蒙求
    b = load(base / "wenzimengqiu.json")
    bid = book("mx:wenzimengqiu", b["title"], "王筠", "清", "蒙学",
               abstract=b.get("abstract", ""), intro=_lines(b.get("preface")))
    for vi, vol in enumerate(b["content"]):
        add_work("mx:wenzimengqiu:%d" % vi, "mengxue", title=b["title"] + " " + vol["title"],
                 author="王筠", dynasty="清", paras=vol.get("paragraphs") or [], book_id=bid,
                 volume=vol["title"], chapter=vol["title"])
    log("mengxue 完成")


# --------------------------------------------------------------------------
# 作者传记池
# --------------------------------------------------------------------------
def load_author_bios():
    for fn in ("authors.tang.json", "authors.song.json"):
        arr = load(SRC / "全唐诗" / fn)
        for x in arr:
            nm = t2s(x.get("name", ""))
            d = x.get("desc", "") or ""
            if nm and d and len(d) > len(BIO.get(nm, "")):
                BIO[nm] = d
    arr = load(SRC / "宋词" / "author.song.json")
    for x in arr:
        nm = x.get("name", "")
        d = x.get("description", "") or ""
        if nm and d and len(d) > len(BIO.get(nm, "")):
            BIO[nm] = d
    log("作者传记池:", len(BIO))


# --------------------------------------------------------------------------
# 数据库
# --------------------------------------------------------------------------
DDL = """
CREATE TABLE work (
  id INTEGER PRIMARY KEY,
  uid TEXT NOT NULL,
  dataset TEXT NOT NULL,
  collection TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  title_s TEXT NOT NULL DEFAULT '',
  rhythmic TEXT NOT NULL DEFAULT '',
  rhythmic_s TEXT NOT NULL DEFAULT '',
  author TEXT NOT NULL DEFAULT '',
  author_s TEXT NOT NULL DEFAULT '',
  dynasty TEXT NOT NULL DEFAULT '',
  volume TEXT NOT NULL DEFAULT '',
  section TEXT NOT NULL DEFAULT '',
  chapter TEXT NOT NULL DEFAULT '',
  book_id INTEGER,
  tags TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL,
  content_s TEXT NOT NULL,
  notes TEXT NOT NULL DEFAULT '',
  bio TEXT NOT NULL DEFAULT '',
  meta TEXT NOT NULL DEFAULT '',
  line_count INTEGER NOT NULL DEFAULT 0,
  char_count INTEGER NOT NULL DEFAULT 0,
  has_strain INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE book (
  id INTEGER PRIMARY KEY,
  key TEXT UNIQUE,
  title TEXT,
  title_s TEXT,
  author TEXT,
  dynasty TEXT,
  category TEXT,
  abstract TEXT,
  intro TEXT,
  work_count INTEGER NOT NULL DEFAULT 0,
  char_count INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE author (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  name_s TEXT NOT NULL UNIQUE,
  dynasty TEXT NOT NULL DEFAULT '',
  bio TEXT NOT NULL DEFAULT '',
  work_count INTEGER NOT NULL DEFAULT 0,
  char_count INTEGER NOT NULL DEFAULT 0,
  datasets TEXT NOT NULL DEFAULT ''
);

CREATE TABLE strain (
  work_id INTEGER PRIMARY KEY,
  strains TEXT NOT NULL
);

CREATE TABLE meta (
  k TEXT PRIMARY KEY,
  v TEXT
);

CREATE TABLE work_tag (
  tag TEXT NOT NULL,
  work_id INTEGER NOT NULL,
  PRIMARY KEY (tag, work_id)
) WITHOUT ROWID;

CREATE TABLE work_tag_ord (
  tag TEXT NOT NULL,
  ord INTEGER NOT NULL,
  work_id INTEGER NOT NULL,
  PRIMARY KEY (tag, ord)
) WITHOUT ROWID;

CREATE TABLE work_meta (
  id INTEGER PRIMARY KEY,
  dynasty TEXT NOT NULL DEFAULT '',
  dataset TEXT NOT NULL DEFAULT '',
  clean INTEGER NOT NULL DEFAULT 0,
  char_count INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
"""


def open_db():
    if OUT_DB.exists():
        OUT_DB.unlink()
    for suf in ("-wal", "-shm"):
        p = Path(str(OUT_DB) + suf)
        if p.exists():
            p.unlink()
    conn = sqlite3.connect(str(OUT_DB))
    conn.execute("PRAGMA page_size=4096")
    conn.execute("PRAGMA journal_mode=OFF")
    conn.execute("PRAGMA synchronous=OFF")
    conn.execute("PRAGMA temp_store=MEMORY")
    conn.execute("PRAGMA locking_mode=EXCLUSIVE")
    conn.execute("PRAGMA cache_size=-400000")
    conn.executescript(DDL)
    return conn


def insert_works(conn):
    sql = "INSERT INTO work(%s) VALUES (%s)" % (",".join(WORK_COLS), ",".join("?" * len(WORK_COLS)))
    B = 2000
    for i in range(0, len(WORKS), B):
        conn.executemany(sql, WORKS[i:i + B])
    conn.commit()
    log("work 写入:", len(WORKS))


def insert_books(conn):
    rows = []
    for b in BOOKS:
        rows.append((b["key"], b["title"], t2s(b["title"]), b["author"], b["dynasty"],
                     b["category"], b["abstract"], b["intro"]))
    conn.executemany("INSERT INTO book(key,title,title_s,author,dynasty,category,abstract,intro) "
                     "VALUES (?,?,?,?,?,?,?,?)", rows)
    conn.execute("UPDATE book SET work_count=(SELECT count(*) FROM work WHERE work.book_id=book.id), "
                 "char_count=(SELECT coalesce(sum(char_count),0) FROM work WHERE work.book_id=book.id)")
    conn.commit()
    log("book 写入:", len(rows))


def insert_fts(conn):
    conn.execute("""CREATE VIRTUAL TABLE work_fts USING fts5(
        title_s, author_s, rhythmic_s, content_s, dataset,
        content='', tokenize='unicode61 remove_diacritics 0')""")
    sql = "INSERT INTO work_fts(rowid,title_s,author_s,rhythmic_s,content_s,dataset) VALUES (?,?,?,?,?,?)"
    B = 2000
    for i in range(0, len(FTS_ROWS), B):
        conn.executemany(sql, FTS_ROWS[i:i + B])
    conn.commit()
    log("FTS 写入:", len(FTS_ROWS))


def insert_strain(conn):
    uid2id = {}
    for wid, uid, ds in conn.execute("SELECT id, uid, dataset FROM work WHERE dataset IN ('tang','song')"):
        uid2id[uid] = wid
    files = sorted(glob.glob(str(SRC / "strains" / "json" / "*.json")))
    rows = []
    for fp in files:
        for x in load(fp):
            wid = uid2id.get(x.get("id"))
            if wid is None:
                continue
            rows.append((wid, "\n".join(x.get("strains") or [])))
    conn.executemany("INSERT OR REPLACE INTO strain(work_id,strains) VALUES (?,?)", rows)
    conn.execute("UPDATE work SET has_strain=1 WHERE id IN (SELECT work_id FROM strain)")
    conn.commit()
    log("strain 写入:", len(rows))


def insert_tags(conn):
    rows, seen = [], set()
    for wid, tags in conn.execute("SELECT id, tags FROM work WHERE tags<>''"):
        for t in tags.split(","):
            t = t.strip()
            if t and (t, wid) not in seen:
                seen.add((t, wid))
                rows.append((t, wid))
    conn.executemany("INSERT OR IGNORE INTO work_tag(tag, work_id) VALUES (?,?)", rows)
    conn.commit()
    log("标签写入:", len(rows), "条,", len({r[0] for r in rows}), "个标签")


def insert_authors(conn):
    # 统计
    cnt = defaultdict(Counter)      # author_s -> Counter(author 原文)
    for a_s, a in conn.execute("SELECT author_s, author FROM work WHERE author_s<>''"):
        cnt[a_s][a] += 1

    ag = defaultdict(lambda: [0, 0, set()])
    for a_s, c, ch, ds in conn.execute(
            "SELECT author_s, count(*), sum(char_count), group_concat(dataset) "
            "FROM work WHERE author_s<>'' GROUP BY author_s"):
        g = ag[a_s]
        g[0], g[1] = c, ch or 0
        g[2] = set((ds or "").split(","))

    # 朝代: 出现最多的
    dyn = {}
    for a_s, d, c in conn.execute(
            "SELECT author_s, dynasty, count(*) c FROM work WHERE author_s<>'' AND dynasty<>'' "
            "GROUP BY author_s, dynasty ORDER BY c"):
        dyn[a_s] = d  # 后面的覆盖前面 => 取最大

    rows = []
    for a_s, counter in cnt.items():
        g = ag[a_s]
        rows.append((counter.most_common(1)[0][0], a_s, dyn.get(a_s, ""), BIO.get(a_s, ""),
                     g[0], g[1], ",".join(sorted(x for x in g[2] if x))))
    # 只有传记没有作品的作者也补上
    known = set(cnt)
    for a_s, bio in BIO.items():
        if a_s and a_s not in known:
            rows.append((a_s, a_s, "", bio, 0, 0, ""))
    conn.executemany("INSERT INTO author(name,name_s,dynasty,bio,work_count,char_count,datasets) "
                     "VALUES (?,?,?,?,?,?,?)", rows)
    conn.commit()
    log("author 写入:", len(rows))


INDEX_SQL = """
CREATE UNIQUE INDEX ux_work_uid ON work(uid);
CREATE INDEX ix_work_author ON work(author_s, dataset);
CREATE INDEX ix_work_dynasty ON work(dynasty);
CREATE INDEX ix_work_book ON work(book_id, chapter);
CREATE INDEX ix_work_len ON work(char_count);
CREATE INDEX ix_work_rhythm ON work(rhythmic_s) WHERE rhythmic_s <> '';
CREATE INDEX ix_author_work ON author(work_count DESC);
CREATE INDEX ix_book_cat ON book(category);
CREATE INDEX ix_work_tags ON work(tags) WHERE tags <> '';
CREATE INDEX ix_work_title ON work(title_s) WHERE title_s <> '';
CREATE INDEX ix_wm_ds ON work_meta(dataset, clean, char_count DESC);
CREATE INDEX ix_wm_ds_id ON work_meta(dataset, clean);
CREATE INDEX ix_wm_dyn ON work_meta(dynasty, clean);
CREATE INDEX ix_wm_clean_len ON work_meta(clean, char_count DESC);
CREATE INDEX ix_wm_clean ON work_meta(clean);
"""


def insert_work_meta(conn):
    """作品窄表：收录全部作品，并写入清洗标记 clean（1=完整可展示，0=残句/占位/缺标题）。"""
    conn.execute("INSERT INTO work_meta(id,dynasty,dataset,clean,char_count) "
                 "SELECT id,dynasty,dataset,"
                 "CASE WHEN char_count>=16 "
                 "AND title NOT LIKE '%□%' AND author NOT LIKE '%□%' AND content NOT LIKE '%□%' "
                 "AND title NOT LIKE '句%' AND author<>'' AND length(author)<=3 "
                 "AND (title<>'' OR rhythmic<>'') THEN 1 ELSE 0 END, char_count FROM work")
    conn.commit()
    n = conn.execute("SELECT count(*) FROM work_meta").fetchone()[0]
    nc = conn.execute("SELECT count(*) FROM work_meta WHERE clean=1").fetchone()[0]
    log("作品窄表写入:", n, "其中完整可展示:", nc)


def insert_tag_ord(conn):
    """选集顺序表：唐诗三百首 / 宋词三百首 按原书次序排列，供「名篇」页顺序浏览。"""
    ds_of = {wid: ds for wid, ds in conn.execute("SELECT id, dataset FROM work")}
    rows = []
    for wid, o in TAG_ORD.items():
        ds = ds_of.get(wid, "")
        tag = "唐诗三百首" if ds == "tang" else "宋词三百首"
        rows.append((tag, o, wid))
    conn.executemany("INSERT OR IGNORE INTO work_tag_ord(tag, ord, work_id) VALUES (?,?,?)", rows)
    conn.commit()
    log("选集顺序写入:", len(rows))


def build_stats(conn):
    stats = {}
    stats["total_works"] = conn.execute("SELECT count(*) FROM work").fetchone()[0]
    stats["total_chars"] = conn.execute("SELECT sum(char_count) FROM work").fetchone()[0]
    stats["total_authors"] = conn.execute("SELECT count(*) FROM author WHERE work_count>0").fetchone()[0]
    stats["datasets"] = [
        {"key": k, "name": n, "count": c, "chars": ch}
        for k, n, c, ch in conn.execute(
            "SELECT dataset, collection, count(*), sum(char_count) FROM work GROUP BY dataset ORDER BY count(*) DESC")
    ]
    stats["dynasties"] = [
        {"name": n, "count": c} for n, c in conn.execute(
            "SELECT dynasty, count(*) c FROM work WHERE dynasty<>'' GROUP BY dynasty ORDER BY c DESC")
    ]
    stats["top_authors"] = [
        {"name": n, "work_count": c} for n, c in conn.execute(
            "SELECT name, work_count FROM author ORDER BY work_count DESC LIMIT 30")
    ]
    stats["top_rhythmic"] = [
        {"name": n, "count": c} for n, c in conn.execute(
            "SELECT rhythmic_s, count(*) c FROM work WHERE rhythmic_s<>'' GROUP BY rhythmic_s "
            "ORDER BY c DESC LIMIT 30")
    ]
    stats["stars"] = {
        "tang300": conn.execute("SELECT count(*) FROM work_tag_ord WHERE tag='唐诗三百首'").fetchone()[0],
        "song300": conn.execute("SELECT count(*) FROM work_tag_ord WHERE tag='宋词三百首'").fetchone()[0],
    }
    stats["built_at"] = time.strftime("%Y-%m-%d %H:%M:%S")
    stats["source"] = "chinese-poetry (github.com/chinese-poetry/chinese-poetry)"
    conn.execute("INSERT OR REPLACE INTO meta(k,v) VALUES ('stats',?)",
                 (json.dumps(stats, ensure_ascii=False),))
    conn.commit()
    return stats


def main():
    log("开始构建")
    prep_tang300()
    prep_song300()
    log("三百首标签就绪: tang300=%d" % len(TANG300))

    ingest_tangsong()
    ingest_ci()
    ingest_yuan()
    ingest_yuding()
    ingest_huajian()
    ingest_nantang()
    ingest_shijing()
    ingest_chuci()
    ingest_sishu()
    ingest_other_books()
    ingest_mengxue()
    load_author_bios()
    log("收集完成, 共 %d 条作品, %d 本书" % (len(WORKS), len(BOOKS)))

    conn = open_db()
    insert_works(conn)
    insert_books(conn)
    insert_fts(conn)
    insert_strain(conn)
    insert_tags(conn)
    insert_tag_ord(conn)
    insert_authors(conn)
    conn.executescript(INDEX_SQL)
    insert_work_meta(conn)
    conn.commit()
    stats = build_stats(conn)
    log("统计:", stats["total_works"], "作品", stats["total_chars"], "字", stats["total_authors"], "作者")
    for d in stats["datasets"]:
        log("   %-10s %-8s %7d 首 %10d 字" % (d["key"], d["name"], d["count"], d["chars"]))

    conn.execute("ANALYZE")
    conn.commit()
    conn.execute("VACUUM")
    conn.execute("PRAGMA journal_mode=WAL")
    conn.commit()
    conn.close()
    log("数据库大小: %.1f MB  ->  %s" % (OUT_DB.stat().st_size / 1048576, OUT_DB))
    log("完成")


if __name__ == "__main__":
    main()
