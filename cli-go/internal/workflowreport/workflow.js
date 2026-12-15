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
  function fitText(element, maxWidth) {
    const width = element.getComputedTextLength();
    if (width > maxWidth) {
      element.setAttribute("textLength", maxWidth);
      element.setAttribute("lengthAdjust", "spacingAndGlyphs");
    }
    return Math.min(width, maxWidth);
  }
  const labelPadding = 5;
  const labelObstacles = [];
  let graphHeight = diagram.Height;
  function blockLabelArea(x, y, width, height) {
    labelObstacles.push({
      left: x - labelPadding, right: x + width + labelPadding,
      top: y - labelPadding, bottom: y + height + labelPadding
    });
  }
  for (const node of diagram.Nodes) blockLabelArea(node.X, node.Y, node.Width, node.Height);
  for (const output of diagram.Outputs) blockLabelArea(output.X, output.Y, output.Width, output.Height);

  function nearestFreePosition(origin, min, max, blocked) {
    let start = min;
    let best;
    function consider(end) {
      if (start > end) return;
      const position = Math.min(Math.max(origin, start), end);
      if (best === undefined || Math.abs(position - origin) < Math.abs(best - origin)) best = position;
    }
    blocked.sort((a, b) => a[0] - b[0]);
    for (const [left, right] of blocked) {
      consider(Math.min(left, max));
      start = Math.max(start, right);
      if (start > max) return best;
    }
    consider(max);
    return best;
  }

  function positionEdgeLabel(label, edge) {
    const box = label.getBBox();
    const x = Math.min(Math.max(box.x, labelPadding), diagram.Width - box.width - labelPadding);
    const y = Math.min(Math.max(box.y, labelPadding), graphHeight - box.height - labelPadding);
    const verticalBlocks = [];
    const horizontalBlocks = [];
    for (const obstacle of labelObstacles) {
      if (x < obstacle.right && x + box.width > obstacle.left) {
        verticalBlocks.push([obstacle.top - box.height, obstacle.bottom]);
      }
      if (y < obstacle.bottom && y + box.height > obstacle.top) {
        horizontalBlocks.push([obstacle.left - box.width, obstacle.right]);
      }
    }
    const freeY = nearestFreePosition(y, labelPadding, graphHeight - box.height - labelPadding, verticalBlocks);
    const freeX = nearestFreePosition(x, labelPadding, diagram.Width - box.width - labelPadding, horizontalBlocks);
    let left = x;
    let top = y;
    if (freeY !== undefined && (freeX === undefined || Math.abs(freeY - y) <= Math.abs(freeX - x))) {
      top = freeY;
    } else if (freeX !== undefined) {
      left = freeX;
    } else {
      top = graphHeight;
      graphHeight = top + box.height + labelPadding;
    }
    label.setAttribute("x", edge.LabelAt.X + left - box.x);
    label.setAttribute("y", edge.LabelAt.Y - 8 + top - box.y);
    blockLabelArea(left, top, box.width, box.height);
  }

  for (const stage of diagram.Stages) {
    rect(svg, stage, "stage-box");
    const heading = add(svg, "text", {x: stage.X + 17, y: stage.Y + 30, class: "stage-heading"}, stage.Title);
    const box = heading.getBBox();
    blockLabelArea(box.x, box.y, box.width, box.height);
  }
  const edges = diagram.Edges.map(edge => {
    const group = add(svg, "g", {class: edge.Kind ? "edge " + edge.Kind : "edge"});
    add(group, "path", {d: edge.Path, class: "edge-line"});
    add(group, "path", {d: edge.Arrow, class: "edge-arrow"});
    const label = edge.Label && add(svg, "text", {
      x: edge.LabelAt.X, y: edge.LabelAt.Y - 8, "text-anchor": "middle", class: "edge-label"
    }, edge.Label);
    if (label) positionEdgeLabel(label, edge);
    return {edge, group, label};
  });

  const cards = new Map();
  function registerCard(card, group) {
    cards.set(card, group);
    group.addEventListener("click", () => select(card));
    group.addEventListener("keydown", event => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        select(card);
      }
    });
  }
  for (const node of diagram.Nodes) {
    const title = node.Elapsed ? node.Name + " · 耗时 " + node.Elapsed : node.Name;
    const group = add(svg, "g", {class: "node " + node.Kind, tabindex: "0", role: "button",
      "aria-label": title, "aria-pressed": "false"});
    rect(group, node, "card");
    add(group, "title", {}, title);
    const headerY = node.Y + 17;
    let available = node.Width - 20;
    if (node.Elapsed) {
      const elapsed = add(group, "text", {
        x: node.X + node.Width - 10, y: headerY, "text-anchor": "end", class: "node-elapsed"
      });
      add(elapsed, "tspan", {}, "耗时 ");
      add(elapsed, "tspan", {class: "elapsed-value"}, node.Elapsed);
      available -= fitText(elapsed, available - (node.Process ? 48 : 0)) + 12;
    }
    if (node.Process) {
      const process = add(group, "text", {x: node.X + 10, y: headerY, class: "process"}, node.Process);
      fitText(process, available);
    }
    const showExecution = node.Kind === "";
    const label = add(group, "text", {
      "text-anchor": showExecution ? "start" : "middle",
      "dominant-baseline": showExecution ? "auto" : "central",
      class: "node-name"
    });
    const x = node.X + (showExecution ? 12 : node.Width / 2);
    const textCenter = node.Y + node.Height / 2 + (showExecution ? (node.Process || node.Elapsed ? 3 : -6) : 0);
    node.NameLines.forEach((line, index) => {
      const y = textCenter + (index - (node.NameLines.length - 1) / 2) * 18;
      const span = add(label, "tspan", {x, y}, line);
      fitText(span, node.Width - 24);
    });
    if (showExecution) {
      const footerY = node.Y + node.Height - 10;
      const status = add(group, "text", {
        x: node.X + node.Width - 10, y: footerY, "text-anchor": "end", class: "node-status " + node.StatusColor
      }, node.StatusLabel || node.Status || "-");
      const statusWidth = fitText(status, node.Width / 3);
      const period = add(group, "text", {x: node.X + 10, y: footerY, class: "node-period"}, "最新周期：" + (node.Period || "-"));
      fitText(period, node.Width - statusWidth - 30);
    }
    registerCard(node, group);
  }
  for (const output of diagram.Outputs) {
    const group = add(svg, "g", {class: "node model-output-card", tabindex: "0", role: "button",
      "aria-label": output.Name, "aria-pressed": "false"});
    rect(group, output, "model-output-box");
    let y = output.Y + 22;
    for (const row of output.Rows) {
      add(group, "text", {x: output.X + 12, y, class: "model-output-field"}, row.Label);
      for (const line of row.Lines) {
        const value = add(group, "text", {x: output.X + 86, y, class: "model-output-value " + row.Color}, line);
        fitText(value, output.Width - 98);
        y += 18;
      }
    }
    registerCard(output, group);
  }

  function showOutputDetails(output, heading) {
    add(details, heading, {}, output.Name);
    const list = add(details, "dl", {class: "output-details"});
    for (const row of output.Rows) {
      add(list, "dt", {}, row.Label);
      add(list, "dd", {}, row.Value);
    }
  }
  let selected;
  function select(card) {
    selected = card !== selected ? card : undefined;
    for (const [item, group] of cards) {
      const active = item === selected;
      group.classList.toggle("selected", active);
      group.setAttribute("aria-pressed", String(active));
    }
    for (const {edge, group, label} of edges) {
      const active = !!selected && (selected.Rows ? edge.OutputIndex === selected.Index :
        edge.Source === selected.ID || edge.Target === selected.ID);
      group.classList.toggle("active", active);
      group.classList.toggle("muted", !!selected && !active);
      if (label) label.classList.toggle("muted", !!selected && !active);
    }
    details.hidden = !selected;
    details.replaceChildren();
    if (!selected) return;
    if (selected.Rows) {
      showOutputDetails(selected, "h2");
      return;
    }
    add(details, "h2", {}, selected.Name);
    const list = add(details, "dl");
    const execution = selected.Kind === "" ? {最新周期: selected.Period, 状态: selected.StatusLabel || selected.Status} : {};
    for (const [label, value] of Object.entries({
      模块: selected.Stage, 类型: selected.Process, ...execution, 耗时: selected.Elapsed,
      "节点 ID": selected.ID, "任务 ID": selected.TaskID, "作业 ID": selected.JobID
    })) {
      if (!value) continue;
      add(list, "dt", {}, label);
      add(list, "dd", {}, value);
    }
    if (selected.Kind === "output") {
      for (const output of diagram.Outputs) {
        if (output.SourceID === selected.ID) showOutputDetails(output, "h3");
      }
    }
  }

  const initial = {x: 0, y: 0, width: diagram.Width, height: graphHeight};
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

  let first = diagram.Nodes[0];
  for (const node of diagram.Nodes) {
    if (node.Stage !== first.Stage) break;
    if (node.Y < first.Y || (node.Y === first.Y && node.X < first.X)) first = node;
  }
  select(first ?? diagram.Outputs[0]);
})();
