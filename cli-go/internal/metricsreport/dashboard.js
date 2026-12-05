(() => {
  'use strict';
  const el = id => document.getElementById(id);
  const data = JSON.parse(el('report-data').textContent);
  const {times} = data;
  const begin = Math.min(data.begin, times[0]);
  const end = Math.max(data.end, times[times.length - 1]);
  const number = new Intl.NumberFormat('zh-CN', {maximumFractionDigits: 6});
  const date = new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
  });
  const clock = new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  });
  const dateText = time => date.format(time).replaceAll('/', '-');
  const intervals = times.slice(1).map((time, i) => time - times[i]).filter(gap => gap > 0).sort((a, b) => a - b);
  const gapLimit = intervals.length > 1 ? intervals[Math.floor((intervals.length - 1) / 2)] * 1.5 : Infinity;
  const minSpan = Math.min(end - begin, Math.max(1000, (intervals[0] || 1000) * 2));
  let start = begin;
  let stop = end;
  let activePoint = -1;
  let drag = null;
  let redrawPending = false;

  el('target').textContent = `${data.model} · 版本 ${data.version} · 环境 ${data.environment}`;
  el('context').textContent = `${dateText(data.begin)} 至 ${dateText(data.end)}（北京时间） · ${number.format(times.length)} 个采样点`;
  const panels = data.panels.map(panel => {
    const card = document.createElement('article');
    card.className = 'card';
    card.style.setProperty('--accent', panel.color);
    const title = document.createElement('h2');
    title.textContent = panel.label;
    if (panel.unit) {
      const unit = document.createElement('span');
      unit.className = 'unit';
      unit.textContent = panel.unit;
      title.append(unit);
    }
    const canvas = document.createElement('canvas');
    canvas.setAttribute('aria-label', panel.label);
    const reading = document.createElement('p');
    reading.className = 'reading';
    card.append(title);
    let extrema;
    if (!panel.categories) {
      extrema = document.createElement('p');
      extrema.className = 'extrema';
      card.append(extrema);
    }
    card.append(canvas, reading);
    el('charts').append(card);
    connectCanvas(canvas);
    return { ...panel, canvas, reading, extrema, categorical: Boolean(panel.categories), samples: panel.categories || panel.values };
  });

  function setWindow(nextStart, nextStop) {
    const span = Math.max(minSpan, Math.min(end - begin, nextStop - nextStart));
    start = Math.min(Math.max(begin, nextStart), end - span);
    stop = start + span;
    activePoint = -1;
    drawAll();
  }
  el('back').onclick = () => setWindow(start - (stop - start) / 2, stop - (stop - start) / 2);
  el('next').onclick = () => setWindow(start + (stop - start) / 2, stop + (stop - start) / 2);
  el('zoom').onclick = () => setWindow(start + (stop - start) / 4, stop - (stop - start) / 4);
  el('reset').onclick = () => setWindow(begin, end);

  function bounds(canvas) {
    return {left: 65, right: Math.max(66, canvas.clientWidth - 15), top: 16, bottom: canvas.clientHeight - 26};
  }
  function timeAt(event, canvas) {
    const {left, right} = bounds(canvas);
    const x = event.clientX - canvas.getBoundingClientRect().left;
    return start + (stop - start) * Math.max(0, Math.min(1, (x - left) / (right - left)));
  }
  function firstAtOrAfter(time) {
    let left = 0, right = times.length;
    while (left < right) {
      const middle = (left + right) >>> 1;
      if (times[middle] < time) left = middle + 1;
      else right = middle;
    }
    return left;
  }
  function nearest(time) {
    const i = firstAtOrAfter(time);
    if (i === times.length || i > 0 && time - times[i - 1] <= times[i] - time) return i - 1;
    return i;
  }
  function connectCanvas(canvas) {
    canvas.addEventListener('pointermove', event => {
      const time = timeAt(event, canvas);
      activePoint = nearest(time);
      if (drag?.canvas === canvas) drag.current = time;
      queueDraw();
    });
    canvas.addEventListener('pointerleave', () => {
      if (drag) return;
      activePoint = -1;
      drawAll();
    });
    canvas.addEventListener('pointerdown', event => {
      if (event.button !== 0) return;
      const time = timeAt(event, canvas);
      drag = {canvas, start: time, current: time};
      canvas.setPointerCapture(event.pointerId);
    });
    canvas.addEventListener('pointerup', event => {
      if (drag?.canvas !== canvas) return;
      const from = drag.start, to = timeAt(event, canvas);
      drag = null;
      if (Math.abs(from - to) < (stop - start) * 0.01) {
        drawAll();
        return;
      }
      setWindow(Math.min(from, to), Math.max(from, to));
    });
    canvas.addEventListener('pointercancel', () => {
      drag = null;
      drawAll();
    });
    canvas.addEventListener('dblclick', () => setWindow(begin, end));
  }

  function queueDraw() {
    if (redrawPending) return;
    redrawPending = true;
    requestAnimationFrame(() => {
      redrawPending = false;
      drawAll();
    });
  }

  function drawAll() {
    el('window').textContent = `${dateText(start)} 至 ${dateText(stop)}`;
    for (const panel of panels) drawPanel(panel);
  }

  function yScale(panel, first, last, top, bottom) {
    const values = panel.samples.slice(first, last).filter(value => value !== null);
    if (values.length === 0) return null;
    if (panel.categorical) {
      const categories = [...new Set(values)];
      const lanes = new Map(categories.map((value, i) => [value, i]));
      const y = value => top + (lanes.get(value) + 0.5) * (bottom - top) / categories.length;
      const ticks = categories.filter((_, i) => i % Math.ceil(categories.length / 5) === 0);
      return {y, ticks};
    }
    let lo = Infinity, hi = -Infinity;
    for (const value of values) {
      lo = Math.min(lo, value);
      hi = Math.max(hi, value);
    }
    const minimum = lo, maximum = hi;
    if (lo === hi) {
      const padding = lo === 0 ? 1 : Math.max(Number.MIN_VALUE, Math.abs(lo) * 0.05);
      lo = Math.max(0, lo - padding);
      hi = Math.min(Number.MAX_VALUE, hi + padding);
    }
    const extent = hi - lo;
    lo = Math.max(0, lo - extent * 0.07);
    if (panel.unit !== '%') {
      const axis = integerScale(lo, Math.min(Number.MAX_VALUE, hi + extent * 0.07), top, bottom);
      return {...axis, minimum, maximum};
    }
    hi = Math.min(100, hi + extent * 0.07);
    return {
      minimum, maximum,
      y: value => bottom - (value - lo) / (hi - lo) * (bottom - top),
      ticks: Array.from({length: 5}, (_, i) => lo + (hi - lo) * (i / 4)),
    };
  }

  function integerScale(lo, hi, top, bottom) {
    const targetStep = Math.max(1, (hi - lo) / 4);
    const magnitude = 10 ** Math.floor(Math.log10(targetStep));
    const step = [1, 2, 5, 10].map(factor => factor * magnitude).find(candidate => candidate >= targetStep);
    const first = Math.floor(lo / step);
    const last = Math.ceil(hi / step);
    const minimum = first * step;
    const maximum = Math.min(Number.MAX_VALUE, last * step);
    const ticks = Array.from({length: last - first + 1}, (_, i) => (first + i) * step)
      .filter(value => value <= maximum);
    return {y: value => bottom - (value - minimum) / (maximum - minimum) * (bottom - top), ticks};
  }

  function drawPanel(panel) {
    const {canvas} = panel;
    const width = canvas.clientWidth, height = canvas.clientHeight;
    const density = window.devicePixelRatio || 1;
    const pixels = [Math.round(width * density), Math.round(height * density)];
    if (canvas.width !== pixels[0] || canvas.height !== pixels[1]) [canvas.width, canvas.height] = pixels;
    const ctx = canvas.getContext('2d');
    ctx.setTransform(density, 0, 0, density, 0, 0);
    ctx.clearRect(0, 0, width, height);
    ctx.font = '11px system-ui, sans-serif';
    const {left, right, top, bottom} = bounds(canvas);
    const x = time => left + (time - start) / (stop - start) * (right - left);
    const first = firstAtOrAfter(start), last = firstAtOrAfter(Math.floor(stop) + 1);
    const scale = yScale(panel, first, last, top, bottom);
    if (panel.extrema) {
      const text = scale
        ? `最大值 ${number.format(scale.maximum)} · 最小值 ${number.format(scale.minimum)}`
        : '最大值 — · 最小值 —';
      if (panel.extrema.textContent !== text) panel.extrema.textContent = text;
    }
    ctx.fillStyle = '#a8bfd9';
    ctx.strokeStyle = '#2a425c';
    ctx.lineWidth = 1;
    ctx.beginPath();
    const divisions = width < 260 ? 1 : 4;
    for (let i = 0; i <= divisions; i++) {
      const time = start + (stop - start) * i / divisions;
      const column = x(time);
      ctx.moveTo(column, top);
      ctx.lineTo(column, bottom);
      ctx.textAlign = i === 0 ? 'left' : i === divisions ? 'right' : 'center';
      ctx.fillText(clock.format(time), column, bottom + 16);
    }
    if (scale) {
      ctx.textAlign = 'right';
      for (const tick of scale.ticks) {
        const row = scale.y(tick);
        ctx.moveTo(left, row);
        ctx.lineTo(right, row);
        const label = typeof tick === 'string' ? tick : axisLabel(tick);
        ctx.fillText(label, left - 6, row + 4, left - 9);
      }
    }
    ctx.stroke();
    if (!scale) {
      ctx.textAlign = 'center';
      ctx.fillText('当前时间范围暂无数据', (left + right) / 2, (top + bottom) / 2);
    } else {
      drawSeries(ctx, panel, first, last, x, scale.y);
    }
    const at = times[activePoint];
    if (at >= start && at <= stop) {
      const column = x(at), value = panel.samples[activePoint];
      ctx.strokeStyle = '#bbdcff';
      ctx.beginPath();
      ctx.moveTo(column, top);
      ctx.lineTo(column, bottom);
      ctx.stroke();
      if (scale && value !== null) {
        ctx.fillStyle = panel.color;
        ctx.beginPath();
        ctx.arc(column, scale.y(value), 4, 0, Math.PI * 2);
        ctx.fill();
      }
      panel.reading.textContent = `${dateText(at)} · ${value === null ? '缺失' : typeof value === 'string' ? value : number.format(value) + ' ' + panel.unit}`;
    } else {
      panel.reading.textContent = '悬停查看采样点，拖动选取时间范围';
    }
    if (drag?.canvas === canvas) {
      ctx.fillStyle = '#7dd3fc30';
      ctx.fillRect(x(Math.min(drag.start, drag.current)), top, Math.abs(x(drag.start) - x(drag.current)), bottom - top);
    }
  }

  function axisLabel(value) {
    if (value >= 10000 && value % 10000 === 0) return number.format(value / 10000) + '万';
    if (value > 0 && value < 0.00001) return value.toExponential(2);
    return number.format(value);
  }

  function drawSeries(ctx, panel, first, last, x, y) {
    ctx.strokeStyle = panel.color;
    ctx.lineWidth = 1.75;
    ctx.lineJoin = 'round';
    ctx.beginPath();
    let previous = null;
    for (let i = first; i < last; i++) {
      const value = panel.samples[i];
      if (value !== null) {
        const px = x(times[i]), py = y(value);
        if (previous === null || times[i] - times[i - 1] > gapLimit || panel.categorical && previous !== value) {
          ctx.moveTo(px, py);
        } else {
          ctx.lineTo(px, py);
        }
      }
      previous = value;
    }
    ctx.stroke();
    ctx.fillStyle = panel.color;
    for (let i = first; i < last; i++) {
      const value = panel.samples[i];
      if (value !== null) ctx.fillRect(x(times[i]) - 0.8, y(value) - 0.8, 1.6, 1.6);
    }
  }

  const observer = new ResizeObserver(drawAll);
  observer.observe(el('charts'));
  drawAll();
})();
