(() => {
  "use strict";

  const svg = document.getElementById("graph");
  const details = document.getElementById("details");
  function add(parent, tag, attributes = {}, text) {
    const element = parent.namespaceURI === "http://www.w3.org/2000/svg" || parent === svg
      ? document.createElementNS(svg.namespaceURI, tag) : document.createElement(tag);
    for (const [key, value] of Object.entries(attributes)) element.setAttribute(key, value);
    if (text !== undefined) element.textContent = text;
    parent.append(element);
    return element;
  }
  function rect(parent, box, classname) {
    return add(parent, "rect", {x: box.X, y: box.Y, width: box.Width, height: box.Height, rx: 9, class: classname});
  }

  const defs = add(svg, "defs");
  for (const [id, color] of [["arrow", "#78a5c9"], ["warm-arrow", "#f9ca70"]]) {
    const marker = add(defs, "marker", {
      id, viewBox: "0 0 10 10", refX: 10, refY: 5,
      markerWidth: 7, markerHeight: 7, orient: "auto-start-reverse"
    });
    add(marker, "path", {d: "M0 0L10 5L0 10Z", fill: color});
  }
  for (const stage of diagram.Stages) {
    rect(svg, stage, "stage-box");
    add(svg, "text", {x: stage.X + 17, y: stage.Y + 30, class: "stage-heading"}, stage.Title);
  }
  const edges = diagram.Edges.map(edge => {
    const path = add(svg, "path", {d: edge.Path, class: edge.Warm ? "edge warm" : "edge",
      "marker-end": edge.Warm ? "url(#warm-arrow)" : "url(#arrow)"});
    const label = edge.Label && add(svg, "text", {
      x: edge.LabelAt.X, y: edge.LabelAt.Y - 8, "text-anchor": "middle", class: "edge-label"
    }, edge.Label);
    return {edge, path, label};
  });

  const cards = new Map();
  for (const node of diagram.Nodes) {
    const group = add(svg, "g", {class: "node " + node.Kind, tabindex: "0", role: "button",
      "aria-label": node.Name, "aria-pressed": "false"});
    rect(group, node, "card");
    add(group, "title", {}, node.Name);
    if (node.Process) add(group, "text", {x: node.X + 9, y: node.Y + 16, class: "process"}, node.Process);
    const label = add(group, "text", {"text-anchor": "middle", class: "node-name"});
    const center = node.X + node.Width / 2;
    const maxLines = node.Process ? 2 : 3;
    const lines = wrap(label, node.Name, node.Width - 24, maxLines);
    label.setAttribute("y", node.Y + node.Height / 2 + (node.Process ? 9 : 5) - (lines.length - 1) * 8);
    label.replaceChildren();
    lines.forEach((line, index) => add(label, "tspan", {x: center, dy: index ? 16 : 0}, line));
    for (const port of Object.values(node.Ports)) {
      add(group, "circle", {cx: port.X, cy: port.Y, r: 2.6, class: "port"});
    }
    cards.set(node.ID, group);
    group.addEventListener("click", () => select(node));
    group.addEventListener("keydown", event => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        select(node);
      }
    });
  }

  function wrap(element, text, width, maxLines) {
    const chars = Array.from(text);
    const lines = [];
    let line = "";
    for (const [index, char] of chars.entries()) {
      const lastLine = lines.length === maxLines - 1;
      const remainder = lastLine && index < chars.length - 1;
      element.textContent = line + char + (remainder ? "…" : "");
      if (line && element.getComputedTextLength() > width) {
        if (lastLine) {
          lines.push(line + "…");
          return lines;
        }
        lines.push(line);
        line = char;
      } else {
        line += char;
      }
    }
    return [...lines, line];
  }

  let selected;
  function select(node) {
    selected = node && selected?.ID !== node.ID ? node : undefined;
    for (const [id, group] of cards) {
      const active = id === selected?.ID;
      group.classList.toggle("selected", active);
      group.setAttribute("aria-pressed", String(active));
    }
    for (const {edge, path, label} of edges) {
      const active = !!selected && (edge.Source === selected.ID || edge.Target === selected.ID);
      path.classList.toggle("active", active);
      path.classList.toggle("muted", !!selected && !active);
      if (label) label.classList.toggle("muted", !!selected && !active);
    }
    details.hidden = !selected;
    details.replaceChildren();
    if (!selected) return;
    add(details, "h2", {}, selected.Name);
    const list = add(details, "dl");
    for (const [label, value] of Object.entries({
      模块: selected.Stage, 类型: selected.Process, 状态: selected.Status,
      "节点 ID": selected.ID, "任务 ID": selected.TaskID, "作业 ID": selected.JobID
    })) {
      if (!value) continue;
      add(list, "dt", {}, label);
      add(list, "dd", {}, value);
    }
  }

  const initial = {x: 0, y: 0, width: diagram.Width, height: diagram.Height};
  let view = {...initial};
  svg.style.aspectRatio = initial.width + " / " + initial.height;
  function draw() {
    svg.setAttribute("viewBox", [view.x, view.y, view.width, view.height].join(" "));
  }
  function scaleAt(factor, x, y) {
    const limit = Math.max(initial.width, initial.height);
    const width = view.width * factor;
    if (width < Math.min(initial.width / 10, 120) || width > limit * 4) return;
    view = {x: x + (view.x - x) * factor, y: y + (view.y - y) * factor,
      width, height: view.height * factor};
    draw();
  }
  function zoom(factor) {
    scaleAt(factor, view.x + view.width / 2, view.y + view.height / 2);
  }
  document.getElementById("zoom-in").addEventListener("click", () => zoom(0.72));
  document.getElementById("zoom-out").addEventListener("click", () => zoom(1 / 0.72));
  document.getElementById("fit").addEventListener("click", () => { view = {...initial}; draw(); });
  svg.addEventListener("wheel", event => {
    if (!event.ctrlKey && !event.metaKey) return;
    const matrix = svg.getScreenCTM();
    if (!matrix) return;
    event.preventDefault();
    const at = new DOMPoint(event.clientX, event.clientY).matrixTransform(matrix.inverse());
    scaleAt(event.deltaY > 0 ? 1.18 : 1 / 1.18, at.x, at.y);
  }, {passive: false});
  let drag;
  svg.addEventListener("pointerdown", event => {
    if (event.button !== 0 || event.target.closest(".node")) return;
    const matrix = svg.getScreenCTM();
    if (!matrix) return;
    drag = {x: event.clientX, y: event.clientY, scale: matrix.a, start: {...view}, moved: false};
    svg.setPointerCapture(event.pointerId);
    svg.classList.add("dragging");
  });
  svg.addEventListener("pointermove", event => {
    if (!drag) return;
    const dx = event.clientX - drag.x;
    const dy = event.clientY - drag.y;
    drag.moved ||= Math.abs(dx) + Math.abs(dy) > 3;
    view.x = drag.start.x - dx / drag.scale;
    view.y = drag.start.y - dy / drag.scale;
    draw();
  });
  function stopDrag(event) {
    if (drag && !drag.moved && event.type === "pointerup") select();
    drag = undefined;
    svg.classList.remove("dragging");
  }
  svg.addEventListener("pointerup", stopDrag);
  svg.addEventListener("pointercancel", stopDrag);
  draw();
})();
