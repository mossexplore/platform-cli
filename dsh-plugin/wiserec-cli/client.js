window.__ModuleLoader__.load({
  id: 'dsh-wiserec-cli',
  factory(require) {
    const { createElement, useSyncExternalStore, useEffect, useState, useRef, useLayoutEffect, useMemo, Fragment } = require('react')
    const namespace = 'wiserec.keepalive'
    const colors = new Map([
      ['signed-in', '#4285d4'], ['healthy', '#459a62'], ['expired', '#ce5058'], ['uncertain', '#b88016'],
      ['paused', '#858a96'], ['unchecked', '#858a96'],
      ['login-required', '#858a96'], ['business-required', '#858a96'],
    ])
    const dictionaries = {
      zh: {
        'signed-in': 'WiseRec 已登录，尚未确认保活状态',
        healthy: 'WiseRec 保活正常', expired: 'WiseRec 登录已过期', uncertain: 'WiseRec 保活待确认',
        paused: 'WiseRec 保活已暂停', unchecked: 'WiseRec 保活未检查',
        'login-required': 'WiseRec 等待登录', 'business-required': 'WiseRec 等待选择业务',
        environment: '当前环境', platform: '管理台', tenant: '当前租户', team: '当前团队',
        tenantLevel: '未选择（租户级）', notSelected: '未选择', unbound: '未绑定环境',
        login: '登录状态', valid: '已登录', missing: '未登录', expiredLogin: '已过期', invalid: '登录失效',
        remaining: '剩余有效期', expiredAt: '过期时间', checked: '最近检查', confirmed: '上次保活',
        nextAt: '下次预计保活', retryAt: '下次预计重试', estimate: '（约 {value}后）', soon: '即将检查',
        justNow: '刚刚', ago: '{value}前', minute: '{value} 分钟', hour: '{value} 小时', short: '不到 1 分钟',
        pending: '受控命令等待确认，请进入会话核对', productionPending: '生产环境受控命令等待确认，请进入会话核对',
        stopped: '已手动停止', disabled: '保活已关闭', retry: '等待重试', in_flight: '正在检查',
        bind: '请先连接环境', signin: '请在当前会话中登录', relogin: '请在当前会话中重新登录',
        choose: '请使用 ml business use 选择业务', resume: '会话恢复活动后将自动检查',
      },
      en: {
        'signed-in': 'WiseRec signed in, keepalive not yet verified',
        healthy: 'WiseRec keepalive active', expired: 'WiseRec login expired', uncertain: 'WiseRec keepalive unconfirmed',
        paused: 'WiseRec keepalive paused', unchecked: 'WiseRec keepalive unchecked',
        'login-required': 'WiseRec login required', 'business-required': 'WiseRec business selection required',
        environment: 'Environment', platform: 'Console', tenant: 'Tenant', team: 'Team',
        tenantLevel: 'None (tenant level)', notSelected: 'Not selected', unbound: 'No environment',
        login: 'Login', valid: 'Signed in', missing: 'Signed out', expiredLogin: 'Expired', invalid: 'Session invalid',
        remaining: 'Time left', expiredAt: 'Expired at', checked: 'Last check', confirmed: 'Last renewal',
        nextAt: 'Next renewal', retryAt: 'Next retry', estimate: '(in ~{value})', soon: 'Checking soon',
        justNow: 'Just now', ago: '{value} ago', minute: '{value} min', hour: '{value} hr', short: 'Under 1 min',
        pending: 'Open session to review a controlled command', productionPending: 'Open session to review a production command',
        stopped: 'Stopped manually', disabled: 'Keepalive off', retry: 'Retry pending', in_flight: 'Checking',
        bind: 'Connect an environment first', signin: 'Sign in to this session', relogin: 'Sign in again',
        choose: 'Select a business with ml business use', resume: 'Checks resume on activity',
      },
    }

    function beijing(ms) {
      return new Date(ms + 8 * 60 * 60 * 1000).toISOString().slice(0, 19).replace('T', ' ')
    }
    function duration(ms, t) {
      const minutes = Math.floor(ms / 60000)
      if (!minutes) return t('short')
      const hours = Math.floor(minutes / 60)
      return [hours && t('hour', { value: hours }), minutes % 60 && t('minute', { value: minutes % 60 })]
        .filter(Boolean).join(' ')
    }
    function ago(ms, t) {
      return ms < 60000 ? t('justNow') : t('ago', { value: duration(ms, t) })
    }

    const h = createElement
    const base = '/api/wiserec-cli/confirmations'
    function registerConfirmation(ctx) {
      const subscribers = new Set()
      let ids = new Map()
      const docks = new Set()
      const activeInterval = 200
      const idleInterval = 1500
      const loadingInterval = 100
      function hasRunningDock() {
        for (const dock of docks) {
          if (dock.running) return true
          try {
            if (ctx.sessions?.binding?.(dock.id)?.session?.getSnapshot?.().running) return true
          } catch { /* a disposed session can disappear between renders */ }
        }
        return false
      }
      function subscribe(fn) {
        subscribers.add(fn)
        return () => subscribers.delete(fn)
      }
      function usePending(sessionId) {
        return useSyncExternalStore(subscribe, () => ids.get(sessionId))
      }
      ctx.effect(() => {
        const controller = new AbortController()
        let timer
        async function refresh() {
          const next = new Map()
          try {
            const response = await fetch(base, { cache: 'no-store', signal: AbortSignal.any([controller.signal, AbortSignal.timeout(3000)]) })
            if (response.ok) {
              for (const entry of await response.json()) {
                if (typeof entry === 'string') next.set(entry, 'unknown')
                else next.set(entry.sessionId, entry.risk)
              }
            }
          } catch { /* hide stale cards */ }
          if (controller.signal.aborted) return
          ids = next
          for (const fn of subscribers) fn()
          // During idle time check only local session state, without extra HTTP requests.
          const due = Date.now() + (ids.size ? 500 : idleInterval)
          function tick() {
            const left = due - Date.now()
            if (left <= 0 || hasRunningDock()) return void refresh()
            timer = setTimeout(tick, Math.min(activeInterval, left))
          }
          timer = setTimeout(tick, activeInterval)
        }
        void refresh()
        return () => { controller.abort(); clearTimeout(timer) }
      }, 'WiseRec pending confirmations')

      // Scoped to the active conversation. All external values are React text nodes.
      const pickerStyle = `
        .wr-msg {
          --surface:light-dark(#fff,#22252c);--ink:light-dark(#192337,#f0f3fc);--muted:light-dark(#606f85,#afbbce);
          --line:light-dark(#e3e8f0,#3b404c);--soft:light-dark(#f5f7fb,#2b2f39);
          --accent:light-dark(#275cde,#9ebcff);--tint:light-dark(#edf4ff,#2c3d60);
          container:message-card / inline-size;box-sizing:border-box;width:100%;min-width:0;max-height:80vh;
          max-width:var(--dsh-composer-card-max-width, 100%);margin-inline:auto;
          display:flex;flex-direction:column;overflow:hidden;border:1px solid var(--line);border-radius:18px;
          background:var(--surface);color:var(--ink);box-shadow:0 5px 18px #1423420a,0 1px 3px #14234208;
          font-family:inherit;font-size:14px;line-height:1.55;text-align:left
        }
        .wr-msg *{box-sizing:border-box}
        .wr-msg :is(header,footer,nav,form,.toolbar,.recipient,.reminder,.name,.caption,.state,.member-row){
          display:flex;align-items:center;gap:8px;min-width:0}
        .wr-msg :is(button,select,input){font:inherit;color:inherit;border:0;padding:0;background:none;margin:0}
        .wr-msg :is(button,select){cursor:pointer;white-space:nowrap}
        .wr-msg button{display:inline-flex;align-items:center;justify-content:center;gap:6px;
          font-size:13px;font-weight:500;border-radius:8px;padding:0 12px;min-height:34px}
        .wr-msg button:enabled:hover{background:var(--soft)}
        .wr-msg button:disabled{opacity:.46;cursor:not-allowed}
        .wr-msg :is(button,select,input):focus-visible{outline:2px solid var(--accent);outline-offset:2px}
        .wr-msg svg{flex:none}
        .wr-msg header,.wr-msg footer{flex:none;padding:16px 24px}
        .wr-msg header{gap:10px;padding-block:20px 18px}
        .wr-msg header strong{font-size:17px;font-weight:650;flex:none}
        .wr-msg .brand{color:var(--muted);font-size:13px;border-left:1px solid var(--line);padding-left:11px;
          overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
        .wr-msg .symbol,.wr-msg .avatar{display:inline-grid;place-items:center;flex:none;width:32px;height:32px;
          color:var(--accent);background:var(--tint);border-radius:9px}
        .wr-msg .close{margin-left:auto;min-height:30px;width:30px;padding:0;color:var(--muted)}
        .wr-msg .body{overflow:auto;overscroll-behavior:contain;padding:0 24px 20px}
        .wr-msg .toolbar{gap:16px}
        .wr-msg nav{background:var(--soft);padding:4px;border-radius:11px;gap:1px;flex:none}
        .wr-msg nav button{min-height:34px;padding-inline:16px;font-size:14px;color:var(--muted);border-radius:7px;flex-direction:row-reverse}
        .wr-msg nav button[aria-pressed=true]{background:var(--surface);color:var(--accent);font-weight:600;box-shadow:0 1px 4px #14234222}
        .wr-msg form{margin:0;flex:1;border:1px solid var(--line);border-radius:10px;height:42px;padding:0 4px 0 11px;color:var(--muted)}
        .wr-msg form:focus-within{border-color:var(--accent);box-shadow:0 0 0 2px var(--tint)}
        .wr-msg form input[type=search]{min-width:0;width:100%;flex:1;color:var(--ink);outline:none;appearance:none}
        .wr-msg input::placeholder{color:var(--muted)}
        .wr-msg form button{min-height:26px;color:var(--accent);padding:0 10px;border-radius:6px}
        .wr-msg form input::-webkit-search-cancel-button{display:none}
        .wr-msg form button.clear{color:var(--muted);width:20px;padding:0}
        .wr-msg form button[type=submit]:before{content:"";width:1px;height:14px;background:var(--line);margin-right:4px}
        .wr-msg .list{overflow:auto;max-height:min(323px,48vh);margin-top:12px}
        .wr-msg .list-title{display:flex;align-items:center;gap:6px;margin:22px 0 7px;font-weight:600}
        .wr-msg .list-title small{background:var(--soft);font-size:12px;padding:0 6px;border-radius:6px}
        .wr-msg .list-title + .list{margin-top:0}
        .wr-msg .identity small{display:block;font-size:12px;font-weight:400;line-height:16px}
        .wr-msg .identity .label{min-width:0;flex:1}
        .wr-msg .identity input{height:30px;max-width:210px;width:100%;border:1px solid var(--accent);
          background:var(--surface);border-radius:7px;outline:none;box-shadow:0 0 0 3px var(--tint);padding:0 8px}
        .wr-msg .actions{width:98px;text-align:center;white-space:nowrap}
        .wr-msg .actions button{padding:0;width:35px;color:var(--muted)}
        .wr-msg .actions button:hover,.wr-msg .actions button.save{color:var(--accent)}
        .wr-msg .actions button.remove{color:light-dark(#b63b33,#ff9f94)}
        .wr-msg .actions button:enabled:hover{background:var(--tint)}
        .wr-msg table{border-collapse:separate;border-spacing:0;table-layout:fixed;width:100%;text-align:left;font:inherit}
        .wr-msg th,.wr-msg td{text-align:left;padding:6px;overflow-wrap:anywhere;font-variant-numeric:tabular-nums}
        .wr-msg th{font-weight:500;font-size:12px;color:var(--muted);position:sticky;top:0;background:var(--surface);height:33px;padding-block:4px;z-index:1}
        .wr-msg th:first-child,.wr-msg td:first-child{width:43px;padding-inline:12px 4px;border-radius:9px 0 0 9px}
        .wr-msg th:nth-child(2){width:29%}
        .wr-msg th:nth-child(3){width:20%}
        .wr-msg .groups th:nth-child(2){width:43%}
        .wr-msg .groups th:nth-child(3){width:20%}
        .wr-msg td:last-child{border-radius:0 9px 9px 0}
        .wr-msg td{height:58px;color:var(--muted);font-size:14px}
        .wr-msg .name{font-size:14px;color:var(--ink);font-weight:550;gap:9px}
        .wr-msg .avatar{border-radius:50%;font-size:13px;background:light-dark(#e6edff,#354973);color:light-dark(#365ec4,#c4d6ff)}
        .wr-msg tr:nth-child(3n+2) .avatar{background:light-dark(#dbf4ed,#20473f);color:light-dark(#087564,#9be6d4)}
        .wr-msg tr:nth-child(3n) .avatar{background:light-dark(#f1eaff,#4d376c);color:light-dark(#764cb4,#e2c8ff)}
        .wr-msg .groups .avatar{border-radius:50%}
        .wr-msg tbody tr{cursor:pointer}
        .wr-msg tbody tr:hover td,.wr-msg .member-row:hover{background:var(--soft)}
        .wr-msg tbody tr[aria-selected=true] td{background:var(--tint)}
        .wr-msg tbody tr[aria-selected=true] .name{color:var(--accent)}
        .wr-msg input[type=radio]{appearance:none;cursor:pointer;vertical-align:middle;flex:none;width:16px;height:16px;
          border:1.5px solid light-dark(#adbacd,#8492a9);border-radius:50%}
        .wr-msg input[type=radio]:checked{background:#3065e6;border-color:#3065e6}
        .wr-msg input[type=radio]:checked:after{content:"";display:block;width:4px;height:8px;
          border:solid white;border-width:0 1.7px 1.7px 0;transform:translate(5px,1px) rotate(45deg)}
        .wr-msg small,.wr-msg .caption,.wr-msg .recipient,.wr-msg .reminder,.wr-msg .state{color:var(--muted);font-size:13px}
        .wr-msg .state{justify-content:center;padding:24px 8px;overflow-wrap:anywhere}
        .wr-msg .reminder{margin:10px 0;flex-wrap:wrap}
        .wr-msg select{background:var(--soft);color:var(--ink);border-radius:7px;padding:5px 8px}
        .wr-msg .warning{color:light-dark(#ad4d11,#ffbc80)}
        .wr-msg .member-row{cursor:pointer;padding:7px;border-radius:8px;overflow-wrap:anywhere}
        .wr-msg .preview{margin-top:16px;background:var(--soft);border-radius:12px;padding:13px 16px;min-height:62px}
        .wr-msg .attachment{display:flex;align-items:center;gap:10px;overflow-wrap:anywhere;white-space:pre-wrap}
        .wr-msg .preview .symbol{background:var(--surface)}
        .wr-msg .preview .copy{flex:1;min-width:0}
        .wr-msg .caption{gap:6px;font-weight:500;font-size:12px;margin-bottom:5px}
        .wr-msg .text{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.6;overflow:auto}
        .wr-msg .link{color:var(--accent);min-height:26px;padding:0;margin:5px 14px 0 0}
        .wr-msg footer{border-top:1px solid var(--line);justify-content:flex-end}
        .wr-msg .recipient{flex:1;overflow-wrap:anywhere;gap:6px;flex-wrap:wrap;line-height:1.35}
        .wr-msg .recipient strong{color:var(--ink);font-weight:600;max-height:3em;overflow:auto}
        .wr-msg footer .primary{background:#2e62df;color:white;min-height:40px;padding:0 19px;font-size:14px;font-weight:600;flex-direction:row-reverse}
        .wr-msg footer .primary:enabled:hover{background:#204fc5}
        @container message-card (max-width:570px){
          .wr-msg header,.wr-msg footer,.wr-msg .body{padding-inline:13px}
          .wr-msg .toolbar{flex-direction:column;align-items:stretch;gap:9px}
          .wr-msg .toolbar form{flex:none}
          .wr-msg nav button{flex:1}
          .wr-msg table,.wr-msg tbody{display:block}
          .wr-msg thead{position:absolute;clip-path:inset(100%);width:1px;height:1px;overflow:hidden;white-space:nowrap}
          .wr-msg tbody tr{display:grid;grid-template-columns:30px minmax(0,1fr) minmax(74px,32%);align-items:center;
            padding:8px 6px;border-radius:9px;gap:3px 6px}
          .wr-msg tbody tr:hover{background:var(--soft)}
          .wr-msg tbody tr[aria-selected=true]{background:var(--tint)}
          .wr-msg tbody tr td,.wr-msg tbody tr:hover td,.wr-msg tbody tr[aria-selected=true] td{padding:0;background:transparent}
          .wr-msg td:first-child{width:auto;padding:0;grid-column:1;grid-row:1/3;text-align:center}
          .wr-msg td.identity{grid-column:2;grid-row:1}
          .wr-msg td.account{grid-column:3;grid-row:1;text-align:right;font-size:12px}
          .wr-msg td{height:auto}
          .wr-msg td.detail{grid-column:2/4;grid-row:2;font-size:12px}
          .wr-msg tr:has(.actions) td.detail{grid-column:2}
          .wr-msg td.actions{grid-column:3;grid-row:2;text-align:right;width:auto}
          .wr-msg td.actions button{min-height:28px}
          .wr-msg .groups td.detail:before{content:"群主 · "}
          .wr-msg .avatar{display:none}
          .wr-msg footer{flex-wrap:wrap;gap:6px}
          .wr-msg .recipient{flex-basis:100%}
        }
        @media (forced-colors:active){.wr-msg input[type=radio]{appearance:auto}.wr-msg input[type=radio]:after{display:none}}
      `
      const paths = {
        edit: 'M4 16 16 4q1.5-1.5 3 0l1 1q1.5 1.5 0 3L8 20l-5 1 1-5ZM14 6l4 4',
        remove: 'M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7',
        file: 'M14 3H6a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8l-5-5ZM14 3v6h5M9 13h6M9 17h4',
        image: 'M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2ZM3 17l5-5 4 4 4-5 5 6M14 9h.1',
        send: 'M21 3 3 10.5l7.5 3L13.5 21 21 3ZM10.5 13.5 21 3',
        person: 'M16 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0ZM4 21v-1a6 6 0 0 1 6-6h4a6 6 0 0 1 6 6v1',
        group: 'M13 8a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0ZM2 20v-1a5 5 0 0 1 5-5h5a5 5 0 0 1 5 5v1M16 5a3.5 3.5 0 0 1 0 6.5M18 14a5 5 0 0 1 4 5v1',
        search: 'M17 10.5a6.5 6.5 0 1 1-13 0 6.5 6.5 0 1 1 13 0ZM16 16l5 5',
        close: 'M6 6l12 12M18 6 6 18',
        text: 'M5 4h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H9l-6 4V6a2 2 0 0 1 2-2ZM7 9h10M7 13h6',
      }
      const icon = (name, size = 16) => h('svg', { 'aria-hidden': true, width: size, height: size, viewBox: '0 0 24 24',
        fill: 'none', stroke: 'currentColor', strokeWidth: 1.8, strokeLinecap: 'round', strokeLinejoin: 'round' },
      h('path', { d: paths[name] }))
      function Preview({ text }) {
        const ref = useRef(null)
        const [expanded, expand] = useState(false)
        const [long, setLong] = useState(false)
        const [copy, setCopy] = useState('复制全文')
        useLayoutEffect(() => {
          const el = ref.current
          const measure = () => setLong(el.scrollHeight > parseFloat(getComputedStyle(el).lineHeight) * 4 + 1)
          const observer = new ResizeObserver(measure)
          observer.observe(el)
          measure()
          return () => observer.disconnect()
        }, [text])
        async function copyFull() {
          try { await navigator.clipboard.writeText(text); setCopy('已复制') }
          catch { setCopy('请手动复制') }
        }
        return h('div', { className: 'preview attachment', 'aria-label': '消息预览' },
          h('span', { className: 'symbol' }, icon('text', 18)), h('div', { className: 'copy' },
          h('div', { className: 'text', ref, style: expanded ? { maxHeight: 280 } : { maxHeight: '6.4em', overflow: 'hidden' } }, text),
          long && h(Fragment, null, h('button', { className: 'link', 'aria-expanded': expanded, onClick: () => expand(!expanded) }, expanded ? '收起' : '展开全文'),
            h('button', { className: 'link', onClick: copyFull }, copy))))
      }

      const defaultRows = 10
      function MessageCard({ item, refresh }) {
        const q = item.query
        const sending = q.mode === 'send'
        const compose = q.mode === 'compose'
        const [reminder, remind] = useState('none')
        const [memberKey, setMemberKey] = useState('')
        const [member, setMember] = useState('')
        const [memberDirty, setMemberDirty] = useState(true)
        function clearReminder() {
          remind('none')
          setMemberKey('')
          setMember('')
          setMemberDirty(true)
        }
        const [chosenKind, setKind] = useState(null)
        const kind = chosenKind || q.kind
        const [editing, setEditing] = useState(null)
        const [remark, setRemark] = useState('')
        const [keyword, setKeyword] = useState(q.keyword)
        const [picked, select] = useState(null)
        const choice = picked ?? q.initialChoice ?? ''
        const [dirty, setDirty] = useState(false)
        const [failure, fail] = useState(false)
        const [done, finish] = useState(false)
        const [pending, setPending] = useState(null)
        const lock = useRef(false)
        const edits = useRef(0)
        const group = kind === 'group'
        const title = compose ? '发送消息' : sending ? '确认发送' : q.mode === 'pick' ? '选择接收对象' : group ? '选择群组' : '选择联系人'
        const current = !dirty && q.kind === kind && keyword.trim() === q.keyword
        const local = compose && q.saved && (!q.online || !current)
        const visible = !q.busy && !q.prompt && !pending && (local || current)
        function filter(saved, value) {
          const key = value.trim().toLowerCase()
          if (!key) return saved.slice(0, defaultRows)
          return saved.filter(r => [r.remark, ...r.cells.slice(0, 2)].some(v => v.toLowerCase().includes(key)))
        }
        const rows = local ? filter(q.saved[kind], keyword) : q.rows
        function edit(nextKind, next) {
          clearReminder()
          setEditing(null)
          edits.current++
          setDirty(true)
          setKind(nextKind)
          setKeyword(next)
          const matches = next.trim() && q.saved ? filter(q.saved[nextKind], next) : []
          select(matches.length === 1 ? matches[0].choiceId : '')
        }
        useEffect(() => {
          if (pending && !q.busy && q.revision > pending.revision) {
            lock.current = false
            setDirty(edits.current !== pending.edits)
            setPending(null)
          }
        }, [q.revision, pending])
        async function respond(action) {
          if (done || failure || (lock.current && action !== 'cancel')) return
          if (action === 'search' && (!keyword.trim() || keyword.trim().startsWith('-'))) return
          lock.current = true
          const managing = action === 'rename' || action === 'remove'
          if (managing || (compose && action === 'confirm') || ['search','member','install','login'].includes(action)) {
            if (managing) {
              setEditing(null)
              setKeyword('')
            }
            if (action === 'search') { setEditing(null); select(''); clearReminder() }
            if (action === 'member') { setMember(''); setMemberDirty(false) }
            setPending({ revision: q.revision, edits: edits.current })
          } else finish(true)
          const { sessionId, confirmationId, nonce } = item
          try {
            const res = await fetch(base + '/message', {
              method: 'POST', headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ sessionId, confirmationId, nonce, revision: q.revision, action,
                ...(compose && ['confirm', 'member'].includes(action) ? { kind } : {}),
                ...(managing ? { kind, choiceId: editing.id } : {}),
                ...(action === 'rename' ? { remark } : {}),
                ...(action === 'search' ? { keyword: keyword.trim(), kind } : {}),
                ...(action === 'select' ? { choiceId: choice } : {}),
                ...(action === 'member' ? { choiceId: choice, keyword: memberKey.trim() } : {}),
                ...(compose && action === 'confirm' ? { choiceId: choice, all: reminder === 'all',
                  memberId: reminder === 'one' ? member : '' } : {}) }),
              signal: AbortSignal.timeout(5000),
            })
            if (res.ok && compose) refresh?.()
            if (!res.ok && action === 'cancel' && res.status === 403) {
              // A search may have completed between the last poll and cancellation.
              const next = await fetch(base + '/detail?sessionId=' + encodeURIComponent(sessionId), {
                cache: 'no-store', signal: AbortSignal.timeout(3000),
              }).then(r => r.json())
              if (next?.confirmationId === confirmationId) {
                const retry = await fetch(base + '/message', {
                  method: 'POST', headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify({ sessionId, confirmationId, nonce: next.nonce, revision: next.query.revision, action }),
                  signal: AbortSignal.timeout(3000),
                })
                if (!retry.ok) fail(true)
              }
            } else if (!res.ok) fail(true)
          } catch { fail(true) }
        }
        if (failure) return h('div', { role: 'alert' }, '交互结果未确认，请核对 CLI 输出，不要重复发送')
        if (done || Date.now() >= item.expiresAt) return null
        const cancel = () => respond('cancel')
        const headings = group ? ['群名','群号','群主'] : ['姓名','账号','部门']
        if (local) { headings[0] += ' / 备注'; headings.push('操作') }
        function choose(value) {
          if (value !== choice) clearReminder()
          select(value)
        }
        const selected = visible && rows.find(row => choice && row.choiceId === choice)
        const nameIndex = group ? 1 : 0
        const accountIndex = group ? 0 : 1
        function manage(row, action) {
          select('')
          clearReminder()
          setRemark(row.remark)
          setEditing({ id: row.choiceId, action })
        }
        function actions(row, active) {
          const button = (label, content, click, style) => h('button', {
            type: 'button', title: label, 'aria-label': label, onClick: click, className: style,
          }, content)
          return h('td', { className: 'actions', onClick: e => e.stopPropagation() }, active
            ? h(Fragment, null,
              editing.action === 'rename'
                ? button('保存备注', '保存', () => respond('rename'), 'save')
                : button('确认移除', '移除', () => respond('remove'), 'remove'),
              button('取消编辑', icon('close'), () => setEditing(null)))
            : h(Fragment, null,
              button('编辑备注', icon('edit'), () => manage(row, 'rename')),
              button('从常用列表移除', icon('remove'), () => manage(row, 'remove'))))
        }
        function resultRow(row, i) {
          const { choiceId, cells, remark: alias } = row
          const active = editing?.id === choiceId
          const name = cells[nameIndex] || '未提供'
          const rename = active && editing.action === 'rename'
          return h('tr', { key: choiceId || i, 'aria-selected': !!choiceId && choiceId === choice,
            onClick: () => !editing && choiceId && choose(choiceId) },
            h('td', null, h('input', { type: 'radio', name: item.confirmationId, 'aria-label': [alias,...cells].filter(Boolean).join(' '),
              disabled: !choiceId || !!editing, checked: !!choiceId && choiceId === choice, onChange: () => choose(choiceId) })),
            h('td', { className: 'identity' }, h('div', { className: 'name' },
              h('span', { className: 'avatar', 'aria-hidden': true }, group ? icon('group', 18) : Array.from(name)[0]),
              h('div', { className: 'label' }, rename ? h('input', { value: remark, 'aria-label': '本地备注', autoFocus: true,
                maxLength: 128, placeholder: '清空恢复原名', onChange: e => setRemark(e.target.value),
                onKeyDown(e) {
                  if (e.key === 'Enter' && !e.nativeEvent.isComposing) { e.preventDefault(); respond('rename') }
                } }) : alias || name, (alias || rename) && h('small', null, name)))),
            h('td', { className: 'account' }, cells[accountIndex] || '未提供'),
            h('td', { className: 'detail' }, cells[2] || '未提供'), local && actions(row, active))
        }
        const results = visible && rows.length > 0
          ? h('table', { className: group ? 'groups' : 'people' }, h('thead', null, h('tr', null, h('th', { 'aria-label': '选择' }),
            ...headings.map(name => h('th', { key: name, className: name === '操作' ? 'actions' : '' }, name)))),
          h('tbody', null, ...rows.map(resultRow)))
          : h('div', { className: 'state', role: 'status' }, icon('search'), q.busy || q.prompt ? q.busy || q.error :
            pending ? '正在处理…' : local ? keyword.trim() ? '没有匹配的常用对象，请点击在线搜索' : '暂无常用对象，请输入关键词在线搜索' :
              (visible && q.error) || '请输入关键词并搜索')
        return h('div', { style: { width: '100%', minWidth: 0, boxSizing: 'border-box',
          paddingInline: 'var(--dsh-composer-side-clearance, 0px)' } },
        h('section', { className: 'wr-msg', 'aria-label': (q.tool || '') + ' ' + title,
          onKeyDown: e => {
            e.stopPropagation()
            if (e.key === 'Escape' && !e.nativeEvent.isComposing) editing ? setEditing(null) : cancel()
          } },
          h('style', null, pickerStyle),
          h('header', null, h('span', { className: 'symbol' }, icon('send', 18)), h('strong', null, title),
            q.tool && h('span', { className: 'brand', title: q.tool }, q.tool),
            h('button', { className: 'close', onClick: cancel, 'aria-label': '关闭' }, icon('close', 18))),
          h('div', { className: 'body' }, sending
            ? h(Fragment, null, h('strong', null, group ? '接收群号　' : '接收账号　', q.target),
              q.at && h('div', null, '提醒成员　', q.at),
              q.all && h('div', { role: 'alert', className: 'warning' }, '将提醒群内所有成员'))
            : h(Fragment, null,
              h('div', { className: 'toolbar' },
                (compose || q.mode === 'pick') && h('nav', null, ...['person','group'].map(k =>
                  h('button', { key: k, 'aria-pressed': k === kind, onClick: () => k !== kind && edit(k, '') }, k === 'group' ? '群组' : '联系人', icon(k)))),
                h('form', { onSubmit: e => { e.preventDefault(); e.stopPropagation(); if (!q.busy && !q.prompt) respond('search') } },
                  icon('search', 17), h('input', { type: 'search', value: keyword, 'aria-label': '关键词', placeholder: compose ? (group ? '搜索群名、备注或群号' : '搜索姓名、备注或账号') : group ? '搜索群组' : '搜索联系人',
                    onKeyDown: e => { if (e.key === 'Enter' && e.nativeEvent.isComposing) e.preventDefault() },
                    onChange: e => edit(kind, e.target.value) }),
                  keyword && h('button', { type: 'button', className: 'clear', 'aria-label': '清空关键词',
                    onClick: () => edit(kind, '') }, icon('close', 14)),
                  h('button', { type: 'submit', disabled: !!pending || !!q.busy || !!q.prompt || !keyword.trim() || keyword.trim().startsWith('-') }, visible && !local && q.error && !q.prompt && !q.rows.length ? '重新搜索' : compose ? '在线搜索' : '搜索'))),
              q.cacheError && h('small', { role: 'alert', className: 'warning' }, q.cacheError),
              compose && visible && h('div', { className: 'list-title' }, local ? group ? '常用群组' : '常用联系人' : '在线搜索结果',
                h('small', null, rows.length)),
              h('div', { className: 'list' }, results),
              visible && !local && q.more && h('small', null, '仅显示部分候选，请缩小搜索范围'),
              compose && !q.attachmentType && selected && group && h('div', null,
                h('label', { className: 'reminder' }, '群内提醒', h('select', { value: reminder, onChange: e => {
                  clearReminder()
                  remind(e.target.value)
                } }, h('option', { value: 'none' }, '不提醒'), h('option', { value: 'one' }, '指定成员'),
                h('option', { value: 'all' }, '所有人'))),
                reminder === 'all' && h('strong', { role: 'alert' }, ' 将提醒群内所有成员'),
                reminder === 'one' && h(Fragment, null,
                  h('form', { onSubmit: e => { e.preventDefault(); e.stopPropagation(); respond('member') } },
                    h('input', { type: 'search', placeholder: '搜索提醒对象', 'aria-label': '搜索提醒对象', value: memberKey,
                      onKeyDown: e => { if (e.key === 'Enter' && e.nativeEvent.isComposing) e.preventDefault() },
                      onChange: e => { setMemberKey(e.target.value); setMember(''); setMemberDirty(true) } }),
                    h('button', { type: 'submit', disabled: !memberKey.trim() || memberKey.trim().startsWith('-') }, '查找成员')),
                  !memberDirty && h('small', { role: 'status' }, q.error || '请核对成员身份，搜索无法验证群成员关系'),
                  ...(!memberDirty && q.members || []).map(r => h('div', { key: r.choiceId }, h('label', { className: 'member-row' },
                    h('input', { type: 'radio', name: 'member-' + item.confirmationId, checked: member === r.choiceId,
                      onChange: () => setMember(r.choiceId) }), r.cells.join(' · '))))))),

          q.attachmentType
            ? h('div', { className: 'preview attachment' },
              h('span', { className: 'symbol' }, icon(q.attachmentType, 18)),
              h('span', { 'aria-label': q.attachmentType === 'image' ? '图片' : '文件' }, q.attachmentName))
            : q.text && h(Preview, { text: q.text })),
          h('footer', null,
            q.checkingAttachment && h('small', { role: 'status' }, '正在核对附件…'),
            editing && h('div', { className: 'recipient', role: 'status' }, editing.action === 'rename'
              ? group ? '编辑本地备注，原群名保持不变' : '编辑本地备注，原姓名保持不变'
              : '确认从常用列表移除？仅删除本地记录。'),
            selected && h('div', { className: 'recipient', 'aria-live': 'polite' }, compose ? '发送给' : '已选择',
              h('strong', null, selected.remark || selected.cells[nameIndex]), selected.cells[accountIndex]),
            h('button', { onClick: cancel }, '取消'),
            q.prompt ? h('button', { className: 'primary', onClick: () => respond(q.prompt) },
              q.prompt === 'install' ? '同意安装' : '打开登录窗口') :
            h('button', { className: 'primary', disabled: !sending && (!selected || !!q.checkingAttachment || !!editing || (reminder === 'one' && !member)),
              onClick: () => respond(sending || compose ? 'confirm' : 'select') }, sending || compose ? '确认发送' : '确认选择', (sending || compose) && icon('send', 15)))))
      }

      function Card({ sessionId, renderFactorySlot }) {
        const [item, setItem] = useState(null)
        const loadNow = useRef(null)
        useEffect(() => {
          let timer, loading = false, again = false
          const controller = new AbortController()
          async function load() {
            if (loading) { again = true; return }
            clearTimeout(timer)
            loading = true
            let detail = null
            try {
              const response = await fetch(base + '/detail?sessionId=' + encodeURIComponent(sessionId), {
                cache: 'no-store', signal: AbortSignal.any([controller.signal, AbortSignal.timeout(3000)]),
              })
              if (response.ok) detail = await response.json()
            } catch { /* no usable detail */ }
            if (controller.signal.aborted) return
            setItem(previous => {
              if (detail?.sessionId !== sessionId) return null
              return previous?.confirmationId === detail.confirmationId && previous.nonce === detail.nonce &&
                previous.query?.checkingAttachment === detail.query?.checkingAttachment ? previous : detail
            })
            loading = false
            const fast = detail?.query?.busy || detail?.query?.checkingAttachment
            timer = setTimeout(load, again ? 0 : fast ? loadingInterval : 1000)
            again = false
          }
          loadNow.current = load
          void load()
          return () => { loadNow.current = null; controller.abort(); clearTimeout(timer) }
        }, [sessionId])
        if (item?.sessionId === sessionId && item.query?.protocol === 'dsh-message-v1') {
          return h(MessageCard, { key: item.confirmationId + (item.query.reset ? '-login' : ''), item, refresh: () => loadNow.current?.() })
        }
        return item?.sessionId === sessionId ? h(Decision, { key: item.confirmationId, item, renderFactorySlot }) : null
      }

      // Use the native scroll body's content width, not the window or a character limit.
      // Measure the actual themed tags and code before paint, also after resizing.
      function Fitted({ children }) {
        const ref = useRef(null)
        const [width, setWidth] = useState(null)
        useLayoutEffect(() => {
          const body = ref.current.closest('[data-approval-scroll]')
          if (!body) return setWidth(0)
          const observer = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width))
          observer.observe(body)
          return () => observer.disconnect()
        }, [])
        return h('span', { ref }, width !== null && h(Measured, { key: width, width, children }))
      }

      function Measured({ width, children }) {
        const ref = useRef(null)
        const [sizes, setSizes] = useState(null)
        useLayoutEffect(() => {
          setSizes(Array.from(ref.current.children, el => el.getBoundingClientRect().width))
        }, [])
        return h('span', { ref }, children(width, sizes))
      }

      // A wbr is a soft break: copying the command never inserts a newline.
      function wrapToken(text) {
        return Array.from(text, (char, i) => h(Fragment, { key: i }, i ? h('wbr') : null, char))
      }

      function Heading({ query }) {
        const { Tag } = require('@deepseek-ai/dsh-client-ui-primitives/client')
        const labels = [query.environment + '环境', (query.tenant || query.businessId) + '租户']
        return h(Fragment, null, wrapToken(query.summary), ' ', h(Fitted, null, (width, sizes) => {
          const tags = labels.map((text, i) => sizes && sizes[i * 2] > width
            ? h('bdi', { key: i }, wrapToken(text))
            : h(Tag, { key: i, tone: i ? 'info' : query.tone }, text))
          if (!sizes) return [tags[0], h('nobr', { key: 'gap' }, ' '), tags[1]]
          const together = sizes.reduce((a, b) => a + b, 0) <= width
          if (together) return h('nobr', null, tags[0], ' ', tags[1])
          return h(Fragment, null, sizes[0] > width && h('br'), tags[0], h('br'), tags[1])
        }))
      }

      function Command({ parts }) {
        const label = '将执行如下CLI命令： '
        return h(Fitted, null, (width, sizes) => {
          if (!sizes) return [
            h('nobr', { key: 'label' }, label, h('code', null, parts.join(' '))),
            ...parts.map((part, i) => h('nobr', { key: i }, h('code', null, part))),
          ]
          return h(Fragment, null, label, sizes[0] > width && h('br'),
            h('code', { dir: 'ltr' }, parts.map((part, i) => h(Fragment, { key: i },
              i ? ' ' : null, sizes[i + 1] > width ? wrapToken(part) : h('nobr', null, part)))))
        })
      }

      function Scope({ query }) {
        const { target, impact, items } = query
        return h(Fragment, null,
          h(Command, { parts: query.command }),
          target && h('div', null, '操作对象：', h('code', null, wrapToken(target))),
          impact && h('div', null, '影响范围：', wrapToken(impact)),
          items.length > 0 && h('ol', null, items.map((text, i) =>
            h('li', { key: i }, h('code', null, wrapToken(text))))))
      }

      function Decision({ item, renderFactorySlot }) {
        const q = item.query
        const title = useMemo(() => h(Heading, { query: q }), [q])
        const description = useMemo(() => q.target || q.impact || q.items?.length
          ? h(Scope, { query: q }) : h(Command, { parts: q.command }), [q])
        const submitted = useRef(false)
        const mounted = useRef(true)
        const [readyAt] = useState(() => Date.now() + (/^(?:prod|product|production)(?:$|[-_.])/i.test(q.environment)
          || q.risk === 'production' || ['danger', 'warning'].includes(q.tone) ? 500 : 0))
        const [now, tick] = useState(Date.now)
        const [failed, fail] = useState(false)
        useEffect(() => {
          mounted.current = true
          const clock = setInterval(() => tick(Date.now()), 500)
          return () => { mounted.current = false; clearInterval(clock) }
        }, [])
        const canAnswer = () => mounted.current && !submitted.current && Date.now() < item.expiresAt
        async function decide(decision) {
          if (!canAnswer()) return
          // Native card releases its pending latch on a rejected callback.
          if (decision === 'approved' && Date.now() < readyAt) throw Error('Approval cooling down')
          submitted.current = true
          const { sessionId, confirmationId, nonce } = item
          try {
            const response = await fetch(base + '/decide', {
              method: 'POST', headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ sessionId, confirmationId, nonce, decision }),
              signal: AbortSignal.timeout(4000),
            })
            if (!response.ok) fail(true)
          } catch { fail(true) }
        }
        if (now >= item.expiresAt) return null
        if (failed) return h('div', { role: 'alert' }, '提交失败，请查看 CLI 输出')
        // rc.4 renders title and description as React children. Keep markup local:
        // all query values are plain text, never HTML or executable shell input.
        return h('div', {
          // The native card maps Enter in its scroll area to allow. Require
          // intentional button activation while reviewing or copying the command.
          onKeyDownCapture(event) {
            if (event.key === 'Enter' && !event.target.closest('button')) event.stopPropagation()
          },
        }, renderFactorySlot('conversation.approval.card', {
          requestKey: item.confirmationId,
          title, description,
          allowLabel: '仅允许本次',
          rejectCountdown: { remainingMs: item.expiresAt - now, onClear() {} },
          canAnswer, onAllow: () => decide('approved'), onReject: () => decide('rejected'),
        }))
      }
      function Dock({ sessionId, renderFactorySlot, session }) {
        useEffect(() => {
          const dock = { id: sessionId, running: session?.running }
          docks.add(dock)
          return () => docks.delete(dock)
        }, [sessionId, session?.running])
        return usePending(sessionId) ? h(Card, { key: sessionId, sessionId, renderFactorySlot }) : null
      }
      const name = 'conversation.input.dock'
      ctx.slots.inject(name, () => ctx.slots.register({ name, id: 'wiserec.confirm', order: 15 }, Dock))
      return usePending
    }

    const loginPath = '/api/wiserec-cli/login'
    async function loginRequest(sessionId, action, data, signal) {
      const response = await fetch(loginPath, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action, sessionId, ...data }),
        signal: AbortSignal.any([signal, AbortSignal.timeout(action === 'list' ? 35000 : 16000)]),
      })
      if (!response.ok) {
        if (response.status === 409) {
          const body = await response.json().catch(() => null)
          throw new Error(body?.busy ? 'busy' : 'stale')
        }
        throw new Error('unavailable')
      }
      return response.json()
    }

    const loginStyle = `
      dialog.wr-login::backdrop {background:rgba(14,20,33,.34);backdrop-filter:blur(3px)}
      dialog.wr-login[open] {display:flex;flex-direction:column;position:fixed;inset:0;margin:auto;
        box-sizing:border-box;border:none;border-radius:18px;overflow:hidden;pointer-events:auto;
        background:var(--dsw-alias-bg-layer-2,Canvas);box-shadow:0 14px 38px #10192e29;
        max-width:calc(100vw - 40px);max-height:calc(100dvh - 48px);-webkit-app-region:no-drag}

      [role=dialog].wr-login {
        --wr-edge:var(--dsw-alias-border-l2,#8883); --wr-muted:var(--dsw-alias-label-secondary,#747986);
        --wr-wash:var(--dsw-alias-interactive-bg-hover,#85899512); --wr-blue:#456cf8;
        width:min(720px,100%); padding:0 22px; gap:0; container-type:inline-size;
        color:var(--dsw-alias-label-primary,inherit); font-size:14px; line-height:1.5;
      }
      .wr-login * {box-sizing:border-box}
      .wr-login header,.wr-login footer,.wr-login button,.wr-login .wr-icon {
        display:flex; align-items:center; gap:10px; flex:none
      }
      .wr-login header {height:76px;font-size:18px;font-weight:600}
      .wr-login .wr-icon {width:36px;height:36px;border-radius:11px;justify-content:center;
        background:#557aff1a;color:color-mix(in srgb,var(--wr-blue) 80%,currentColor)}
      .wr-login button,.wr-login-trigger {font:inherit;font-size:14px;font-weight:500;cursor:pointer;
        background:transparent;color:inherit;border:1px solid var(--wr-edge,#8884);border-radius:9px;
        height:36px;padding:0 19px;justify-content:center}
      .wr-login-trigger {display:inline-flex;align-items:center;gap:5px;white-space:nowrap;
        height:28px;padding:0 9px;font-size:13px;-webkit-app-region:no-drag}
      .wr-login button:enabled:hover,.wr-login-trigger:enabled:hover {background:var(--dsw-alias-interactive-bg-hover,#85899518)}
      .wr-login .wr-close {margin-left:auto;width:32px;padding:0;border:0;color:var(--wr-muted)}
      .wr-login button.wr-go {background:var(--wr-blue);color:#fff;min-width:84px;border:none}
      .wr-login button.wr-go:enabled:hover {background:#385ee0}
      .wr-login button:disabled,.wr-login-trigger:disabled {opacity:.45;cursor:default}
      .wr-login .wr-list {overflow:auto;min-height:0;overscroll-behavior:contain;scroll-padding-top:38px}
      .wr-login .wr-grid {display:grid;grid-template-columns:22px 16% 20% 18% minmax(0,1fr);align-items:center;
        gap:6px;padding:0 12px;overflow-wrap:anywhere}
      .wr-login .wr-head {position:sticky;top:0;z-index:1;height:37px;font-size:12px;font-weight:500;
        background:linear-gradient(var(--wr-wash),var(--wr-wash)),var(--dsw-alias-bg-layer-2,Canvas);
        color:var(--wr-muted);border-radius:8px}
      .wr-login label.wr-grid {min-height:53px;cursor:pointer;border-bottom:1px solid var(--wr-edge);padding-block:10px}
      .wr-login label:hover {background:var(--wr-wash);border-radius:8px}
      .wr-login label:has(:checked) {background:#456cf81a;box-shadow:inset 0 0 0 1px var(--wr-blue);border-radius:8px}
      .wr-login input {width:16px;height:16px;margin:0;appearance:none;border:1.4px solid #949cae;
        border-radius:50%;cursor:pointer;background:var(--dsw-alias-bg-layer-2,Canvas)}
      .wr-login input:checked {border:5px solid var(--wr-blue)}
      .wr-login b {font-weight:550}
      .wr-login .wr-env-danger {color:color-mix(in srgb,#e5484d 80%,currentColor);font-weight:550}
      .wr-login .wr-env-warning {color:color-mix(in srgb,#e07b15 82%,currentColor);font-weight:550}
      .wr-login .wr-env-success {color:color-mix(in srgb,#2e9e5b 80%,currentColor);font-weight:550}
      .wr-login .wr-env-info {color:color-mix(in srgb,#3d75f5 80%,currentColor);font-weight:550}
      .wr-login small {min-width:0;white-space:normal;word-break:normal;overflow-wrap:anywhere;hyphens:none;
        font:12.5px/1.55 ui-monospace,Consolas,monospace;color:color-mix(in srgb,currentColor 70%,var(--wr-muted))}
      .wr-login em {font-weight:500;line-height:22px;font-size:12px;font-style:normal;justify-self:start;
        padding:2px 7px;border-radius:6px;background:#527bff1a;color:color-mix(in srgb,#557eff 62%,currentColor)}
      .wr-login em.wr-rec {background:#9463ee1a;color:color-mix(in srgb,#955aea 64%,currentColor)}
      .wr-login footer {height:76px;justify-content:flex-end}
      [role=dialog].wr-login.wr-dense {width:min(860px,100%)}
      .wr-login.wr-dense header,.wr-login.wr-dense footer {height:56px}
      .wr-login.wr-dense label.wr-grid {min-height:clamp(32px,calc((100vh - 275px) / 15),53px);padding-block:2px}
      .wr-login .wr-busy {display:flex;align-items:center;gap:8px;margin-right:auto;min-width:0;
        font-size:14px;color:var(--wr-muted)}
      .wr-login .wr-mini-spin {width:15px;height:15px;flex:none;border-radius:50%;
        border:1.8px solid color-mix(in srgb,var(--wr-blue) 22%,transparent);
        border-top-color:var(--wr-blue);animation:wr-spin .9s linear infinite}
      .wr-login .wr-info {padding:32px 6px;text-align:center;overflow:auto;overflow-wrap:anywhere}
      .wr-login .wr-info p {margin:8px 0 0;color:var(--wr-muted);font-size:13px}
      .wr-login .wr-spin {margin:0 auto 14px;width:28px;height:28px;border:3px solid #456cf82a;
        border-top-color:var(--wr-blue);border-radius:50%;animation:wr-spin 1s linear infinite}
      @keyframes wr-spin {to{transform:rotate(360deg)}}
      @container(max-width:570px){
        .wr-login .wr-grid {padding-inline:5px;grid-template-columns:20px 70px 90px 86px minmax(0,1fr);font-size:12px;gap:4px}
        .wr-login em {font-size:11px;padding:2px 4px}
      }
      @container(max-width:445px){
        .wr-login .wr-head {display:none}
        .wr-login label.wr-grid {grid-template-columns:20px 1fr auto;gap:3px 6px}
        .wr-login input {grid-row:1/3}
        .wr-login b {grid-area:2/2;color:var(--wr-muted)}
        .wr-login label span {font-size:14px}
        .wr-login em {justify-self:end}
        .wr-login small {grid-area:3/2/4/4;font-size:12px}
        .wr-login header,.wr-login footer {height:64px}
        .wr-login button {padding:0 12px}
      }
    `
    function sparkles(size) {
      return h('svg', { width: size, height: size, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
        strokeWidth: 1.8, strokeLinecap: 'round', strokeLinejoin: 'round', 'aria-hidden': true },
      h('path', { d: 'M10.2 5.4Q11.26 11.94 17.8 13Q11.26 14.06 10.2 20.6Q9.14 14.06 2.6 13Q9.14 11.94 10.2 5.4Z' }),
      h('path', { d: 'M18.6 2.5Q19.06 5.34 21.9 5.8Q19.06 6.26 18.6 9.1Q18.14 6.26 15.3 5.8Q18.14 5.34 18.6 2.5Z',
        fill: 'currentColor', stroke: 'none' }))
    }

    const titles = { tenant: '选择租户', team: '选择团队', environment: '切换环境', upgrade: '确认升级 CLI' }
    const columns = {
      tenant: ['租户 ID', '租户名', '部门名', '部门 ID'],
      team: ['团队 ID', '团队名', '所属租户', '所属部门'],
    }

    function LoginTable({ kind, choices, selected, select, connect, busy }) {
      const list = useRef(null)
      useLayoutEffect(() => {
        const box = list.current
        const target = box.querySelector('input:checked') || box.querySelector('input')
        target?.focus()
        if (target?.checked) target.closest('label')?.scrollIntoView?.({ block: 'nearest' })
        if (choices.length <= 15) return
        // A fixed pixel cap would cut through wrapped addresses. Measure the header and 15 actual rows.
        const rows = Array.from(box.children).slice(0, 16)
        const fit = () => {
          const height = rows.reduce((total, row) => total + row.getBoundingClientRect().height, 0)
          box.style.maxHeight = Math.ceil(height) + 'px'
        }
        const observer = new ResizeObserver(fit)
        rows.forEach(row => observer.observe(row))
        fit()
        return () => observer.disconnect()
      }, [choices])
      return h('div', { ref: list, className: 'wr-list', role: 'radiogroup', 'aria-label': titles[kind] || '选择 WiseMLOps 环境',
        onKeyDown(e) {
          if (e.key === 'Enter' && !e.nativeEvent.isComposing && selected && !busy) {
            e.preventDefault()
            connect(selected)
          }
        } },
      h('div', { className: 'wr-grid wr-head', 'aria-hidden': true },
        ...['', ...(columns[kind] || ['环境标识', '环境名', '管理台类型', '管理台地址'])].map(text => h('span', { key: text }, text))),
      choices.map(row => h('label', { className: 'wr-grid', key: row.id, onDoubleClick: () => { if (!busy) connect(row) } },
        h('input', { type: 'radio', name: 'wr-env', checked: selected === row, onChange: () => select(row) }),
        row.cells ? h(Fragment, null,
          h('b', null, row.cells[0]), h('span', null, row.cells[1]),
          h('em', null, row.cells[2]), h('small', null, row.cells[3])) :
        h(Fragment, null,
        h('b', null, row.label || row.id),
        h('span', { className: ['danger', 'warning', 'success', 'info'].includes(row.tone) ? 'wr-env-' + row.tone : undefined }, row.name),
        h('em', { className: row.platform === '搜推广工程平台' ? 'wr-rec' : undefined }, row.platform),
        h('small', null, row.address.split(/(?<=[./-])/).map((part, i) => h(Fragment, { key: i }, part, h('wbr'))))))))
    }

    // Chromium's top layer escapes the composer's clipping and stacking contexts.
    function LoginDialog({ className, onClose, children, title }) {
      const ref = useRef(null)
      useLayoutEffect(() => {
        const element = ref.current
        element.showModal()
        return () => element.close()
      }, [])
      return h('dialog', { ref, className, role: 'dialog', 'aria-label': title, 'aria-modal': true,
        onCancel: e => { e.preventDefault(); onClose() },
        onKeyDown: e => e.stopPropagation(), onClick: e => e.stopPropagation(),
        onMouseDown: e => e.stopPropagation() }, children)
    }

    function Login({ sessionId, openers, reportLogin }) {
      const [view, setView] = useState(null)
      const [selected, select] = useState(null)
      const [busy, setBusy] = useState(false)
      const active = useRef(null)
      function release() {
        const job = active.current
        if (!job) return
        active.current = null
        clearTimeout(job.timer)
        job.controller.abort()
        if (!job.accepted) void loginRequest(sessionId, 'cancel', { token: job.token }, AbortSignal.timeout(3000)).catch(() => {})
      }
      function close() {
        release()
        setBusy(false)
        setView(null)
      }
      function fail(error) {
        const text = {
          missing: '未找到 WiseRec CLI，请检查安装路径',
          stale: '会话忙碌或选择已过期，请稍后重新打开',
          failed: '登录未完成，请核对当前环境、网络和登录状态',
          list: '无法获取环境列表，请检查 CLI 配置和权限服务',
          unknown: '无法确认环境授权，请检查权限服务',
          initial: '暂无可核实的授权。首次登录请在终端使用 ml env connect 环境标识，完成后重新打开。',
          empty: '暂无已授权环境，请联系管理员确认权限',
        }
        setView({ error: text[error] || '连接中断，请核对会话状态后重新打开' })
      }
      function open(prompt) {
        if (active.current) return
        const job = { token: crypto.randomUUID(), controller: new AbortController(), prompt }
        active.current = job
        select(null)
        setBusy(false)
        setView({ busy: prompt ? '正在加载' : '正在获取环境列表', loading: job })
      }
      async function load(job) {
        try {
          const data = await loginRequest(sessionId, 'list', { token: job.token, prompt: job.prompt }, job.controller.signal)
          if (active.current !== job) return
          if (data.error) return fail(data.error)
          if (!data.choices.length) return fail(data.unknown ? 'unknown' : data.initial ? 'initial' : 'empty')
          select(data.kind === 'upgrade' ? data.choices[0] : data.current ? data.choices.find(row => row.id === data.current) ?? null : null)
          setBusy(Boolean(data.busy))
          setView({ choices: data.choices, kind: data.kind, missed: data.missed })
        } catch (err) { if (active.current === job) fail(err.message) }
      }
      // Poll live session busy state while the environment list is open so login unlocks automatically.
      useEffect(() => {
        if (!view?.choices) return
        const job = active.current
        if (!job || job.started) return
        let cancelled = false
        let timer
        async function pollBusy() {
          try {
            const data = await loginRequest(sessionId, 'result', { token: job.token }, job.controller.signal)
            if (cancelled || active.current !== job || job.started) return
            if (typeof data.busy === 'boolean') setBusy(data.busy)
          } catch (err) { if (!cancelled && !job.started && err.message === 'stale') return close() }
          if (!cancelled && active.current === job && !job.started) timer = setTimeout(pollBusy, 800)
        }
        timer = setTimeout(pollBusy, 800)
        return () => { cancelled = true; clearTimeout(timer) }
      }, [view?.choices, sessionId])
      // Claim a pending command or tool only after rendering its dialog.
      useEffect(() => {
        const job = view?.loading
        if (job && !job.requested) {
          job.requested = true
          void load(job)
        }
      }, [view?.loading])
      useEffect(() => {
        const controller = new AbortController()
        const { signal } = controller
        let timer
        async function watch() {
          try {
            if (!active.current && document.visibilityState !== 'hidden') {
              const data = await loginRequest(sessionId, 'watch', {}, signal)
              if (!signal.aborted && data.prompt && document.visibilityState !== 'hidden') void open(data.prompt)
            }
          } catch { /* Unavailable client: do not claim the prompt. */ }
          if (!signal.aborted) timer = setTimeout(watch, 700)
        }
        openers.set(sessionId, open)
        void watch()
        return () => {
          if (openers.get(sessionId) === open) openers.delete(sessionId)
          controller.abort()
          clearTimeout(timer)
          release()
        }
      }, [sessionId])

      async function connect(row) {
        const job = active.current
        if (!job || job.started || busy) return
        const choices = view?.choices
        job.started = true
        setView(view.kind ? { kind: view.kind, busy: '正在确认' } : { busy: '正在登录' + row.name, connecting: true })
        const call = action => loginRequest(sessionId, action, { token: job.token, environment: row.id }, job.controller.signal)
        async function progress() {
          try {
            const data = await call('progress')
            if (active.current !== job) return
            setView({ kind: 'upgrade', tracking: true, busy: data.stage || '正在准备升级' })
            job.timer = setTimeout(progress, 1000)
          } catch { if (active.current === job) close() }
        }
        async function check() {
          try {
            const data = await call('result')
            if (active.current !== job) return
            if (!data.result) job.timer = setTimeout(check, 600)
            else if (data.result === 'success') {
              // Button logins have no command/executed event.
              if (!job.prompt) reportLogin(sessionId, { kind: 'success', text: data.text || '已登录环境 ' + row.id })
              setView({ success: '已登录' + row.name })
              job.timer = setTimeout(close, 1500)
            } else fail('failed')
          } catch (err) { if (active.current === job) fail(err.message) }
        }
        try {
          const response = await call('connect')
          if (active.current === job && response.selected) {
            job.accepted = true
            if (view.kind === 'upgrade') return progress()
            return close()
          }
          if (active.current === job) await check()
        } catch (err) {
          if (active.current !== job) return
          if (err.message === 'busy' && choices) {
            job.started = false
            setBusy(true)
            setView({ choices })
            return
          }
          fail(err.message)
        }
      }

      const title = view?.tracking ? 'CLI 安装进度' : titles[view?.kind] || 'WiseMLOps环境'
      const upgrade = view?.kind === 'upgrade'
      return h(Fragment, null, h('style', null, loginStyle),
        view && h(LoginDialog, { title, className: view.choices?.length > 10 ? 'wr-login wr-dense' : 'wr-login', onClose: close },
          h('header', null, h('div', { className: 'wr-icon' }, sparkles(22)), title,
            h('button', { type: 'button', className: 'wr-close', onClick: close, 'aria-label': '关闭' },
              h('svg', { width: 18, height: 18, viewBox: '0 0 20 20', stroke: 'currentColor', strokeWidth: 1.6 },
                h('path', { d: 'M5 5l10 10M15 5L5 15' })))),
          view.missed && h('p', { role: 'status' }, '未找到匹配项，请从可用列表中选择。'),
          view.choices && upgrade ? h('div', { className: 'wr-info' },
            h('strong', null, view.choices[0].cells.join(' · ')),
            h('p', null, '请先结束其他 CLI 任务，并移出 wiserec-platform 中的个人文件。'),
            h('p', null, '安装将暂停保活、替换 Skill 并更新 /ml。请在安装窗口中自行确认。')) :
          view.choices ? h(LoginTable, { kind: view.kind, choices: view.choices, selected, select, connect, busy }) :
            h('div', { className: 'wr-info', role: view.error ? 'alert' : 'status' },
              view.busy && h('div', { className: 'wr-spin' }), view.busy || view.error || view.success,
              view.tracking && h('p', null, '请在 Windows 安装窗口中自行确认。隐藏此窗口不会中断升级。'),
              view.connecting && h('p', null, '如打开 Edge，请在浏览器中完成登录')),
          h('footer', null,
            view.choices && busy && h('div', { className: 'wr-busy', role: 'status' },
              h('span', { className: 'wr-mini-spin', 'aria-hidden': true }),
              '会话正在执行任务，完成后可切换环境'),
            h('button', { type: 'button', onClick: close }, view.tracking ? '隐藏' : view.error || view.success ? '关闭' : '取消'),
            view.choices && h('button', { type: 'button', className: 'wr-go', disabled: !selected || busy,
              onClick: () => connect(selected) }, upgrade ? '继续安装' : view.kind ? '切换' : '登录'))))
    }

    function registerLoginNotice(ctx, useStatus) {
      const notices = new Map()
      const listeners = new Set()
      function subscribe(fn) {
        listeners.add(fn)
        return () => listeners.delete(fn)
      }
      function notify() {
        for (const fn of listeners) fn()
      }
      function dismiss(id) {
        clearTimeout(notices.get(id)?.timer)
        notices.delete(id)
        notify()
      }
      // Use the retained session directly. Never submit the composer's draft or attachments.
      const requested = new WeakSet()
      async function requestStatus(id, notice) {
        let submission
        try {
          const session = ctx.sessions.binding(id)?.session
          if (!session || requested.has(session)) return
          const state = session.getSnapshot()
          if (state.sessionId !== id || !state.blank || state.running || state.removed ||
              state.subagent || state.awaitingFirstTurn || state.pendingSubmissions.length) return
          requested.add(session)
          const text = '查看登录状态'
          submission = session.beginSubmission({ mode: 'queue', text, attachments: [] })
          const receipt = await session.prompt([{ type: 'text', text }], 'queue', undefined, submission.requestId)
          if (receipt.ok) return
        } catch {
          submission?.abandon()
        }
        if (notices.get(id) === notice) {
          notices.set(id, { ...notice, text: notice.text + '。状态查询未确认送达，请在会话中查看。' })
          notify()
        }
      }
      function reportLogin(id, result) {
        clearTimeout(notices.get(id)?.timer)
        const timer = setTimeout(() => dismiss(id), 12000)
        const notice = { timer, text: result.text, ok: result.kind === 'success' }
        notices.set(id, notice)
        notify()
        if (notice.ok && !notice.text.includes('租户引导未完成')) void requestStatus(id, notice)
      }
      ctx.on('command/executed', (id, name, result) => {
        if (name === 'ml-login' && result?.text) reportLogin(id, result)
      })
      ctx.effect(() => () => {
        for (const notice of notices.values()) clearTimeout(notice.timer)
        notices.clear()
      })
      function Notice({ sessionId, session, useProjection }) {
        const result = useSyncExternalStore(subscribe, () => notices.get(sessionId))
        const status = useStatus(sessionId)
        const title = useProjection('title', value => value)
        const [hidden, hide] = useState(null)
        useEffect(() => { if (result) hide(null) }, [result])
        // DSH hides the title and trailing status until the first turn/start.
        // After the transient result, show only live, session-scoped login data.
        const blank = session.blank
        const valid = status?.login === 'valid' && status.env &&
          !['expired', 'login-required', 'unchecked'].includes(status.state)
        const notice = result ?? (blank && valid && hidden !== sessionId
          ? { ok: true, text: '已登录环境 ' + status.env } : null)
        if (!notice) return null
        // Match InputBar's outer clearance and inner card, including percentage caps in embedded views.
        const bar = h('div', { role: 'status', style: {
          boxSizing: 'border-box', width: '100%', maxWidth: 'var(--dsh-composer-card-max-width, 100%)',
          marginInline: 'auto', minWidth: 0,
          display: 'flex', alignItems: 'center', gap: 8, padding: '8px 12px', fontSize: 13,
          borderRadius: 10, background: notice.ok ? 'rgba(48,163,100,.12)' : 'rgba(199,139,40,.13)',
        } },
        h('b', { 'aria-hidden': true, style: { color: notice.ok ? '#329663' : '#b88016' } }, notice.ok ? '✓' : '!'),
        h('span', { style: { flex: 1, overflowWrap: 'anywhere' } }, notice.text,
          blank && notice.ok && title && h('span', { style: { display: 'block', marginTop: 3 } },
            '会话标题：' + title + '（开始对话后显示在侧栏）')),
        h('button', { type: 'button', 'aria-label': '关闭登录提示', onClick: () => {
          hide(sessionId)
          dismiss(sessionId)
        },
          style: { color: 'inherit', background: 'transparent', border: 0, cursor: 'pointer', fontSize: 16 } }, '×'))
        return h('div', { style: {
          boxSizing: 'border-box', width: '100%', minWidth: 0,
          paddingInline: 'var(--dsh-composer-side-clearance, 0px)',
        } }, bar)
      }
      const name = 'conversation.input.dock'
      ctx.slots.inject(name, () => ctx.slots.register({ name, id: 'wiserec.login.notice', order: 10 }, Notice))
      return reportLogin
    }

    function apply(ctx) {
      const openers = new Map()
      function LoginButton({ sessionId }) {
        const [message, setMessage] = useState('')
        const status = useStatus(sessionId)
        if (!sessionId) return null
        const signedIn = Boolean(status?.env) &&
          !['expired', 'login-required', 'unchecked'].includes(status.state) &&
          (status.login === 'valid' || ['signed-in', 'healthy', 'business-required'].includes(status.state))
        function launch() {
          const open = openers.get(sessionId)
          setMessage(open ? '' : '请先打开当前会话的聊天输入框')
          open?.()
        }
        return h(Fragment, null, h('button', { type: 'button', className: 'wr-login-trigger',
          onClick: launch }, sparkles(15), signedIn ? '切换WiseMLOps环境' : 'WiseMLOps环境'),
        message && h('span', { role: 'alert' }, message))
      }
      function LoginOverlay({ sessionId }) {
        return sessionId ? h(Login, { key: sessionId, sessionId, openers, reportLogin }) : null
      }
      for (const [name, Component] of [
        ['conversation.session.header.utilities', LoginButton],
        ['conversation.hero.options', LoginButton],
        ['conversation.input.overlay', LoginOverlay],
      ]) {
        ctx.slots.inject(name, () => ctx.slots.register({ name, id: 'wiserec.login', order: -2 }, Component))
      }
      const usePending = registerConfirmation(ctx)
      let entries = new Map()
      const listeners = new Set()
      const subscribe = listener => {
        listeners.add(listener)
        return () => listeners.delete(listener)
      }
      const reportLogin = registerLoginNotice(ctx, useStatus)
      function useStatus(sessionId) {
        return useSyncExternalStore(subscribe, () => entries.get(sessionId))
      }

      ctx.effect(() => {
        const controller = new AbortController()
        let timer
        async function refresh() {
          let snapshot = new Map()
          try {
            const response = await fetch('/api/wiserec-cli/keepalive-status', {
              cache: 'no-store', signal: AbortSignal.any([controller.signal, AbortSignal.timeout(5000)]),
            })
            if (response.ok) snapshot = new Map(Object.entries(await response.json()))
          } catch {
            // An unavailable host must not leave old results visible.
          }
          if (controller.signal.aborted) return
          timer = setTimeout(refresh, 2000)
          let changed = entries.size !== snapshot.size
          for (const [id, value] of snapshot) {
            const old = entries.get(id)
            if (old && Object.keys(old).length === Object.keys(value).length &&
                Object.keys(value).every(key => old[key] === value[key])) snapshot.set(id, old)
            else changed = true
          }
          if (!changed) return
          entries = snapshot
          for (const listener of listeners) listener()
        }
        void refresh()
        return () => {
          controller.abort()
          clearTimeout(timer)
        }
      }, 'WiseRec keepalive status polling')

      ctx.effect(() => ctx.locale.register(namespace, dictionaries), 'WiseRec keepalive status locale')
      function Mark({ sessionId, t }) {
        const status = useStatus(sessionId)
        const pending = usePending(sessionId)
        if (pending) return createElement('span', {
          title: 'CLI 命令等待确认', role: 'img', 'aria-label': 'CLI 命令等待确认', style: { color: '#d28719' },
        }, '●')
        if (!colors.has(status?.state)) return null
        const label = t(status.state)
        return createElement('span', {
          role: 'img', 'aria-label': label, title: label,
          style: { color: colors.get(status.state), fontSize: '12px', lineHeight: 1 },
        }, '●')
      }
      function Detail({ sessionId, t }) {
        const status = useStatus(sessionId)
        const pending = usePending(sessionId)
        const [now, setNow] = useState(Date.now)
        useEffect(() => {
          const timer = setInterval(() => setNow(Date.now()), 15_000)
          return () => clearInterval(timer)
        }, [sessionId])
        const reminder = pending && h('strong', { style: { color: '#ffc473' } },
          t(pending === 'production' ? 'productionPending' : 'pending'))
        if (!colors.has(status?.state)) return reminder || null
        const secondary = 'var(--dsw-alias-hovercard-label-secondary, #bcc1cb)'
        const line = '1px solid color-mix(in srgb, currentColor 15%, transparent)'
        const group = (...rows) => h('div', { style: {
          display: 'grid', gridTemplateColumns: '6.2em minmax(0, 1fr)', gap: '3px 10px',
          paddingTop: 6, borderTop: line,
        } }, ...rows)
        const row = (key, value) => h(Fragment, null,
          h('span', { style: { color: secondary } }, t(key)),
          h('span', { style: { minWidth: 0, overflowWrap: 'anywhere' } }, value || '—'))
        const { state, reason, env, alias, expiresAt, nextAt, checkedAt } = status
        const tone = { danger: '#ffa29b', warning: '#ffc473', info: '#98caff', success: '#81dfaf' }[status.tone] || secondary
        const environment = env && h('span', null, h('span', { style: {
          color: tone, background: 'color-mix(in srgb, currentColor 13%, transparent)',
          borderRadius: 4, padding: '1px 5px', fontWeight: 500,
        } }, alias || env), alias && alias !== env && h('span', { style: { color: secondary } }, ' ', env))
        const expired = state === 'expired' || expiresAt <= now
        const valid = !expired && state !== 'login-required' && (status.login === 'valid' ||
          ['signed-in', 'healthy', 'business-required'].includes(state))
        const login = expired ? t(reason === 'expired' ? 'invalid' : 'expiredLogin')
          : valid ? t('valid') : state === 'login-required' || status.login === 'missing' ? t('missing') : '—'
        const badge = expired ? (reason === 'expired' ? 'invalid' : 'expired') : reason || (status.retry ? 'retry' : state)
        const next = valid && Number.isFinite(nextAt) && nextAt > now - 30_000 &&
          (state === 'healthy' || status.retry)
        const nextTime = next && beijing(nextAt)
        const help = expired ? 'relogin' : reason === 'unbound' ? 'bind' : state === 'business-required'
          ? 'choose' : state === 'login-required' ? 'signin' : reason === 'paused' ? 'resume' : undefined
        return h('div', { style: {
          display: 'grid', gap: 6, minWidth: 0, paddingTop: 7, borderTop: line,
          fontSize: 12, lineHeight: '18px', fontVariantNumeric: 'tabular-nums',
          color: 'var(--dsw-alias-hovercard-label-primary, #fff)',
        } }, reminder,
        h('div', { style: { display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, flexWrap: 'wrap' } },
          h('strong', { style: { fontSize: 13 } }, 'WiseRec CLI'),
          h('span', null, h('span', { style: { color: colors.get(expired ? 'expired' : state) } }, '● '), t(badge).replace(/^WiseRec /, ''))),
        group(row('environment', environment || (reason === 'unbound' ? t('unbound') : '—')),
          row('platform', status.platform),
          row('tenant', valid && (state === 'business-required' ? t('notSelected') : status.tenant)),
          row('team', valid && state !== 'business-required' &&
            (status.team === '未选择（租户级）' ? t('tenantLevel') : status.team))),
        group(row('login', login),
          valid && expiresAt > now && row('remaining', duration(expiresAt - now, t)),
          expired && expiresAt <= now && row('expiredAt', beijing(expiresAt))),
        group(row('checked', Number.isFinite(checkedAt) ? ago(now - checkedAt, t) : '—'),
          status.lastConfirmed && row('confirmed', status.lastConfirmed),
          next && row(status.retry ? 'retryAt' : 'nextAt', nextAt <= now ? t('soon') :
            h('span', null, nextTime.slice(nextTime.slice(0, 10) === beijing(now).slice(0, 10) ? 11 : 0),
              h('span', { style: { color: secondary } }, ' ', t('estimate', { value: duration(Math.max(60_000, nextAt - now), t) }))))),
        help && h('div', { style: { color: secondary } }, t(help)))
      }
      for (const [name, Component] of [
        ['sidebar.session.row.trailing', Mark], ['sidebar.session.row.hover', Detail],
      ]) {
        ctx.slots.inject(name, () => ctx.slots.register({ name, id: namespace, order: 20, locale: namespace }, Component))
      }
    }

    return { apply, inject: ['slots', 'locale', 'sessions'] }
  },
})
