const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const restaurants = require('./restaurants.js');
const { applyFilter, applySearch, fetchData, renderList } = restaurants;
const { loadReviews, setFormScore, submitComment } = require('./reviews.js');
const { initTheme, initSettings } = require('./settings.js');
const { initMap, goRoute } = require('./map.js');
const { runRouletteAnimation } = require('./roulette.js');

test('catalog uses all 12 filters and distinct menu or category tags', () => {
    const catalog = require('../restaurants.json');
    const html = fs.readFileSync(path.join(__dirname, '../index.html'), 'utf8');
    const filters = [...html.matchAll(/data-category="([^"]+)"/g)].map(m => m[1]).filter(c => c !== 'all');
    assert.equal(filters.length, 12);
    assert.deepEqual(new Set(catalog.map(r => r.food)), new Set(filters));
    assert.equal(new Set(catalog.map(r => new URL(r.url).pathname)).size, catalog.length);
    for (const { title, food, tags } of catalog) {
        assert.ok(tags.length >= 1 && tags.length <= 3, title);
        assert.ok(tags.every(t => t && t.trim() === t), title);
        assert.equal(new Set([food, ...tags]).size, 1 + tags.length, title);
    }
});

const originals = new Map();
function browser(overrides = {}) {
    const defaults = {
        document: {
            body: { dataset: { reviewLimit: '300' } },
            getElementById: () => ({ appendChild() {} }),
            createElement: () => ({ dataset: {}, addEventListener() {}, querySelector() {} }),
        },
        window: {},
        alert() {},
        fetch: async () => Response.json([]),
    };
    for (const [key, value] of Object.entries({ ...defaults, ...overrides })) {
        originals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
        Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
    }
}

test.afterEach(() => {
    for (const [key, descriptor] of originals) {
        if (descriptor) Object.defineProperty(globalThis, key, descriptor);
        else delete globalThis[key];
    }
    originals.clear();
});

test('review HTML escapes names and comments before inserting them', async () => {
    const inserted = [];
    const container = { replaceChildren() { inserted.length = 0; }, appendChild(element) { inserted.push(element); } };
    browser({
        document: {
            addEventListener() {},
            getElementById() { return {}; },
            createElement() { return { innerHTML: '', className: '' }; },
        },
        fetch: async () => ({ ok: true, json: async () => [{
            score: 5,
            author_name: '<img src=x onerror=alert(1)>',
            comment: '<script>alert(1)</script>',
        }] }),
    });
    await loadReviews(1, container);
    assert.equal(inserted.length, 1);
    assert.match(inserted[0].innerHTML, /&lt;img src=x onerror=alert\(1\)&gt;/);
    assert.match(inserted[0].innerHTML, /&lt;script&gt;alert\(1\)&lt;\/script&gt;/);
    assert.doesNotMatch(inserted[0].innerHTML, /<img|<script>/);
});

test('map initialization tolerates a missing Kakao SDK', () => {
    const warnings = [];
    browser({ console: { warn: message => warnings.push(message) } });
    assert.doesNotThrow(initMap);
    assert.equal(warnings.length, 1);
});

test('settings and directions still work with blocked storage or a corrupt preference', () => {
    let opened, message;
    const clicks = {};
    const radios = [{ value: 'kakaomap', checked: true }, { value: 'navermap', checked: false }];
    browser({
        localStorage: {
            getItem(key) {
                if (key === 'navi-pref') return '"]';
                throw new Error('blocked');
            },
            setItem() { throw new Error('blocked'); },
        },
        document: {
            body: { classList: { toggle() {}, contains() { return false; } } },
            getElementById: id => ({
                addEventListener(event, fn) { clicks[id] = fn; },
                classList: { remove() {} },
            }),
            querySelectorAll: () => radios,
        },
        window: {
            matchMedia: () => ({ matches: false }),
            open(url, target, features) { opened = { url, features }; },
        },
        navigator: { userAgent: 'desktop' },
        alert(value) { message = value; },
    });
    const restaurant = { title: 'A', x: 127, y: 37 };
    initTheme();
    clicks['btn-theme']();
    initSettings();
    goRoute(restaurant);
    assert.equal(new URL(opened.url).host, 'map.kakao.com');
    assert.match(opened.features, /noopener/);
    radios[0].checked = false;
    radios[1].checked = true;
    clicks['btn-save-settings']();
    assert.match(message, /현재 페이지/);
    goRoute(restaurant);
    assert.equal(new URL(opened.url).host, 'map.naver.com');
    radios[0].checked = true;
    radios[1].checked = false;
    clicks['btn-save-settings']();
});

test('concurrent review submits send one request and restore the button', async () => {
    let resolveRequest;
    let requestCount = 0;
    const button = { disabled: false };
    const form = {
        querySelector(selector) {
            if (selector === '.star-picker') return { dataset: { score: 5 } };
            if (selector === '.review-comment-input') return { value: 'hello' };
            if (selector === '.author-chip.active') return { dataset: { type: 'anon' } };
            if (selector === 'button[type="submit"]') return button;
            return null;
        },
    };
    browser({
        fetch() {
            requestCount++;
            return new Promise(resolve => { resolveRequest = resolve; });
        },
    });
    const first = submitComment(1, form, [], {});
    const second = submitComment(1, form, [], {});
    assert.equal(requestCount, 1);
    assert.equal(button.disabled, true);
    resolveRequest({ ok: false, json: async () => ({ error: 'test rejection' }) });
    await Promise.all([first, second]);
    assert.equal(button.disabled, false);
});

test('restaurant card escapes data and rejects executable links', () => {
    let card;
    const container = { innerHTML: '', appendChild(element) { card = element; } };
    browser({
        document: {
            addEventListener() {},
            getElementById(id) {
                if (id === 'res-list') return container;
                if (id === 'list-count') return { textContent: '' };
                return {};
            },
            createElement() {
                return { innerHTML: '', dataset: {}, addEventListener() {}, querySelector() { return null; } };
            },
        },
        kakao: { maps: {
            LatLng: class {},
            CustomOverlay: class { setMap() {} },
        } },
    });
    const restaurant = {
        ID: 1, title: '<img src=x onerror=alert(1)>',
        addr: '<script>alert(1)</script>', food: '<b>양식</b>',
        tags: ['면요리', '<img onerror=alert(1)>'],
        url: 'javascript:alert(1)', x: 126.93, y: 37.38,
    };
    renderList([restaurant]);
    assert.ok(card);
    assert.match(card.innerHTML, /&lt;img src=x onerror=alert\(1\)&gt;/);
    assert.match(card.innerHTML, /&lt;script&gt;alert\(1\)&lt;\/script&gt;/);
    assert.match(card.innerHTML, /&lt;b&gt;양식&lt;\/b&gt;/);
    assert.match(card.innerHTML, /#면요리/);
    assert.match(card.innerHTML, /#&lt;img onerror=alert\(1\)&gt;/);
    assert.doesNotMatch(card.innerHTML, /<img|<script|<b>|javascript:/i);
});

test('roulette escapes restaurant titles in animation and result', () => {
    const inner = { innerHTML: '', style: {}, offsetHeight: 0 };
    const result = { innerHTML: '', classList: { add() {}, remove() {} } };
    const start = { disabled: false };
    const elements = {
        'chk-roulette-exclude-pub': { checked: true },
        'chk-roulette-exclude-cafe': { checked: true },
        'roulette-inner': inner,
        'roulette-result': result,
        'btn-start-roulette': start,
        'btn-go-winner': { addEventListener() {} },
    };
    browser({
        document: {
            addEventListener() {},
            getElementById(id) { return elements[id] || null; },
        },
        setTimeout(callback) { callback(); },
    });
    runRouletteAnimation([
        { ID: 1, title: "<img src=x onerror=alert(1)>", food: "한식" },
        { ID: 2, title: "제외할 주점", food: "일식", tags: ["술집"] },
        { ID: 3, title: "제외할 카페", food: "카페·디저트", tags: ["커피"] },
    ]);
    assert.doesNotMatch(inner.innerHTML + result.innerHTML, /제외할/);
    assert.match(inner.innerHTML, /&lt;img src=x onerror=alert\(1\)&gt;/);
    assert.match(result.innerHTML, /&lt;img src=x onerror=alert\(1\)&gt;/);
    assert.doesNotMatch(inner.innerHTML + result.innerHTML, /<img/i);
});

test('list remains available when Kakao Maps SDK fails to load', async () => {
    const inserted = [];
    const list = { innerHTML: '', appendChild(card) { inserted.push(card); } };
    browser({
        console: { warn() {}, error() {} },
        document: {
            addEventListener() {},
            getElementById(id) { return id === 'res-list' ? list : { textContent: '' }; },
            createElement() { return { dataset: {}, innerHTML: '', querySelector() { return null; }, addEventListener() {} }; },
        },
        fetch: async () => ({ ok: true, json: async () => [
            { ID: 1, title: '첫째', food: '한식', addr: 'A', url: 'https://example.test/1', x: 126.93, y: 37.38 },
            { ID: 2, title: '둘째', food: '한식', addr: 'B', url: 'https://example.test/2', x: 126.94, y: 37.39 },
        ] }),
    });
    await fetchData();
    assert.equal(inserted.length, 2);
});

test('category changes expand only collapsed mobile lists, searches always expand them', async () => {
    let height = 400;
    const sheet = { style: {}, scrollTop: 12, getBoundingClientRect: () => ({ height }) };
    const main = { getBoundingClientRect: () => ({ height: 1000 }) };
    const button = { classList: { add() {} }, scrollIntoView() {} };
    browser({
        document: {
            addEventListener() {},
            getElementById: id => id === 'bottom-sheet' ? sheet : id === 'search-input' ? null : {},
            querySelector: selector => selector === '.main-content' ? main : null,
            querySelectorAll: () => [],
        },
        window: {
            innerWidth: 375,
            matchMedia: () => ({ matches: false }),
            getComputedStyle: () => ({ position: 'relative' }),
        },
    });
    await applyFilter('all', button);
    assert.equal(sheet.style.height, undefined);
    assert.equal(sheet.scrollTop, 12);
    height = 399;
    await applyFilter('all', button);
    assert.equal(sheet.style.height, '550px');
    assert.equal(sheet.scrollTop, 0);
    height = 550;
    await applySearch();
    assert.equal(sheet.style.height, '700px');
    window.innerWidth = 1200;
    sheet.style.height = '';
    await applySearch();
    assert.equal(sheet.style.height, '');
});

test('search query preserves special characters', async () => {
    let requested;
    browser({
        document: { addEventListener() {}, getElementById() { return { innerHTML: '', textContent: '' }; } },
        fetch: async url => { requested = url; return { ok: true, json: async () => [] }; },
    });
    await fetchData('all', 'A&B');
    assert.equal(new URL(requested, 'https://example.test').searchParams.get('search'), 'A&B');
});

test('older search response cannot replace the latest result', async () => {
    const pending = [];
    browser({
        fetch: () => new Promise(resolve => pending.push(resolve)),
    });
    const first = fetchData('all', 'A');
    const second = fetchData('all', 'B');
    pending[1]({ ok: true, json: async () => [{ title: 'B' }] });
    await second;
    pending[0]({ ok: true, json: async () => [{ title: 'A' }] });
    await first;
    assert.equal(restaurants.currentRestaurants[0].title, 'B');
});

test('failed or malformed searches keep the last usable list and roulette candidates', async () => {
    const count = {};
    browser({
        console: { warn() {} },
        document: {
            getElementById: () => count,
            createElement: () => ({ dataset: {}, addEventListener() {}, querySelector() {} }),
        },
        fetch: async () => Response.json([{ title: '기존 식당' }]),
    });
    count.appendChild = () => {};
    await fetchData();
    const rendered = restaurants.currentRestaurants;
    for (const response of [Response.json([], { status: 500 }), Response.json({ error: 'invalid' })]) {
        globalThis.fetch = async () => response;
        await fetchData();
        assert.match(count.textContent, /이전 목록/);
        assert.equal(rendered[0].title, '기존 식당');
        assert.equal(restaurants.currentRestaurants, rendered);
    }
});

test('rating control highlights the range but only announces the selected score', () => {
    browser();
    const stars = [1, 2, 3, 4, 5].map(score => ({
        dataset: { score: String(score) },
        classList: { toggle(name, enabled) { this[name] = enabled; } },
        setAttribute(name, value) { this[name] = value; },
    }));
    const picker = { dataset: {}, querySelectorAll: () => stars };
    setFormScore(picker, 3);
    assert.equal(picker.dataset.score, 3);
    assert.deepEqual(stars.map(s => s.classList.active), [true, true, true, false, false]);
    assert.deepEqual(stars.filter(s => s['aria-pressed'] === 'true'), [stars[2]]);
});

for (const withMap of [false, true]) {
    test(`GPS refresh does not count as a new search (map=${withMap})`, async () => {
        const { initMap, requestUserLocation } = await import(`./map.js?gps=${withMap}`);
        let refresh;
        const onLocated = () => { refresh = applySearch(false); };
        const events = [], requests = [];
        const input = { value: '후로', blur() {} };
        const gps = { classList: { add() {} }, innerHTML: '' };
        const maps = {
            Map: class { setMinLevel() {} setMaxLevel() {} panTo() {} },
            event: { addListener() {} }, LatLng: class {}, CustomOverlay: class { setMap() {} }, Circle: class { setMap() {} } };
        browser({
            document: {
                addEventListener() {},
                getElementById(id) { return id === 'search-input' ? input : id === 'bottom-sheet' ? null : gps; },
                querySelector() { return { dataset: { category: 'all' } }; },
                createElement() { return { style: {} }; },
            },
            window: { skueatTrack(type, fields) { events.push({ type, ...fields }); }, ...(withMap ? { kakao: { maps } } : {}) },
            kakao: { maps },
            navigator: { geolocation: { getCurrentPosition(success) { success({ coords: { latitude: 37.38, longitude: 126.93 } }); } } },
            fetch: async url => {
                requests.push(new URL(url, 'https://example.test').searchParams.get('search'));
                return Response.json([]);
            },
        });
        if (withMap) initMap();
        await applySearch();
        requestUserLocation(onLocated);
        await refresh;
        assert.equal(requests.length, 2, 'GPS must still refresh the list');
        assert.equal(requests[1], '후로');
        assert.equal(events.filter(e => e.type === 'search').length, 1, 'GPS must not count as another search');
        requestUserLocation(onLocated);
        await refresh;
        assert.equal(requests.length, withMap ? 2 : 3);
        await applySearch();
        assert.equal(events.filter(e => e.type === 'search').length, 2, 'explicit repeated searches still count');
    });
}

test('more reviews retries the same cursor without losing earlier reviews', async () => {
    const items = [], queries = [];
    const list = {
        appendChild(item) { items.push(item); },
        replaceChildren() { items.length = 0; },
    };
    browser({
        document: {
            createElement: () => ({
                addEventListener(name, fn) { this[name] = fn; },
                remove() { items.splice(items.indexOf(this), 1); },
            }),
        },
        fetch: async url => {
            queries.push(url);
            if (queries.length === 1) return Response.json([{ comment: 'first' }], { headers: { 'X-Next-Cursor': '9' } });
            if (queries.length === 2) return new Response(null, { status: 500 });
            return Response.json([{ comment: 'second' }]);
        },
    });
    await loadReviews(1, list);
    const more = items[1];
    await more.click();
    assert.equal(more.disabled, false);
    assert.equal(items.length, 2);
    await more.click();
    assert.equal(queries[1], '/api/reviews?restaurant_id=1&before=9');
    assert.equal(queries[1], queries[2]);
    assert.equal(items.length, 2);
    assert.match(items[0].innerHTML, /first/);
    assert.match(items[1].innerHTML, /second/);
});
