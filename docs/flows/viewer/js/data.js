// Loading flows and what every view needs to know about them.

export const LAYERS = [
  { key: 'outside', label: 'Ngoài hệ thống', color: '#64748b' },
  { key: 'adapter-in', label: 'Adapter vào', color: '#2563eb' },
  { key: 'application', label: 'Ứng dụng', color: '#059669' },
  { key: 'domain', label: 'Domain', color: '#7c3aed' },
  { key: 'adapter-out', label: 'Adapter ra', color: '#d97706' },
];
export const layerOf = (n) => n.layer || 'outside';
export const layerColor = (n) => LAYERS.find((l) => l.key === layerOf(n)).color;

export const KIND_LABEL = {
  actor: 'Tác nhân', handler: 'Handler', usecase: 'Use case', port: 'Port', adapter: 'Adapter',
  'domain-service': 'Domain service', entity: 'Entity', repository: 'Repository', 'db-table': 'Bảng DB', external: 'Hệ thống ngoài',
};
export const PATH_LABEL = { happy: 'Luồng chính', alt: 'Nhánh khác', error: 'Lỗi' };
export const STATUS_LABEL = { planned: 'Dự kiến', partial: 'Đang làm', implemented: 'Đã có code' };

export async function getJSON(url) {
  const res = await fetch(url, { cache: 'no-store' });
  if (!res.ok) throw new Error(`Không tải được ${url} (${res.status})`);
  return res.json();
}

/**
 * Where the repository is, for links that open VS Code in WSL. make flows
 * writes ../local.json; a value saved in the settings dialog wins.
 */
export async function loadSettings() {
  const saved = JSON.parse(localStorage.getItem('flowviz.settings') || 'null');
  if (saved) return saved;
  try {
    return await getJSON('../local.json');
  } catch {
    return { repoRoot: '', wslDistro: '' };
  }
}

export function saveSettings(s) {
  localStorage.setItem('flowviz.settings', JSON.stringify(s));
}

export function vscodeLink(settings, file, line) {
  if (!settings.repoRoot || !file) return null;
  const path = `${settings.repoRoot.replace(/\/$/, '')}/${file}${line ? ':' + line : ''}`;
  return settings.wslDistro ? `vscode://vscode-remote/wsl+${settings.wslDistro}${path}` : `vscode://file${path}`;
}

/** Indexes a flow for quick lookups; edges get their array index. */
export function prepare(flow) {
  const nodes = new Map(flow.nodes.map((n) => [n.id, n]));
  const edges = flow.edges.map((e, index) => ({ ...e, index }));
  const groups = new Map((flow.groups || []).map((g) => [g.id, g]));
  const entities = flow.entities || [];
  const errors = flow.errors || [];
  const rules = new Map((flow.rules || []).map((r) => [r.id, r]));
  return { flow, nodes, edges, groups, entities, errors, rules, states: flow.states || [] };
}

/** The order in which steps are replayed: by order, then as written. */
export function stepOrder(a, b) {
  return a.order - b.order || a.index - b.index;
}

/** Entities a node works with: named in its label or signature. */
export function entitiesOf(model, node) {
  const text = `${node.label} ${node.signature || ''}`;
  return model.entities.filter((e) => {
    const type = (e.symbol || '').split('.').pop();
    return [e.name, type].some((w) => w && new RegExp(`\\b${w}\\b`).test(text));
  });
}

export function matches(query, ...fields) {
  const q = query.trim().toLowerCase();
  return !q || fields.some((f) => f && f.toLowerCase().includes(q));
}
