window.__ModuleLoader__.load({
  id: 'dsh-wiserec-cli',
  factory(require) {
    const { createElement, useSyncExternalStore, useEffect, useState } = require('react')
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
      let ids = new Set()
      function subscribe(fn) {
        subscribers.add(fn)
        return () => subscribers.delete(fn)
      }
      function usePending(sessionId) {
        return useSyncExternalStore(subscribe, () => ids.has(sessionId))
      }
      ctx.effect(() => {
        const controller = new AbortController()
        let timer
        async function refresh() {
          let next = new Set()
          try {
            const response = await fetch(base, { cache: 'no-store', signal: AbortSignal.any([controller.signal, AbortSignal.timeout(3000)]) })
            if (response.ok) next = new Set(await response.json())
          } catch { /* hide stale cards */ }
          if (controller.signal.aborted) return
          ids = next
          for (const fn of subscribers) fn()
          timer = setTimeout(refresh, ids.size ? 500 : 1500)
        }
        void refresh()
        return () => { controller.abort(); clearTimeout(timer) }
      }, 'WiseRec pending confirmations')

      function Card({ sessionId }) {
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
            setItem(detail?.sessionId === sessionId ? detail : null)
            timer = setTimeout(load, 1000)
          }
          void load()
          return () => { controller.abort(); clearTimeout(timer) }
        }, [sessionId])
        return item?.sessionId === sessionId ? h(Decision, { key: item.confirmationId, item }) : null
      }

      function Decision({ item }) {
        const q = item.query
        const production = /^(?:prod|product|production)(?:$|[-_.])/i.test(q.environment)
        const accent = production ? '#c63d42' : '#98610d'
        const [locked, lock] = useState(false)
        const [cooling, cool] = useState(production)
        const [now, tick] = useState(Date.now)
        const [failed, fail] = useState(false)
        useEffect(() => {
          const clock = setInterval(() => tick(Date.now()), 500)
          const delay = setTimeout(() => cool(false), 500)
          return () => { clearInterval(clock); clearTimeout(delay) }
        }, [])
        async function decide(decision) {
          if (locked || Date.now() >= item.expiresAt) return
          lock(true)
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
        const seconds = Math.ceil((item.expiresAt - now) / 1000)
        if (seconds <= 0) return null
        const row = { display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 10 }
        const button = { padding: '6px 14px', borderRadius: 7, border: '1px solid currentColor', cursor: 'pointer' }
        return h('section', { role: 'group', 'aria-label': 'WiseRec 组件包查询确认', style: {
          padding: '12px 16px', margin: '8px 0', borderRadius: 12, border: '1px solid ' + accent,
          borderLeftWidth: 4, background: 'color-mix(in srgb, ' + accent + ' 7%, transparent)',
          fontSize: 13, lineHeight: 1.65, overflowWrap: 'anywhere',
        } },
        h('div', { style: row },
          h('strong', null, production ? '生产环境 · 确认查询组件包' : '确认查询组件包'),
          h('span', { style: { marginLeft: 'auto', fontVariantNumeric: 'tabular-nums' } }, seconds + ' 秒')),
        h('div', { style: { maxHeight: '32vh', overflowY: 'auto', whiteSpace: 'pre-wrap' } },
        h('div', null, q.environment + ' · ' + q.platform + ' · ' + q.username),
        h('div', null, '当前业务 · ' + (q.tenant ? q.tenant + ' / ' : '') + q.businessId),
        h('strong', null, q.allBusiness ? '查询范围 · 全部租户' : '查询范围 · 当前租户'),
        h('div', null, '类型 ' + q.type + ' · 第 ' + q.page + ' 页 · 每页 ' + q.size + ' 条'),
        q.name && h('div', null, '组件包名称 · ', h('bdi', null, q.name)),
        q.version && h('div', null, '组件包版本 · ', h('bdi', null, q.version))),
        h('div', { style: { ...row, marginTop: 10 } },
          h('span', { style: { marginRight: 'auto' } }, failed ? '提交失败，请查看 CLI 输出' : 'ml component-pkg list'),
          h('button', { type: 'button', style: { ...button, background: 'transparent', color: 'inherit' },
            disabled: locked, onClick: () => decide('rejected') }, '拒绝'),
          h('button', { type: 'button', disabled: cooling || locked, onClick: () => decide('approved'),
            style: { ...button, background: accent, color: 'white', opacity: cooling || locked ? 0.5 : 1 } }, '确认查询')))
      }
      function Dock({ sessionId }) {
        return usePending(sessionId) ? h(Card, { key: sessionId, sessionId }) : null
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
          title: '组件包查询等待确认', role: 'img', 'aria-label': '组件包查询等待确认', style: { color: '#d28719' },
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
