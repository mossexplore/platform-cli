'use strict';

const dashboard = document.querySelector('[data-dashboard]');
const modulePanel = name => dashboard.querySelector(`[data-module="${name}"]`);

function showRows(kind, rows) {
  const panel = modulePanel('ranking-' + kind);
  panel.querySelector('tbody').replaceChildren(...rows.childNodes);
  panel.querySelector('select').disabled = false;
  panel.removeAttribute('aria-busy');
}

async function loadModule(name, apply) {
  const panel = modulePanel(name);
  panel.setAttribute('aria-busy', 'true');
  try {
    const response = await fetch(dashboard.dataset.dashboard, {headers: {'X-Fragment': name}});
    if (response.redirected) { location.assign(response.url); return; }
    if (!response.ok) throw new Error();
    const doc = new DOMParser().parseFromString(await response.text(), 'text/html');
    return apply(doc);
  } catch {
    const retry = document.createElement('button');
    retry.type = 'button';
    retry.className = 'text-button';
    retry.textContent = '重试';
    const error = document.createElement('div');
    error.className = 'analytics-load-error';
    error.setAttribute('role', 'alert');
    const labels = {stats: '核心指标', analysis: '数据分析', confirmations: '人工确认',
      'ranking-commands': '常用命令', 'ranking-actors': '活跃用户'};
    error.append(labels[name] + '加载失败。', retry);
    panel.querySelectorAll('.analytics-placeholder, .hint').forEach(node => { node.hidden = true; });
    panel.querySelector('.analytics-load-error')?.remove();
    panel.prepend(error);
    retry.addEventListener('click', () => {
      retry.disabled = true;
      error.textContent = '正在重新加载…';
      loadModule(name, apply).finally(() => error.remove());
    });
    return false;
  } finally {
    panel.removeAttribute('aria-busy');
  }
}

function loadRanking(kind) {
  return loadModule('ranking-' + kind, doc => showRows(kind, doc.querySelector('[data-ranking-rows]')));
}

async function loadDashboard() {
  const empty = await loadModule('stats', doc => {
    const stats = doc.querySelector('[data-total]');
    if (!stats) throw new Error();
    modulePanel('stats').replaceChildren(stats);
    return stats.dataset.total === '0';
  });
  if (empty) {
    const message = document.createElement('div');
    message.className = 'panel empty';
    message.textContent = '所选范围暂无调用记录，请调整筛选条件。';
    modulePanel('analysis').replaceChildren(message);
    modulePanel('analysis').removeAttribute('aria-busy');
    dashboard.querySelector('.analytics-grid').hidden = true;
    modulePanel('confirmations').hidden = true;
    return;
  }
  const loaded = await loadModule('analysis', doc => {
    const analysis = doc.querySelector('.analytics-analysis');
    const rows = doc.querySelector('[data-command-rows]').content.querySelector('tbody');
    if (!analysis || !rows) throw new Error();
    modulePanel('analysis').replaceChildren(analysis);
    initializeAnalyticsChart();
    // An independent ranking may already have loaded after a previous chart failure.
    if (modulePanel('ranking-commands').querySelector('select').disabled) {
      showRows('commands', rows);
      modulePanel('ranking-commands').querySelector('.analytics-load-error')?.remove();
    }
    return true;
  });
  if (!loaded) await loadRanking('commands');
  loadRanking('actors');
  loadModule('confirmations', doc => {
    const section = doc.querySelector('[data-confirmations]');
    if (!section) throw new Error();
    modulePanel('confirmations').replaceChildren(section);
  });
}

loadDashboard();
