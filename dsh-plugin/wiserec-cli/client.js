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
          timer = setTimeout(refresh, ids.size ? 500 : 1500)
        }
        void refresh()
        return () => { controller.abort(); clearTimeout(timer) }
      }, 'WiseRec pending confirmations')

      function Card({ sessionId, renderFactorySlot }) {
        const [item, setItem] = useState(null)
        useEffect(() => {
          let timer
          const controller = new AbortController()
          async function load() {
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
              return previous?.confirmationId === detail.confirmationId && previous.nonce === detail.nonce ? previous : detail
            })
            timer = setTimeout(load, 1000)
          }
          void load()
          return () => { controller.abort(); clearTimeout(timer) }
        }, [sessionId])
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
      function Dock({ sessionId, renderFactorySlot }) {
        return usePending(sessionId) ? h(Card, { key: sessionId, sessionId, renderFactorySlot }) : null
      }
      const name = 'conversation.input.dock'
      ctx.slots.inject(name, () => ctx.slots.register({ name, id: 'wiserec.confirm', order: 15 }, Dock))
      return usePending
    }

    function apply(ctx) {
      const usePending = registerConfirmation(ctx)
      let entries = new Map()
      const listeners = new Set()
      const subscribe = listener => {
        listeners.add(listener)
        return () => listeners.delete(listener)
      }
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

    return { apply, inject: ['slots', 'locale'] }
  },
})
