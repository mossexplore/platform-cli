window.__ModuleLoader__.load({
  id: 'dsh-wiserec-cli',
  factory(require) {
    const { createElement, useSyncExternalStore, useEffect, useState, useRef, useLayoutEffect, useMemo, Fragment } = require('react')
    const namespace = 'wiserec.keepalive'
    const colors = new Map([
      ['healthy', '#459a62'], ['expired', '#ce5058'], ['uncertain', '#b88016'],
      ['paused', '#858a96'], ['unchecked', '#858a96'],
      ['login-required', '#858a96'], ['business-required', '#858a96'],
    ])
    const dictionaries = {
      zh: {
        healthy: 'WiseRec 保活正常', expired: 'WiseRec 登录已过期', uncertain: 'WiseRec 保活待确认',
        paused: 'WiseRec 保活已暂停', unchecked: 'WiseRec 保活未检查',
        'login-required': 'WiseRec 等待登录', 'business-required': 'WiseRec 等待选择业务',
        environment: '环境 {value}', checked: '最近检查 {value}', confirmed: '环境上次续期成功 {value}',
      },
      en: {
        healthy: 'WiseRec keepalive active', expired: 'WiseRec login expired', uncertain: 'WiseRec keepalive unconfirmed',
        paused: 'WiseRec keepalive paused', unchecked: 'WiseRec keepalive unchecked',
        'login-required': 'WiseRec login required', 'business-required': 'WiseRec business selection required',
        environment: 'Environment {value}', checked: 'Last checked {value}', confirmed: 'Environment last renewed {value}',
      },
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
        const title = query.summary || (query.allBusiness ? '允许查询全部租户的组件包列表吗？' : '允许查询组件包列表吗？')
        return h(Fragment, null, query.summary ? wrapToken(title) : title, ' ', h(Fitted, null, (width, sizes) => {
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
          entries = snapshot
          timer = setTimeout(refresh, 10_000)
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
        if (pending) return createElement('strong', null,
          pending === 'production' ? '生产环境 CLI 命令等待确认' : 'CLI 命令等待确认')
        if (!colors.has(status?.state)) return null
        const checkedAt = Number.isFinite(status.checkedAt)
          ? new Date(status.checkedAt + 8 * 60 * 60 * 1000).toISOString().slice(0, 19).replace('T', ' ')
          : undefined
        return createElement('div', null,
          createElement('strong', null, t(status.state)),
          status.env && createElement('div', null, t('environment', { value: status.env })),
          checkedAt && createElement('div', null, t('checked', { value: checkedAt })),
          status.lastConfirmed && createElement('div', null, t('confirmed', { value: status.lastConfirmed })),
        )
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
