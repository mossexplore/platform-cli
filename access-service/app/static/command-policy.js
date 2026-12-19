'use strict';

function commandRules(raw) {
  return new Set(raw.split(/\r?\n/).map(line => line.trim().replace(/\s+/g, ' ')).filter(Boolean));
}

function policyHint(deny, confirm) {
  if (deny.size > 500 || confirm.size > 500) return {error: '每份命令列表最多 500 项'};
  let overlap = false;
  for (const group of [deny, confirm]) {
    const other = group === deny ? confirm : deny;
    for (const path of group) {
      if (other.has(path)) return {error: '同一命令不能同时添加到两个列表。'};
      if (path.length > 128 || !/^ml( [a-z][a-z0-9_-]*)+$/.test(path)) {
        return {error: '请填写完整的 ml 命令路径，每条最多 128 字符。'};
      }
      for (let i = path.indexOf(' '); i >= 0; i = path.indexOf(' ', i + 1)) {
        if (other.has(path.slice(0, i))) overlap = true;
      }
    }
  }
  return overlap ? {warning: '两份清单包含父子命令，重叠部分按禁止规则执行。'} : {};
}

function resetEditor(dialog, update) {
  dialog.addEventListener('close', () => {
    dialog.querySelector('form').reset();
    dialog.querySelector('.form-error').hidden = true;
    update();
  });
  update();
}

document.querySelectorAll('[data-command-policy]').forEach(panel => {
  const inputs = [...panel.querySelectorAll('[data-command-input]')];
  const counts = panel.querySelectorAll('[data-command-count]');
  const hint = panel.querySelector('[data-policy-hint]');
  const update = () => {
    const groups = inputs.map(input => commandRules(input.value));
    groups.forEach((group, index) => counts[index].textContent = group.size + ' 条');
    const {error, warning} = policyHint(...groups);
    hint.className = error ? 'err' : 'warn';
    hint.textContent = error || warning || '';
    panel.closest('form').querySelector('[type=submit]').disabled = Boolean(error);
  };
  panel.addEventListener('input', update);
  resetEditor(panel.closest('dialog'), update);
});

function initChannelEditors() {
  document.querySelectorAll('.channel-editor').forEach(dialog => {
    if (dialog.dataset.channelsReady) return;
    dialog.dataset.channelsReady = 'true';
    const form = dialog.querySelector('form');
    const {enabled, controlled, allow_controlled_dsh: dsh, allow_controlled_terminal: terminal} = form.elements;
    const hint = form.querySelector('.notice span');
    const button = form.querySelector('[data-commands]');
    const rules = document.getElementById(button.dataset.commands);
    const preview = form.querySelector('.preview-list');
    button.textContent = '查看命令（' + rules.dataset.count + '）';
    button.addEventListener('click', () => {
      preview.textContent = rules.content.textContent || '该环境暂未配置需人工确认的命令';
      preview.hidden = !preview.hidden;
      button.setAttribute('aria-expanded', String(!preview.hidden));
    });
    const update = () => {
      controlled.disabled = !enabled.checked;
      const active = enabled.checked && controlled.checked;
      form.querySelector('.channels').hidden = !active;
      dsh.disabled = terminal.disabled = !active;
      form.querySelector('.feature p').textContent = !enabled.checked ? '请先开启「允许访问」。'
        : active ? '仅对当前人员在此环境中的受控命令生效。' : '所有渠道均禁止执行此类命令，普通命令不受影响。';
      const invalid = active && !dsh.checked && !terminal.checked;
      form.querySelector('[type=submit]').disabled = invalid;
      hint.className = invalid ? 'err' : terminal.checked ? 'warn' : '';
      hint.textContent = invalid ? '至少选择一个执行渠道。' : terminal.checked
        ? (dsh.checked ? 'DSH 逐次确认。普通终端无交互时禁止执行。' : '仅限交互式终端。DSH 和无人值守脚本禁止执行。')
        : '普通终端禁止执行。由 DSH 启动的脚本仍按 DSH 处理。';
    };
    form.addEventListener('change', update);
    resetEditor(dialog, () => {
      preview.hidden = true;
      button.setAttribute('aria-expanded', 'false');
      update();
    });
  });
}
initChannelEditors();
document.addEventListener('people-page-updated', initChannelEditors);
