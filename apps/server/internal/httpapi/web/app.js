const state = {
  token: localStorage.getItem('laPlumaToken') || '',
  tab: 'daily',
  operators: [],
  uiDoc: {},
  uiRevision: 0,
  profiles: [],
  plans: [],
  taskTypes: [],
  activeProfileId: null,
  currentTaskFlow: [],
  selectedRunId: null,
  selectedRun: null,
  selectedEvents: [],
  selectedRunLogs: [],
  logItems: [],
  logCursor: '',
  settingsOperatorId: 'char_002_amiya',
  settingsSignature: '',
  runPollTimer: null,
  toastTimer: null,
  screenshotUrl: null,
  copilotResults: [],
  copilotQueue: [],
  copilotSet: null,
  copilotDetail: null,
  training: null,
  trainingOperators: [],
  trainingPlan: null,
  trainingApplyResult: null,
  data: {},
  infrastSchedules: [],
  infrastName: '',
  notificationsDoc: {},
  notificationsRevision: 0,
  maintenanceDoc: {},
  maintenanceRevision: 0,
  maintenanceDiagnostics: null,
  previewConfigDoc: {},
  previewConfigRevision: 0,
  previewState: null,
  previewTimer: null,
  previewSnapshotUrl: null,
};

const pseudoTaskOptions = [
  {
    type: 'UserDataUpdate',
    title: '数据更新',
    examples: [{ params: { updateOperBox: true, updateDepot: true, triggerInterval: 'everyTime' } }],
  },
  {
    type: 'DepotMaintain',
    title: '库存保持',
    examples: [{
      params: {
        updateDepot: true, skipDuringActivity: false, skipDuringResourceCollection: false,
        onlyFirstInsufficientPlan: false, sortByProgress: false, countDualChipAsChipPack: false,
        useAutoSeries: false, useMedicine: true, useStone: true, useExpiringMedicine: false,
        planList: [{ stage: '1-7', dropId: '30012', dropCount: 10, useMedicine: false, medicineCount: 0, useStone: false, stoneCount: 0 }],
      },
    }],
  },
];

const $ = (selector) => document.querySelector(selector);
const $$ = (selector) => Array.from(document.querySelectorAll(selector));

function esc(value) {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch]));
}

function showToast(message, isError = false) {
  const node = $('#toast');
  node.textContent = message;
  node.className = 'toast' + (isError ? ' error' : '');
  node.hidden = false;
  clearTimeout(state.toastTimer);
  state.toastTimer = setTimeout(() => { node.hidden = true; }, 3600);
}

async function api(path, options = {}) {
  const headers = Object.assign({}, options.headers || {});
  if (state.token) headers.Authorization = 'Bearer ' + state.token;
  let body = options.body;
  if (body !== undefined && body !== null && typeof body !== 'string' && !(body instanceof Blob)) {
    body = JSON.stringify(body);
    if (!headers['Content-Type']) headers['Content-Type'] = 'application/json';
  }
  const response = await fetch(path, { method: options.method || 'GET', headers, body });
  if (response.status === 204) return null;
  const text = await response.text();
  let payload = null;
  if (text) {
    try { payload = JSON.parse(text); } catch { payload = null; }
  }
  if (!response.ok) {
    const problem = payload || {};
    let message = problem.detail || problem.title || problem.message || ('HTTP ' + response.status);
    if (Array.isArray(problem.errors) && problem.errors.length) {
      message += '：' + problem.errors.map((item) => item.message || item.pointer).join('；');
    }
    if (problem.code) message = '[' + problem.code + '] ' + message;
    throw new Error(message);
  }
  return payload;
}

async function apiBlob(path) {
  const headers = {};
  if (state.token) headers.Authorization = 'Bearer ' + state.token;
  const response = await fetch(path, { headers });
  if (!response.ok) {
    let message = 'HTTP ' + response.status;
    try {
      const problem = await response.json();
      message = problem.detail || problem.title || message;
    } catch {}
    throw new Error(message);
  }
  return response.blob();
}

function findOperator(id) {
  return state.operators.find((item) => item.id === id)
    || state.operators.find((item) => item.id === 'char_002_amiya')
    || { id: 'char_002_amiya', name: '阿米娅', quote: '今天也请多指教', avatarUrl: '/game-assets/avatar/char_002_amiya.png' };
}

function effectiveQuote(operator, signature) {
  const value = String(signature || '').trim();
  return value || operator.quote || '今天也请多指教';
}

function setToken(value) {
  state.token = value || '';
  if (state.token) localStorage.setItem('laPlumaToken', state.token);
  else localStorage.removeItem('laPlumaToken');
  $('#token-input').value = state.token;
  updateTokenStatus();
}

function updateTokenStatus() {
  $('#token-status').textContent = state.token ? 'Bearer 已设置' : '本地模式 / 无 Token';
}

function updateHeaderIdentity() {
  const operator = findOperator(state.settingsOperatorId);
  const signature = state.settingsSignature;
  $('#identity-name').textContent = operator.name || operator.id;
  $('#identity-quote').textContent = effectiveQuote(operator, signature);
  const image = $('#identity-avatar');
  if (operator.avatarUrl) {
    image.src = operator.avatarUrl;
    image.hidden = false;
  } else {
    image.hidden = true;
  }
}

function renderSettingsOperators() {
  const search = ($('#operator-search')?.value || '').trim().toLowerCase();
  const seed = findOperator(state.settingsOperatorId);
  const options = state.operators.filter((operator) => !search
    || operator.name.toLowerCase().includes(search)
    || operator.id.toLowerCase().includes(search));
  if (!options.some((operator) => operator.id === state.settingsOperatorId)) {
    options.unshift(seed);
  }
  const select = $('#settings-operator');
  select.innerHTML = options.map((operator) => {
    const stars = operator.rarity ? ' ' + '★'.repeat(Math.min(operator.rarity, 6)) : '';
    return `<option value="${esc(operator.id)}">${esc(operator.name)}${stars} · ${esc(operator.id)}</option>`;
  }).join('');
  if (!options.some((operator) => operator.id === state.settingsOperatorId)) {
    select.value = options[0]?.id || state.settingsOperatorId;
  } else {
    select.value = state.settingsOperatorId;
  }
  renderSettingsPreview();
}

function renderSettingsPreview() {
  const operator = state.operators.find((item) => item.id === state.settingsOperatorId)
    || findOperator(state.settingsOperatorId);
  const signature = $('#settings-signature').value;
  const quote = effectiveQuote(operator, signature);
  const image = $('#settings-avatar');
  image.src = operator.avatarUrl || '/game-assets/avatar/char_002_amiya.png';
  $('#settings-operator-name').textContent = operator.name || operator.id;
  $('#settings-effective-quote').textContent = quote;
  $('#settings-quote-source').textContent = String(signature || '').trim() ? '个性签名' : '干员台词';
}

async function loadIdentity() {
  const [configResult, operatorResult] = await Promise.all([
    api('/api/config/ui').catch(() => null),
    api('/api/data/operators').catch(() => ({ items: [] })),
  ]);
  state.operators = operatorResult.items || [];
  if (configResult) {
    state.uiDoc = configResult.document || {};
    state.uiRevision = configResult.revision || 0;
  }
  state.settingsOperatorId = state.uiDoc.operatorId || 'char_002_amiya';
  state.settingsSignature = state.uiDoc.signature || '';
  $('#settings-signature').value = state.settingsSignature;
  updateHeaderIdentity();
  renderSettingsOperators();
}

function switchTab(tab) {
  state.tab = tab;
  $$('#tabs button').forEach((button) => button.classList.toggle('active', button.dataset.tab === tab));
  $$('.view').forEach((section) => { section.hidden = section.id !== 'view-' + tab; });
  stopRunPolling();
  stopPreviewPolling();
  if (tab === 'device') { loadDevice().then(() => loadPreview()).then(() => { startPreviewPolling(); loadPreviewFrame().catch(() => {}); }).catch(showError); }
  if (tab === 'daily') loadDaily().catch(showError);
  if (tab === 'runs') { loadRuns().catch(showError); startRunPolling(); }
  if (tab === 'copilot') { renderCopilotSearch(); renderCopilotQueue(); }
  if (tab === 'roguelike') { updateRoguelikeThemes(); renderRoguelikeOptions(); }
  if (tab === 'training') { loadTraining().catch(showError); }
  if (tab === 'data') { loadData().catch(showError); }
  if (tab === 'infrast') { loadInfrast().catch(showError); }
  if (tab === 'logs') { if (!state.logItems.length) searchLogs(true).catch(showError); }
  if (tab === 'settings') {
    renderSettingsOperators();
    loadNotifications().catch(showError);
    loadMaintenance().catch(showError);
    loadPreviewSettings().catch(showError);
  }
}

function showError(error) {
  showToast(error.message || String(error), true);
}

function renderKV(container, entries) {
  container.innerHTML = entries.map(([label, value]) => `<div class="kv"><small>${esc(label)}</small>${esc(value ?? '—')}</div>`).join('');
}

async function loadDevice() {
  const [device, readiness] = await Promise.all([
    api('/api/device'),
    fetch('/readiness').then((response) => response.json().catch(() => ({ status: String(response.status) }))),
  ]);
  renderKV($('#device-view'), [
    ['readiness', readiness.status],
    ['设备状态', device.state],
    ['deviceKey', device.deviceKey],
    ['地址', device.address],
    ['ADB 路径', device.adbPath],
    ['连接配置', device.config],
    ['客户端类型', device.clientType],
    ['Core 可用', device.core?.available ? '是' : '否'],
    ['Core 版本', device.core?.version || '—'],
    ['Core 已连接', device.core?.connected ? '是' : '否'],
    ['Core 毒化', device.core?.poisoned ? '是' : '否'],
    ['已对账时间', device.reconciledAt || '—'],
    ['最近错误', device.lastError ? `${device.lastError.code}: ${device.lastError.message}` : '—'],
  ]);
}

async function reconcileDevice() {
  const view = await api('/api/device/reconcile', { method: 'POST', body: { confirm: true } });
  showToast('设备对账完成：' + view.state);
  await loadDevice();
}

async function connectDevice() {
  const view = await api('/api/device/connect', { method: 'POST', body: {} });
  showToast('Core 连接完成：' + (view.core?.connected ? '已连接' : '未连接'));
  await loadDevice();
}

async function loadScreenshot() {
  const blob = await apiBlob('/api/device/screenshot');
  if (state.screenshotUrl) URL.revokeObjectURL(state.screenshotUrl);
  state.screenshotUrl = URL.createObjectURL(blob);
  const image = $('#device-screenshot');
  image.src = state.screenshotUrl;
  image.hidden = false;
}

function stopPreviewPolling() {
  if (state.previewTimer) {
    clearInterval(state.previewTimer);
    state.previewTimer = null;
  }
}

function startPreviewPolling() {
  stopPreviewPolling();
  const interval = Math.max(1, Number(state.previewState?.snapshotIntervalSeconds || 10)) * 1000;
  state.previewTimer = setInterval(() => {
    if (state.tab !== 'device') return;
    loadPreview().catch(() => {});
    loadPreviewFrame().catch(() => {});
  }, interval);
}

async function loadPreview() {
  const view = await api('/api/device/preview');
  state.previewState = view;
  renderPreview();
}

function renderPreview() {
  const view = state.previewState;
  const container = $('#preview-view');
  if (!view) { container.innerHTML = '<div class="muted">尚未读取预览状态。</div>'; return; }
  const snapshot = view.snapshot || {};
  const live = view.live || {};
  const entries = [
    ['默认模式 / 间隔', `${view.defaultMode || 'snapshot'} · ${view.snapshotIntervalSeconds || 10}s`],
    ['快照', snapshot.available ? '可用' : '等待首次快照'],
    ['快照时间', snapshot.capturedAt || '—'],
    ['快照尺寸', snapshot.width && snapshot.height ? `${snapshot.width}×${snapshot.height}` : '未观测'],
    ['快照新鲜', snapshot.fresh ? '是' : '否'],
    ['快照错误', snapshot.error ? `${snapshot.error.code}: ${snapshot.error.message}` : '—'],
    ['实时信令', live.reachable ? '可达' : '不可达'],
    ['实时服务', live.serverRunning ? (live.managed ? '运行中（本服务托管）' : '运行中（外部）') : '未运行'],
    ['实时设备', (live.devices || []).join('、') || '——'],
    ['观看者', live.viewers ?? 0],
    ['默认弱口令', live.weakCredentials ? '是（拒绝启动实时预览，请先改密）' : '否'],
    ['说明', live.note || '—'],
  ];
  container.innerHTML = entries.map(([label, value]) => `<div class="kv"><small>${esc(label)}</small>${esc(value ?? '—')}</div>`).join('');
}

async function loadPreviewFrame() {
  const blob = await apiBlob('/api/device/screenshot?source=preview');
  if (state.previewSnapshotUrl) URL.revokeObjectURL(state.previewSnapshotUrl);
  state.previewSnapshotUrl = URL.createObjectURL(blob);
  const image = $('#preview-image');
  image.src = state.previewSnapshotUrl;
  image.hidden = false;
}

async function issuePreviewTicket() {
  const deviceId = ($('#preview-device-id').value || '').trim() || 'mumu-la-pluma';
  const ticket = await api('/api/device/preview/ticket', { method: 'POST', body: { deviceId } });
  const container = $('#preview-ticket');
  container.innerHTML = `<div class="kv-grid">
    <div class="kv"><small>一次性票据</small><code>${esc(ticket.token)}</code></div>
    <div class="kv"><small>有效期</small>${esc(ticket.expiresInMs)}ms</div>
    <div class="kv"><small>设备</small>${esc(ticket.deviceId || deviceId)}</div>
    <div class="kv"><small>同源 WebSocket</small>${esc(ticket.websocket || '')}</div>
  </div>
  <div class="muted">票据一次性且 15 秒过期，只用于同源 /webrtc-signaling/connect_client；上游 token 不会下发浏览器。完整实时画面请使用支持 WebRTC 的客户端，并确认已预装 ScrcpyOverWebRTC 服务且修改默认密码。</div>`;
  showToast('已签发预览票据（15 秒内有效）');
}

function activeProfile() {
  return state.profiles.find((item) => item.active)
    || state.profiles.find((item) => item.id === state.activeProfileId)
    || state.profiles[0]
    || null;
}

async function loadDaily() {
  const [profileResult, planResult, taskResult] = await Promise.all([
    api('/api/profiles'),
    api('/api/plans'),
    api('/api/task-types'),
  ]);
  state.profiles = profileResult.items || [];
  state.plans = planResult.items || [];
  state.taskTypes = taskResult.items || [];
  const active = state.profiles.find((item) => item.active) || state.profiles[0] || null;
  state.activeProfileId = active ? active.id : null;
  state.currentTaskFlow = active ? (Array.isArray(active.taskFlow) ? active.taskFlow : []) : [];
  renderProfiles();
  renderTaskTypeOptions();
  renderTaskFlow();
  renderPlanProfileChecks();
  renderPlans();
}

function renderProfiles() {
  const container = $('#profile-list');
  if (!state.profiles.length) {
    container.innerHTML = '<div class="item muted">暂无执行配置，请在下方创建一个。</div>';
    return;
  }
  container.innerHTML = state.profiles.map((profile) => {
    const active = profile.id === state.activeProfileId;
    const connection = profile.connection || {};
    return `<div class="item" data-profile-id="${esc(profile.id)}">
      <div class="item-head">
        <span class="item-title">${esc(profile.name)} ${active ? '<span class="chip">当前</span>' : ''}</span>
        <span class="actions">
          ${active ? '' : `<button type="button" data-profile-action="activate" data-profile-id="${esc(profile.id)}">激活</button>`}
          <button type="button" class="danger" data-profile-action="delete" data-profile-id="${esc(profile.id)}">删除</button>
        </span>
      </div>
      <div class="muted">${esc(profile.id)} · ${esc(connection.clientType || 'Official')} · ${esc(connection.address || '—')} · ${esc(connection.config || '—')}</div>
    </div>`;
  }).join('');
}

function renderTaskTypeOptions() {
  const select = $('#task-type-add');
  const coreOptions = state.taskTypes.map((info) => `<option value="${esc(info.type)}">${esc(info.title || info.type)} (${esc(info.type)})</option>`);
  const pseudoOptions = pseudoTaskOptions.map((info) => `<option value="${esc(info.type)}">${esc(info.title)} (${esc(info.type)} · 伪任务)</option>`);
  select.innerHTML = coreOptions.concat(pseudoOptions).join('');
}

function renderTaskFlow() {
  const profile = activeProfile();
  $('#taskflow-title').textContent = profile ? `任务流程 · ${profile.name}` : '任务流程（请先创建配置）';
  const container = $('#taskflow-list');
  if (!profile) {
    container.innerHTML = '<div class="item muted">还没有执行配置。</div>';
    return;
  }
  const entries = state.currentTaskFlow;
  if (!entries.length) {
    container.innerHTML = '<div class="item muted">任务流为空。</div>';
    return;
  }
  container.innerHTML = entries.map((entry, index) => {
    const days = Array.isArray(entry.daysOfWeek) ? entry.daysOfWeek : [];
    const weekdayHtml = [1, 2, 3, 4, 5, 6, 7].map((day) =>
      `<label><input type="checkbox" class="weekday" value="${day}" ${days.includes(day) ? 'checked' : ''}>周${'一二三四五六日'[day - 1]}</label>`).join('');
    const paramsText = entry.params === undefined ? '{}' : JSON.stringify(entry.params, null, 2);
    return `<div class="item task-entry" data-entry-id="${esc(entry.id)}" data-entry-type="${esc(entry.type)}">
      <div class="row">
        <span class="chip">${esc(entry.type)}</span>
        <input class="entry-name" value="${esc(entry.name || '')}" placeholder="显示名称">
        <label><input type="checkbox" class="entry-enabled" ${entry.enabled === false ? '' : 'checked'}>启用</label>
        <label><input type="checkbox" class="entry-required" ${entry.required === false ? '' : 'checked'}>必要</label>
        <label><input type="checkbox" class="entry-daily-once" ${entry.dailyOnce ? 'checked' : ''}>每日一次</label>
        <button type="button" class="danger entry-remove" data-index="${index}">移除</button>
      </div>
      <div class="row weekday-row"><span class="muted">每周：</span>${weekdayHtml}</div>
      <div class="muted">id: ${esc(entry.id)}</div>
      <label class="muted">params JSON</label>
      <textarea class="entry-params" rows="4">${esc(paramsText)}</textarea>
    </div>`;
  }).join('');
}

function collectTaskFlow() {
  const cards = $$('#taskflow-list .task-entry');
  if (!cards.length) return [];
  return cards.map((card) => {
    const id = card.dataset.entryId;
    const type = card.dataset.entryType;
    const name = card.querySelector('.entry-name').value.trim();
    const paramsRaw = card.querySelector('.entry-params').value.trim() || '{}';
    let params;
    try { params = JSON.parse(paramsRaw); } catch { throw new Error(`任务 ${id} 的 params 不是合法 JSON`); }
    if (!params || typeof params !== 'object' || Array.isArray(params)) throw new Error(`任务 ${id} 的 params 必须是对象`);
    const enabled = card.querySelector('.entry-enabled').checked;
    const required = card.querySelector('.entry-required').checked;
    const dailyOnce = card.querySelector('.entry-daily-once').checked;
    const daysOfWeek = Array.from(card.querySelectorAll('.weekday:checked')).map((node) => Number(node.value));
    const entry = { id, type, params };
    if (name) entry.name = name;
    if (!enabled) entry.enabled = false;
    if (!required) entry.required = false;
    if (daysOfWeek.length) entry.daysOfWeek = daysOfWeek;
    if (dailyOnce) entry.dailyOnce = true;
    return entry;
  });
}

function syncFlowFromDom() {
  state.currentTaskFlow = collectTaskFlow();
}

function addTaskToFlow() {
  if (!activeProfile()) { showToast('请先创建执行配置', true); return; }
  syncFlowFromDom();
  const type = $('#task-type-add').value;
  const info = state.taskTypes.find((item) => item.type === type)
    || pseudoTaskOptions.find((item) => item.type === type);
  if (!info) return;
  const base = type.toLowerCase().replace(/[^a-z0-9]+/g, '') || 'task';
  let id = `${base}-${Date.now()}`;
  while (state.currentTaskFlow.some((entry) => entry.id === id)) id += '-1';
  const example = info.examples && info.examples[0] ? info.examples[0].params : {};
  state.currentTaskFlow.push({ id, name: info.title || type, type, params: example || {}, enabled: true, required: true });
  renderTaskFlow();
}

function removeTaskFromFlow(index) {
  syncFlowFromDom();
  state.currentTaskFlow.splice(index, 1);
  renderTaskFlow();
}

async function saveTaskFlow() {
  const profile = activeProfile();
  if (!profile) { showToast('请先创建执行配置', true); return; }
  const taskFlow = collectTaskFlow();
  const updated = await api('/api/profiles/' + encodeURIComponent(profile.id), {
    method: 'PUT',
    body: { taskFlow },
  });
  state.currentTaskFlow = Array.isArray(updated.taskFlow) ? updated.taskFlow : [];
  state.profiles = state.profiles.map((item) => item.id === updated.id ? updated : item);
  renderProfiles();
  renderTaskFlow();
  showToast('任务流已保存');
}

async function profileAction(action, profileId) {
  if (action === 'activate') {
    await api('/api/profiles/' + encodeURIComponent(profileId) + '/activate', { method: 'POST', body: {} });
    showToast('已切换执行配置');
    await loadDaily();
    return;
  }
  if (action === 'delete') {
    if (!window.confirm('确定删除该执行配置？引用它的计划会一并删除。')) return;
    await api('/api/profiles/' + encodeURIComponent(profileId), { method: 'DELETE', body: {} });
    showToast('已删除执行配置');
    await loadDaily();
  }
}

function parseTimes(value) {
  return String(value || '').split(',').map((item) => item.trim()).filter(Boolean);
}

function renderPlanProfileChecks() {
  const container = $('#plan-profile-checks');
  if (!state.profiles.length) {
    container.innerHTML = '<span class="muted">尚无可选配置</span>';
    return;
  }
  container.innerHTML = state.profiles.map((profile) =>
    `<label><input type="checkbox" name="profileId" value="${esc(profile.id)}" ${profile.id === state.activeProfileId ? 'checked' : ''}>${esc(profile.name)}</label>`).join('');
}

function renderPlans() {
  const container = $('#plan-list');
  if (!state.plans.length) {
    container.innerHTML = '<div class="item muted">暂无执行计划。</div>';
    return;
  }
  container.innerHTML = state.plans.map((plan) => {
    const schedule = plan.schedule || {};
    const times = Array.isArray(schedule.times) ? schedule.times.join(', ') : '';
    const profileNames = (plan.profileIds || []).map((id) => {
      const profile = state.profiles.find((item) => item.id === id);
      return profile ? profile.name : id;
    }).join(' → ');
    return `<div class="item plan-card" data-plan-id="${esc(plan.id)}">
      <div class="item-head">
        <span><span class="item-title">${esc(plan.name)}</span> <span class="muted">${esc(profileNames)}</span></span>
        <span class="actions">
          <button type="button" class="primary plan-execute">执行</button>
          <button type="button" class="danger plan-delete">删除</button>
        </span>
      </div>
      <div class="muted">id: ${esc(plan.id)} · revision: ${esc((plan.planRevision || '').slice(0, 23))}… · 策略: ${esc(plan.failurePolicy)}</div>
      <div class="muted">定时：${schedule.enabled ? '已启用' : '已暂停'} · ${esc(times || '未设置')} · 注册: ${esc(schedule.registeredAt || '未注册')}${schedule.lastError ? ' · 错误: ' + esc(schedule.lastError) : ''}</div>
      <form class="form-grid plan-schedule-form">
        <label>启用定时 <input type="checkbox" class="plan-enabled" ${schedule.enabled ? 'checked' : ''}></label>
        <label>时间（HH:mm，逗号分隔） <input class="plan-times" value="${esc(times)}"></label>
        <div class="actions"><button type="submit">保存定时</button></div>
      </form>
    </div>`;
  }).join('');
}

async function executePlan(planId) {
  const key = 'ui-' + (crypto.randomUUID ? crypto.randomUUID() : Date.now() + '-' + Math.random().toString(16).slice(2));
  const run = await api('/api/plans/' + encodeURIComponent(planId) + '/execute', {
    method: 'POST',
    headers: { 'Idempotency-Key': key },
    body: {},
  });
  showToast('已创建 Run：' + run.id);
  return run;
}

async function createPlan() {
  const form = $('#plan-create-form');
  const data = new FormData(form);
  const profileIds = Array.from(form.querySelectorAll('input[name="profileId"]:checked')).map((node) => node.value);
  if (!profileIds.length) throw new Error('请至少选择一个执行配置');
  const times = parseTimes(data.get('times'));
  if (data.get('scheduleEnabled') && !times.length) throw new Error('启用定时至少需要一个 HH:mm 时间');
  await api('/api/plans', {
    method: 'POST',
    body: {
      name: String(data.get('name') || ''),
      profileIds,
      failurePolicy: String(data.get('failurePolicy') || 'stop'),
      schedule: { enabled: Boolean(data.get('scheduleEnabled')), times, pausedTimes: [] },
    },
  });
  form.reset();
  showToast('计划已创建');
  await loadDaily();
}

async function savePlanSchedule(planId) {
  const card = $$('.plan-card').find((node) => node.dataset.planId === planId);
  if (!card) return;
  const plan = state.plans.find((item) => item.id === planId);
  const enabled = card.querySelector('.plan-enabled').checked;
  const times = parseTimes(card.querySelector('.plan-times').value);
  const schedule = await api('/api/plans/' + encodeURIComponent(planId) + '/schedule', {
    method: 'PUT',
    body: { enabled, times, pausedTimes: plan?.schedule?.pausedTimes || [] },
  });
  state.plans = state.plans.map((item) => item.id === planId ? { ...item, schedule } : item);
  renderPlans();
  showToast('计划定时已保存');
}

async function loadRuns(soft = false) {
  const [active, terminal] = await Promise.all([
    api('/api/runs?state=active&limit=50'),
    api('/api/runs?state=terminal&limit=50'),
  ]);
  const items = [...(active.items || []), ...(terminal.items || [])];
  renderRunList(items);
  if (state.selectedRunId) {
    const selected = items.find((item) => item.id === state.selectedRunId);
    const active = selected && !['succeeded', 'failed', 'stopped', 'interrupted'].includes(selected.state);
    const changed = selected && (!state.selectedRun || state.selectedRun.state !== selected.state || state.selectedRun.revision !== selected.revision);
    if (selected && (active || changed)) {
      await loadRunDetail(state.selectedRunId, true);
    }
  }
  if (!soft && !state.selectedRunId && items.length) {
    await loadRunDetail(items[0].id);
  }
}

function renderRunList(items) {
  const container = $('#run-list');
  if (!items.length) {
    container.innerHTML = '<div class="item muted">暂无 Run。</div>';
    return;
  }
  container.innerHTML = items.map((run) => `<div class="item ${run.id === state.selectedRunId ? 'selected' : ''}" data-run-id="${esc(run.id)}">
    <div class="item-head">
      <span class="item-title"><span class="state-${esc(run.state)}">${esc(run.state)}</span> · ${esc(run.operationId)}</span>
      <span class="muted">${esc(run.id.slice(0, 8))}…</span>
    </div>
    <div class="muted">${esc(run.createdAt)} · profile ${esc((run.profileId || '—').slice(0, 8))} · ${run.planId ? 'plan ' + esc(run.planId.slice(0, 8)) : '单次任务'}</div>
  </div>`).join('');
}

function renderRunSteps(run) {
  const steps = run.progress && run.progress.steps ? run.progress.steps : (run.result && run.result.steps ? run.result.steps : []);
  if (!steps.length) return '<div class="muted">暂无步骤</div>';
  return `<table><thead><tr><th>#</th><th>类型</th><th>状态</th><th>原因/错误</th></tr></thead><tbody>${steps.map((step) => {
    const reason = step.error ? `${step.error.code}: ${step.error.message}` : (step.reason || '');
    return `<tr><td>${esc(step.index)}</td><td>${esc(step.type)}</td><td class="state-${esc(step.state)}">${esc(step.state)}</td><td>${esc(reason)}</td></tr>`;
  }).join('')}</tbody></table>`;
}

function renderRunLogsTable(records) {
  if (!records || !records.length) return '<div class="muted">该 Run 暂无日志</div>';
  return `<div class="log-table-wrap"><table><thead><tr><th>seq</th><th>时间</th><th>级别</th><th>来源</th><th>taskchain</th><th>what/subtask</th><th>消息</th><th>fields</th></tr></thead><tbody>${records.map((record) => {
    const message = record.message || record.msg || '';
    return `<tr><td>${esc(record.seq)}</td><td class="nowrap">${esc(record.ts)}</td><td>${esc(record.level)}</td><td>${esc(record.source)}</td><td>${esc(record.taskchain || '')}</td><td>${esc([record.what, record.subtask].filter(Boolean).join(' / '))}</td><td class="message">${esc(message)}</td><td>${esc(record.fields ? JSON.stringify(record.fields) : '')}</td></tr>`;
  }).join('')}</tbody></table></div>`;
}

function renderRunDetail() {
  const run = state.selectedRun;
  const container = $('#run-detail');
  if (!run) {
    container.innerHTML = '<div class="muted">选择左侧 Run 查看详情。</div>';
    return;
  }
  const profileProgress = run.progress && run.progress.profiles ? run.progress.profiles : [];
  const progressHtml = profileProgress.length
    ? `<h3>配置链进度</h3><div class="list">${profileProgress.map((item) => `<div class="kv"><small>${esc(item.profileId.slice(0, 8))}</small>${esc(item.profileName || '')} · <span class="state-${esc(item.status)}">${esc(item.status)}</span></div>`).join('')}</div>`
    : '';
  const eventsHtml = state.selectedEvents.map((event) =>
    `<li><strong>#${esc(event.seq)}</strong> ${esc(event.at)} · ${esc(event.type)} ${esc(event.payload ? JSON.stringify(event.payload) : '')}</li>`).join('');
  container.innerHTML = `
    <div class="kv-grid">
      <div class="kv"><small>ID</small>${esc(run.id)}</div>
      <div class="kv"><small>状态</small><span class="state-${esc(run.state)}">${esc(run.state)}</span></div>
      <div class="kv"><small>operationId</small>${esc(run.operationId)}</div>
      <div class="kv"><small>revision</small>${esc(run.revision)}</div>
      <div class="kv"><small>profileId</small>${esc(run.profileId || '—')}</div>
      <div class="kv"><small>planId</small>${esc(run.planId || '—')}</div>
      <div class="kv"><small>deviceKey</small>${esc(run.deviceKey || '—')}</div>
      <div class="kv"><small>finishedAt</small>${esc(run.finishedAt || '—')}</div>
    </div>
    ${progressHtml}
    ${renderStructuredProgress(run.progress)}
    <h3>步骤</h3>${renderRunSteps(run)}
    ${run.result ? `<h3>结果</h3>${renderRunResult(run.result)}` : ''}
    ${run.error ? `<h3>错误</h3><pre>${esc(JSON.stringify(run.error, null, 2))}</pre>` : ''}
    ${run.recovery ? `<h3>恢复信息</h3><pre>${esc(JSON.stringify(run.recovery, null, 2))}</pre>` : ''}
    <h3>事件</h3><ul class="timeline">${eventsHtml || '<li class="muted">暂无事件</li>'}</ul>
    <h3>日志</h3>${renderRunLogsTable(state.selectedRunLogs)}
  `;
}

async function loadRunDetail(runId, keepLogs = false) {
  state.selectedRunId = runId;
  const [run, events, logs] = await Promise.all([
    api('/api/runs/' + encodeURIComponent(runId)),
    api('/api/runs/' + encodeURIComponent(runId) + '/events?limit=200'),
    api('/api/logs?runId=' + encodeURIComponent(runId) + '&limit=500').catch(() => ({ items: [] })),
  ]);
  state.selectedRun = run;
  state.selectedEvents = events.items || [];
  state.selectedRunLogs = logs.items || [];
  renderRunDetail();
  $$('#run-list .item').forEach((node) => node.classList.toggle('selected', node.dataset.runId === runId));
}

async function stopSelectedRun() {
  if (!state.selectedRunId) throw new Error('请先选择 Run');
  const mode = $('#run-stop-mode').value || 'now';
  await api('/api/runs/' + encodeURIComponent(state.selectedRunId) + '/stop', { method: 'POST', body: { mode } });
  showToast('已提交停止请求');
  await loadRuns(true);
  await loadRunDetail(state.selectedRunId, true);
}

async function continueSelectedRun() {
  if (!state.selectedRunId) throw new Error('请先选择 Run');
  await api('/api/runs/' + encodeURIComponent(state.selectedRunId) + '/continue', { method: 'POST', body: {} });
  showToast('已继续 Run');
  await loadRuns(true);
  await loadRunDetail(state.selectedRunId, true);
}

async function skipSelectedRun() {
  if (!state.selectedRunId) throw new Error('请先选择 Run');
  await api('/api/runs/' + encodeURIComponent(state.selectedRunId) + '/skip', { method: 'POST', body: {} });
  showToast('已跳过下一项');
  await loadRuns(true);
  await loadRunDetail(state.selectedRunId, true);
}

async function retrySelectedRun() {
  const run = state.selectedRun;
  if (!run) throw new Error('请先选择 Run');
  if (run.operationId === 'run_daily_chain' && run.planId) {
    const created = await executePlan(run.planId);
    await loadRuns(true);
    await loadRunDetail(created.id);
    return;
  }
  if (!run.profileId) throw new Error('该 Run 缺少 profileId，无法重试');
  const planSteps = run.plan && Array.isArray(run.plan.steps) ? run.plan.steps : [];
  const steps = planSteps.map((step) => ({ name: step.name || '', type: step.type, params: step.params || {} }));
  if (!steps.length) throw new Error('该 Run 没有可重试的步骤');
  const key = 'ui-retry-' + (crypto.randomUUID ? crypto.randomUUID() : Date.now());
  const created = await api('/api/runs', {
    method: 'POST',
    headers: { 'Idempotency-Key': key },
    body: { profileId: run.profileId, steps, onFailure: run.plan?.onFailure || 'stop' },
  });
  showToast('已创建重试 Run：' + created.id);
  await loadRuns(true);
  await loadRunDetail(created.id);
}

function startRunPolling() {
  stopRunPolling();
  state.runPollTimer = setInterval(() => {
    if (state.tab !== 'runs') return;
    loadRuns(true).catch(() => {});
  }, 4000);
}

function stopRunPolling() {
  if (state.runPollTimer) clearInterval(state.runPollTimer);
  state.runPollTimer = null;
}

function renderLogsTable() {
  const container = $('#log-table-wrap');
  if (!state.logItems.length) {
    container.innerHTML = '<div class="item muted">没有符合条件的日志。</div>';
    return;
  }
  container.innerHTML = `<table><thead><tr><th>seq</th><th>ts</th><th>时间</th><th>level</th><th>source</th><th>runId</th><th>step</th><th>taskchain/subtask</th><th>msg/what</th><th>message</th><th>fields</th></tr></thead><tbody>${state.logItems.map((record) => {
    return `<tr>
      <td>${esc(record.seq)}</td>
      <td class="nowrap">${esc(record.ts)}</td>
      <td class="nowrap">${esc(new Date(record.ts).toLocaleString())}</td>
      <td>${esc(record.level)}</td>
      <td>${esc(record.source)}</td>
      <td>${esc(record.runId || '')}</td>
      <td>${esc(record.stepIndex ?? '')}</td>
      <td>${esc([record.taskchain, record.subtask].filter(Boolean).join(' / '))}</td>
      <td>${esc([record.msg, record.what].filter(Boolean).join(' / '))}</td>
      <td class="message">${esc(record.message || '')}</td>
      <td>${esc(record.fields ? JSON.stringify(record.fields) : '')}</td>
    </tr>`;
  }).join('')}</tbody></table>`;
}

async function searchLogs(reset) {
  if (reset) {
    state.logItems = [];
    state.logCursor = '';
  }
  const runId = $('#log-run-id').value.trim();
  const level = $('#log-level').value;
  const keyword = $('#log-keyword').value.trim();
  const params = new URLSearchParams();
  params.set('limit', '200');
  if (runId) params.set('runId', runId);
  if (level) params.set('level', level);
  if (keyword) params.set('keyword', keyword);
  if (!reset && state.logCursor) params.set('cursor', state.logCursor);
  const page = await api('/api/logs?' + params.toString());
  const items = page.items || [];
  state.logItems = reset ? items : state.logItems.concat(items);
  state.logCursor = page.nextCursor || '';
  renderLogsTable();
  if (!items.length && !reset) showToast('没有更多日志');
}

async function saveSettings() {
  const operatorId = $('#settings-operator').value;
  const signature = $('#settings-signature').value;
  const document = Object.assign({}, state.uiDoc, { operatorId, signature });
  const body = { document };
  if (state.uiRevision) body.revision = state.uiRevision;
  const record = await api('/api/config/ui', { method: 'PUT', body });
  state.uiDoc = record.document || document;
  state.uiRevision = record.revision || state.uiRevision;
  state.settingsOperatorId = state.uiDoc.operatorId || operatorId;
  state.settingsSignature = state.uiDoc.signature || '';
  updateHeaderIdentity();
  renderSettingsOperators();
  showToast('设置已保存');
}

function cloneJson(value) {
  return JSON.parse(JSON.stringify(value === undefined ? {} : value));
}

function nestedObject(target, key) {
  if (!target[key] || typeof target[key] !== 'object' || Array.isArray(target[key])) target[key] = {};
  return target[key];
}

function renderNotificationsForm() {
  const form = $('#notifications-form');
  if (!form) return;
  const document = state.notificationsDoc || {};
  const channels = document.channels || {};
  const feishu = channels.feishu || {};
  const telegram = channels.telegram || {};
  form.enabled.checked = Boolean(document.enabled);
  form.feishuEnabled.checked = Boolean(feishu.enabled);
  form.feishuAppId.value = feishu.appId || '';
  form.feishuAppSecret.value = feishu.appSecret || '';
  form.feishuChatId.value = feishu.chatId || '';
  form.feishuOpenId.value = feishu.openId || '';
  form.feishuMsgType.value = feishu.msgType || 'text';
  form.telegramEnabled.checked = Boolean(telegram.enabled);
  form.telegramBotToken.value = telegram.botToken || '';
  form.telegramChatId.value = telegram.chatId || '';
}

async function loadNotifications() {
  const record = await api('/api/notifications');
  state.notificationsDoc = record.document || {};
  state.notificationsRevision = record.revision || 0;
  renderNotificationsForm();
}

async function saveNotifications() {
  const form = $('#notifications-form');
  const document = cloneJson(state.notificationsDoc);
  document.enabled = form.enabled.checked;
  const channels = nestedObject(document, 'channels');
  const feishu = nestedObject(channels, 'feishu');
  feishu.enabled = form.feishuEnabled.checked;
  feishu.appId = form.feishuAppId.value.trim();
  feishu.appSecret = form.feishuAppSecret.value;
  feishu.chatId = form.feishuChatId.value.trim();
  feishu.openId = form.feishuOpenId.value.trim();
  feishu.msgType = form.feishuMsgType.value || 'text';
  const telegram = nestedObject(channels, 'telegram');
  telegram.enabled = form.telegramEnabled.checked;
  telegram.botToken = form.telegramBotToken.value.trim();
  telegram.chatId = form.telegramChatId.value.trim();
  const body = { document };
  if (state.notificationsRevision) body.revision = state.notificationsRevision;
  const record = await api('/api/notifications', { method: 'PUT', body });
  state.notificationsDoc = record.document || document;
  state.notificationsRevision = record.revision || state.notificationsRevision;
  renderNotificationsForm();
  showToast('通知配置已保存');
}

async function testNotificationChannel(channel) {
  const result = await api('/api/notifications/test', { method: 'POST', body: { channel } });
  showToast(result.message || '测试消息已发送');
}

function defaultMaintenanceDoc() {
  return {
    coreChannel: 'stable',
    resourceSource: {
      autoUpdate: false, warnOnUpdateFailure: false, source: 'git',
      git: { backend: 'git', branch: null, url: 'https://github.com/MaaAssistantArknights/MaaResource.git' },
      mirrorchyan: { cdk: false, checkInterval: 600 }, local: { path: '' },
    },
    autoUpdate: { enabled: false, updateCore: true },
    lastJob: null,
  };
}

function renderMaintenanceForm() {
  const form = $('#maintenance-form');
  if (!form) return;
  const document = state.maintenanceDoc || {};
  const source = document.resourceSource || {};
  const git = source.git || {};
  const local = source.local || {};
  const mirror = source.mirrorchyan || {};
  const auto = document.autoUpdate || {};
  form.coreChannel.value = document.coreChannel || 'stable';
  form.resourceSourceKind.value = source.source || 'git';
  form.gitUrl.value = git.url || '';
  form.gitBranch.value = git.branch || '';
  form.localPath.value = local.path || '';
  form.mirrorChyanCdk.value = '';
  form.mirrorchyanInterval.value = mirror.checkInterval ?? 600;
  form.resourceAutoUpdate.checked = Boolean(source.autoUpdate);
  form.autoUpdateEnabled.checked = Boolean(auto.enabled);
  form.autoUpdateCore.checked = auto.updateCore !== false;
}

async function loadMaintenance() {
  const configResult = await api('/api/config/maintenance').catch(() => null);
  if (configResult) {
    state.maintenanceDoc = configResult.document || {};
    state.maintenanceRevision = configResult.revision || 0;
  } else {
    state.maintenanceDoc = defaultMaintenanceDoc();
    state.maintenanceRevision = 0;
  }
  state.maintenanceDiagnostics = await api('/api/maintenance/diagnostics');
  renderMaintenanceForm();
  renderMaintenanceDiagnostics();
}

function renderMaintenanceDiagnostics() {
  const container = $('#maintenance-diagnostics');
  if (!container) return;
  const diagnostics = state.maintenanceDiagnostics;
  if (!diagnostics) { container.innerHTML = '<div class="muted">尚未读取维护诊断。</div>'; return; }
  const job = diagnostics.lastJob;
  const active = (pointer) => pointer ? `${pointer.version} · ${pointer.path} · ${pointer.activatedAt} · ${pointer.sha256 ? pointer.sha256.slice(0, 12) : '无摘要'}` : '未切换';
  let html = `<h3>维护任务诊断</h3><div class="kv-grid">
    <div class="kv"><small>进行中</small>${diagnostics.active ? '是' : '否'}</div>
    <div class="kv"><small>最近任务阶段</small>${esc(job?.stage || '无')}</div>
    <div class="kv"><small>类型 / 触发</small>${esc(job?.kind || '—')} / ${esc(job?.trigger || '—')}</div>
    <div class="kv"><small>版本 / 上一版本</small>${esc(job?.version || '—')} / ${esc(job?.previousVersion || '—')}</div>
    <div class="kv"><small>运行时版本</small>${esc(job?.runtimeVersion || '—')}</div>
    <div class="kv"><small>SHA-256</small>${esc(job?.sha256 ? job.sha256.slice(0, 16) + '…' : '—')}</div>
    <div class="kv"><small>开始 / 结束</small>${esc(job?.startedAt || '—')} / ${esc(job?.finishedAt || '—')}</div>
    <div class="kv"><small>错误</small>${esc(job?.error ? `${job.error.code}: ${job.error.message}` : '—')}</div>
    <div class="kv"><small>Core active</small>${esc(active(diagnostics.coreActive))}</div>
    <div class="kv"><small>资源 active</small>${esc(active(diagnostics.resourceActive))}</div>
  </div>`;
  const auto = state.maintenanceDoc?.autoUpdate || {};
  if (auto.lastError) html += `<div class="muted">自动更新最近错误：${esc(auto.lastError)} · ${esc(auto.lastErrorAt || '')}</div>`;
  container.innerHTML = html;
}

function buildMaintenanceDocument() {
  const form = $('#maintenance-form');
  const document = cloneJson(Object.keys(state.maintenanceDoc || {}).length ? state.maintenanceDoc : defaultMaintenanceDoc());
  document.coreChannel = form.coreChannel.value;
  const source = nestedObject(document, 'resourceSource');
  const sourceKind = form.resourceSourceKind.value;
  source.source = sourceKind;
  source.autoUpdate = form.resourceAutoUpdate.checked;
  const git = nestedObject(source, 'git');
  git.url = form.gitUrl.value.trim() || git.url || 'https://github.com/MaaAssistantArknights/MaaResource.git';
  git.branch = form.gitBranch.value.trim() || null;
  const local = nestedObject(source, 'local');
  local.path = form.localPath.value.trim();
  const mirror = nestedObject(source, 'mirrorchyan');
  const typedCdk = form.mirrorChyanCdk.value.trim();
  if (typedCdk) mirror.cdk = typedCdk;
  if (mirror.cdk === undefined) mirror.cdk = false;
  mirror.checkInterval = Math.max(0, Number(form.mirrorchyanInterval.value || 600));
  const auto = nestedObject(document, 'autoUpdate');
  auto.enabled = form.autoUpdateEnabled.checked;
  auto.updateCore = form.autoUpdateCore.checked;
  return document;
}

async function saveMaintenance() {
  const document = buildMaintenanceDocument();
  const body = { document };
  if (state.maintenanceRevision) body.revision = state.maintenanceRevision;
  const record = await api('/api/config/maintenance', { method: 'PUT', body });
  state.maintenanceDoc = record.document || document;
  state.maintenanceRevision = record.revision || state.maintenanceRevision;
  renderMaintenanceForm();
  state.maintenanceDiagnostics = await api('/api/maintenance/diagnostics');
  renderMaintenanceDiagnostics();
  showToast('更新设置已保存');
}

async function triggerCoreUpdate() {
  const form = $('#maintenance-form');
  const channel = form.coreChannel.value || 'stable';
  const version = form.coreVersion.value.trim();
  const sha256 = form.maintenanceSha256.value.trim();
  const body = { channel };
  if (version) body.version = version;
  if (sha256) body.sha256 = sha256;
  const job = await api('/api/maintenance/core-update', { method: 'POST', body });
  showToast(`Core 更新任务已受理：${job.id} (${job.stage})`);
  setTimeout(() => loadMaintenance().catch(() => {}), 800);
}

async function triggerResourceUpdate() {
  const form = $('#maintenance-form');
  const sha256 = form.maintenanceSha256.value.trim();
  const body = {};
  if (sha256) body.sha256 = sha256;
  const job = await api('/api/maintenance/resource-update', { method: 'POST', body });
  showToast(`资源更新任务已受理：${job.id} (${job.stage})`);
  setTimeout(() => loadMaintenance().catch(() => {}), 800);
}

function renderPreviewSettingsForm() {
  const form = $('#preview-settings-form');
  if (!form) return;
  const document = state.previewConfigDoc || {};
  form.defaultMode.value = document.defaultMode || 'snapshot';
  form.snapshotIntervalSeconds.value = document.snapshotIntervalSeconds ?? 10;
}

async function loadPreviewSettings() {
  const record = await api('/api/config/preview').catch(() => null);
  state.previewConfigDoc = record?.document || { defaultMode: 'snapshot', snapshotIntervalSeconds: 10 };
  state.previewConfigRevision = record?.revision || 0;
  renderPreviewSettingsForm();
}

async function savePreviewSettings() {
  const form = $('#preview-settings-form');
  const document = Object.assign(cloneJson(state.previewConfigDoc || {}), {
    defaultMode: form.defaultMode.value || 'snapshot',
    snapshotIntervalSeconds: Math.max(1, Math.min(60, Number(form.snapshotIntervalSeconds.value || 10))),
  });
  const body = { document };
  if (state.previewConfigRevision) body.revision = state.previewConfigRevision;
  const record = await api('/api/config/preview', { method: 'PUT', body });
  state.previewConfigDoc = record.document || document;
  state.previewConfigRevision = record.revision || state.previewConfigRevision;
  renderPreviewSettingsForm();
  showToast('预览设置已保存');
}


function localDateString(date) {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return year + '-' + month + '-' + day;
}

function fmtValue(value) {
  if (value === null || value === undefined) return '未观测';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

async function ensureProfile() {
  if (!state.profiles.length) await loadDaily();
  const profile = activeProfile();
  if (!profile) throw new Error('请先创建执行配置');
  return profile;
}

async function createRun(steps, extra = {}) {
  const profile = await ensureProfile();
  const key = 'ui-' + (crypto.randomUUID ? crypto.randomUUID() : Date.now() + '-' + Math.random().toString(16).slice(2));
  const body = Object.assign({ profileId: profile.id, steps, onFailure: 'stop' }, extra);
  const run = await api('/api/runs', { method: 'POST', headers: { 'Idempotency-Key': key }, body });
  showToast('已创建 Run：' + run.id);
  return run;
}

function renderCopilotMatch(match) {
  if (!match) return '';
  const labels = { ready: '可直接执行', borrow: '可借支援', train: '需培养', check: '需核对', blocked: '编队不足' };
  const parts = [];
  if (Array.isArray(match.missing) && match.missing.length) parts.push('缺少：' + match.missing.join('、'));
  if (Array.isArray(match.training) && match.training.length) parts.push('需培养：' + match.training.join('、'));
  if (Array.isArray(match.check) && match.check.length) parts.push('需核对：' + match.check.join('、'));
  return `<div class="muted">Box 联动：${esc(labels[match.mode] || match.mode || '未知')} · ${esc(match.totalSlots ?? 0)} 个槽位${parts.length ? ' · ' + esc(parts.join('；')) : ''}</div>`;
}

function renderCopilotDetail() {
  const container = $('#copilot-detail');
  const detail = state.copilotDetail;
  if (!detail) { container.innerHTML = ''; return; }
  container.innerHTML = `<h3>作业详情</h3>
    <div class="kv-grid">
      <div class="kv"><small>标题</small>${esc(detail.title || '')}</div>
      <div class="kv"><small>关卡</small>${esc(detail.stage || '—')} · ${esc(detail.stageId || '')}</div>
      <div class="kv"><small>难度</small>${esc(detail.recommendedMode || '—')}</div>
      <div class="kv"><small>干员</small>${esc(detail.operators || '—')}</div>
    </div>
    ${renderCopilotMatch(detail.match)}
    ${detail.details ? `<pre>${esc(detail.details)}</pre>` : ''}`;
}

function renderCopilotSearch() {
  const container = $('#copilot-search-results');
  if (state.copilotSet) {
    const set = state.copilotSet;
    const entries = Array.isArray(set.entries) ? set.entries : [];
    container.innerHTML = `<div class="item"><div class="item-head"><span class="item-title">作业集：${esc(set.name || set.setId)}</span><span class="muted">${esc(set.setId)} · ${esc(set.raid)}</span></div>
      <div class="muted">展开条目 ${entries.length}</div></div>` +
      (set.items || []).map((item) => {
        const itemEntries = entries.filter((entry) => entry.itemIndex === (set.items || []).indexOf(item));
        return `<div class="item">
          <div class="item-head"><span class="item-title">${esc(item.name || ('作业 #' + item.id))}</span>
            <span class="actions"><button type="button" data-copilot-view="${esc(String(item.id))}">详情</button><button type="button" data-copilot-add="${esc(String(item.id))}" data-copilot-title="${esc(item.name || '')}" data-copilot-stage="${esc(item.stage || '')}">加入队列</button></span></div>
          <div class="muted">${esc(item.stage || item.stageId || '—')} · ${esc(item.operators || '')}</div>
          ${renderCopilotMatch(item.match)}
          <div class="muted">${itemEntries.map((entry) => esc(entry.mode) + (entry.completed ? ' 已完成' : '')).join(' / ')}</div>
        </div>`;
      }).join('') || '<div class="item muted">作业集为空。</div>';
    return;
  }
  if (!state.copilotResults.length) {
    container.innerHTML = '<div class="item muted">输入条件搜索作业站，或导入本地作业文件。</div>';
    return;
  }
  container.innerHTML = state.copilotResults.map((item) => `<div class="item">
    <div class="item-head"><span class="item-title">${esc(item.title || ('作业 ' + item.id))}</span>
      <span class="actions">
        <button type="button" data-copilot-view="${esc(String(item.id))}">详情</button>
        <button type="button" data-copilot-add="${esc(String(item.id))}" data-copilot-title="${esc(item.title || '')}" data-copilot-stage="${esc(item.stageCode || item.stageId || '')}">加入队列</button>
      </span>
    </div>
    <div class="muted">${esc(item.stageCode || item.stageId || '—')} · 作者 ${esc(item.uploader || '—')} · 热度 ${esc(item.hotScore ?? 0)} · 访问 ${esc(item.views ?? 0)}</div>
    <div class="muted">${esc((item.operators || []).join('、'))}</div>
    ${renderCopilotMatch(item.match)}
  </div>`).join('');
}

function renderCopilotQueue() {
  const container = $('#copilot-queue-list');
  if (!state.copilotQueue.length) {
    container.innerHTML = '<div class="item muted">队列为空。</div>';
    return;
  }
  container.innerHTML = state.copilotQueue.map((item, index) => `<div class="item">
    <div class="item-head"><span class="item-title">${esc(item.title || item.id)}</span>
      <span class="actions"><span class="muted">${esc(item.stage || '')}${item.isRaid ? ' · 突袭' : ''}</span><button type="button" class="danger" data-copilot-remove="${index}">移除</button></span></div>
    <div class="muted">${esc(item.filename)}</div>
    ${renderCopilotMatch(item.match)}
  </div>`).join('');
}

async function searchCopilots() {
  const form = $('#copilot-search-form');
  const data = new FormData(form);
  const params = new URLSearchParams();
  for (const key of ['query', 'stage', 'operator', 'orderBy']) {
    const value = String(data.get(key) || '').trim();
    if (value) params.set(key, value);
  }
  params.set('limit', '20');
  const result = await api('/api/copilots?' + params.toString());
  state.copilotSet = null;
  state.copilotResults = result.copilots || [];
  renderCopilotSearch();
  showToast('找到 ' + state.copilotResults.length + ' 个作业');
}

async function showCopilotDetail(id) {
  const detail = await api('/api/copilots/' + encodeURIComponent(id));
  state.copilotDetail = detail;
  renderCopilotDetail();
  return detail;
}

async function addCopilotToQueue(id, title, stage) {
  const detail = await showCopilotDetail(id);
  if (!detail.content || typeof detail.content !== 'object') throw new Error('作业内容为空，无法导入');
  const imported = await api('/api/copilots/import', {
    method: 'POST',
    body: { name: 'prts-' + id + '.json', content: JSON.stringify(detail.content) },
  });
  state.copilotQueue.push({
    id: String(id), title: detail.title || title || ('作业 ' + id),
    stage: detail.stage || stage || '', filename: imported.path, isRaid: false, match: detail.match || null,
  });
  renderCopilotQueue();
  showToast('已加入队列：' + (detail.title || id));
}

async function importCopilotFile(file) {
  const content = await file.text();
  const saved = await api('/api/copilots/import', {
    method: 'POST', body: { name: file.name, content },
  });
  state.copilotQueue.push({
    id: saved.id, title: file.name, stage: saved.stage || '', filename: saved.path, isRaid: false,
  });
  renderCopilotQueue();
  showToast('已导入作业文件：' + file.name);
}

async function expandCopilotSet() {
  const form = $('#copilot-set-form');
  const data = new FormData(form);
  const setId = String(data.get('setId') || '').trim();
  if (!setId) throw new Error('请输入作业集 ID');
  const raid = String(data.get('raid') || 'normal');
  const profile = await ensureProfile();
  const params = new URLSearchParams({ raid, profileId: profile.id });
  const result = await api('/api/copilot-sets/' + encodeURIComponent(setId) + '?' + params.toString());
  state.copilotSet = result;
  state.copilotResults = [];
  renderCopilotSearch();
  showToast('已展开作业集：' + (result.name || setId));
}

async function runCopilotQueue() {
  if (!state.copilotQueue.length) throw new Error('作业队列为空');
  const mode = $('#copilot-run-mode').value || 'continuous';
  const steps = state.copilotQueue.map((item) => {
    const params = { formation: false, ignore_requirements: true, use_sanity_potion: false, loop_times: 1 };
    if (item.isRaid) {
      params.copilot_list = [{ filename: item.filename, stage_name: item.stage || '', is_raid: true, id: 0 }];
    } else {
      params.filename = item.filename;
    }
    return { name: item.title, type: 'Copilot', params };
  });
  const run = await createRun(steps, { pauseAfterEach: mode === 'manual' });
  switchTab('runs');
  await loadRunDetail(run.id);
}

function updateRoguelikeThemes() {
  const form = $('#roguelike-form');
  if (!form) return;
  const type = form.type.value || 'Roguelike';
  const themeSelect = $('#roguelike-theme');
  const previous = themeSelect.value;
  const themes = type === 'Reclamation'
    ? ['Tales', 'RelaunchAnchor']
    : ['Phantom', 'Mizuki', 'Sami', 'Sarkaz', 'JieGarden', 'BlackFlow'];
  themeSelect.innerHTML = themes.map((theme) => `<option value="${esc(theme)}">${esc(theme)}</option>`).join('');
  if (themes.includes(previous)) themeSelect.value = previous;
  if (form.dataset.lastType !== type) {
    form.dataset.lastType = type;
    applyRoguelikeExample();
  }
}

function applyRoguelikeExample() {
  const form = $('#roguelike-form');
  if (!form) return;
  const type = form.type.value || 'Roguelike';
  const theme = $('#roguelike-theme').value;
  const info = state.taskTypes.find((item) => item.type === type);
  const params = info && info.examples && info.examples[0] ? JSON.parse(JSON.stringify(info.examples[0].params || {})) : {};
  params.theme = theme;
  params.mode = Number(form.mode.value || 0);
  form.params.value = JSON.stringify(params, null, 2);
}

function renderRoguelikeOptions() {
  const form = $('#roguelike-form');
  const container = $('#roguelike-options');
  if (!form || !container) return;
  const type = form.type.value || 'Roguelike';
  const info = state.taskTypes.find((item) => item.type === type);
  container.innerHTML = info ? `<h3>${esc(info.title || type)}</h3><div class="muted">${esc(info.description || '')}</div>` : '';
}

async function submitRoguelike() {
  const form = $('#roguelike-form');
  const type = form.type.value || 'Roguelike';
  let params;
  try { params = JSON.parse(form.params.value || '{}'); } catch { throw new Error('参数 JSON 无效'); }
  if (!params || typeof params !== 'object' || Array.isArray(params)) throw new Error('参数必须是 JSON 对象');
  const theme = $('#roguelike-theme').value;
  if (theme) params.theme = theme;
  if (String(form.mode.value || '') !== '') params.mode = Number(form.mode.value);
  const info = state.taskTypes.find((item) => item.type === type);
  const run = await createRun([{ name: info ? info.title : type, type, params }]);
  switchTab('runs');
  await loadRunDetail(run.id);
}

async function loadTrainingOperators(profileId) {
  const status = $('#training-operator-status').value || 'trainable';
  const params = new URLSearchParams({ profileId, status });
  const result = await api('/api/training/operators?' + params.toString());
  state.trainingOperators = result.operators || [];
}

function renderTrainingQueue() {
  const snapshot = state.training;
  const container = $('#training-queue');
  const context = $('#training-context');
  if (!snapshot) {
    container.innerHTML = '<div class="item muted">尚未读取队列。</div>';
    return;
  }
  context.textContent = `配置 ${snapshot.profileId.slice(0, 8)} · 游戏日 ${snapshot.gameDate} · ${snapshot.clientType} · revision ${(snapshot.revision || '').slice(0, 12)} · 流程同步 ${snapshot.flowSync?.status || '未应用'}`;
  const settings = snapshot.settings || {};
  const form = $('#training-settings-form');
  form.autoSwitch.checked = settings.autoSwitch !== false;
  form.notifyOnComplete.checked = settings.notifyOnComplete !== false;
  form.useMedicine.value = settings.useMedicine ?? 0;
  form.useStone.value = settings.useStone ?? 0;
  if (!snapshot.queue.length) {
    container.innerHTML = '<div class="item muted">养成队列为空。</div>';
    return;
  }
  container.innerHTML = snapshot.queue.map((item, index) => `<div class="item">
    <div class="item-head"><span class="item-title">${esc(item.operator.name || item.operatorId)} <span class="chip">${esc(item.operator.profession || '')}</span></span>
      <span class="actions">
        <button type="button" data-training-move="up" data-index="${index}" ${index === 0 ? 'disabled' : ''}>上移</button>
        <button type="button" data-training-move="down" data-index="${index}" ${index === snapshot.queue.length - 1 ? 'disabled' : ''}>下移</button>
        <button type="button" class="danger" data-training-remove="${index}">移除</button>
      </span></div>
    <div class="muted">精 ${esc(item.currentElite)} → 精 ${esc(item.targetElite)} · 进度 ${esc(item.progress)}% · ${item.isComplete ? '材料已齐' : '材料未齐'}</div>
    <div class="muted">${(item.materials || []).map((material) => esc(material.name) + ' ' + esc(material.stillNeeded) + '/' + esc(material.needed)).join('；') || '无材料数据'}</div>
  </div>`).join('');
}

function renderTrainingOperators() {
  const container = $('#training-operators');
  const search = ($('#training-operator-search').value || '').trim().toLowerCase();
  const queued = new Set((state.training?.queue || []).map((item) => item.operatorId));
  const filtered = state.trainingOperators.filter((operator) => !search
    || String(operator.name || '').toLowerCase().includes(search)
    || String(operator.id || '').toLowerCase().includes(search));
  const shown = filtered.slice(0, 80);
  if (!shown.length) {
    container.innerHTML = '<div class="item muted">没有符合条件的干员。</div>';
    return;
  }
  container.innerHTML = shown.map((operator) => `<div class="item">
    <div class="item-head"><span class="item-title">${esc(operator.name)} <span class="chip">${esc(operator.rarity ? '★' + operator.rarity : '')}</span> <span class="muted">${esc(operator.profession || '')}</span></span>
      <span class="actions">${operator.canTrain ? `<button type="button" data-training-add="${esc(operator.id)}" ${queued.has(operator.id) ? 'disabled' : ''}>${queued.has(operator.id) ? '已在队列' : '添加'}</button>` : `<span class="muted">${esc(operator.disabledReason || operator.ownership)}</span>`}</span></div>
    <div class="muted">${esc(operator.id)} · ${esc(operator.ownership)} · 精 ${esc(operator.currentElite)} · 等级 ${esc(operator.currentLevel)}</div>
  </div>`).join('') + (filtered.length > shown.length ? `<div class="muted">还有 ${filtered.length - shown.length} 个候选，请细化搜索。</div>` : '');
}

function renderTrainingPlan() {
  const container = $('#training-plan');
  const applyResult = state.trainingApplyResult;
  const plan = state.trainingPlan;
  let html = '';
  if (applyResult) {
    html += `<h3>应用结果</h3><div class="kv-grid">
      <div class="kv"><small>成功</small>${applyResult.success ? '是' : '否'}</div>
      <div class="kv"><small>关卡数</small>${esc(applyResult.stageCount)}</div>
      <div class="kv"><small>流程同步</small>${esc(applyResult.flowSync?.status || '')}</div>
      <div class="kv"><small>同步消息</small>${esc(applyResult.flowSync?.error || '')}</div>
    </div>`;
  }
  if (!plan) {
    container.innerHTML = html + '<div class="muted">尚未生成计划。</div>';
    return;
  }
  html += `<h3>养成计划</h3><div class="kv-grid">
    <div class="kv"><small>模式</small>${esc(plan.mode)}</div>
    <div class="kv"><small>总理智</small>${esc(plan.totalSanity)}</div>
    <div class="kv"><small>预计分钟</small>${esc(plan.estimatedTime ?? 0)}</div>
    <div class="kv"><small>队列 revision</small>${esc((plan.queueRevision || '').slice(0, 12))}</div>
  </div>`;
  if (plan.warnings && plan.warnings.length) {
    html += `<div class="item"><strong>警告</strong><div class="muted">${plan.warnings.map(esc).join('<br>')}</div></div>`;
  }
  const stages = Array.isArray(plan.stages) ? plan.stages : [];
  if (stages.length) {
    html += `<table><thead><tr><th>关卡</th><th>次数</th><th>理智</th><th>开放</th><th>来源</th><th>材料</th></tr></thead><tbody>${stages.map((stage) => `<tr>
      <td>${esc(stage.stage)}</td><td>${esc(stage.totalTimes)}</td><td>${esc(stage.sanity)}</td><td>${stage.isOpen ? '开放' : '关闭'}</td><td>${esc(stage.dataSource)}</td>
      <td>${(stage.materials || []).map((material) => esc(material.name) + '×' + esc(material.count)).join('、')}</td>
    </tr>`).join('')}</tbody></table>`;
  }
  container.innerHTML = html;
}

async function loadTraining() {
  const profile = await ensureProfile();
  state.training = await api('/api/training/queue?profileId=' + encodeURIComponent(profile.id));
  await loadTrainingOperators(profile.id);
  renderTrainingQueue();
  renderTrainingOperators();
  renderTrainingPlan();
}

function trainingQueuePayload(queue) {
  return queue.map((item, index) => ({
    operatorId: item.operatorId, currentElite: item.currentElite ?? 0, targetElite: item.targetElite ?? 2,
    priority: index + 1, status: item.status || 'pending', addedAt: item.addedAt || new Date().toISOString(),
  }));
}

async function saveTrainingQueue(queue) {
  const profile = await ensureProfile();
  state.training = await api('/api/training/queue?profileId=' + encodeURIComponent(profile.id), {
    method: 'PUT',
    body: { profileId: profile.id, revision: state.training?.revision, queue: trainingQueuePayload(queue) },
  });
  renderTrainingQueue();
  await loadTrainingOperators(profile.id);
  renderTrainingOperators();
}

async function mutateTrainingQueue(action, index) {
  const queue = (state.training?.queue || []).slice();
  if (action === 'remove') queue.splice(index, 1);
  if (action === 'up' && index > 0) { const item = queue.splice(index, 1)[0]; queue.splice(index - 1, 0, item); }
  if (action === 'down' && index < queue.length - 1) { const item = queue.splice(index, 1)[0]; queue.splice(index + 1, 0, item); }
  await saveTrainingQueue(queue);
}

async function addTrainingOperator(operatorId) {
  const queue = (state.training?.queue || []).slice();
  if (queue.some((item) => item.operatorId === operatorId)) throw new Error('干员已在队列中');
  const candidate = state.trainingOperators.find((item) => item.id === operatorId);
  queue.push({
    operatorId, currentElite: candidate?.currentElite || 0, targetElite: 2,
    status: 'pending', addedAt: new Date().toISOString(),
  });
  await saveTrainingQueue(queue);
  showToast('已添加干员：' + (candidate?.name || operatorId));
}

async function saveTrainingSettings() {
  const profile = await ensureProfile();
  const form = $('#training-settings-form');
  const settings = Object.assign({}, state.training?.settings || {}, {
    autoSwitch: form.autoSwitch.checked, notifyOnComplete: form.notifyOnComplete.checked,
    useMedicine: Number(form.useMedicine.value || 0), useStone: Number(form.useStone.value || 0),
  });
  state.training = await api('/api/training/queue?profileId=' + encodeURIComponent(profile.id), {
    method: 'PUT',
    body: { profileId: profile.id, revision: state.training?.revision, settings },
  });
  renderTrainingQueue();
  showToast('养成设置已保存');
}

async function generateTrainingPlan() {
  const profile = await ensureProfile();
  const mode = $('#training-plan-mode').value || 'current';
  state.trainingPlan = await api('/api/training/plan', {
    method: 'POST', body: { profileId: profile.id, mode },
  });
  state.trainingApplyResult = null;
  renderTrainingPlan();
  showToast('养成计划已生成');
}

async function applyTrainingPlan() {
  if (!state.trainingPlan) throw new Error('请先生成计划');
  const profile = await ensureProfile();
  const result = await api('/api/training/apply', {
    method: 'POST',
    body: { profileId: profile.id, plan: state.trainingPlan, settings: state.training?.settings },
  });
  state.trainingApplyResult = result;
  await loadTraining().catch(() => {});
  if (result.profile) {
    state.profiles = state.profiles.map((item) => item.id === result.profile.id ? result.profile : item);
    renderProfiles();
    state.currentTaskFlow = Array.isArray(result.profile.taskFlow) ? result.profile.taskFlow : state.currentTaskFlow;
    renderTaskFlow();
  }
  showToast(result.success ? '养成计划已应用' : '计划已写入，但任务流程同步失败', !result.success);
}

function renderDepotData(depot) {
  const container = $('#data-depot');
  if (!depot) { container.innerHTML = '<div class="muted">读取失败</div>'; return; }
  const items = depot.items || [];
  container.innerHTML = `<div class="kv-grid"><div class="kv"><small>识别时间</small>${esc(depot.capturedAt || '未识别')}</div><div class="kv"><small>物品数</small>${esc(depot.itemCount || items.length)}</div></div>` +
    (items.length ? `<table><thead><tr><th>ID</th><th>名称</th><th>数量</th></tr></thead><tbody>${items.slice(0, 120).map((item) => `<tr><td>${esc(item.id)}</td><td>${esc(item.name)}</td><td>${esc(item.count)}</td></tr>`).join('')}</tbody></table>` : '<div class="muted">尚未识别仓库。</div>');
}

function renderOperBoxData(operbox) {
  const container = $('#data-operbox');
  if (!operbox) { container.innerHTML = '<div class="muted">读取失败</div>'; return; }
  const data = operbox.data || [];
  container.innerHTML = `<div class="kv-grid"><div class="kv"><small>识别时间</small>${esc(operbox.capturedAt || '未识别')}</div><div class="kv"><small>识别状态</small>${esc(operbox.recognition?.status || 'missing')}</div><div class="kv"><small>已拥有 / 总数</small>${esc(operbox.operCount || 0)} / ${esc(operbox.operTotal || 0)}</div></div>` +
    (data.length ? `<table><thead><tr><th>ID</th><th>名称</th><th>精级</th><th>等级</th><th>潜能</th></tr></thead><tbody>${data.slice(0, 120).map((item) => `<tr><td>${esc(item.id)}</td><td>${esc(item.name)}</td><td>${esc(item.elite ?? 0)}</td><td>${esc(item.level ?? 0)}</td><td>${esc(item.potential ?? 0)}</td></tr>`).join('')}</tbody></table>` : '<div class="muted">尚未识别干员。</div>');
}

function renderStagesData(stages) {
  const container = $('#data-stages');
  if (!stages) { container.innerHTML = '<div class="muted">读取失败</div>'; return; }
  container.innerHTML = `<div class="kv-grid"><div class="kv"><small>游戏日</small>${esc(stages.gameDate)}</div><div class="kv"><small>客户端</small>${esc(stages.clientType)}</div><div class="kv"><small>资源全开</small>${stages.allResourceStagesOpen ? '是' : '否'}</div></div>
    <div class="muted">开放：${(stages.open || []).map((item) => esc(item.stage) + '(' + esc(item.name) + ')').join('、') || '无'}</div>
    <div class="muted">关闭：${(stages.closed || []).map((item) => esc(item.stage) + '(' + esc(item.name) + ')').join('、') || '无'}</div>`;
}

function renderActivityData(activity) {
  const container = $('#data-activity');
  if (!activity) { container.innerHTML = '<div class="muted">读取失败</div>'; return; }
  const activities = Array.isArray(activity.activities) ? activity.activities : [];
  container.innerHTML = `<h3>活动</h3><div class="kv-grid">
    <div class="kv"><small>状态</small>${esc(activity.status)}</div>
    <div class="kv"><small>活动</small>${esc(activity.name || '—')}</div>
    <div class="kv"><small>资源全开</small>${activity.resourceCollection?.open ? '是' : '否'}</div>
    <div class="kv"><small>更新时间</small>${activity.dataUpdatedAt ? new Date(activity.dataUpdatedAt).toLocaleString() : '—'}</div>
  </div>` + (activities.length ? `<div class="muted">${activities.map((item) => esc(item.name || item.code) + ' · ' + (item.stages || []).slice(0, 8).join(',')).join('<br>')}</div>` : '') + (activity.failure ? `<div class="muted">${esc(activity.failure.message)}</div>` : '');
}

function renderDropStats(stats) {
  const container = $('#data-drop-stats');
  if (!stats) { container.innerHTML = '<div class="muted">读取失败</div>'; return; }
  const total = stats.total || {};
  const groups = Array.isArray(stats.groups) ? stats.groups : [];
  container.innerHTML = `<div class="kv-grid"><div class="kv"><small>战斗次数</small>${esc(total.battles ?? 0)}</div><div class="kv"><small>理智</small>${esc(total.sanity ?? 0)}</div><div class="kv"><small>记录</small>${esc(total.records ?? 0)}</div></div>` +
    `<table><thead><tr><th>${stats.groupBy === 'stage' ? '关卡' : '物品'}</th><th>数量</th><th>战斗</th><th>理智</th></tr></thead><tbody>${groups.slice(0, 80).map((group) => `<tr><td>${esc(group.name || group.key)}</td><td>${esc(group.count ?? '')}</td><td>${esc(group.battles ?? '')}</td><td>${esc(group.sanity ?? '')}</td></tr>`).join('')}</tbody></table>`;
}

function renderDropsData(drops) {
  const container = $('#data-drops');
  if (!drops || !drops.items || !drops.items.length) { container.innerHTML = '<div class="item muted">没有掉落记录。</div>'; return; }
  container.innerHTML = `<table><thead><tr><th>时间</th><th>日期</th><th>关卡</th><th>次数</th><th>理智</th><th>掉落</th></tr></thead><tbody>${drops.items.map((record) => `<tr><td class="nowrap">${esc(record.timestamp)}</td><td>${esc(record.businessDate)}</td><td>${esc(record.stage)}</td><td>${esc(record.times)}</td><td>${record.sanity === null ? '未知' : esc(record.sanity)}</td><td>${(record.items || []).map((item) => esc(item.name) + '×' + esc(item.count)).join('、')}</td></tr>`).join('')}</tbody></table>`;
}

async function loadData() {
  const profile = await ensureProfile();
  const pid = profile.id;
  const days = Math.max(1, Math.min(365, Number($('#data-drop-days').value || 7)));
  const to = localDateString(new Date());
  const fromDate = new Date();
  fromDate.setDate(fromDate.getDate() - (days - 1));
  const from = localDateString(fromDate);
  const groupBy = $('#data-drop-group').value || 'item';
  const query = (base, extra = {}) => {
    const params = new URLSearchParams(Object.assign({ profileId: pid }, extra));
    return `${base}?${params.toString()}`;
  };
  const [depot, operbox, stages, activity, stats, drops] = await Promise.all([
    api(query('/api/data/depot')).catch(() => null),
    api(query('/api/data/operbox')).catch(() => null),
    api(query('/api/data/stages/open')).catch(() => null),
    api(query('/api/data/activity')).catch(() => null),
    api(query('/api/data/drops/stats', { groupBy, from, to })).catch(() => null),
    api(query('/api/data/drops', { limit: '50' })).catch(() => null),
  ]);
  state.data = { depot, operbox, stages, activity, stats, drops };
  renderDepotData(depot);
  renderOperBoxData(operbox);
  renderStagesData(stages);
  renderActivityData(activity);
  renderDropStats(stats);
  renderDropsData(drops);
}

async function createRecognitionRun(type) {
  const label = type === 'Depot' ? '仓库识别' : '干员识别';
  const run = await createRun([{ name: label, type, params: { enable: true } }]);
  showToast(label + '已创建 Run：' + run.id + '，完成后在数据页刷新');
}

function downloadJsonFile(filename, payload) {
  const blob = new Blob([JSON.stringify(payload)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function exportDepot(format) {
  const depot = state.data.depot;
  const items = (depot && Array.isArray(depot.items) ? depot.items : []).filter((item) => Number(item.count) >= 0);
  if (!items.length) throw new Error('仓库快照为空，请先执行仓库识别');
  if (format === 'arkplanner') {
    downloadJsonFile('depot-arkplanner.json', {
      '@type': '@penguin-statistics/depot',
      items: items.map((item) => ({ id: String(item.id), have: Number(item.count), name: item.name || '' })),
    });
    showToast('已导出 ArkPlanner 格式');
    return;
  }
  const flat = {};
  items.forEach((item) => { flat[String(item.id)] = Number(item.count); });
  downloadJsonFile('depot-lolicon.json', flat);
  showToast('已导出 Lolicon 格式');
}

function renderInfrastList() {
  const container = $('#infrast-list');
  if (!state.infrastSchedules.length) {
    container.innerHTML = '<div class="item muted">暂无基建排班文件。</div>';
    return;
  }
  container.innerHTML = state.infrastSchedules.map((item) => `<div class="item ${item.name === state.infrastName ? 'selected' : ''}">
    <div class="item-head"><span class="item-title">${esc(item.name)} ${item.valid ? '<span class="chip">有效</span>' : '<span class="chip">无效</span>'}</span>
      <span class="actions"><button type="button" data-infrast-open="${esc(item.name)}">打开</button></span></div>
    <div class="muted">${esc(item.title || '无标题')} · ${esc(item.planCount)} 个计划 · ${esc(item.updatedAt)}</div>
  </div>`).join('');
}

async function loadInfrast() {
  const result = await api('/api/infrast/schedules');
  state.infrastSchedules = result.items || [];
  renderInfrastList();
}

async function openInfrast(name) {
  const record = await api('/api/infrast/schedules/' + encodeURIComponent(name));
  state.infrastName = name;
  $('#infrast-name').value = name;
  $('#infrast-document').value = JSON.stringify(record.document, null, 2);
  renderInfrastList();
}

function newInfrast() {
  const name = $('#infrast-name').value.trim();
  if (!name) throw new Error('请输入排班文件名');
  state.infrastName = name;
  $('#infrast-document').value = JSON.stringify({ title: '', description: '', plans: [{ name: '默认', rooms: {} }] }, null, 2);
  showToast('已准备新排班文件：' + name);
}

async function saveInfrast() {
  if (!state.infrastName) throw new Error('请先选择或新建排班文件');
  let document;
  try { document = JSON.parse($('#infrast-document').value || '{}'); } catch { throw new Error('排班文档不是合法 JSON'); }
  if (!document || typeof document !== 'object' || Array.isArray(document)) throw new Error('排班文档必须是 JSON 对象');
  const record = await api('/api/infrast/schedules/' + encodeURIComponent(state.infrastName), { method: 'PUT', body: document });
  state.infrastName = record.name;
  showToast('基建排班已保存');
  await loadInfrast();
}

function renderFightBlock(fight) {
  if (!fight) return '';
  const totals = fight.totals || {};
  const stages = Array.isArray(fight.stages) ? fight.stages : [];
  return `<h3>Fight 进度</h3>
    <div class="kv-grid">
      <div class="kv"><small>当前关卡</small>${esc(fight.currentStage)} / ${esc(fight.totalStages)}</div>
      <div class="kv"><small>战斗次数</small>${esc(totals.battles ?? 0)}</div>
      <div class="kv"><small>理智消耗</small>${totals.sanityUnknown ? '未知' : esc(totals.sanitySpent ?? 0)}</div>
      <div class="kv"><small>理智药 / 源石</small>${esc(totals.medicine ?? 0)} / ${esc(totals.stone ?? 0)}</div>
    </div>
    <table><thead><tr><th>关卡</th><th>状态</th><th>次数</th><th>开战理智</th><th>结束理智</th><th>掉落</th></tr></thead><tbody>${stages.map((stage) => `<tr>
      <td>${esc(stage.stage)}</td><td class="state-${esc(stage.state)}">${esc(stage.state)}</td><td>${esc(stage.times)}</td>
      <td>${stage.sanityBefore === null || stage.sanityBefore === undefined ? '—' : esc(stage.sanityBefore)}</td>
      <td>${stage.sanityAfter === null || stage.sanityAfter === undefined ? '—' : esc(stage.sanityAfter)}</td>
      <td>${(stage.drops || []).map((item) => esc(item.name) + '×' + esc(item.count)).join('、') || '—'}</td>
    </tr>`).join('')}</tbody></table>`;
}

function renderRoguelikeBlock(rl, title = 'Roguelike 进度') {
  if (!rl) return '';
  const investment = rl.investment;
  const combat = rl.combat;
  const settlement = rl.settlement;
  const blackflow = rl.blackflow;
  const events = Array.isArray(rl.recentEvents) ? rl.recentEvents : [];
  const runs = Array.isArray(rl.recentRuns) ? rl.recentRuns : [];
  return `<h3>${esc(title)}</h3>
    <div class="kv-grid">
      <div class="kv"><small>主题 / 模式</small>${esc(rl.theme || '—')} / ${esc(rl.mode ?? '—')}</div>
      <div class="kv"><small>观测</small>${rl.observed ? '已观测' : '未观测'}${rl.degraded ? ' · 降级' : ''}</div>
      <div class="kv"><small>层 / 节点</small>${rl.currentFloor === null || rl.currentFloor === undefined ? '未观测' : esc(rl.currentFloor)} / ${esc(rl.currentNode || '未观测')}</div>
      <div class="kv"><small>编队 / 干员 / 收藏品</small>${fmtValue(rl.squad)} / ${fmtValue(rl.operators)} / ${fmtValue(rl.collectibles)}</div>
      <div class="kv"><small>战斗</small>${combat ? (combat.inCombat ? '战斗中' : '未战斗') + (combat.stage ? ' · ' + esc(combat.stage) : '') : '未观测'}</div>
      <div class="kv"><small>投资</small>${investment ? esc(investment.count ?? '—') + ' 次 · 上限 ' + (investment.reachedLimit ? '已到' : '未到') : '未观测'}</div>
      <div class="kv"><small>结算</small>${settlement ? '层 ' + esc(settlement.floor ?? '—') + ' · 分 ' + esc(settlement.score ?? '—') + ' · 步 ' + esc(settlement.steps ?? '—') : '未观测'}</div>
    </div>
    ${events.length ? `<div class="muted">最近事件：${events.slice(-8).map((event) => esc(event.type) + ':' + esc(event.name) + (event.option ? '(' + esc(event.option) + ')' : '')).join(' → ')}</div>` : ''}
    ${runs.length ? `<table><thead><tr><th>局</th><th>结果</th><th>层</th><th>分数</th></tr></thead><tbody>${runs.map((item) => `<tr><td>${esc(item.index)}</td><td>${esc(item.result)}</td><td>${esc(item.floor ?? '—')}</td><td>${esc(item.score ?? '—')}</td></tr>`).join('')}</tbody></table>` : ''}
    ${settlement ? `<details class="subform"><summary>结算详情</summary><pre>${esc(JSON.stringify(settlement, null, 2))}</pre></details>` : ''}
    ${blackflow ? `<details class="subform"><summary>BlackFlow 进度</summary>
      <div class="kv-grid">
        <div class="kv"><small>层 / 当前节点</small>${esc(blackflow.floor ?? '未观测')} / ${esc(blackflow.currentNode?.name || blackflow.currentNode?.id || '未观测')}</div>
        <div class="kv"><small>行动点</small>${blackflow.actionPoints ? esc(blackflow.actionPoints.before ?? '—') + ' → ' + esc(blackflow.actionPoints.after ?? '—') : '未观测'}</div>
        <div class="kv"><small>最近路由</small>${blackflow.lastRoute ? esc(blackflow.lastRoute.movement || '—') + ' → ' + esc(blackflow.lastRoute.target?.name || blackflow.lastRoute.target?.id || '—') + (blackflow.lastRoute.safetyMargin !== undefined ? ' · 安全余量 ' + esc(blackflow.lastRoute.safetyMargin) : '') : '未观测'}</div>
        <div class="kv"><small>策略</small>${blackflow.strategy ? esc(blackflow.strategy.profile || '—') + ' · ' + esc(blackflow.strategy.outcome || '—') + ' · ' + esc(blackflow.strategy.nextAction || '') : '未观测'}</div>
      </div>
      ${(blackflow.milestones || []).length ? `<div class="muted">里程碑：${blackflow.milestones.map((item) => esc(item.id) + ':' + esc(item.status) + '(层 ' + esc(item.floor ?? '—') + ')').join(' / ')}</div>` : ''}
      ${(blackflow.warnings || []).length ? `<div class="muted">警告：${blackflow.warnings.map((item) => esc(item.code) + (item.message ? '(' + esc(item.message) + ')' : '')).join(' / ')}</div>` : ''}
      <details><summary>原始 JSON</summary><pre>${esc(JSON.stringify(blackflow, null, 2))}</pre></details>
    </details>` : ''}`;
}

function renderReclamationBlock(rc) {
  if (!rc) return '';
  const events = Array.isArray(rc.events) ? rc.events : [];
  return `<h3>生息演算进度</h3><div class="kv-grid">
    <div class="kv"><small>主题 / 模式</small>${esc(rc.theme || '—')} / ${esc(rc.mode ?? '—')}</div>
    <div class="kv"><small>阶段</small>${esc(rc.phase || '—')}</div>
    <div class="kv"><small>观测</small>${rc.observed ? '已观测' : '未观测'}</div>
    <div class="kv"><small>当前动作</small>${esc(rc.currentAction || '—')}</div>
    <div class="kv"><small>当前节点</small>${esc(rc.currentNode || '未观测')}</div>
    <div class="kv"><small>事件数</small>${esc(events.length)}</div>
  </div>${events.length ? `<div class="muted">${events.slice(-8).map((event) => esc(event.type) + ':' + esc(event.name)).join(' → ')}</div>` : ''}`;
}

function renderCopilotBlock(cp) {
  if (!cp) return '';
  const items = Array.isArray(cp.items) ? cp.items : [];
  return `<h3>Copilot 条目状态</h3><div class="kv-grid">
    <div class="kv"><small>当前条目</small>${cp.currentItem === null || cp.currentItem === undefined ? '—' : esc(cp.currentItem)}</div>
    <div class="kv"><small>当前动作</small>${esc(cp.action || '—')}${cp.target ? ' / ' + esc(cp.target) : ''}</div>
    <div class="kv"><small>动作计数</small>${esc(cp.actionCount ?? 0)}</div>
  </div>` + (items.length ? `<table><thead><tr><th>#</th><th>文件</th><th>关卡</th><th>状态</th><th>错误</th></tr></thead><tbody>${items.map((item) => `<tr><td>${esc(item.stepIndex ?? '')}:${esc(item.itemIndex)}</td><td>${esc((item.filename || '').split('/').pop())}</td><td>${esc(item.stage || '—')}</td><td>${esc(item.status)}</td><td>${esc(item.error || '')}</td></tr>`).join('')}</tbody></table>` : '<div class="muted">暂无条目。</div>');
}

function renderOperProgressBlock(op) {
  if (!op) return '';
  const details = Array.isArray(op.details) ? op.details : [];
  const summary = op.summary;
  return `<h3>干员培养进度</h3>
    <div class="kv-grid">
      <div class="kv"><small>观测</small>${op.observed ? '已观测' : '未观测'}</div>
      <div class="kv"><small>明细数</small>${esc(details.length)}</div>
      <div class="kv"><small>汇总 成功/失败/跳过</small>${summary ? `${esc(summary.success)} / ${esc(summary.failed)} / ${esc(summary.skipped)}` : '未观测'}</div>
    </div>
    ${details.length ? `<table><thead><tr><th>时间</th><th>干员</th><th>职业</th><th>结果</th><th>详情</th><th>目标</th></tr></thead><tbody>${details.map((item) => `<tr>
      <td class="nowrap">${esc(item.at)}</td><td>${esc(item.name || '—')}</td><td>${esc(item.role || '—')}</td><td>${esc(item.result || '—')}</td><td>${esc(item.resultDetail || '—')}</td>
      <td>${[item.elite !== undefined ? '精' + item.elite : '', item.skillLevel !== undefined ? '技能' + item.skillLevel : '', Array.isArray(item.skillMastery) && item.skillMastery.some((v) => v > 0) ? '专精' + item.skillMastery.join('/') : ''].filter(Boolean).join(' · ') || '—'}</td>
    </tr>`).join('')}</tbody></table>` : ''}
    ${summary && Array.isArray(summary.finished) && summary.finished.length ? `<div class="muted">已完成：${summary.finished.map((plan) => esc(plan.name) + '(' + [plan.elite ? '精' + plan.elite : '', plan.skillLevel ? '技能' + plan.skillLevel : '', plan.skillMastery?.some((v) => v > 0) ? '专精' + plan.skillMastery.join('/') : ''].filter(Boolean).join(',') + ')').join('、')}</div>` : ''}`;
}

function renderSwitchThemeBlock(theme) {
  if (!theme) return '';
  const notFound = Array.isArray(theme.notFound) ? theme.notFound : [];
  return `<h3>主题切换</h3><div class="kv-grid">
    <div class="kv"><small>状态</small>${esc(theme.status || '—')}</div>
    <div class="kv"><small>观测</small>${theme.observed ? '已观测' : '未观测'}</div>
    <div class="kv"><small>目标主题</small>${esc((theme.themes || []).join(' / ') || '—')}</div>
    <div class="kv"><small>当前动作</small>${esc(theme.currentAction || '—')}</div>
    <div class="kv"><small>跳过</small>${theme.skipped ? '是（无可切换主题）' : '否'}</div>
    <div class="kv"><small>未找到</small>${esc(notFound.join('、') || '—')}</div>
  </div>`;
}

function renderStructuredProgress(progress) {
  if (!progress) return '';
  return [
    renderFightBlock(progress.fight), renderRoguelikeBlock(progress.roguelike),
    renderReclamationBlock(progress.reclamation), renderCopilotBlock(progress.copilot),
    renderOperProgressBlock(progress.operProgress), renderSwitchThemeBlock(progress.switchTheme),
  ].filter(Boolean).join('');
}

function renderRunResult(result) {
  if (!result) return '';
  const summary = result.summary || {};
  const steps = Array.isArray(result.steps) ? result.steps : [];
  let html = `<div class="kv-grid">
    <div class="kv"><small>完成度</small>${esc(result.completion)}</div>
    <div class="kv"><small>总数</small>${esc(summary.total ?? steps.length)}</div>
    <div class="kv"><small>成功 / 失败 / 跳过</small>${esc(summary.succeeded ?? 0)} / ${esc(summary.failed ?? 0)} / ${esc(summary.skipped ?? 0)}</div>
    <div class="kv"><small>停止 / 未知</small>${esc(summary.stopped ?? 0)} / ${esc(summary.unknown ?? 0)}</div>
  </div>`;
  if (steps.length) {
    html += `<table><thead><tr><th>#</th><th>类型</th><th>状态</th><th>必要</th><th>原因/错误</th><th>时间</th></tr></thead><tbody>${steps.map((step) => `<tr>
      <td>${esc(step.index)}</td><td>${esc(step.type)}</td><td class="state-${esc(step.state)}">${esc(step.state)}</td><td>${step.required ? '是' : '否'}</td>
      <td>${esc(step.error ? step.error.code + ': ' + step.error.message : (step.reason || ''))}</td><td class="nowrap">${esc(step.finishedAt || step.startedAt || '')}</td>
    </tr>`).join('')}</tbody></table>`;
  }
  steps.forEach((step) => {
    if (!step.data) return;
    const data = step.data;
    let detail = '';
    if (step.type === 'Fight' && data.drops) {
      detail = `<div class="kv-grid"><div class="kv"><small>关卡</small>${esc(data.stage || '—')}</div><div class="kv"><small>次数</small>${esc(data.times ?? data.battles ?? 0)}</div><div class="kv"><small>理智</small>${esc(data.sanity ?? '未知')}</div></div>
        <div class="muted">掉落：${(data.drops || []).map((item) => esc(item.name) + '×' + esc(item.count)).join('、') || '—'}</div>`;
    } else if (step.type === 'Roguelike') {
      detail = renderRoguelikeBlock(data, 'Roguelike 结果');
    } else if (step.type === 'Reclamation') {
      detail = renderReclamationBlock(data);
    } else if (step.type === 'Copilot' || step.type === 'SSSCopilot' || step.type === 'ParadoxCopilot') {
      detail = renderCopilotBlock(data);
    } else if (step.type === 'OperProgress') {
      detail = renderOperProgressBlock(data);
    } else if (step.type === 'SwitchTheme') {
      detail = renderSwitchThemeBlock(data);
    } else {
      detail = `<pre>${esc(JSON.stringify(data, null, 2))}</pre>`;
    }
    html += `<details class="subform"><summary>步骤 #${esc(step.index)} ${esc(step.type)} 数据</summary>${detail}<details><summary>原始 JSON</summary><pre>${esc(JSON.stringify(data, null, 2))}</pre></details></details>`;
  });
  return html;
}

function bindEvents() {
  $$('#tabs button').forEach((button) => button.addEventListener('click', () => switchTab(button.dataset.tab)));
  $('#identity').addEventListener('click', () => switchTab('settings'));
  $('#token-save').addEventListener('click', () => {
    setToken($('#token-input').value.trim());
    state.logItems = [];
    state.selectedRun = null;
    state.selectedRunId = null;
    loadIdentity().catch(showError);
    switchTab(state.tab);
  });
  $('#token-clear').addEventListener('click', () => {
    setToken('');
    state.logItems = [];
    state.selectedRun = null;
    state.selectedRunId = null;
    loadIdentity().catch(showError);
    switchTab(state.tab);
  });

  $('#device-refresh').addEventListener('click', () => loadDevice().catch(showError));
  $('#device-reconcile').addEventListener('click', () => reconcileDevice().catch(showError));
  $('#device-connect').addEventListener('click', () => connectDevice().catch(showError));
  $('#device-screenshot-btn').addEventListener('click', () => loadScreenshot().catch(showError));

  $('#profiles-refresh').addEventListener('click', () => loadDaily().catch(showError));
  $('#plans-refresh').addEventListener('click', () => loadDaily().catch(showError));
  $('#profile-list').addEventListener('click', (event) => {
    const button = event.target.closest('button[data-profile-action]');
    if (!button) return;
    profileAction(button.dataset.profileAction, button.dataset.profileId).catch(showError);
  });
  $('#profile-create-form').addEventListener('submit', (event) => {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const name = String(data.get('name') || '').trim();
    if (!name) return;
    const connection = {
      address: String(data.get('address') || '').trim(),
      adbPath: String(data.get('adbPath') || '').trim(),
      config: String(data.get('config') || '').trim(),
      clientType: String(data.get('clientType') || 'Official'),
    };
    api('/api/profiles', { method: 'POST', body: { name, connection, taskFlow: [], instanceOptions: {} } })
      .then(() => { form.reset(); showToast('执行配置已创建'); return loadDaily(); })
      .catch(showError);
  });

  $('#taskflow-add').addEventListener('click', () => { try { addTaskToFlow(); } catch (error) { showError(error); } });
  $('#taskflow-save').addEventListener('click', () => { saveTaskFlow().catch(showError); });
  $('#taskflow-list').addEventListener('click', (event) => {
    const button = event.target.closest('.entry-remove');
    if (!button) return;
    try { removeTaskFromFlow(Number(button.dataset.index)); } catch (error) { showError(error); }
  });

  $('#plan-create-form').addEventListener('submit', (event) => { event.preventDefault(); createPlan().catch(showError); });
  $('#plan-list').addEventListener('click', (event) => {
    const card = event.target.closest('.plan-card');
    if (!card) return;
    const planId = card.dataset.planId;
    if (event.target.closest('.plan-execute')) executePlan(planId).then(() => loadRuns(true)).catch(showError);
    if (event.target.closest('.plan-delete')) {
      if (!window.confirm('确定删除该计划？')) return;
      api('/api/plans/' + encodeURIComponent(planId), { method: 'DELETE' }).then(() => { showToast('计划已删除'); return loadDaily(); }).catch(showError);
    }
  });
  $('#plan-list').addEventListener('submit', (event) => {
    const form = event.target.closest('.plan-schedule-form');
    if (!form) return;
    event.preventDefault();
    const card = form.closest('.plan-card');
    savePlanSchedule(card.dataset.planId).catch(showError);
  });

  $('#runs-refresh').addEventListener('click', () => loadRuns().catch(showError));
  $('#run-list').addEventListener('click', (event) => {
    const item = event.target.closest('.item[data-run-id]');
    if (!item) return;
    loadRunDetail(item.dataset.runId).catch(showError);
  });
  $('#run-stop').addEventListener('click', () => stopSelectedRun().catch(showError));
  $('#run-continue').addEventListener('click', () => continueSelectedRun().catch(showError));
  $('#run-skip').addEventListener('click', () => skipSelectedRun().catch(showError));
  $('#run-retry').addEventListener('click', () => retrySelectedRun().catch(showError));

  $('#log-search').addEventListener('click', () => searchLogs(true).catch(showError));
  $('#log-more').addEventListener('click', () => searchLogs(false).catch(showError));

  $('#operator-search').addEventListener('input', renderSettingsOperators);
  $('#settings-operator').addEventListener('change', (event) => {
    state.settingsOperatorId = event.target.value;
    renderSettingsPreview();
  });
  $('#settings-signature').addEventListener('input', renderSettingsPreview);
  $('#settings-form').addEventListener('submit', (event) => { event.preventDefault(); saveSettings().catch(showError); });

  $('#copilot-search-form').addEventListener('submit', (event) => { event.preventDefault(); searchCopilots().catch(showError); });
  $('#copilot-set-form').addEventListener('submit', (event) => { event.preventDefault(); expandCopilotSet().catch(showError); });
  $('#copilot-import-btn').addEventListener('click', () => $('#copilot-file-input').click());
  $('#copilot-file-input').addEventListener('change', (event) => {
    const file = event.target.files && event.target.files[0];
    if (!file) return;
    importCopilotFile(file).catch(showError).finally(() => { event.target.value = ''; });
  });
  $('#copilot-search-results').addEventListener('click', (event) => {
    const viewButton = event.target.closest('button[data-copilot-view]');
    if (viewButton) { showCopilotDetail(viewButton.dataset.copilotView).catch(showError); return; }
    const addButton = event.target.closest('button[data-copilot-add], button[data-copilot-set-add]');
    if (!addButton) return;
    addCopilotToQueue(addButton.dataset.copilotAdd || addButton.dataset.copilotSetAdd, addButton.dataset.copilotTitle || '', addButton.dataset.copilotStage || '').catch(showError);
  });
  $('#copilot-queue-list').addEventListener('click', (event) => {
    const button = event.target.closest('button[data-copilot-remove]');
    if (!button) return;
    state.copilotQueue.splice(Number(button.dataset.copilotRemove), 1);
    renderCopilotQueue();
  });
  $('#copilot-queue-clear').addEventListener('click', () => { state.copilotQueue = []; renderCopilotQueue(); });
  $('#copilot-queue-run').addEventListener('click', () => runCopilotQueue().catch(showError));

  $('#roguelike-form').addEventListener('submit', (event) => { event.preventDefault(); submitRoguelike().catch(showError); });
  $('#roguelike-form').querySelector('[name="type"]').addEventListener('change', () => { updateRoguelikeThemes(); renderRoguelikeOptions(); });
  $('#roguelike-theme').addEventListener('change', () => {
    const form = $('#roguelike-form');
    try {
      const params = JSON.parse(form.params.value || '{}');
      if (params && typeof params === 'object' && !Array.isArray(params)) {
        params.theme = $('#roguelike-theme').value;
        form.params.value = JSON.stringify(params, null, 2);
      }
    } catch {}
  });
  $('#roguelike-open-runs').addEventListener('click', () => switchTab('runs'));

  $('#training-refresh').addEventListener('click', () => loadTraining().catch(showError));
  $('#training-queue').addEventListener('click', (event) => {
    const remove = event.target.closest('button[data-training-remove]');
    if (remove) { mutateTrainingQueue('remove', Number(remove.dataset.trainingRemove)).catch(showError); return; }
    const move = event.target.closest('button[data-training-move]');
    if (move) { mutateTrainingQueue(move.dataset.trainingMove, Number(move.dataset.index)).catch(showError); }
  });
  $('#training-operators').addEventListener('click', (event) => {
    const add = event.target.closest('button[data-training-add]');
    if (!add) return;
    addTrainingOperator(add.dataset.trainingAdd).catch(showError);
  });
  $('#training-settings-form').addEventListener('submit', (event) => { event.preventDefault(); saveTrainingSettings().catch(showError); });
  $('#training-operator-search').addEventListener('input', renderTrainingOperators);
  $('#training-operator-status').addEventListener('change', () => {
    ensureProfile().then((profile) => loadTrainingOperators(profile.id)).then(renderTrainingOperators).catch(showError);
  });
  $('#training-plan-btn').addEventListener('click', () => generateTrainingPlan().catch(showError));
  $('#training-apply-btn').addEventListener('click', () => applyTrainingPlan().catch(showError));

  $('#data-refresh').addEventListener('click', () => loadData().catch(showError));
  $('#data-drop-refresh').addEventListener('click', () => loadData().catch(showError));
  $('#data-drop-group').addEventListener('change', () => loadData().catch(showError));
  $('#data-stages-refresh').addEventListener('click', () => loadData().catch(showError));
  $('#data-drops-refresh').addEventListener('click', () => loadData().catch(showError));
  $('#data-run-depot').addEventListener('click', () => createRecognitionRun('Depot').catch(showError));
  $('#data-run-operbox').addEventListener('click', () => createRecognitionRun('OperBox').catch(showError));

  $('#infrast-refresh').addEventListener('click', () => loadInfrast().catch(showError));
  $('#infrast-new').addEventListener('click', () => { try { newInfrast(); } catch (error) { showError(error); } });
  $('#infrast-save').addEventListener('click', () => saveInfrast().catch(showError));
  $('#infrast-list').addEventListener('click', (event) => {
    const button = event.target.closest('button[data-infrast-open]');
    if (!button) return;
    openInfrast(button.dataset.infrastOpen).catch(showError);
  });

  $('#preview-refresh').addEventListener('click', () => loadPreview().catch(showError));
  $('#preview-snapshot-btn').addEventListener('click', () => { loadPreview().then(() => loadPreviewFrame()).catch(showError); });
  $('#preview-ticket-btn').addEventListener('click', () => issuePreviewTicket().catch(showError));

  $('#data-export-arkplanner').addEventListener('click', () => { try { exportDepot('arkplanner'); } catch (error) { showError(error); } });
  $('#data-export-lolicon').addEventListener('click', () => { try { exportDepot('lolicon'); } catch (error) { showError(error); } });

  $('#notifications-refresh').addEventListener('click', () => loadNotifications().catch(showError));
  $('#notifications-save').addEventListener('click', () => saveNotifications().catch(showError));
  $('#notifications-test-feishu').addEventListener('click', () => testNotificationChannel('feishu').catch(showError));
  $('#notifications-test-telegram').addEventListener('click', () => testNotificationChannel('telegram').catch(showError));

  $('#maintenance-refresh').addEventListener('click', () => loadMaintenance().catch(showError));
  $('#maintenance-save').addEventListener('click', () => saveMaintenance().catch(showError));
  $('#maintenance-core-update').addEventListener('click', () => triggerCoreUpdate().catch(showError));
  $('#maintenance-resource-update').addEventListener('click', () => triggerResourceUpdate().catch(showError));

  $('#preview-settings-refresh').addEventListener('click', () => loadPreviewSettings().catch(showError));
  $('#preview-settings-save').addEventListener('click', () => savePreviewSettings().catch(showError));
}

function initialize() {
  updateTokenStatus();
  $('#token-input').value = state.token;
  bindEvents();
  loadIdentity().catch(showError);
  loadDaily().then(() => { updateRoguelikeThemes(); renderRoguelikeOptions(); }).catch(showError);
}

document.addEventListener('DOMContentLoaded', initialize);
