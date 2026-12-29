/* 中华诗歌 · 前端单页应用（原生 JS，无依赖） */
'use strict';

const app = document.getElementById('app');
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => Array.from(el.querySelectorAll(s));

/* ---------------- 简繁显示偏好（全站生效，localStorage 记忆；默认简体） ---------------- */
let LANG = 's';
try { if (localStorage.getItem('poetry-lang') === 't') LANG = 't'; } catch (e) { /* 隐私模式下忽略 */ }
let DICT_READY = false;
let dictPromise = null;
const T2S_CHARS = new Map();
const T2S_PHRASES = new Map();
const T2S_FIRST = new Set();

/* 从后端拉取繁简字典（与建库/服务端同口径：先整词替换、再逐字映射） */
function loadDict() {
  if (dictPromise) return dictPromise;
  dictPromise = api('/api/dict').then(d => {
    const parse = (text, isPhrase) => {
      for (const line of String(text || '').split('\n')) {
        const t = line.replace(/\r$/, '');
        if (!t) continue;
        const i = t.indexOf('\t');
        if (i <= 0) continue;
        const k = t.slice(0, i);
        const v = t.slice(i + 1).trim().split(/\s+/)[0] || '';
        if (!k || !v) continue;
        const kr = Array.from(k), vr = Array.from(v);
        if (!isPhrase) {
          if (kr.length === 1 && vr.length >= 1) T2S_CHARS.set(kr[0], vr[0]);
        } else {
          T2S_PHRASES.set(k, vr[0]);
          T2S_FIRST.add(kr[0]);
        }
      }
    };
    parse(d.chars, false);
    parse(d.phrases, true);
    DICT_READY = true;
  }).catch(e => {
    console.warn('繁简字典加载失败，简体显示将降级为原文', e);
    DICT_READY = true;
  });
  return dictPromise;
}

/* 繁转简：与 Go 端 t2s() 同算法——最长短语优先、从左到右单遍扫描，余下逐字映射。
   词典全部是等长映射，因此转换前后字符数不变，检索高亮区间可直接复用。 */
function t2s(s) {
  if (s === null || s === undefined) return '';
  s = String(s);
  if (!s || !T2S_CHARS.size || !/[^\x00-\x7f]/.test(s)) return s;
  const rs = Array.from(s);
  let out = '', i = 0;
  while (i < rs.length) {
    let hit = false;
    if (T2S_FIRST.has(rs[i]) && i + 1 < rs.length) {
      const maxL = Math.min(rs.length - i, 20);
      for (let l = maxL; l >= 2; l--) {
        const v = T2S_PHRASES.get(rs.slice(i, i + l).join(''));
        if (v !== undefined) { out += v; i += l; hit = true; break; }
      }
    }
    if (hit) continue;
    const v = T2S_CHARS.get(rs[i]);
    out += (v !== undefined ? v : rs[i]);
    i += 1;
  }
  return out;
}

/* 按当前简繁偏好返回显示文本：简体模式转简体，繁体模式保持原文 */
function L(s) {
  if (s === null || s === undefined) return '';
  return LANG === 's' ? t2s(s) : String(s);
}

/* 刷新顶栏简繁按钮的选中态 */
function updateLangUI() {
  document.documentElement.dataset.lang = LANG;
  const btn = $('#lang-btn');
  if (!btn) return;
  $$('button[data-l]', btn).forEach(el => el.classList.toggle('on', el.dataset.l === LANG));
  btn.title = LANG === 's' ? '当前：简体 · 点击切换为繁体' : '当前：繁体 · 点击切换为简体';
}

/* ---------------- 基础工具 ---------------- */
function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}
function fmt(n) {
  n = Number(n) || 0;
  if (n >= 1e8) return (n / 1e8).toFixed(2).replace(/\.?0+$/, '') + ' 亿';
  if (n >= 1e4) return (n / 1e4).toFixed(1).replace(/\.0$/, '') + ' 万';
  return n.toLocaleString('zh-CN');
}
function fmtExact(n) { return (Number(n) || 0).toLocaleString('zh-CN'); }

/* 阿拉伯数字转中文数字（1–999），用于名篇序号 */
function cnNum(n) {
  const d = '零一二三四五六七八九';
  n = parseInt(n, 10) || 0;
  if (n <= 0) return String(n);
  if (n < 10) return d[n];
  if (n < 20) return '十' + (n % 10 ? d[n % 10] : '');
  if (n < 100) return d[Math.floor(n / 10)] + '十' + (n % 10 ? d[n % 10] : '');
  if (n < 1000) {
    const h = Math.floor(n / 100), r = n % 100;
    const s = d[h] + '百';
    if (r === 0) return s;
    if (r < 10) return s + '零' + d[r];
    return s + cnNum(r);
  }
  return String(n);
}

/* 按 rune 区间给文本加 <mark> */
function mark(text, ranges) {
  const s = String(text ?? '');
  if (!s) return '';
  if (!ranges || !ranges.length) return esc(s);
  const cs = Array.from(s);
  let out = '', p = 0;
  for (const [a, b] of ranges) {
    const aa = Math.max(0, Math.min(a, cs.length));
    const bb = Math.max(aa, Math.min(b, cs.length));
    if (aa > p) out += esc(cs.slice(p, aa).join(''));
    if (bb > aa) out += '<mark>' + esc(cs.slice(aa, bb).join('')) + '</mark>';
    p = Math.max(p, bb);
  }
  if (p < cs.length) out += esc(cs.slice(p).join(''));
  return out;
}

function toast(msg) {
  const t = $('#toast');
  t.textContent = msg;
  t.classList.add('show');
  clearTimeout(toast._t);
  toast._t = setTimeout(() => t.classList.remove('show'), 1800);
}

/* 取诗文前若干行用于竖排展示 */
function poemLines(text, maxLines = 6, maxChars = 46) {
  const lines = String(text || '').split('\n').map(s => s.trim()).filter(Boolean);
  const out = [];
  let n = 0;
  for (const ln of lines) {
    if (out.length >= maxLines) break;
    if (out.length && n + ln.length > maxChars) break;
    out.push(ln);
    n += ln.length;
  }
  return out.join('\n');
}

/* 竖排诗笺：按句读断列，每列最多 maxCol 字、最多 maxCols 列，超长句截断加省略号 */
function vLines(text, maxCols = 5, maxCol = 9) {
  const raw = String(text || '').split('\n').map(s => s.trim()).filter(Boolean);
  const cols = [];
  for (const ln of raw) {
    const parts = ln.match(/[^，。！？；：、,.!?;:]+[，。！？；：、,.!?;:]*/g) || [ln];
    for (const p of parts) cols.push(p);
  }
  const out = [];
  for (const c of cols) {
    if (out.length >= maxCols) break;
    const r = Array.from(c);
    out.push(r.length > maxCol ? r.slice(0, maxCol - 1).join('') + '…' : c);
  }
  return out.join('\n');
}

/* ---------------- 请求 ---------------- */
async function api(path, params) {
  const u = new URL(path, location.origin);
  if (params) {
    for (const [k, v] of Object.entries(params)) {
      if (v === undefined || v === null || v === '') continue;
      if (Array.isArray(v)) v.forEach(x => u.searchParams.append(k, x));
      else u.searchParams.set(k, v);
    }
  }
  const r = await fetch(u);
  let j;
  try { j = await r.json(); } catch (e) { throw new Error('服务返回异常（HTTP ' + r.status + '）'); }
  if (!j.ok) throw new Error(j.error || '请求失败');
  return j.data;
}

/* ---------------- 路由 ---------------- */
function parseHash() {
  let h = location.hash.replace(/^#/, '') || '/';
  const i = h.indexOf('?');
  let path = i < 0 ? h : h.slice(0, i);
  const qs = i < 0 ? '' : h.slice(i + 1);
  const query = {};
  new URLSearchParams(qs).forEach((v, k) => {
    if (k in query) query[k] = [].concat(query[k], v);
    else query[k] = v;
  });
  if (path.length > 1 && path.endsWith('/')) path = path.slice(0, -1);
  return { path, query };
}
function buildHash(path, params) {
  const sp = new URLSearchParams();
  if (params) {
    for (const [k, v] of Object.entries(params)) {
      if (v === undefined || v === null || v === '') continue;
      if (Array.isArray(v)) v.forEach(x => { if (x !== '') sp.append(k, x); });
      else sp.set(k, v);
    }
  }
  const qs = sp.toString();
  return '#' + path + (qs ? '?' + qs : '');
}
function go(path, params) {
  const h = buildHash(path, params);
  if (location.hash === h) { render(); } else { location.hash = h; }
}

let renderSeq = 0;
async function render() {
  const seq = ++renderSeq;
  const { path, query } = parseHash();
  setActiveNav(path);
  window.scrollTo(0, 0);
  app.innerHTML = '<div class="loading"><div class="spinner"></div>正在展卷…</div>';
  try {
    if (LANG === 's' && !DICT_READY) await loadDict();
    let html = '';
    if (path === '/' || path === '') html = await viewHome();
    else if (path === '/search') html = await viewSearch(query);
    else if (path === '/masterpiece') html = await viewMasterpiece(query);
    else if (path.startsWith('/work/')) html = await viewWork(path.slice(6), query);
    else if (path === '/authors') html = await viewAuthors(query);
    else if (path.startsWith('/author/')) html = await viewAuthor(path.slice(8), query);
    else if (path === '/books') html = await viewBooks();
    else if (path.startsWith('/book/')) html = await viewBook(path.slice(6));
    else if (path === '/stats') html = await viewStats();
    else html = '<div class="wrap"><div class="err-box">页面不存在：' + esc(path) + '</div></div>';
    if (seq !== renderSeq) return;
    app.innerHTML = html;
    afterRender(path, query);
  } catch (e) {
    if (seq !== renderSeq) return;
    app.innerHTML = '<div class="wrap"><div class="err-box">加载失败：' + esc(e.message || e) + '</div></div>';
    console.error(e);
  }
}
function setActiveNav(path) {
  let key = 'home';
  if (path.startsWith('/search')) key = 'search';
  else if (path.startsWith('/masterpiece')) key = 'masterpiece';
  else if (path.startsWith('/author')) key = 'authors';
  else if (path.startsWith('/book')) key = 'books';
  else if (path.startsWith('/stats')) key = 'stats';
  $$('.nav a').forEach(a => a.classList.toggle('active', a.dataset.nav === key));
}

/* ---------------- 公共片段 ---------------- */
/* 列表卡片：按全局简繁偏好显示标题、词牌、作者、摘句（高亮区间两体等长通用） */
function workCard(w, opts = {}) {
  const titleRaw = w.title || w.rhythmic || '(无题)';
  const title = L(titleRaw);
  const rhy = (w.rhythmic && w.rhythmic !== titleRaw) ? L(w.rhythmic) : '';
  const tags = (w.tags || '').split(',').filter(Boolean);
  const tagHtml = tags.length ? '<span class="wc-tag">' + esc(L(tags[0])) + (tags.length > 1 ? ' +' + (tags.length - 1) : '') + '</span>' : '';
  const rhyHtml = rhy ? '<span class="wc-rhy">' + mark(rhy, w.rhythmic_hl) + '</span>' : '';
  const auth = w.author ? '<span class="wc-author">' + mark(L(w.author), w.author_hl) + (w.dynasty ? ' · ' + esc(L(w.dynasty)) : '') + '</span>' : '';
  const ex = w.excerpt ? '<div class="wc-excerpt">' + mark(L(w.excerpt), w.excerpt_hl) + '</div>' : '';
  const foot = [];
  if (w.collection && !opts.hideCollection) foot.push(esc(w.collection));
  if (w.char_count) foot.push(esc(w.char_count) + ' 字');
  if (w.line_count) foot.push(esc(w.line_count) + ' 句');
  return '<a class="work-card" href="#/work/' + w.id + '">' +
    '<div class="wc-head"><span class="wc-title">' + mark(title, w.title_hl) + '</span>' + rhyHtml + auth + tagHtml + '</div>' +
    ex +
    (foot.length ? '<div class="wc-foot">' + foot.map(x => '<span>' + x + '</span>').join('') + '</div>' : '') +
    '</a>';
}

/* 名篇条目：左侧为原书序号，右侧为诗题、作者与摘句 */
function masterpieceRow(w, ord, compact) {
  const titleRaw = w.title || w.rhythmic || '(无题)';
  const title = L(titleRaw);
  const rhy = (w.rhythmic && w.rhythmic !== titleRaw) ? L(w.rhythmic) : '';
  return '<a class="mp-row' + (compact ? ' sm' : '') + '" href="#/work/' + w.id + '">' +
    '<span class="mp-no"><small>第</small>' + (ord ? cnNum(ord) : '·') + '<small>篇</small></span>' +
    '<span class="mp-main">' +
    '<span class="mp-head"><span class="mp-title">' + esc(title) + '</span>' +
    (rhy ? '<span class="wc-rhy">' + esc(rhy) + '</span>' : '') +
    '<span class="wc-author">' + esc(L(w.author || '佚名')) + (w.dynasty ? ' · ' + esc(L(w.dynasty)) : '') + '</span></span>' +
    (w.excerpt ? '<span class="mp-ex">' + esc(L(w.excerpt)) + '</span>' : '') +
    '</span></a>';
}

function pagerHtml(page, size, total) {
  const pages = Math.max(1, Math.ceil(total / size));
  if (pages <= 1) return '';
  const btn = (p, label, on) => '<button type="button" data-page="' + p + '"' + (on ? ' class="on"' : '') + '>' + label + '</button>';
  const out = [];
  out.push('<button type="button" data-page="' + (page - 1) + '"' + (page <= 1 ? ' disabled' : '') + '>‹ 上一页</button>');
  const set = new Set([1, pages, page - 1, page, page + 1, Math.min(pages, page + 2), Math.max(1, page - 2)]);
  if (page <= 4) [2, 3, 4, 5].forEach(p => { if (p < pages) set.add(p); });
  if (page >= pages - 3) [pages - 1, pages - 2, pages - 3, pages - 4].forEach(p => { if (p > 1) set.add(p); });
  const list = Array.from(set).filter(p => p >= 1 && p <= pages).sort((a, b) => a - b);
  let last = 0;
  for (const p of list) {
    if (p - last > 1) out.push('<span class="gap">…</span>');
    out.push(btn(p, String(p), p === page));
    last = p;
  }
  out.push('<button type="button" data-page="' + (page + 1) + '"' + (page >= pages ? ' disabled' : '') + '>下一页 ›</button>');
  out.push('<span class="info">第 ' + page + ' / ' + pages + ' 页 · 共 ' + fmtExact(total) + ' 条</span>');
  return '<div class="pager" data-pager="1">' + out.join('') + '</div>';
}
function bindPager(root, onPage) {
  $$('[data-pager]', root).forEach(el => {
    el.addEventListener('click', ev => {
      const b = ev.target.closest('button[data-page]');
      if (!b || b.disabled) return;
      const p = parseInt(b.dataset.page, 10);
      if (p >= 1) onPage(p);
    });
  });
}

function barRow(label, value, max, cls) {
  const pct = max > 0 ? Math.max(1, Math.round(value / max * 1000) / 10) : 0;
  return '<div class="bar-row"><div class="label" title="' + esc(label) + '">' + esc(label) + '</div>' +
    '<div class="track"><div class="fill ' + (cls || '') + '" style="width:' + pct + '%"></div></div>' +
    '<div class="val">' + fmtExact(value) + '</div></div>';
}

/* ---------------- 缓存 ---------------- */
let statsCache = null;
async function getStats(force) {
  if (!statsCache || force) statsCache = await api('/api/stats');
  return statsCache;
}
let mpTagsCache = null;
async function getMpTags() {
  if (!mpTagsCache) mpTagsCache = (await api('/api/masterpiece/tags')).items || [];
  return mpTagsCache;
}

/* ---------------- 首页 ---------------- */
const HOT_Q = ['明月', '春风', '故乡', '江南', '黄河', '梅花', '秋雨', '雪'];

async function viewHome() {
  const [st, day, mpT, mpC] = await Promise.all([
    getStats(),
    api('/api/day'),
    api('/api/masterpiece', { tag: '唐诗三百首', size: 6 }).catch(() => ({ items: [], ord: [], total: 0 })),
    api('/api/masterpiece', { tag: '宋词三百首', size: 6 }).catch(() => ({ items: [], ord: [], total: 0 }))
  ]);
  const s = st.stats;
  const qs = HOT_Q.map(q => '<a href="#/search?q=' + encodeURIComponent(q) + '">' + esc(q) + '</a>').join('');

  const scrollCard = (p, label) => p ? (
    '<a class="scroll-card" href="#/work/' + p.id + '">' +
    '<span class="scroll-tag">每日一首 · ' + esc(label) + '</span>' +
    '<span class="scroll-poem">' + esc(vLines(L(p.content), 5, 9)) + '</span>' +
    '<span class="scroll-by">' + esc(L(p.author || '佚名')) + '　' + esc(L(p.title || (p.rhythmic || '').split('・')[0] || '')) + '</span>' +
    '</a>'
  ) : '';

  const mpPanel = (tag, data) => {
    const items = data.items || [], ord = data.ord || [];
    return '<div class="panel">' +
      '<h2>' + esc(tag) + ' <small>' + fmtExact(data.total) + ' 篇 · 按原书次第</small></h2>' +
      '<div class="mp-list">' + (items.length ? items.map((w, i) => masterpieceRow(w, ord[i], true)).join('') : '<p class="muted small">暂无数据</p>') + '</div>' +
      '<div style="margin-top:12px"><a class="btn ghost sm" href="' + buildHash('/masterpiece', { tag }) + '">查看全部 ' + fmtExact(data.total) + ' 篇 →</a></div>' +
      '</div>';
  };

  return '<div class="wrap">' +
    '<section class="hero">' +
    '<div class="hero-copy">' +
    '<div class="hero-kicker"><span>上起先秦</span><i></i><span>下迄明清</span><i></i><span>收录 ' + fmtExact(s.total_works) + ' 首（篇）</span></div>' +
    '<h1>中华<span>诗歌</span></h1>' +
    '<p class="lead">千载风雅，一检索而得。诗、词、曲、文，原文可读，名篇可按原书次第细品。</p>' +
    '<div class="searchbox"><input id="home-q" type="search" placeholder="检索诗题、作者、正文、词牌……" autocomplete="off"><button id="home-go" type="button">检 索</button></div>' +
    '<div class="hot-q"><span>试试：</span>' + qs + '</div>' +
    '</div>' +
    '<div class="hero-poems">' + scrollCard(day.tang, '唐诗三百首') + scrollCard(day.ci, '宋词三百首') + '</div>' +
    '</section>' +

    '<section class="stat-strip">' +
    '<div class="stat"><b>' + fmtExact(s.total_works) + '</b><span>诗词文赋 · 篇</span></div>' +
    '<div class="stat"><b>' + fmt(s.total_chars) + '</b><span>收录正文 · 字</span></div>' +
    '<div class="stat"><b>' + fmtExact(s.total_authors) + '</b><span>有作品的作者 · 位</span></div>' +
    '<div class="stat"><b>' + fmtExact(st.book_count) + ' <small>部</small> / ' + fmtExact(st.tag_count) + ' <small>标签</small></b><span>典籍与专题</span></div>' +
    '</section>' +

    '<section>' +
    '<div class="section-head"><h2>名篇诵读</h2><span class="sec-sub">《唐诗三百首》与《宋词三百首》，依原书次第</span><a class="sec-link" href="#/masterpiece">全部名篇 →</a></div>' +
    '<div class="cols-2">' + mpPanel('唐诗三百首', mpT) + mpPanel('宋词三百首', mpC) + '</div>' +
    '</section>' +

    '<section>' +
    '<div class="section-head"><h2>分集收录</h2><span class="sec-sub">共 ' + s.datasets.length + ' 个数据集，点击即可浏览</span></div>' +
    '<div class="ds-grid">' +
    s.datasets.map(d => '<a class="ds-card" href="' + buildHash('/search', { dataset: d.key }) + '">' +
      '<span class="ds-name">' + esc(d.name) + '</span>' +
      '<span class="ds-meta"><b>' + fmtExact(d.count) + '</b> 首' + (d.chars ? ' · ' + fmt(d.chars) + ' 字' : '') + '</span>' +
      '</a>').join('') +
    '</div>' +
    '</section>' +
    '</div>';
}

/* ---------------- 检索 ---------------- */
const SORT_TABS = [
  ['relevance', '相关度'], ['id', '收录顺序'], ['length', '篇幅长'], ['length_asc', '篇幅短']
];
const FIELDS = [['all', '全文'], ['title', '诗题'], ['author', '作者'], ['content', '正文'], ['rhythmic', '词牌']];
let facetAll = null;
async function getFacets() { if (!facetAll) facetAll = await api('/api/facets'); return facetAll; }

async function viewSearch(query) {
  const q = query.q || '';
  const field = query.field || 'all';
  const sort = query.sort || (q ? 'relevance' : 'id');
  const page = Math.max(1, parseInt(query.page || '1', 10) || 1);
  const size = 20;
  const datasets = [].concat(query.dataset || []).filter(Boolean);
  const dynasty = query.dynasty || '';
  const tag = query.tag || '';

  const [res, fc, st] = await Promise.all([
    api('/api/search', { q, field, sort, page, size, dataset: datasets, dynasty, tag }),
    getFacets(),
    getStats()
  ]);
  window.__searchState = { q, field, sort, page, size, datasets, dynasty, tag, total: res.total };

  const dsChips = st.stats.datasets.map(d =>
    '<button type="button" class="chip' + (datasets.includes(d.key) ? ' on' : '') + '" data-facet="ds" data-val="' + d.key + '">' + esc(d.name) + '<span class="n">' + fmt(d.count) + '</span></button>'
  ).join('');
  const dyChips = (fc.dynasties || []).map(d =>
    '<button type="button" class="chip' + (dynasty === d.name ? ' on' : '') + '" data-facet="dyn" data-val="' + esc(d.name) + '">' + esc(L(d.name)) + '<span class="n">' + fmt(d.count) + '</span></button>'
  ).join('');
  const allTags = fc.tags || [];
  const TAG_LIMIT = 18;
  const tagOpen = !!window.__tagOpen;
  const shownTags = tagOpen ? allTags : allTags.slice(0, TAG_LIMIT);
  const tgChips = shownTags.map(t =>
    '<button type="button" class="chip' + (tag === t.name ? ' on' : '') + '" data-facet="tag" data-val="' + esc(t.name) + '">' + esc(L(t.name)) + '<span class="n">' + fmt(t.count) + '</span></button>'
  ).join('') + (allTags.length > TAG_LIMIT
    ? '<button type="button" class="chip chip-more" data-tag-toggle="1">' + (tagOpen ? '收起 ▴' : '展开全部 ' + allTags.length + ' 个 ▾') + '</button>' : '');

  const af = [];
  datasets.forEach(d => af.push('<span class="af-tag">分集：' + esc(d) + '<button type="button" data-af="ds" data-val="' + esc(d) + '" aria-label="移除">×</button></span>'));
  if (dynasty) af.push('<span class="af-tag">朝代：' + esc(L(dynasty)) + '<button type="button" data-af="dyn" aria-label="移除">×</button></span>');
  if (tag) af.push('<span class="af-tag">标签：' + esc(L(tag)) + '<button type="button" data-af="tag" aria-label="移除">×</button></span>');

  const sortTabs = (res.browse ? SORT_TABS.filter(x => x[0] !== 'relevance') : SORT_TABS).map(([k, label]) =>
    '<button type="button" class="' + (sort === k ? 'on' : '') + '" data-sort="' + k + '">' + label + '</button>'
  ).join('');

  const cnt = res.browse
    ? (q ? '浏览 <b>' + fmtExact(res.total) + '</b> 条结果' : '共 <b>' + fmtExact(res.total) + '</b> 篇')
    : '找到 <b>' + fmtExact(res.total) + '</b> 条结果' + (res.terms && res.terms.length ? '，关键词：' + res.terms.map(t => '<code>' + esc(t.replace(/ /g, '')) + '</code>').join(' ') : '') +
      (res.exclude && res.exclude.length ? '，排除：' + res.exclude.map(t => '<code>' + esc(t.replace(/ /g, '')) + '</code>').join(' ') : '');

  const items = res.items || [];
  const listHtml = items.length ? '<div class="work-list">' + items.map(w => workCard(w)).join('') + '</div>'
    : '<div class="panel" style="text-align:center;padding:40px 20px"><p class="muted">没有找到符合条件的作品。</p><p class="small muted">可以尝试：简化关键词、减少筛选条件，或用空格分隔多个关键词。</p></div>';

  return '<div class="wrap">' +
    '<div class="search-top">' +
    '<input id="s-q" type="search" value="' + esc(q) + '" placeholder="检索诗题 / 作者 / 正文 / 词牌，空格分隔多个词，-词 表示排除" autocomplete="off">' +
    '<select id="s-field">' + FIELDS.map(([k, l]) => '<option value="' + k + '"' + (field === k ? ' selected' : '') + '>' + l + '</option>').join('') + '</select>' +
    '<button class="btn" id="s-go" type="button">检 索</button>' +
    '</div>' +
    '<div class="search-layout">' +
    '<aside class="panel facets">' +
    '<div class="facet-group"><h4>数据集（可多选）</h4><div class="chips">' + dsChips + '</div></div>' +
    '<div class="facet-group"><h4>朝代</h4><div class="chips">' + dyChips + '</div></div>' +
    '<div class="facet-group"><h4>专题标签</h4><div class="chips">' + tgChips + '</div></div>' +
    '</aside>' +
    '<section>' +
    (res.hint ? '<div class="hint">' + esc(res.hint) + '</div>' : '') +
    (af.length ? '<div class="active-filters">' + af.join('') + '</div>' : '') +
    '<div class="result-bar"><span class="cnt">' + cnt + '</span><span class="small muted">' + (res.ms ? res.ms.toFixed(0) + ' ms' : '') + '</span><div class="sort-tabs">' + sortTabs + '</div></div>' +
    listHtml +
    pagerHtml(res.page, res.size, res.total) +
    '<div class="panel syntax-tip" style="margin-top:18px"><h2>检索语法 <small>小提示</small></h2>' +
    '<p class="small muted">· 多个关键词用空格分隔，表示同时包含：<code>明月 故乡</code></p>' +
    '<p class="small muted">· 关键词前加 <code>-</code> 表示排除：<code>明月 -李白</code></p>' +
    '<p class="small muted">· 简体 / 繁体均可检索，默认简体展示，右上角可切换全站简繁：<code>春风 又绿江南岸</code></p>' +
    '</div>' +
    '</section>' +
    '</div></div>';
}

async function afterSearch(query) {
  const st = window.__searchState || {};
  const rerun = (patch) => {
    const next = Object.assign({}, st, patch);
    next.page = patch.page !== undefined ? patch.page : 1;
    const params = { q: next.q, field: next.field === 'all' ? '' : next.field, sort: next.sort, page: next.page > 1 ? next.page : '', dataset: next.datasets, dynasty: next.dynasty, tag: next.tag };
    go('/search', params);
  };
  const inp = $('#s-q'), fld = $('#s-field');
  const doQuery = () => {
    const qv = inp.value.trim();
    rerun({ q: qv, sort: qv ? (st.sort === 'relevance' || !st.sort ? 'relevance' : st.sort) : 'id' });
  };
  if (inp) inp.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); doQuery(); } });
  if ($('#s-go')) $('#s-go').addEventListener('click', doQuery);
  if (fld) fld.addEventListener('change', () => rerun({ field: fld.value }));

  $$('[data-sort]', app).forEach(b => b.addEventListener('click', () => rerun({ sort: b.dataset.sort })));
  $$('[data-facet]', app).forEach(b => b.addEventListener('click', () => {
    const kind = b.dataset.facet, val = b.dataset.val;
    if (kind === 'ds') {
      const has = st.datasets.includes(val);
      const nd = has ? st.datasets.filter(x => x !== val) : st.datasets.concat([val]);
      rerun({ datasets: nd });
    } else if (kind === 'dyn') {
      rerun({ dynasty: st.dynasty === val ? '' : val });
    } else if (kind === 'tag') {
      rerun({ tag: st.tag === val ? '' : val });
    }
  }));
  $$('[data-tag-toggle]', app).forEach(b => b.addEventListener('click', () => {
    window.__tagOpen = !window.__tagOpen;
    rerun({ page: st.page || 1 });
  }));
  $$('[data-af]', app).forEach(b => b.addEventListener('click', () => {
    const kind = b.dataset.af;
    if (kind === 'ds') rerun({ datasets: st.datasets.filter(x => x !== b.dataset.val) });
    else if (kind === 'dyn') rerun({ dynasty: '' });
    else if (kind === 'tag') rerun({ tag: '' });
  }));
  bindPager(app, p => rerun({ page: p }));
}

/* ---------------- 名篇 ---------------- */
async function viewMasterpiece(query) {
  const tags = await getMpTags();
  if (!tags.length) return '<div class="wrap"><div class="page-head"><h1>名篇</h1></div><div class="panel"><p class="muted">暂无选集顺序数据。</p></div></div>';
  let tag = query.tag || '';
  if (!tags.some(t => t.name === tag)) tag = tags[0].name;
  const page = Math.max(1, parseInt(query.page || '1', 10) || 1);
  const size = 20;
  const res = await api('/api/masterpiece', { tag, page, size });
  window.__mpState = { tag: res.tag || tag };
  const tabs = tags.map(t => '<button type="button" class="' + (t.name === tag ? 'on' : '') + '" data-mptag="' + esc(t.name) + '">' + esc(t.name) + '<span class="n">' + fmtExact(t.count) + ' 篇</span></button>').join('');
  const items = res.items || [], ord = res.ord || [];
  const list = items.length
    ? '<div class="mp-list">' + items.map((w, i) => masterpieceRow(w, ord[i], false)).join('') + '</div>'
    : '<p class="muted">暂无篇目</p>';
  return '<div class="wrap">' +
    '<div class="page-head"><h1>名篇</h1><p class="page-sub">《唐诗三百首》《宋词三百首》依原书次第排列 · 共 ' + fmtExact(res.total) + ' 篇</p></div>' +
    '<div class="sec-tabs">' + tabs + '</div>' +
    '<div class="panel">' +
    '<div class="result-bar"><span class="cnt">《' + esc(tag) + '》 共 <b>' + fmtExact(res.total) + '</b> 篇</span><span class="small muted">' + (res.ms ? res.ms.toFixed(1) + ' ms' : '') + '</span></div>' +
    list +
    pagerHtml(res.page, res.size, res.total) +
    '</div></div>';
}
function afterMasterpiece(query) {
  const st = window.__mpState || {};
  $$('[data-mptag]', app).forEach(b => b.addEventListener('click', () => go('/masterpiece', { tag: b.dataset.mptag })));
  bindPager(app, p => go('/masterpiece', { tag: st.tag || query.tag || '', page: p > 1 ? p : '' }));
}

/* ---------------- 作品详情 ---------------- */
async function viewWork(id) {
  const d = await api('/api/work/' + encodeURIComponent(id));
  /* 正文显示跟随全局简繁偏好（顶部按钮切换，localStorage 记忆） */
  const content = LANG === 's' && d.content_s ? d.content_s : d.content;
  const lines = String(content || '').split('\n');
  while (lines.length && lines[lines.length - 1].trim() === '') lines.pop();
  const strain = d.strain_lines || [];
  /* 繁简字典为等长映射，平仄标注与正文行一一对齐，简体模式下同样可显示 */
  const useStrain = strain.some(x => x && x.trim());
  const linesHtml = lines.map((ln, i) => {
    if (!ln.trim()) return '<span class="poem-line">&nbsp;</span>';
    const st = useStrain && strain[i] ? strain[i] : '';
    return '<span class="poem-line' + (st ? ' has-strain' : '') + '">' + esc(ln) +
      (st ? '<span class="strain">' + esc(st) + '</span>' : '') + '</span>';
  }).join('');

  const title = L(d.title || d.rhythmic || '(无题)');
  const crumb = [];
  if (d.collection) crumb.push('<a href="' + buildHash('/search', { dataset: d.dataset }) + '">' + esc(L(d.collection)) + '</a>');
  if (d.book) crumb.push('<a href="#/book/' + d.book.id + '">' + esc(L(d.book.title)) + '</a>');
  if (d.volume) crumb.push(esc(L(d.volume)));
  if (d.section) crumb.push(esc(L(d.section)));
  if (d.chapter) crumb.push(esc(L(d.chapter)));

  const metaPills = [];
  if (d.dynasty) metaPills.push('<span class="pill">' + esc(L(d.dynasty)) + '</span>');
  if (d.collection) metaPills.push('<span class="pill">' + esc(L(d.collection)) + '</span>');
  metaPills.push('<span class="pill">' + fmtExact(d.char_count) + ' 字 · ' + fmtExact(d.line_count) + ' 句</span>');
  (d.tags || []).forEach(t => metaPills.push('<a class="pill tags" href="' + buildHash('/search', { tag: t }) + '">' + esc(L(t)) + '</a>'));

  const ai = d.author_info;
  const authorBlock = ai ? (
    '<div class="panel">' +
    '<h2>作者 <small><a href="' + buildHash('/author/' + encodeURIComponent(ai.name_s || d.author_s || d.author), {}) + '">查看 ' + esc(L(ai.name)) + ' 的全部 ' + fmtExact(ai.work_count) + ' 首作品 →</a></small></h2>' +
    '<p class="bio-text">' + esc(L(ai.bio) || '暂无小传。') + '</p>' +
    (ai.datasets && ai.datasets.length ? '<div class="detail-meta" style="justify-content:flex-start;margin-top:10px">' +
      ai.datasets.map(x => '<a class="pill" href="' + buildHash('/search', { q: ai.name_s || d.author_s || d.author, field: 'author', dataset: x.key }) + '">' + esc(x.name) + ' ' + fmtExact(x.count) + ' 首</a>').join('') + '</div>' : '') +
    '</div>'
  ) : '';

  const relList = (arr) => arr && arr.length ? '<div class="work-list">' + arr.map(w => workCard(w)).join('') + '</div>' : '';

  return '<div class="wrap">' +
    '<div class="crumb">' + crumb.join(' <i>/</i> ') + '</div>' +
    '<div class="panel poem-panel">' +
    '<span class="poem-seal" aria-hidden="true">詩</span>' +
    '<div class="detail-head">' +
    '<h1>' + esc(title) + (d.title && d.rhythmic ? '<span class="rhy">' + esc(L(d.rhythmic)) + '</span>' : '') + '</h1>' +
    '<div class="byline">' + (d.author ? (d.author_s ? '<a href="' + buildHash('/author/' + encodeURIComponent(d.author_s), {}) + '">' + esc(L(d.author)) + '</a>' : esc(L(d.author))) : '佚名') + (d.dynasty ? ' · ' + esc(L(d.dynasty)) : '') + '</div>' +
    '</div>' +
    '<div class="poem-body"><span class="poem-lines">' + linesHtml + '</span></div>' +
    (d.notes ? '<div class="poem-note"><b>注释：</b><br>' + esc(L(d.notes)) + '</div>' : '') +
    (d.meta ? '<div class="poem-note muted small">' + esc(d.meta) + '</div>' : '') +
    '<div class="detail-meta">' + metaPills.join('') + '</div>' +
    ((d.prev || d.next) ? '<div class="nav-prev-next">' +
      (d.prev ? '<a href="#/work/' + d.prev.id + '">‹ 上一篇：' + esc(L(d.prev.title)) + '</a>' : '<span></span>') +
      (d.next ? '<a class="nxt" href="#/work/' + d.next.id + '">下一篇：' + esc(L(d.next.title)) + ' ›</a>' : '<span></span>') +
      '</div>' : '') +
    '</div>' +
    authorBlock +
    (d.same_author && d.same_author.length ? '<div class="panel"><h2>' + esc(L(d.author || '')) + ' 的其他作品 <small>按收录顺序</small></h2>' + relList(d.same_author) + '</div>' : '') +
    (d.same_rhythm && d.same_rhythm.length ? '<div class="panel"><h2>同词牌「' + esc(L(d.rhythmic)) + '」 <small>按收录顺序</small></h2>' + relList(d.same_rhythm) + '</div>' : '') +
    '</div>';
}

/* ---------------- 作者列表 ---------------- */
const AUTHOR_SORTS = [['work_count', '作品数'], ['chars', '总字数'], ['name', '姓名']];
async function viewAuthors(query) {
  const q = query.q || '';
  const sort = query.sort || 'work_count';
  const page = Math.max(1, parseInt(query.page || '1', 10) || 1);
  const size = 36;
  const res = await api('/api/authors', { q, sort, page, size });
  window.__authorState = { q, sort, page };
  const items = res.items || [];
  const cards = items.map(a => '<a class="author-card" href="' + buildHash('/author/' + encodeURIComponent(a.name_s || a.name), {}) + '">' +
    '<div><span class="an">' + esc(L(a.name)) + '</span><span class="ad">' + esc(L(a.dynasty || '')) + '</span></div>' +
    '<div class="astat">' + fmtExact(a.work_count) + ' 首' + (a.char_count ? ' · ' + fmt(a.char_count) + ' 字' : '') + '</div>' +
    (a.bio ? '<div class="abio">' + esc(L(a.bio)) + '</div>' : '') +
    '</a>').join('');
  return '<div class="wrap">' +
    '<div class="page-head"><h1>作者名录</h1><p class="page-sub">共 ' + fmtExact(res.total) + ' 位' + (q ? ' · 前缀「' + esc(q) + '」' : '') + ' · 按作品数量、字数或姓名浏览</p></div>' +
    '<div class="panel">' +
    '<div class="search-top" style="margin:0 0 14px">' +
    '<input id="a-q" type="search" value="' + esc(q) + '" placeholder="按姓名前缀搜索作者，如：李、苏、陶渊明" autocomplete="off">' +
    '<button class="btn" id="a-go" type="button">搜 索</button>' +
    '</div>' +
    '<div class="toolbar"><div class="sort-tabs" style="margin-left:0">' +
    AUTHOR_SORTS.map(([k, l]) => '<button type="button" class="' + (sort === k ? 'on' : '') + '" data-as="' + k + '">' + l + '</button>').join('') +
    '</div></div>' +
    '<div class="author-grid">' + (cards || '<p class="muted">没有找到作者</p>') + '</div>' +
    pagerHtml(res.page, res.size, res.total) +
    '</div></div>';
}
function afterAuthors(query) {
  const st = window.__authorState || {};
  const run = (patch) => {
    const n = Object.assign({}, st, patch);
    go('/authors', { q: n.q, sort: n.sort === 'work_count' ? '' : n.sort, page: n.page > 1 ? n.page : '' });
  };
  const inp = $('#a-q');
  const search = () => run({ q: inp.value.trim(), sort: st.sort, page: 1 });
  if (inp) inp.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); search(); } });
  if ($('#a-go')) $('#a-go').addEventListener('click', search);
  $$('[data-as]', app).forEach(b => b.addEventListener('click', () => run({ sort: b.dataset.as, page: 1 })));
  bindPager(app, p => run({ page: p }));
}

/* ---------------- 作者详情 ---------------- */
const AUTHOR_DETAIL_SORTS = [['id', '按收录顺序'], ['length', '按篇幅']];
async function viewAuthor(rawName, query) {
  const name = decodeURIComponent(rawName);
  const sort = query.sort || 'id';
  const page = Math.max(1, parseInt(query.page || '1', 10) || 1);
  const size = 20;
  const res = await api('/api/author', { name, sort, page, size });
  const a = res.author;
  const items = res.items || [];
  const dsPills = (a.datasets || []).map(d => '<span class="pill">' + esc(d.name) + ' ' + fmtExact(d.count) + ' 首</span>').join('');
  return '<div class="wrap">' +
    '<div class="crumb"><a href="#/authors">作者名录</a> <i>/</i> ' + esc(L(a.name)) + '</div>' +
    '<div class="panel">' +
    '<div class="author-head">' +
    '<div class="avat">' + esc(Array.from(L(a.name_s || a.name || '?')).slice(0, 1).join('')) + '</div>' +
    '<div style="flex:1;min-width:240px">' +
    '<h1>' + esc(L(a.name)) + ' <small>' + esc(L(a.dynasty || '')) + '</small></h1>' +
    '<div class="detail-meta" style="justify-content:flex-start">' +
    '<span class="pill">作品 ' + fmtExact(res.total) + ' 首</span>' + dsPills + '</div>' +
    '</div></div>' +
    (a.bio ? '<p class="bio-text" style="margin-top:14px">' + esc(L(a.bio)) + '</p>' : '<p class="muted small" style="margin-top:12px">暂无作者小传。</p>') +
    '</div>' +
    '<div class="panel">' +
    '<h2>作品列表 <small>' + (res.total ? '第 ' + res.page + ' 页' : '') + '</small></h2>' +
    '<div class="toolbar"><div class="sort-tabs" style="margin-left:0">' +
    AUTHOR_DETAIL_SORTS.map(([k, l]) => '<button type="button" class="' + (sort === k ? 'on' : '') + '" data-ads="' + k + '">' + l + '</button>').join('') +
    '</div><button type="button" class="btn ghost sm" data-jump-search="1" style="margin-left:10px">在检索中查看该作者</button></div>' +
    '<div class="work-list">' + (items.length ? items.map(w => workCard(w)).join('') : '<p class="muted">没有作品</p>') + '</div>' +
    pagerHtml(res.page, res.size, res.total) +
    '</div></div>';
}
function afterAuthor(rawName, query) {
  const name = decodeURIComponent(rawName);
  $$('[data-ads]', app).forEach(b => b.addEventListener('click', () => go('/author/' + encodeURIComponent(name), { sort: b.dataset.ads === 'id' ? '' : b.dataset.ads })));
  const js = $('[data-jump-search]', app);
  if (js) js.addEventListener('click', () => go('/search', { q: name, field: 'author' }));
  bindPager(app, p => go('/author/' + encodeURIComponent(name), { sort: query.sort || '', page: p > 1 ? p : '' }));
}

/* ---------------- 典籍 ---------------- */
async function viewBooks() {
  const res = await api('/api/books');
  const items = res.items || [];
  const cats = [];
  const byCat = {};
  items.forEach(b => {
    const c = b.category || '其他典籍';
    if (!byCat[c]) { byCat[c] = []; cats.push(c); }
    byCat[c].push(b);
  });
  const catHtml = cats.map(c => {
    const list = byCat[c].map(b => '<a class="book-card" href="#/book/' + b.id + '">' +
      '<div class="bt">' + esc(L(b.title_s || b.title)) + '</div>' +
      '<div class="ba">' + esc(L([b.author, b.dynasty].filter(Boolean).join(' · '))) + '</div>' +
      (b.abstract ? '<div class="babs">' + esc(L(b.abstract)) + '</div>' : '') +
      '<div class="bfoot"><span>' + fmtExact(b.work_count) + ' 篇</span><span>' + fmt(b.char_count) + ' 字</span>' + (b.intro_len ? '<span>含导读</span>' : '') + '</div>' +
      '</a>').join('');
    return '<div class="cat-title">' + esc(c) + ' <small>' + byCat[c].length + ' 部</small></div>' +
      '<div class="book-grid">' + list + '</div>';
  }).join('');
  return '<div class="wrap">' +
    '<div class="page-head"><h1>典籍文库</h1><p class="page-sub">收录 ' + items.length + ' 部总集、选集与蒙学读本 · 点击进入可查看章节分组与全部篇目</p></div>' +
    '<div class="panel">' + catHtml + '</div></div>';
}

async function viewBook(id) {
  const b = await api('/api/book/' + encodeURIComponent(id));
  const groups = b.groups || [];
  const gHtml = groups.map((g, i) => {
    const head = [g.volume, g.section].filter(Boolean).map(esc).join(' · ') || '正文';
    const works = (g.works || []).map(w => workCard(w, { hideCollection: true })).join('');
    return '<details class="group"' + (groups.length <= 4 || i < 2 ? ' open' : '') + '>' +
      '<summary class="group-head">' + head + ' <small>' + g.count + ' 篇</small></summary>' +
      '<div class="work-list" style="margin:8px 0 14px">' + works + '</div>' +
      '</details>';
  }).join('');
  return '<div class="wrap">' +
    '<div class="crumb"><a href="#/books">典籍文库</a> <i>/</i> ' + esc(L(b.title)) + '</div>' +
    '<div class="panel">' +
    '<h1 class="book-title">' + esc(L(b.title)) + '</h1>' +
    (b.author || b.category ? '<p class="muted small">' + esc(L([b.author, b.category].filter(Boolean).join(' · '))) + '</p>' : '') +
    (b.abstract ? '<p class="bio-text" style="margin-top:10px">' + esc(L(b.abstract)) + '</p>' : '') +
    '<div class="detail-meta" style="justify-content:flex-start">' +
    '<span class="pill">' + fmtExact(b.work_count) + ' 篇</span><span class="pill">' + fmt(b.char_count) + ' 字</span>' +
    '<span class="pill">' + groups.length + ' 个分组</span></div>' +
    (b.intro ? '<details style="margin-top:14px"><summary class="intro-toggle">展开导读</summary><div class="bio-text" style="margin-top:10px;white-space:pre-line">' + esc(L(b.intro)) + '</div></details>' : '') +
    '</div>' +
    '<div class="panel">' + (gHtml || '<p class="muted">暂无篇目</p>') + '</div>' +
    '</div>';
}

/* ---------------- 统计 ---------------- */
async function viewStats() {
  const [st, fc] = await Promise.all([getStats(), getFacets()]);
  const s = st.stats;
  const maxDs = Math.max(1, ...s.datasets.map(d => d.count));
  const maxCh = Math.max(1, ...s.datasets.map(d => d.chars || 0));
  const maxDy = Math.max(1, ...s.dynasties.map(d => d.count));
  const maxAu = Math.max(1, ...s.top_authors.map(a => a.work_count));
  const maxRh = Math.max(1, ...s.top_rhythmic.map(r => r.count));
  const maxTag = Math.max(1, ...(fc.tags || []).map(t => t.count));

  const dsTable = s.datasets.map(d =>
    '<tr><td>' + esc(d.name) + '</td><td class="mono" style="font-size:11.5px;color:var(--muted)">' + esc(d.key) + '</td><td class="num">' + fmtExact(d.count) + '</td><td class="num">' + fmtExact(d.chars || 0) + '</td>' +
    '<td class="num">' + (d.count ? Math.round((d.chars || 0) / d.count) : 0) + '</td></tr>').join('');

  return '<div class="wrap">' +
    '<div class="page-head"><h1>数据统计</h1><p class="page-sub">建库时间 ' + esc(s.built_at || '') + ' · 数据来源 ' + esc(s.source || 'chinese-poetry') + '</p></div>' +
    '<div class="panel">' +
    '<div class="stat-strip" style="margin-top:0;box-shadow:none">' +
    '<div class="stat"><b>' + fmtExact(s.total_works) + '</b><span>作品总数</span></div>' +
    '<div class="stat"><b>' + fmtExact(s.total_chars) + '</b><span>正文总字数</span></div>' +
    '<div class="stat"><b>' + fmtExact(s.total_authors) + '</b><span>有作品的作者</span></div>' +
    '<div class="stat"><b>' + fmtExact(st.book_count) + '</b><span>典籍数</span></div>' +
    '</div>' +
    '<p class="muted small" style="margin-top:12px">收录《唐诗三百首》' + fmtExact(s.stars.tang300) + ' 首、《宋词三百首》' + fmtExact(s.stars.song300) + ' 首，<a href="#/masterpiece">按原书顺序浏览 →</a></p></div>' +

    '<div class="cols-2">' +
    '<div class="panel"><h2>各数据集作品数</h2><div class="bar-chart">' +
    s.datasets.map(d => barRow(d.name, d.count, maxDs, '')).join('') + '</div></div>' +
    '<div class="panel"><h2>各数据集字数</h2><div class="bar-chart">' +
    s.datasets.map(d => barRow(d.name, d.chars || 0, maxCh, 'gold')).join('') + '</div></div>' +
    '</div>' +

    '<div class="cols-2">' +
    '<div class="panel"><h2>按朝代分布</h2><div class="bar-chart">' +
    s.dynasties.map(d => barRow(L(d.name), d.count, maxDy, 'alt')).join('') + '</div></div>' +
    '<div class="panel"><h2>词牌 / 诗体使用最多</h2><div class="bar-chart">' +
    s.top_rhythmic.map(r => barRow(L(r.name), r.count, maxRh, 'alt')).join('') + '</div></div>' +
    '</div>' +

    '<div class="cols-2">' +
    '<div class="panel"><h2>作品最多的作者 <small>前 20 位</small></h2><div class="bar-chart">' +
    s.top_authors.map(a => barRow(L(a.name), a.work_count, maxAu, '')).join('') + '</div></div>' +
    '<div class="panel"><h2>专题标签 <small>按收录数前 24 个</small></h2><div class="bar-chart">' +
    (fc.tags || []).slice(0, 24).map(t => barRow(L(t.name), t.count, maxTag, 'gold')).join('') + '</div></div>' +
    '</div>' +

    '<div class="panel"><h2>数据集明细</h2>' +
    '<div style="overflow:auto"><table class="tbl"><thead><tr><th>名称</th><th>标识</th><th class="num">作品数</th><th class="num">字数</th><th class="num">平均字数</th></tr></thead>' +
    '<tbody>' + dsTable + '</tbody></table></div></div>' +

    '<div class="panel"><h2>数据库表结构说明 <small>SQLite 性能设计要点</small></h2>' +
    '<table class="tbl"><thead><tr><th>表 / 索引</th><th>用途</th></tr></thead><tbody>' +
    '<tr><td><code>work</code></td><td>作品主表：繁简双语字段（title_s / content_s 供检索）、作者、朝代、字数、行数、标签等冗余列，列表展示无需回表聚合</td></tr>' +
    '<tr><td><code>work_meta</code></td><td>WITHOUT ROWID 窄表（编号、朝代、分集、是否完整、字数），浏览、筛选计数与排序只扫窄表；<code>ix_wm_*</code> 复合索引让排序免建临时表</td></tr>' +
    '<tr><td><code>work_fts</code></td><td>FTS5 外部内容表（contentless，content=\'\'）：诗题 / 作者 / 词牌 / 正文 / 分集 5 列，逐字切分后按 bm25 加权检索</td></tr>' +
    '<tr><td><code>work_tag_ord</code></td><td>名篇选集顺序表（标签、原书序号、作品编号），支撑《唐诗三百首》《宋词三百首》按原书次第浏览</td></tr>' +
    '<tr><td><code>work_tag</code> / <code>author</code> / <code>book</code></td><td>专题标签倒排、作者统计（前缀索引）、典籍目录</td></tr>' +
    '<tr><td><code>strain</code></td><td>平仄标注，按作品与正文行对齐</td></tr>' +
    '</tbody></table></div>' +
    '</div>';
}

/* ---------------- 启动 ---------------- */
function afterRender(path, query) {
  if (path === '/') {
    const inp = $('#home-q'), btn = $('#home-go');
    const submit = () => { const v = inp.value.trim(); if (v) go('/search', { q: v }); };
    if (inp) inp.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); submit(); } });
    if (btn) btn.addEventListener('click', submit);
  } else if (path === '/search') {
    afterSearch(query);
  } else if (path === '/masterpiece') {
    afterMasterpiece(query);
  } else if (path === '/authors') {
    afterAuthors(query);
  } else if (path.startsWith('/author/')) {
    afterAuthor(path.slice(8), query);
  }
}

(function init() {
  const saved = localStorage.getItem('poetry-theme');
  const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
  const theme = saved || (prefersDark ? 'dark' : 'light');
  document.documentElement.dataset.theme = theme;
  $('#theme-btn').addEventListener('click', () => {
    const cur = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
    document.documentElement.dataset.theme = cur;
    localStorage.setItem('poetry-theme', cur);
  });
  updateLangUI();
  const lb = $('#lang-btn');
  if (lb) lb.addEventListener('click', async () => {
    LANG = LANG === 's' ? 't' : 's';
    try { localStorage.setItem('poetry-lang', LANG); } catch (e) { /* 忽略 */ }
    updateLangUI();
    if (LANG === 's' && !DICT_READY) await loadDict();
    render();
  });
  const rb = $('#random-btn');
  if (rb) rb.addEventListener('click', async () => {
    try { const r = await api('/api/random'); go('/work/' + r.id); }
    catch (e) { toast('随机失败：' + (e.message || e)); }
  });
  window.addEventListener('hashchange', render);
  // 快捷键：/ 聚焦搜索框；Esc 取消聚焦
  document.addEventListener('keydown', e => {
    const tag = (e.target && e.target.tagName) || '';
    const inField = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || (e.target && e.target.isContentEditable);
    if (e.key === '/' && !inField && !e.ctrlKey && !e.metaKey && !e.altKey) {
      const box = document.getElementById('home-q') || document.getElementById('s-q') || document.getElementById('a-q');
      if (box) { e.preventDefault(); box.focus(); box.select(); }
    } else if (e.key === 'Escape' && inField) {
      e.target.blur();
    }
  });
  if (!location.hash) location.hash = '#/';
  render();
})();
