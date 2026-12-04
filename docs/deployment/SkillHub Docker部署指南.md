# SkillHub 宿主机 `docker run` 完整部署指南

本文档记录在 **无 `docker compose`** 的 **Linux `amd64`** 宿主机（兼容 EulerOS 4.18 等较旧内核及旧版 Docker）上，使用纯 `docker run` 部署开源企业级 Agent Skill 管理市场 **`iflytek/skillhub`** 的完整步骤。

本方案采用五件套架构（**`skillhub-web` + `skillhub-server` + `skillhub-scanner` + `postgres` + `redis`**）：
- 不部署 `skillhub-github-sync`；
- 包含 `skillhub-scanner`（支持纯内网静态规则扫描，不配置 LLM API Key 即可运行；发布公开或命名空间可见技能时后端要求必须启用安全扫描器）；
- 使用内置 `local` 本地文件存储（持久化到 Docker 数据卷），无需额外搭建 MinIO / S3；
- 适用于企业内网或离线环境私有化部署。

---

## 1. 环境与端口规划

- **宿主机架构**：Linux `amd64`
- **容器运行时**：Docker（无需 `docker compose`）
- **端口规划（宿主机 → 容器）**：

| 服务 | 容器名 | 宿主机端口 → 容器端口 | 说明 |
| --- | --- | --- | --- |
| 前端 Web UI | `skillhub-web` | `13111 → 80`（可按需修改） | 浏览器与 CLI 统一访问入口（静态资源 + `/api/` 反向代理） |
| 后端服务 | `skillhub-server` | 仅内网 `8080` | Spring Boot 后端 API、鉴权、统计与存储管理，不暴露宿主机 |
| 安全扫描 | `skillhub-scanner` | 仅内网 `8000` | Skill 包安全扫描服务（离线静态扫描，无需外部 LLM），不暴露宿主机 |
| 数据库 | `skillhub-postgres` | 仅内网 `5432` | PostgreSQL 16，存储元数据、用户、权限与统计数据，不暴露宿主机 |
| 缓存与会话 | `skillhub-redis` | 仅内网 `6379` | Redis 7，存储会话、限流与异步事件，不暴露宿主机 |

> 5 个容器加入同一个自定义 Docker 网络 `skillhub-net`，彼此通过容器名通信，宿主机只需对外开放前端入口端口（示例为 `13111`）。

---

## 2. 准备 5 个镜像

### 方式一：宿主机可直接访问外网 / 内部镜像源

```bash
docker pull ghcr.io/iflytek/skillhub-server:latest
docker pull ghcr.io/iflytek/skillhub-web:latest
docker pull ghcr.io/iflytek/skillhub-scanner:latest
docker pull postgres:16-alpine
docker pull redis:7-alpine

# 核对 5 个镜像均已就位
docker images | grep -E "skillhub|postgres|redis"
```

### 方式二：离线内网环境（联网机导出 → 目标机导入）

在联网机器上拉取 `linux/amd64` 架构镜像并打包（如果在 Apple Silicon Mac 上导出，务必保留 `--platform linux/amd64`）：

```bash
docker pull --platform linux/amd64 ghcr.io/iflytek/skillhub-server:latest
docker pull --platform linux/amd64 ghcr.io/iflytek/skillhub-web:latest
docker pull --platform linux/amd64 ghcr.io/iflytek/skillhub-scanner:latest
docker pull --platform linux/amd64 postgres:16-alpine
docker pull --platform linux/amd64 redis:7-alpine

docker save -o skillhub-images-amd64.tar \
  ghcr.io/iflytek/skillhub-server:latest \
  ghcr.io/iflytek/skillhub-web:latest \
  ghcr.io/iflytek/skillhub-scanner:latest \
  postgres:16-alpine \
  redis:7-alpine
```

将 `skillhub-images-amd64.tar` 拷贝到目标 Linux 服务器后导入：

```bash
docker load -i skillhub-images-amd64.tar
```

---

## 3. 创建网络、数据卷与基础配置变量

先创建容器互通网络和持久化数据卷，并在当前终端设置部署参数（**请务必替换密码和真实服务器 IP，并妥善保存生成的密钥**）：

```bash
# 1. 创建自定义网络与持久化卷
docker network create skillhub-net
docker volume create skillhub-pgdata
docker volume create skillhub-redisdata
docker volume create skillhub-storage

# 2. 生成匿名下载 Cookie 签名密钥（必填，重建容器时需复用同一个值）
export SKILLHUB_ANON_SECRET="$(openssl rand -hex 32)"
echo "请妥善保存 SKILLHUB_ANON_SECRET=${SKILLHUB_ANON_SECRET}"

# 3. 设置密码与对外访问地址（请替换为实际值）
export SKILLHUB_PG_PASS='ChangeMePostgres123'
export SKILLHUB_REDIS_PASS='ChangeMeRedis123'
export SKILLHUB_ADMIN_USER='admin'
export SKILLHUB_ADMIN_PASS='ChangeMeAdmin!2026'
export SKILLHUB_WEB_PORT='13111'
export SKILLHUB_PUBLIC_URL='http://<服务器真实IP>:13111'
```

> **参数说明**：
> - `SKILLHUB_PUBLIC_URL`（对应 `SKILLHUB_PUBLIC_BASE_URL`）：用于生成页面上的 CLI 安装命令、下载链接和登录回调地址。**必须填写浏览器实际可访问的真实 IP 或域名，禁止填写 `0.0.0.0`**。
> - `SKILLHUB_ADMIN_PASS`（对应 `BOOTSTRAP_ADMIN_PASSWORD`）：由你自行设定的网页管理后台初始超级管理员登录密码。
> - `SKILLHUB_ANON_SECRET`（对应 `SKILLHUB_DOWNLOAD_ANON_COOKIE_SECRET`）：后端启动必填密钥，不传或使用默认占位符会启动报错。

---

## 4. 按顺序启动 5 个容器

### 4.1 启动 PostgreSQL 16

```bash
docker run -d \
  --name skillhub-postgres \
  --network skillhub-net \
  --restart unless-stopped \
  -e POSTGRES_DB=skillhub \
  -e POSTGRES_USER=skillhub \
  -e POSTGRES_PASSWORD="${SKILLHUB_PG_PASS}" \
  -v skillhub-pgdata:/var/lib/postgresql/data \
  postgres:16-alpine
```

等待数据库就绪（返回 `accepting connections` 再继续）：

```bash
docker exec skillhub-postgres pg_isready -U skillhub -d skillhub
```

### 4.2 启动 Redis 7

```bash
docker run -d \
  --name skillhub-redis \
  --network skillhub-net \
  --restart unless-stopped \
  -v skillhub-redisdata:/data \
  redis:7-alpine \
  redis-server --appendonly yes --requirepass "${SKILLHUB_REDIS_PASS}"
```

### 4.3 启动 `skillhub-scanner`（安全扫描服务）

不配置外部 LLM API Key 时自动以离线静态规则模式运行，适用于纯内网环境：

```bash
docker run -d \
  --name skillhub-scanner \
  --network skillhub-net \
  --restart unless-stopped \
  -e SKILLHUB_SCANNER_MAX_CONCURRENT_SCANS=1 \
  -e SKILLHUB_SCANNER_HARD_TIMEOUT_SECONDS=930 \
  -e SKILLHUB_SCANNER_MAX_UPLOAD_SIZE_BYTES=110100480 \
  ghcr.io/iflytek/skillhub-scanner:latest
```

验证扫描服务就绪（返回正常响应即可继续）：

```bash
docker exec skillhub-scanner python -c "import urllib.request; print(urllib.request.urlopen('http://127.0.0.1:8000/health', timeout=2).read().decode())"
```

### 4.4 启动 `skillhub-server`（后端服务）

```bash
docker run -d \
  --name skillhub-server \
  --network skillhub-net \
  --restart unless-stopped \
  -e SPRING_PROFILES_ACTIVE=docker \
  -e SPRING_DATASOURCE_URL=jdbc:postgresql://skillhub-postgres:5432/skillhub \
  -e SPRING_DATASOURCE_USERNAME=skillhub \
  -e SPRING_DATASOURCE_PASSWORD="${SKILLHUB_PG_PASS}" \
  -e SPRING_DATA_REDIS_HOST=skillhub-redis \
  -e SPRING_DATA_REDIS_PORT=6379 \
  -e SPRING_DATA_REDIS_PASSWORD="${SKILLHUB_REDIS_PASS}" \
  -e SPRING_DATA_REDIS_DATABASE=0 \
  -e SKILLHUB_STORAGE_PROVIDER=local \
  -e STORAGE_BASE_PATH=/var/lib/skillhub/storage \
  -e SKILLHUB_PUBLIC_BASE_URL="${SKILLHUB_PUBLIC_URL}" \
  -e SKILLHUB_DOWNLOAD_ANON_COOKIE_SECRET="${SKILLHUB_ANON_SECRET}" \
  -e SKILLHUB_SECURITY_SCANNER_ENABLED=true \
  -e SKILLHUB_SECURITY_SCANNER_URL=http://skillhub-scanner:8000 \
  -e SKILLHUB_SECURITY_SCANNER_MODE=upload \
  -e SKILLHUB_BUILTIN_SKILLS_ENABLED=false \
  -e SESSION_COOKIE_SECURE=false \
  -e BOOTSTRAP_ADMIN_ENABLED=true \
  -e BOOTSTRAP_ADMIN_USERNAME="${SKILLHUB_ADMIN_USER}" \
  -e BOOTSTRAP_ADMIN_PASSWORD="${SKILLHUB_ADMIN_PASS}" \
  -v skillhub-storage:/var/lib/skillhub/storage \
  ghcr.io/iflytek/skillhub-server:latest
```

> **说明**：
> - `SKILLHUB_BUILTIN_SKILLS_ENABLED=false` 用于跳过启动时从外网下载 29 个官方预置示例 Skill，避免内网环境启动超时告警；若服务器可访问外网且需要官方示例 Skill，可改为 `true`。
> - 若后续通过 HTTPS 对外提供服务，请将 `SESSION_COOKIE_SECURE` 改为 `true`，并把 `SKILLHUB_PUBLIC_BASE_URL` 改为 `https://...`。

### 4.5 启动 `skillhub-web`（前端服务）

```bash
docker run -d \
  --name skillhub-web \
  --network skillhub-net \
  --restart unless-stopped \
  --security-opt seccomp=unconfined \
  -p "${SKILLHUB_WEB_PORT}:80" \
  -e SKILLHUB_API_UPSTREAM=http://skillhub-server:8080 \
  ghcr.io/iflytek/skillhub-web:latest
```

> **说明**：
> - `SKILLHUB_API_UPSTREAM=http://skillhub-server:8080` 用于指示 Nginx 将 `/api/` 等接口请求反向代理到后端容器 `skillhub-server` 默认监听的 `8080` 端口。
> - `--security-opt seccomp=unconfined` 用于兼容 EulerOS 4.18 等较旧内核/旧版 Docker 运行 Debian 13 (`nginx:1.30.7-trixie`) 镜像，避免入口脚本被误判不可执行（详见第 8 节问题 3）。
> - **可选：如需通过 `/skillhub` 子路径访问**（如 `http://<域名或IP>:13111/skillhub`），请同时对齐以下三个环境变量（**注意末尾斜杠区别**）：
>   - `skillhub-server`：`SKILLHUB_PUBLIC_BASE_URL=http://<域名或IP>:13111/skillhub`（**不带末尾 `/`**）
>   - `skillhub-web`：增加 `-e SKILLHUB_WEB_BASE_PATH=/skillhub/`（**带末尾 `/`**）和 `-e SKILLHUB_WEB_API_BASE_URL=/skillhub`（**不带末尾 `/`**）

---

## 5. 启动验证与首次登录

1. **检查 5 个容器运行状态**：
   ```bash
   docker ps --filter "name=skillhub-"
   ```
   确认 5 个容器状态均为 `Up`，且 `skillhub-scanner`、`skillhub-web` 状态变为 `(healthy)`。

2. **检查前端初始化脚本执行日志**：
   ```bash
   docker logs skillhub-web | head -n 30
   ```
   正常应看到 `Launching /docker-entrypoint.d/20-base-path.sh`、`20-envsubst-on-templates.sh` 等日志，不再出现 `Ignoring ... not executable`。

3. **检查后端启动日志**：
   ```bash
   docker logs --tail 50 skillhub-server
   ```

4. **浏览器登录**：
   打开 `http://<服务器真实IP>:13111`（如之前打开过失败页面，建议按 `Ctrl + Shift + R` / `Cmd + Shift + R` 强制刷新），使用设置的 `SKILLHUB_ADMIN_USER` / `SKILLHUB_ADMIN_PASS` 登录管理后台。

5. **安全收口建议**：
   首次登录成功并在后台修改管理员密码后，生产环境建议重建 `skillhub-server` 容器并将 `BOOTSTRAP_ADMIN_ENABLED` 改为 `false`（不影响已写入数据库的管理员账号）。

---

## 6. 端口自定义说明

### 6.1 修改对外访问端口（推荐，无需改动容器内部端口）
仅需修改两处并重建对应容器：
- `skillhub-web` 的 `-p <新宿主机端口>:80`；
- `skillhub-server` 的 `SKILLHUB_PUBLIC_BASE_URL=http://<服务器真实IP>:<新宿主机端口>`。

### 6.2 修改 `skillhub-server` 容器内部端口
在自定义网络下通常无需修改 `8080`。若确需修改（如使用 `--network host`），必须两端联动：
- `skillhub-server` 增加 `-e SERVER_PORT=18080`；
- `skillhub-web` 同步修改 `-e SKILLHUB_API_UPSTREAM=http://skillhub-server:18080`。

### 6.3 修改 `skillhub-web` 容器内部端口
`skillhub-web` 默认在容器内写死 `listen 80;`。如需修改内部监听端口，可从镜像导出模板、修改 `listen` 端口后只读挂载覆盖：

```bash
docker run --rm ghcr.io/iflytek/skillhub-web:latest \
  cat /etc/nginx/templates/default.conf.template > /opt/skillhub/default.conf.template

# 修改 /opt/skillhub/default.conf.template 中的 listen 80; 为目标端口（如 listen 8081;）
# 启动 skillhub-web 时增加：
# -v /opt/skillhub/default.conf.template:/etc/nginx/templates/default.conf.template:ro
```

---

## 7. 前端界面定制（零构建 `sub_filter` 方案，适配 `/skillhub` 子路径）

不修改源码、不重新编译镜像，通过向 `skillhub-web` 容器挂载外置脚本和模板，实现以下 9 项界面定制：
- 隐藏「技能市场」搜索框下方的整行 **“来源”** 筛选栏（去除 GitHub 同步来源筛选）；
- 隐藏顶部导航栏中的 **“开源技能”** 入口；
- 隐藏管理后台侧边栏中的 **`github-sync`** 菜单链接；
- 隐藏标签下方原生的 **“已选命名空间清除按钮”**（避免与自定义命名空间栏重复）；
- 去除搜索框 `placeholder` 中的 **“或@命名空间”** 提示文案，并在选中命名空间时不回填 `@<slug>` 到搜索框（同时保持在当前命名空间内搜索关键词正常生效）；
- 在「标签」正上方独立一行新增 **“命名空间”** 横向筛选栏（支持未登录访问、无刷新 SPA 切换，按自定义显示名称展示），并展开显示 **全部标签**（不再折叠进“更多标签”）；
- 将技能卡片右上角的 `@<slug>` 替换为对应命名空间的 **显示名称**（自动跳过 `<code>`/`<pre>`，不影响 CLI 安装命令）；
- 将「技能市场」每个卡片底部一栏改为 **左=作者（`ownerDisplayName`）、右=更新时间**（与「最新发布」卡片底部样式一致，零额外接口请求）。

### 7.1 创建外置定制脚本 `/opt/skillhub/custom-hide.js`

```bash
mkdir -p /opt/skillhub

cat > /opt/skillhub/custom-hide.js <<'EOF'
(function () {
  var NAMESPACES = [
    { slug: "wiserec", displayName: "搜推广工程平台" },
    { slug: "appgallery", displayName: "AppGallery开发部" },
    { slug: "pps", displayName: "广告业务部" },
  ];

  var SOURCE_LABELS = ["来源", "来源:", "来源：", "Source", "Source:"];
  var TAG_LABELS = ["标签", "标签:", "标签：", "Labels", "Label", "Labels:", "Label:"];
  var TOP_NAV_LABELS = ["开源技能", "Open Source Skills", "Open-Source Skills"];
  var BASE = window.location.pathname.indexOf("/skillhub") === 0 ? "/skillhub" : "";

  var NS_MAP = {};
  NAMESPACES.forEach(function (ns) {
    if (ns.slug) {
      NS_MAP["@" + ns.slug.toLowerCase()] = ns.displayName || ns.slug;
    }
  });

  var SKILL_OWNER_MAP = {};
  var SKILL_OWNER_BY_NAME = {};
  var labelCache = null;
  var labelLoading = false;
  var nativeInputValueSetter = Object.getOwnPropertyDescriptor(
    window.HTMLInputElement.prototype,
    "value"
  ).set;

  function collectSkillOwners(payload) {
    if (!payload) return;
    var list = null;
    if (Array.isArray(payload)) {
      list = payload;
    } else if (Array.isArray(payload.items)) {
      list = payload.items;
    } else if (payload.data && Array.isArray(payload.data.items)) {
      list = payload.data.items;
    } else if (Array.isArray(payload.data)) {
      list = payload.data;
    }
    if (!list) return;
    var updated = false;
    list.forEach(function (item) {
      if (!item || !item.ownerDisplayName) return;
      var dn = (item.displayName || item.name || "").trim();
      var ns = (item.namespace || "").replace(/^@/, "").toLowerCase();
      if (ns && dn) {
        SKILL_OWNER_MAP[ns + "::" + dn] = item.ownerDisplayName;
        updated = true;
      }
      if (dn) {
        SKILL_OWNER_BY_NAME[dn] = item.ownerDisplayName;
        updated = true;
      }
    });
    if (updated) {
      setTimeout(applyCustomizations, 0);
    }
  }

  // 拦截 fetch 捕获技能列表响应中的 ownerDisplayName（零额外请求）
  if (typeof window.fetch === "function" && !window.__shFetchWrapped) {
    window.__shFetchWrapped = true;
    var origFetch = window.fetch.bind(window);
    window.fetch = function (input, init) {
      var urlStr = typeof input === "string" ? input : (input && input.url ? input.url : "");
      return origFetch(input, init).then(function (resp) {
        if (urlStr && (urlStr.indexOf("/skills") !== -1 || urlStr.indexOf("/stars") !== -1)) {
          try {
            resp.clone().json().then(collectSkillOwners).catch(function () {});
          } catch (e) {}
        }
        return resp;
      });
    };
  }

  function fetchAllLabels(cb) {
    if (labelCache !== null) return cb(labelCache);
    if (labelLoading) return;
    labelLoading = true;
    fetch(BASE + "/api/web/labels", { credentials: "include" })
      .then(function (r) {
        if (!r.ok) throw new Error("HTTP " + r.status);
        return r.json();
      })
      .then(function (json) {
        var list = Array.isArray(json)
          ? json
          : (json && Array.isArray(json.data) ? json.data : []);
        labelCache = list.filter(function (item) {
          return item && item.slug;
        });
        cb(labelCache);
      })
      .catch(function () {
        labelCache = [];
      })
      .finally(function () {
        labelLoading = false;
      });
  }

  function getMarketSearchInput() {
    if (window.location.pathname.indexOf("/search") === -1) return null;
    var section = document.querySelector("section[aria-label]");
    if (section) {
      var inp = section.querySelector('input[type="text"], input[type="search"], input:not([type])');
      if (inp) return inp;
    }
    return document.querySelector("input[placeholder]");
  }

  // 剥离搜索框中自动填入的 "@<当前命名空间>" 前缀
  function stripSearchBoxNamespace() {
    var input = getMarketSearchInput();
    if (!input) return;
    var currentNs = (new URLSearchParams(window.location.search).get("namespace") || "")
      .replace(/^@/, "")
      .trim();
    if (!currentNs) return;

    var val = input.value || "";
    var re = new RegExp("^@" + currentNs.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + "(?:\\s+|$)", "i");
    if (re.test(val)) {
      var nextVal = val.replace(re, "");
      nativeInputValueSetter.call(input, nextVal);
      input.dispatchEvent(new Event("input", { bubbles: true }));
    }
  }

  function findNativeTagRow() {
    var result = null;
    document.querySelectorAll("span, div, label, p").forEach(function (el) {
      if (result || el.children.length > 0) return;
      if (el.closest && el.closest("#sh-namespace-bar, #sh-labels-bar")) return;
      var text = (el.textContent || "").trim();
      if (TAG_LABELS.indexOf(text) === -1) return;

      var parent = el.parentElement;
      for (var i = 0; i < 4 && parent; i++) {
        if (parent.querySelector("button") && (parent.textContent || "").length < 2000) {
          var row = parent;
          for (var j = 0; j < 3 && row.parentElement; j++) {
            var pStyle = window.getComputedStyle(row.parentElement);
            if (pStyle.display.indexOf("flex") !== -1 && pStyle.flexDirection === "row") {
              row = row.parentElement;
            } else {
              break;
            }
          }
          result = { row: row, labelEl: el };
          break;
        }
        parent = parent.parentElement;
      }
    });
    return result;
  }

  function applyPillStyle(btn, isActive) {
    btn.style.border = isActive ? "1px solid #2563eb" : "1px solid #e5e7eb";
    btn.style.background = isActive ? "#2563eb" : "#ffffff";
    btn.style.color = isActive ? "#ffffff" : "#374151";
  }

  function syncActiveStates() {
    var searchParams = new URLSearchParams(window.location.search);
    var currentNs = (searchParams.get("namespace") || "").replace(/^@/, "").toLowerCase();
    var currentLabel = (searchParams.get("label") || "").toLowerCase();

    document.querySelectorAll("#sh-namespace-bar button[data-ns]").forEach(function (btn) {
      applyPillStyle(btn, (btn.getAttribute("data-ns") || "").toLowerCase() === currentNs);
    });
    document.querySelectorAll("#sh-labels-bar button[data-label]").forEach(function (btn) {
      applyPillStyle(btn, (btn.getAttribute("data-label") || "").toLowerCase() === currentLabel);
    });
    setTimeout(stripSearchBoxNamespace, 0);
  }

  function updateQueryParam(key, value) {
    var url = new URL(window.location.href);
    if (value) {
      url.searchParams.set(key, value);
    } else {
      url.searchParams.delete(key);
    }
    // 无刷新更新 URL 并通知 TanStack Router 重新拉取列表
    window.history.pushState({}, "", url.pathname + url.search + url.hash);
    window.dispatchEvent(new PopStateEvent("popstate"));
    syncActiveStates();
  }

  // 在已选命名空间时拦截搜索提交，避免原生逻辑因搜索框不含 @xxx 而清掉 namespace
  function handleMarketSearchSubmit(e) {
    if (window.location.pathname.indexOf("/search") === -1) return;
    var currentNs = (new URLSearchParams(window.location.search).get("namespace") || "")
      .replace(/^@/, "")
      .trim();
    if (!currentNs) return;

    var input = getMarketSearchInput();
    if (!input) return;
    var raw = (input.value || "").trim();
    if (raw.charAt(0) === "@") return;

    e.preventDefault();
    e.stopImmediatePropagation();
    updateQueryParam("q", raw);
  }

  document.addEventListener(
    "keydown",
    function (e) {
      if (e.key !== "Enter") return;
      var input = getMarketSearchInput();
      if (input && e.target === input) {
        handleMarketSearchSubmit(e);
      }
    },
    true
  );

  document.addEventListener(
    "submit",
    function (e) {
      var input = getMarketSearchInput();
      if (input && e.target && e.target.contains && e.target.contains(input)) {
        handleMarketSearchSubmit(e);
      }
    },
    true
  );

  document.addEventListener(
    "click",
    function (e) {
      var btn = e.target && e.target.closest ? e.target.closest('[data-analytics-id="search.query.submit"]') : null;
      if (btn && btn.tagName === "BUTTON") {
        handleMarketSearchSubmit(e);
      }
    },
    true
  );

  function createPillButton(text, title, isActive, dataAttr, dataVal, onClick) {
    var btn = document.createElement("button");
    btn.type = "button";
    btn.textContent = text;
    if (title) btn.title = title;
    btn.setAttribute(dataAttr, dataVal);

    btn.style.padding = "4px 12px";
    btn.style.borderRadius = "9999px";
    btn.style.fontSize = "13px";
    btn.style.lineHeight = "20px";
    btn.style.cursor = "pointer";
    btn.style.transition = "all 0.15s";
    applyPillStyle(btn, isActive);

    btn.addEventListener("click", onClick);
    return btn;
  }

  function renderFilterBars() {
    if (window.location.pathname.indexOf("/search") === -1) return;

    var tagInfo = findNativeTagRow();
    if (!tagInfo || !tagInfo.row.parentElement) return;

    var searchParams = new URLSearchParams(window.location.search);

    if (!document.getElementById("sh-namespace-bar") && NAMESPACES.length) {
      var currentNs = (searchParams.get("namespace") || "").replace(/^@/, "").toLowerCase();

      var nsBar = document.createElement("div");
      nsBar.id = "sh-namespace-bar";
      nsBar.style.display = "flex";
      nsBar.style.flexWrap = "wrap";
      nsBar.style.alignItems = "center";
      nsBar.style.gap = "8px";
      nsBar.style.width = "100%";
      nsBar.style.marginTop = "16px";
      nsBar.style.marginBottom = "12px";

      var nsTitle = document.createElement("span");
      nsTitle.className = tagInfo.labelEl.className || "";
      nsTitle.textContent = "命名空间";
      nsTitle.style.flexShrink = "0";
      nsBar.appendChild(nsTitle);

      [{ slug: "", displayName: "全部" }].concat(NAMESPACES).forEach(function (ns) {
        nsBar.appendChild(
          createPillButton(
            ns.displayName || ns.slug,
            ns.slug ? "@" + ns.slug : "",
            ns.slug.toLowerCase() === currentNs,
            "data-ns",
            ns.slug,
            function () {
              updateQueryParam("namespace", ns.slug);
            }
          )
        );
      });

      tagInfo.row.parentElement.insertBefore(nsBar, tagInfo.row);
    }

    if (!document.getElementById("sh-labels-bar") && searchParams.get("starredOnly") !== "true") {
      fetchAllLabels(function (labels) {
        if (!labels || !labels.length) return;
        if (document.getElementById("sh-labels-bar")) return;

        var currentTagInfo = findNativeTagRow();
        if (!currentTagInfo || !currentTagInfo.row.parentElement) return;

        var currentLabel = (new URLSearchParams(window.location.search).get("label") || "").toLowerCase();

        var labelBar = document.createElement("div");
        labelBar.id = "sh-labels-bar";
        labelBar.style.display = "flex";
        labelBar.style.flexWrap = "wrap";
        labelBar.style.alignItems = "center";
        labelBar.style.gap = "8px";
        labelBar.style.width = "100%";
        labelBar.style.paddingTop = "10px";
        labelBar.style.borderTop = "1px solid #e5e7eb";

        var labelTitle = document.createElement("span");
        labelTitle.className = currentTagInfo.labelEl.className || "";
        labelTitle.textContent = "标签";
        labelTitle.style.flexShrink = "0";
        labelBar.appendChild(labelTitle);

        [{ slug: "", displayName: "全部" }].concat(labels).forEach(function (lb) {
          labelBar.appendChild(
            createPillButton(
              lb.displayName || lb.slug,
              lb.displayName || lb.slug,
              lb.slug.toLowerCase() === currentLabel,
              "data-label",
              lb.slug,
              function () {
                updateQueryParam("label", lb.slug);
              }
            )
          );
        });

        currentTagInfo.row.parentElement.insertBefore(labelBar, currentTagInfo.row);
        currentTagInfo.row.style.display = "none";
      });
    }

    syncActiveStates();
  }

  function replaceNamespaceBadges() {
    document.querySelectorAll("span, a, div, p").forEach(function (el) {
      if (el.children.length > 0) return;
      if (el.closest && el.closest("code, pre, input, textarea, #sh-namespace-bar, #sh-labels-bar")) return;
      var raw = (el.textContent || "").trim();
      var displayName = NS_MAP[raw.toLowerCase()];
      if (displayName) {
        el.textContent = displayName;
        if (!el.title) el.title = raw;
      }
    });
  }

  // 将“技能市场”卡片底部改为：左=作者(ownerDisplayName)，右=更新时间（与“最新发布”一致）
  function updateMarketCardFooters() {
    if (window.location.pathname.indexOf("/search") === -1) return;

    document.querySelectorAll('[role="link"]').forEach(function (card) {
      var h3 = card.querySelector("h3");
      if (!h3) return;

      var footer = card.querySelector(".border-t");
      if (!footer) return;

      // 1. 隐藏原右下角的来源标签（如“平台技能”/“GitHub 同步”）
      Array.prototype.slice.call(footer.children).forEach(function (child) {
        if (child.classList.contains("sh-card-owner") || child.classList.contains("sh-card-time")) return;
        if (child.classList.contains("ml-auto")) {
          child.style.display = "none";
        } else {
          // 原左侧时间节点移到右侧
          child.classList.add("sh-card-time");
          child.style.marginLeft = "auto";
          child.style.flexShrink = "0";
          child.style.whiteSpace = "nowrap";
        }
      });

      // 2. 匹配 ownerDisplayName 并插到左侧
      var displayName = (h3.getAttribute("title") || h3.textContent || "").trim();
      var nsEl = card.querySelector('[title^="@"]');
      var ns = nsEl ? (nsEl.getAttribute("title") || "").replace(/^@/, "").toLowerCase() : "";
      var owner = (ns && SKILL_OWNER_MAP[ns + "::" + displayName]) || SKILL_OWNER_BY_NAME[displayName] || "";
      if (!owner) return;

      var existingOwner = footer.querySelector(".sh-card-owner");
      if (existingOwner) {
        var nameSpan = existingOwner.querySelector(".sh-card-owner-name");
        if (nameSpan && nameSpan.textContent !== owner) {
          nameSpan.textContent = owner;
          existingOwner.title = owner;
        }
        return;
      }

      var ownerEl = document.createElement("span");
      ownerEl.className = "sh-card-owner";
      ownerEl.title = owner;
      ownerEl.style.display = "flex";
      ownerEl.style.minWidth = "0";
      ownerEl.style.flex = "1";
      ownerEl.style.alignItems = "center";
      ownerEl.style.gap = "4px";
      ownerEl.innerHTML =
        '<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="width:12px;height:12px;flex-shrink:0;"><path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/></svg>' +
        '<span class="sh-card-owner-name" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;"></span>';
      ownerEl.querySelector(".sh-card-owner-name").textContent = owner;

      footer.insertBefore(ownerEl, footer.firstChild);
    });
  }

  function applyCustomizations() {
    // (1) 隐藏技能市场搜索框下的整行“来源”筛选栏
    document.querySelectorAll("span, div, label, p").forEach(function (el) {
      if (el.children.length > 0) return;
      var text = (el.textContent || "").trim();
      if (SOURCE_LABELS.indexOf(text) === -1) return;

      var parent = el.parentElement;
      for (var i = 0; i < 3 && parent; i++) {
        var rowText = parent.textContent || "";
        if (
          (rowText.indexOf("平台技能") !== -1 || rowText.indexOf("GitHub") !== -1) &&
          rowText.length < 120
        ) {
          parent.style.display = "none";
          break;
        }
        parent = parent.parentElement;
      }
    });

    // (2) 隐藏顶部“开源技能”导航入口
    document.querySelectorAll("header a, header button, nav a, nav button").forEach(function (el) {
      var text = (el.textContent || "").trim();
      if (TOP_NAV_LABELS.indexOf(text) !== -1) {
        el.style.display = "none";
      }
    });

    // (3) 隐藏侧边栏的 github-sync 菜单链接
    document.querySelectorAll("a").forEach(function (a) {
      if ((a.getAttribute("href") || "").indexOf("github-sync") !== -1) {
        a.style.display = "none";
      }
    });

    // (4) 隐藏标签下方原生的“已选命名空间清除按钮”
    document.querySelectorAll('[data-analytics-id="search.namespace.clear"]').forEach(function (el) {
      el.style.display = "none";
    });

    // (5) 去除搜索框 placeholder 中的“或@命名空间”
    document.querySelectorAll("input[placeholder]").forEach(function (input) {
      var ph = input.getAttribute("placeholder") || "";
      var nextPh = ph
        .replace(/[，,、\s]*或\s*@?命名空间/g, "")
        .replace(/[，,、\s]*or\s+@?namespace/gi, "");
      if (nextPh !== ph) {
        input.setAttribute("placeholder", nextPh);
      }
    });

    // (6) 渲染“命名空间”栏 + 展开全部“标签”栏
    renderFilterBars();

    // (7) 将卡片右上角的 @slug 替换为对应“显示名称”
    replaceNamespaceBadges();

    // (8) 市场卡片底部改为：左=作者(ownerDisplayName)，右=时间
    updateMarketCardFooters();

    // (9) 去除搜索框中自动回填的 @<当前命名空间>
    stripSearchBoxNamespace();
  }

  new MutationObserver(applyCustomizations).observe(document.documentElement, {
    childList: true,
    subtree: true,
  });
  window.addEventListener("popstate", syncActiveStates);
  document.addEventListener("DOMContentLoaded", applyCustomizations);
  applyCustomizations();
})();
EOF

chmod 644 /opt/skillhub/custom-hide.js
```

### 7.2 导出并修改 Nginx 模板 `/opt/skillhub/default.conf.template`

```bash
docker run --rm ghcr.io/iflytek/skillhub-web:latest \
  cat /etc/nginx/templates/default.conf.template > /opt/skillhub/default.conf.template
chmod 644 /opt/skillhub/default.conf.template
```

编辑 `/opt/skillhub/default.conf.template`，在 `server { ... }` 块内加入以下配置（将脚本挂载在 `/etc/nginx/custom-hide.js` 并通过精确 `location` 暴露，避免与 `20-base-path.sh` 处理 `/usr/share/nginx/html/` 目录冲突）：

```nginx
gzip off;
sub_filter_once on;
sub_filter_types text/html;
sub_filter '</body>' '<script src="/skillhub/custom-hide.js"></script></body>';

location = /skillhub/custom-hide.js {
    alias /etc/nginx/custom-hide.js;
    default_type application/javascript;
    add_header Cache-Control "no-cache";
}
```

> 若采用根路径 `/` 部署而非 `/skillhub` 子路径，将上面两处的 `/skillhub/custom-hide.js` 改为 `/custom-hide.js` 即可。

### 7.3 重建并启动 `skillhub-web`

确认 `skillhub-server` 的 `SKILLHUB_PUBLIC_BASE_URL` 已设置为 `http://<域名或IP>:13111/skillhub`，然后重建 `skillhub-web`：

```bash
docker rm -f skillhub-web

docker run -d \
  --name skillhub-web \
  --network skillhub-net \
  --restart unless-stopped \
  --security-opt seccomp=unconfined \
  -p 13111:80 \
  -e SKILLHUB_API_UPSTREAM=http://skillhub-server:8080 \
  -e SKILLHUB_WEB_BASE_PATH=/skillhub/ \
  -e SKILLHUB_WEB_API_BASE_URL=/skillhub \
  -v /opt/skillhub/default.conf.template:/etc/nginx/templates/default.conf.template:ro \
  -v /opt/skillhub/custom-hide.js:/etc/nginx/custom-hide.js:ro \
  ghcr.io/iflytek/skillhub-web:latest
```

### 7.4 验证与维护

```bash
# 1. 确认容器健康
docker ps --filter "name=skillhub-web"

# 2. 确认 HTML 末尾已注入脚本标签
curl -s http://127.0.0.1:13111/skillhub/ | tail -n 5

# 3. 确认脚本可直接返回 200 OK
curl -I http://127.0.0.1:13111/skillhub/custom-hide.js
```

- **免重启微调**：后续需要增删隐藏项时，直接编辑宿主机 `/opt/skillhub/custom-hide.js` 保存后浏览器强刷（`Ctrl + Shift + R` / `Cmd + Shift + R`）即可生效；若发现“开源技能”未在 `<header>` / `<nav>` 标签内，可将选择器放宽为 `a, button`。
- **一键回滚**：移除 `docker run` 中的两行 `-v /opt/skillhub/...` 挂载并重建 `skillhub-web` 即可恢复原貌。

---

## 8. 常见问题与排障

### 问题 1：`skillhub-server` 启动报错 `SKILLHUB_DOWNLOAD_ANON_COOKIE_SECRET is required`
- **原因**：未传入匿名下载 Cookie 签名密钥，或传入了默认占位符。
- **解决**：使用 `openssl rand -hex 32` 生成 64 位随机十六进制字符串，通过 `-e SKILLHUB_DOWNLOAD_ANON_COOKIE_SECRET=...` 传入并重建 `skillhub-server`。

### 问题 2：内网环境 `skillhub-server` 日志出现 `BuiltinSkillRemotePackageDownloader ... HTTP connect timed out` / `failed=29`
- **现象**：日志中出现 `WARN` 级别的 `Skipping built-in skill ... because package download failed` 以及 `Built-in skill synchronization finished: total=29, published=0, ..., failed=29`。
- **说明**：这是后端启动后的异步后台任务在尝试从外网 CDN 拉取 29 个官方预置示例 Skill，内网无外网连通时会超时跳过，不影响 SkillHub 正常运行。在 `skillhub-server` 中设置 `-e SKILLHUB_BUILTIN_SKILLS_ENABLED=false` 即可彻底关闭。

### 问题 3：浏览器白屏/304，静态资源请求 `/__SKILLHUB_WEB_BASE_PATH__/...` 404，且 `skillhub-web` 健康检查 `/nginx-health` 404
- **特征**：执行 `docker logs skillhub-web | head -n 30` 时，能看到：
  ```text
  /docker-entrypoint.sh: Ignoring /docker-entrypoint.d/20-base-path.sh, not executable
  /docker-entrypoint.sh: Ignoring /docker-entrypoint.d/20-envsubst-on-templates.sh, not executable
  ```
- **根因**：宿主机使用旧内核（如 EulerOS 4.18）与较旧版本 Docker 的默认 seccomp 策略，而 `skillhub-web` 基于 Debian 13 (`nginx:1.30.7-trixie`)。新版 glibc 执行 `[ -x ... ]` 时调用 `faccessat2`，被旧 seccomp 拦截返回 `EPERM`，导致 `/docker-entrypoint.sh` 误判所有 `755` 权限脚本均“不可执行”而跳过，最终运行了 Nginx 默认的 `default.conf`（`server_name localhost`）且未替换 `__SKILLHUB_WEB_BASE_PATH__`。
- **解决**：
  - **推荐**：按 4.5 节给 `skillhub-web` 增加 `--security-opt seccomp=unconfined` 参数并重建容器。
  - **若安全策略禁止关闭 seccomp**：改用 `--entrypoint /bin/sh` 显式顺序执行初始化脚本后再启动 Nginx：
    ```bash
    docker run -d \
      --name skillhub-web \
      --network skillhub-net \
      --restart unless-stopped \
      -p 13111:80 \
      -e SKILLHUB_API_UPSTREAM=http://skillhub-server:8080 \
      --entrypoint /bin/sh \
      ghcr.io/iflytek/skillhub-web:latest \
      -c '. /docker-entrypoint.d/15-local-resolvers.envsh; for f in /docker-entrypoint.d/*.sh; do /bin/sh "$f"; done; exec nginx -g "daemon off;"'
    ```

### 问题 4：页面能打开，但下载链接、CLI 命令或登录跳转地址异常
- **排查**：检查 `skillhub-server` 的 `SKILLHUB_PUBLIC_BASE_URL` 是否误填为 `http://0.0.0.0:...` 或与实际访问端口/子路径不一致，修正后重建 `skillhub-server` 即可。

### 问题 5：新建标签时 `slug` 填写中文报错
- **说明**：标签 `slug` 为机器唯一标识（用于 URL 和检索），仅支持小写英文字母、数字和连字符 `-`（如 `code-review`）；展示给用户的标签名称支持填写中文（如 `代码审查`）。

### 问题 6：普通用户上传公开技能包报“技能包校验失败”（日志 `code=error.security.scanner.required`）
- **原因**：后端策略强制要求发布到公开（`global`）或命名空间可见的技能必须启用安全扫描器；若 `SKILLHUB_SECURITY_SCANNER_ENABLED=false`，仅允许发布 `PRIVATE` 私有技能。
- **解决**：按 4.3 节部署 `skillhub-scanner`，并在 `skillhub-server` 中开启 `SKILLHUB_SECURITY_SCANNER_ENABLED=true` 及配置 `SKILLHUB_SECURITY_SCANNER_URL=http://skillhub-scanner:8000`、`SKILLHUB_SECURITY_SCANNER_MODE=upload`。

---

## 9. 日常运维命令

```bash
# 查看全部容器状态
docker ps -a --filter "name=skillhub-"

# 查看实时日志
docker logs -f skillhub-server
docker logs -f skillhub-scanner
docker logs -f skillhub-web

# 停止 / 启动全部容器（不删除数据卷）
docker stop skillhub-web skillhub-server skillhub-scanner skillhub-redis skillhub-postgres
docker start skillhub-postgres skillhub-redis skillhub-scanner skillhub-server skillhub-web

# 备份 PostgreSQL 数据库
docker exec skillhub-postgres pg_dump -U skillhub -d skillhub > skillhub-backup-$(date +%Y%m%d).sql

# 彻底清理容器（保留数据卷；如需清库再手动 docker volume rm）
docker rm -f skillhub-web skillhub-server skillhub-scanner skillhub-redis skillhub-postgres
```
