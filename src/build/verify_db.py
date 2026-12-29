# -*- coding: utf-8 -*-
import sqlite3, time, io, sys
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8")
con = sqlite3.connect("file:F:/中华诗歌/poetry.db?mode=ro", uri=True)
cur = con.cursor()
print("tables:", [r[0] for r in cur.execute("SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")])
print("work cols:", [r[1] for r in cur.execute("PRAGMA table_info(work)")])
print("has heat col:", any(r[1] in ('heat','baidu','so360','bing','bing_en','google') for r in cur.execute("PRAGMA table_info(work)")))
print("work_meta count/total/clean:", cur.execute("SELECT count(*), sum(clean=1) FROM work_meta").fetchone())
print("work_tag_ord:", cur.execute("SELECT tag, count(*), min(ord), max(ord) FROM work_tag_ord GROUP BY tag ORDER BY tag").fetchall())
print("indexes on work_meta:", [r[1] for r in cur.execute("PRAGMA index_list(work_meta)")])
print("rank_board exists:", cur.execute("SELECT count(*) FROM sqlite_master WHERE name='rank_board'").fetchone()[0])

def plan(sql, args=()):
    print("--", sql[:90])
    for r in cur.execute("EXPLAIN QUERY PLAN " + sql, args):
        print("   ", r[3])

t = time.time()
r = cur.execute("SELECT w.id, w.title FROM work w JOIN work_meta h ON h.id=w.id WHERE h.clean=1 ORDER BY h.id LIMIT 20 OFFSET 0").fetchall()
print("browse global by id: %.1f ms, first=%s" % ((time.time()-t)*1000, r[0]))
plan("SELECT w.id FROM work w JOIN work_meta h ON h.id=w.id WHERE h.clean=1 ORDER BY h.id LIMIT 20")

t = time.time()
r = cur.execute("SELECT w.id FROM work w JOIN work_meta h ON h.id=w.id WHERE h.clean=1 AND h.dataset IN ('tang') ORDER BY h.id LIMIT 20").fetchall()
print("browse tang by id: %.1f ms, n=%d" % ((time.time()-t)*1000, len(r)))
plan("SELECT w.id FROM work w JOIN work_meta h ON h.id=w.id WHERE h.clean=1 AND h.dataset IN ('tang') ORDER BY h.id LIMIT 20")

t = time.time()
r = cur.execute("SELECT w.id FROM work w JOIN work_meta h ON h.id=w.id WHERE h.clean=1 AND h.dynasty='唐' ORDER BY h.id LIMIT 20").fetchall()
print("browse dynasty by id: %.1f ms, n=%d" % ((time.time()-t)*1000, len(r)))
plan("SELECT w.id FROM work w JOIN work_meta h ON h.id=w.id WHERE h.clean=1 AND h.dynasty='唐' ORDER BY h.id LIMIT 20")

t = time.time()
r = cur.execute("SELECT w.id FROM work w JOIN work_meta h ON h.id=w.id WHERE h.clean=1 ORDER BY h.char_count DESC, h.id LIMIT 20").fetchall()
print("browse length: %.1f ms, n=%d" % ((time.time()-t)*1000, len(r)))
plan("SELECT w.id FROM work w JOIN work_meta h ON h.id=w.id WHERE h.clean=1 ORDER BY h.char_count DESC, h.id LIMIT 20")

plan("SELECT count(*) FROM work_meta h WHERE 1=1 AND h.clean=1")
plan("SELECT count(*) FROM work_tag tg JOIN work_meta h ON h.id=tg.work_id AND tg.tag=? AND h.clean=1", ("唐诗三百首",))

t = time.time()
rows = cur.execute("SELECT o.ord, w.id, w.title, w.author FROM work_tag_ord o JOIN work w ON w.id=o.work_id WHERE o.tag=? ORDER BY o.ord LIMIT 12", ("唐诗三百首",)).fetchall()
print("masterpiece tang300 first 12: %.1f ms" % ((time.time()-t)*1000))
for x in rows: print("   ", x)
rows = cur.execute("SELECT o.ord, w.id, w.title, w.rhythmic, w.author FROM work_tag_ord o JOIN work w ON w.id=o.work_id WHERE o.tag=? ORDER BY o.ord LIMIT 5", ("宋词三百首",)).fetchall()
for x in rows: print("   ", x)
print("tang300 clean:", cur.execute("SELECT sum(h.clean), count(*) FROM work_tag_ord o JOIN work_meta h ON h.id=o.work_id WHERE o.tag='唐诗三百首'").fetchone())
print("song300 clean:", cur.execute("SELECT sum(h.clean), count(*) FROM work_tag_ord o JOIN work_meta h ON h.id=o.work_id WHERE o.tag='宋词三百首'").fetchone())

expr = 'dataset : "tang" AND {title_s author_s rhythmic_s content_s} : "明 月"'
t = time.time()
total = cur.execute("SELECT count(*) FROM work_fts WHERE work_fts MATCH ?", (expr,)).fetchone()[0]
print("fts count:", total, "%.1f ms" % ((time.time()-t)*1000))
t = time.time()
r = cur.execute("SELECT rowid, rank FROM work_fts WHERE work_fts MATCH ? ORDER BY rank LIMIT 10", (expr,)).fetchall()
print("fts top10: %.1f ms" % ((time.time()-t)*1000), len(r))
print("fts sample row:", r[0] if r else None)
