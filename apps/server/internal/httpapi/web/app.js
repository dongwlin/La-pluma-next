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
};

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
  if (tab === 'device') loadDevice().catch(showError);
  if (tab === 'daily') loadDaily().catch(showError);
  if (tab === 'runs') { loadRuns().catch(showError); startRunPolling(); }
  if (tab === 'logs') { if (!state.logItems.length) searchLogs(true).catch(showError); }
  if (tab === 'settings') { renderSettingsOperators(); }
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
  select.innerHTML = state.taskTypes.map((info) => `<option value="${esc(info.type)}">${esc(info.title || info.type)} (${esc(info.type)})</option>`).join('');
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
  const info = state.taskTypes.find((item) => item.type === type);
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
    <h3>步骤</h3>${renderRunSteps(run)}
    ${run.result ? `<h3>结果</h3><pre>${esc(JSON.stringify(run.result, null, 2))}</pre>` : ''}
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
}

function initialize() {
  updateTokenStatus();
  $('#token-input').value = state.token;
  bindEvents();
  loadIdentity().catch(showError);
  loadDaily().catch(showError);
}

document.addEventListener('DOMContentLoaded', initialize);
