// Entry point: routing (#/ for the list, #/<slug>/<view> for a flow), the
// toolbar, replay and keyboard shortcuts. Each change re-renders the canvas
// and the panel from state; graphs are small, so this stays simple.

import { html, zoomable, fit, centre } from './dom.js';
import { LAYERS, PATH_LABEL, STATUS_LABEL, getJSON, loadSettings, saveSettings, prepare, stepOrder, layerOf, matches } from './data.js';
import { renderPanel } from './panel.js';
import { renderFlow } from './views/flow.js';
import { renderSequence } from './views/sequence.js';
import { renderEntities } from './views/entity.js';
import { renderStates } from './views/state.js';

const VIEWS = [
  { key: 'flow', label: 'Luồng', render: renderFlow },
  { key: 'sequence', label: 'Tuần tự', render: renderSequence },
  { key: 'entities', label: 'Entity', render: renderEntities },
  { key: 'states', label: 'Trạng thái', render: renderStates },
];

const app = document.getElementById('app');
let settings;
let model = null;
let ui = null;
const state = {
  slug: null, view: 'flow', selected: null, step: -1, search: '', zoom: {}, timer: null,
  layers: new Set(LAYERS.map((l) => l.key)),
  paths: { alt: true, error: false },
};

// --- Routing ----------------------------------------------------------------

async function route() {
  const [, slug, view] = location.hash.replace(/^#\/?/, '#/').split('/');
  try {
    if (!slug) return await showIndex();
    if (slug !== state.slug) await openFlow(slug);
    state.view = VIEWS.some((v) => v.key === view) ? view : 'flow';
    update();
  } catch (err) {
    app.replaceChildren(html('div', { class: 'fatal' }, html('h2', { text: 'Không mở được' }), html('p', { text: err.message }),
      html('a', { href: '#/', text: '← Danh sách luồng' })));
  }
}

async function showIndex() {
  state.slug = null;
  stopPlay();
  const index = await getJSON('../index.json');
  const filter = html('input', { type: 'search', placeholder: 'Lọc theo tên, UC, đường dẫn…', class: 'search' });
  const tbody = html('tbody');
  const fill = () => {
    tbody.replaceChildren(...index.flows
      .filter((f) => matches(filter.value, f.name, f.summary, f.entrypoint.path, f.useCases.join(' '), f.slug))
      .map((f) => html('tr', { onclick: () => { location.hash = `#/${f.slug}/flow`; } },
        html('td', {}, html('a', { href: `#/${f.slug}/flow`, text: f.name }), html('div', { class: 'muted', text: f.summary })),
        html('td', {}, html('code', { text: `${f.entrypoint.method} ${f.entrypoint.path}` })),
        html('td', { text: f.useCases.join(', ') }),
        html('td', {}, html('span', { class: `chip ${f.status}`, text: STATUS_LABEL[f.status] })),
        html('td', { class: 'muted', text: `${f.implemented} có code · ${f.planned} dự kiến` }),
        html('td', { class: 'muted', text: f.updatedAt }))));
  };
  filter.addEventListener('input', fill);
  fill();
  app.replaceChildren(
    html('header', { class: 'top' }, html('h1', { text: 'Luồng nghiệp vụ FamilyShop Hub' })),
    html('main', { class: 'index' },
      html('p', { class: 'muted', text: 'Mỗi luồng được trace từ code thật và kiểm tra bằng make flows-check.' }),
      filter,
      html('table', { class: 'flows' },
        html('thead', {}, html('tr', {}, ['Luồng', 'Điểm vào', 'UC', 'Trạng thái', 'Node', 'Cập nhật'].map((t) => html('th', { text: t })))),
        tbody)));
}

async function openFlow(slug) {
  stopPlay();
  model = prepare(await getJSON(`../${slug}.flow.json`));
  Object.assign(state, { slug, selected: null, step: -1, search: '', zoom: {} });
  document.title = `${model.flow.meta.name} · Luồng nghiệp vụ`;
  buildShell();
}

// --- Layout of a flow page ----------------------------------------------------

function buildShell() {
  const m = model.flow.meta;
  const search = html('input', { type: 'search', class: 'search', placeholder: 'Tìm hàm, entity…  (Enter để chọn)' });
  search.addEventListener('input', () => { state.search = search.value; update(); });
  search.addEventListener('keydown', (ev) => { if (ev.key === 'Enter') findFirst(); });
  const tabs = html('nav', { class: 'tabs' }, VIEWS.map((v) => html('a', { href: `#/${state.slug}/${v.key}`, 'data-view': v.key, text: v.label })));
  const layerChips = html('div', { class: 'filters', title: 'Lọc theo layer' }, LAYERS.map((l) =>
    html('button', { class: 'toggle', 'data-layer': l.key, style: `--c:${l.color}`, text: l.label, onclick: () => {
      state.layers.has(l.key) ? state.layers.delete(l.key) : state.layers.add(l.key);
      resetStep();
      update();
    } })));
  const pathChips = html('div', { class: 'filters' }, ['alt', 'error'].map((p) =>
    html('button', { class: `toggle path-${p}`, 'data-path': p, text: PATH_LABEL[p], onclick: () => {
      state.paths[p] = !state.paths[p];
      resetStep();
      update();
    } })));
  const replay = html('div', { class: 'replay' },
    html('button', { title: 'Về đầu (Home)', text: '⏮', onclick: () => goStep(0) }),
    html('button', { title: 'Bước trước (←)', text: '◀', onclick: () => goStep(state.step - 1) }),
    html('button', { class: 'play', title: 'Phát / dừng (Space)', text: '▶', onclick: togglePlay }),
    html('button', { title: 'Bước sau (→)', text: '▶|', onclick: () => goStep(state.step + 1) }),
    html('input', { type: 'range', min: 0, value: 0, class: 'scrub', oninput: (ev) => goStep(Number(ev.target.value)) }),
    html('button', { title: 'Thoát phát lại (Esc)', text: '✕', onclick: () => { stopPlay(); state.step = -1; update(); } }));
  const caption = html('div', { class: 'caption' });
  const canvas = html('div', { class: 'canvas-wrap' });
  const panel = html('aside', { class: 'panel' });
  app.replaceChildren(
    html('header', { class: 'top' },
      html('a', { href: '#/', class: 'home', text: '← Luồng' }),
      html('h1', { text: m.name }),
      html('code', { class: 'entry', text: `${m.entrypoint.method} ${m.entrypoint.path}` }),
      html('span', { class: 'spacer' }),
      html('button', { class: 'link', text: '⚙ Link VS Code', onclick: openSettings })),
    html('div', { class: 'toolbar' }, tabs, search, layerChips, pathChips, replay,
      html('button', { title: 'Vừa màn hình', text: '⤢ Vừa màn hình', onclick: () => { delete state.zoom[state.view]; update(); } })),
    caption,
    html('div', { class: 'body' }, canvas, panel));
  ui = { tabs, layerChips, pathChips, replay, caption, canvas, panel, search };
}

// --- State changes ------------------------------------------------------------

function visible() {
  const nodes = model.flow.nodes.filter((n) => state.layers.has(layerOf(n)));
  const ids = new Set(nodes.map((n) => n.id));
  const edges = model.edges.filter((e) => (e.path === 'happy' || state.paths[e.path]) && ids.has(e.from) && ids.has(e.to));
  return { nodes, edges, steps: [...edges].sort(stepOrder) };
}

function context(v) {
  return {
    model, state, settings, ...v,
    select, openSettings,
    goToEdge: (e) => {
      const i = v.steps.findIndex((s) => s.index === e.index);
      if (i >= 0) goStep(i); else select({ type: 'edge', id: e.index });
    },
    matchesNode: (n) => matches(state.search, n.label, n.symbol, n.id, n.description),
    matchesEntity: (e) => matches(state.search, e.name, e.symbol, ...(e.fields || []).map((f) => f.name)),
  };
}

function select(sel, view) {
  state.selected = sel;
  if (sel?.type !== 'edge') state.step = state.timer ? state.step : -1;
  if (view && view !== state.view) location.hash = `#/${state.slug}/${view}`;
  else update();
}

function resetStep() {
  stopPlay();
  state.step = -1;
}

function goStep(i) {
  const { steps } = visible();
  if (!steps.length) return;
  state.step = Math.max(0, Math.min(steps.length - 1, i));
  state.selected = null;
  if (state.timer && state.step === steps.length - 1) stopPlay();
  update();
}

function togglePlay() {
  if (state.timer) return stopPlay(), update();
  const { steps } = visible();
  if (state.step >= steps.length - 1) state.step = -1;
  state.timer = setInterval(() => goStep(state.step + 1), 1300);
  goStep(state.step + 1);
}

function stopPlay() {
  clearInterval(state.timer);
  state.timer = null;
}

function findFirst() {
  const v = visible();
  const ctx = context(v);
  const node = v.nodes.find(ctx.matchesNode);
  if (node && state.view !== 'entities') {
    select({ type: 'node', id: node.id });
    focusOn(node.id);
    return;
  }
  const entity = model.entities.find(ctx.matchesEntity);
  if (entity) select({ type: 'entity', id: entity.name }, 'entities');
}

let lastView = null;
function focusOn(id) {
  const p = lastView?.locate(id);
  if (!p) return;
  centre(lastView.root, state.zoom[state.view], p[0], p[1]);
  update();
}

// --- Rendering ----------------------------------------------------------------

function update() {
  if (!model || !ui) return;
  const v = visible();
  const ctx = context(v);
  for (const a of ui.tabs.children) a.classList.toggle('active', a.dataset.view === state.view);
  for (const b of ui.layerChips.children) b.classList.toggle('off', !state.layers.has(b.dataset.layer));
  for (const b of ui.pathChips.children) b.classList.toggle('off', !state.paths[b.dataset.path]);
  const graph = state.view === 'flow' || state.view === 'sequence';
  ui.replay.classList.toggle('hidden', !graph);
  ui.layerChips.classList.toggle('hidden', !graph);
  ui.pathChips.classList.toggle('hidden', !graph);
  const scrub = ui.replay.querySelector('.scrub');
  scrub.max = Math.max(0, v.steps.length - 1);
  scrub.value = Math.max(0, state.step);
  ui.replay.querySelector('.play').textContent = state.timer ? '⏸' : '▶';

  ui.caption.replaceChildren(...captionFor(v));

  const view = VIEWS.find((x) => x.key === state.view).render(ctx);
  ui.canvas.replaceChildren(view.root);
  let zoom = state.zoom[state.view];
  if (!zoom) {
    zoom = state.zoom[state.view] = { x: 20, y: 10, k: 1 };
    if (view.fit === 'fit') fit(view.root, view.viewport, zoom);
    else zoom.k = view.fit.k;
  }
  zoomable(view.root, view.viewport, zoom);
  lastView = view;

  const scroll = ui.panel.scrollTop;
  ui.panel.replaceChildren(renderPanel(ctx));
  if (!state.selected) ui.panel.scrollTop = scroll;
}

function captionFor(v) {
  if (state.step >= 0 && v.steps[state.step]) {
    const e = v.steps[state.step];
    const from = model.nodes.get(e.from).label, to = model.nodes.get(e.to).label;
    const group = e.group && model.groups.get(e.group);
    return [
      html('b', { text: `Bước ${state.step + 1}/${v.steps.length}` }), ' · ',
      html('span', { class: `chip ${e.path}`, text: PATH_LABEL[e.path] }), ' ',
      html('b', { text: `${e.order}. ${e.label}` }), ` — ${from} → ${to}`,
      e.condition ? html('span', { class: 'muted', text: ` · khi ${e.condition}` }) : null,
      group ? html('span', { class: 'muted', text: ` · ${group.label}` }) : null,
    ].filter(Boolean);
  }
  if (state.view === 'flow' || state.view === 'sequence') {
    return [html('span', { class: 'muted', text: `${v.steps.length} bước. Bấm ▶ để phát lại từng bước (← → Space), bấm một node hoặc số bước để xem chi tiết. Cuộn để zoom, kéo nền để di chuyển.` })];
  }
  return [html('span', { class: 'muted', text: 'Bấm một thẻ để xem chi tiết. Cuộn để zoom, kéo nền để di chuyển.' })];
}

// --- Settings -------------------------------------------------------------------

function openSettings() {
  const root = html('input', { value: settings.repoRoot || '', placeholder: '/home/ten/projects/familyshop-hub' });
  const distro = html('input', { value: settings.wslDistro || '', placeholder: 'Ubuntu-22.04 (để trống nếu không dùng WSL)' });
  const dialog = html('dialog', { class: 'settings' },
    html('h3', { text: 'Link mở code trong VS Code' }),
    html('p', { class: 'muted', text: 'make flows tự điền hai giá trị này. Giá trị lưu ở đây (trình duyệt này) sẽ được ưu tiên.' }),
    html('label', {}, 'Thư mục repo', root),
    html('label', {}, 'Tên distro WSL', distro),
    html('div', { class: 'actions' },
      html('button', { text: 'Hủy', onclick: () => dialog.close() }),
      html('button', { class: 'primary', text: 'Lưu', onclick: () => {
        settings = { repoRoot: root.value.trim(), wslDistro: distro.value.trim() };
        saveSettings(settings);
        dialog.close();
        update();
      } })));
  dialog.addEventListener('close', () => dialog.remove());
  document.body.append(dialog);
  dialog.showModal();
}

// --- Keyboard -------------------------------------------------------------------

document.addEventListener('keydown', (ev) => {
  if (!model || !state.slug || ev.target.closest('input, dialog')) return;
  const keys = {
    ArrowRight: () => goStep(state.step + 1),
    ArrowLeft: () => goStep(state.step - 1),
    Home: () => goStep(0),
    ' ': togglePlay,
    Escape: () => { stopPlay(); state.step = -1; state.selected = null; update(); },
    '/': () => ui.search.focus(),
  };
  if (keys[ev.key]) { ev.preventDefault(); keys[ev.key](); }
});

settings = await loadSettings();
window.addEventListener('hashchange', route);
route();
