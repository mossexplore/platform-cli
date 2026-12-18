#!/usr/bin/env python3
"""WeKnora v0.9.0 LLM-Wiki auto-indexer, linter, and incremental sync tool.

Pure Python 3 standard library implementation (zero third-party dependencies).
"""

from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import sys
import urllib.error
import urllib.parse
import urllib.request

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8")
if hasattr(sys.stderr, "reconfigure"):
    sys.stderr.reconfigure(encoding="utf-8")

SCRIPT_DIR = Path(__file__).resolve().parent

CATEGORIES: dict[str, tuple[str, str, str]] = {
    "01-concepts": ("概念与架构", "concepts", "系统概念、架构设计、核心原理与术语定义"),
    "02-guides": ("操作指南与 SOP", "guides", "标准操作步骤、业务接入与发布流程"),
    "03-reference": ("参数与速查手册", "reference", "命令参数、接口契约、配置清单与枚举对照"),
    "04-troubleshooting": ("排障与 FAQ", "troubleshooting", "高频报错码、异常现象排查与解决方案"),
}

SECRET_PATTERNS: list[tuple[re.Pattern[str], str]] = [
    (
        re.compile(r"(?i)(api[_-]?key|secret|password|passwd|token)\s*[:=]\s*['\"]?[A-Za-z0-9_\-\.]{12,}"),
        "疑似明文凭据/密钥",
    ),
    (re.compile(r"-----BEGIN [A-Z ]*PRIVATE KEY-----"), "包含私钥内容"),
    (re.compile(r"(?i)Authorization:\s*Bearer\s+[A-Za-z0-9\-_\.]{16,}"), "疑似 Bearer Token"),
]

VALID_SLUG_SEG = re.compile(r"^[A-Za-z0-9_\-\u4e00-\u9fff]+$")


class WorkspacePaths:
    def __init__(self, root: Path):
        self.root = root.resolve()
        self.wiki_dir = self.root / "wiki"
        self.raw_dir = self.root / "raw"
        self.meta_dir = self.root / "_meta"
        self.state_file = self.meta_dir / "sync_state.json"
        self.log_file = self.meta_dir / "log.md"
        self.desc_file = self.meta_dir / "kb_description.txt"
        self.default_config_file = self.root / "wk-sync.env"


def parse_env_file(path: Path) -> dict[str, str]:
    """Parse a dotenv-style configuration file."""
    result: dict[str, str] = {}
    if not path.exists():
        return result
    for raw_line in path.read_text(encoding="utf-8").splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("export "):
            line = line[len("export ") :].strip()
        if "=" not in line:
            continue
        key, val = line.split("=", 1)
        key = key.strip()
        val = val.strip()
        if len(val) >= 2 and val[0] == val[-1] and val[0] in ("'", '"'):
            val = val[1:-1]
        result[key] = val
    return result


def resolve_config(args: argparse.Namespace, paths: WorkspacePaths) -> dict[str, str]:
    """Resolve config with priority: CLI args > env vars > config file."""
    cfg_path = Path(args.config).expanduser() if args.config else paths.default_config_file
    if args.config and not cfg_path.exists():
        raise SystemExit(
            f"[错误] 指定的配置文件不存在: {cfg_path}\n"
            "请先复制 wk-sync.env.example 为对应配置文件并填写连接信息。"
        )
    file_cfg = parse_env_file(cfg_path)

    def pick(cli_val: str, env_key: str, default: str = "") -> str:
        if cli_val:
            return cli_val
        env_val = os.environ.get(env_key, "").strip()
        if env_val:
            return env_val
        return file_cfg.get(env_key, "").strip() or default

    return {
        "base_url": pick(args.base_url, "WEKNORA_BASE_URL"),
        "api_key": pick(args.api_key, "WEKNORA_ADMIN_API_KEY"),
        "kb_id": pick(args.kb_id, "WEKNORA_KB_ID"),
        "kb_name": pick(args.kb_name, "WEKNORA_KB_NAME"),
        "timeout": pick(str(args.timeout) if args.timeout else "", "WEKNORA_TIMEOUT_SECONDS", "15"),
        "config_path": str(cfg_path),
        "config_exists": "1" if cfg_path.exists() else "0",
    }


def parse_frontmatter(text: str) -> tuple[dict, str]:
    """Parse minimal YAML frontmatter without third-party packages."""
    lines = text.splitlines()
    if not lines or lines[0].strip() != "---":
        return {}, text
    end_idx = None
    for i in range(1, len(lines)):
        if lines[i].strip() == "---":
            end_idx = i
            break
    if end_idx is None:
        return {}, text

    meta: dict = {}
    for line in lines[1:end_idx]:
        raw = line.strip()
        if not raw or raw.startswith("#") or ":" not in raw:
            continue
        key, val = raw.split(":", 1)
        key = key.strip()
        val = val.strip()
        if val.startswith("[") and val.endswith("]"):
            inner = val[1:-1].strip()
            meta[key] = [x.strip().strip("'\"") for x in inner.split(",") if x.strip()] if inner else []
        else:
            meta[key] = val.strip("'\"")
    body = "\n".join(lines[end_idx + 1 :]).lstrip("\n")
    return meta, body


def sha256_text(text: str) -> str:
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def encode_slug(slug: str) -> str:
    return "/".join(urllib.parse.quote(seg, safe="") for seg in slug.split("/"))


def load_wiki_docs(paths: WorkspacePaths, include_generated: bool = False) -> list[dict]:
    docs: list[dict] = []
    if not paths.wiki_dir.exists():
        return docs
    for path in sorted(paths.wiki_dir.rglob("*.md")):
        rel = path.relative_to(paths.wiki_dir).as_posix()
        is_generated = rel == "index.md" or path.name == "_index.md"
        if is_generated and not include_generated:
            continue
        raw_text = path.read_text(encoding="utf-8")
        meta, body = parse_frontmatter(raw_text)
        normalized_body = body.rstrip() + "\n"
        content_hash = sha256_text(
            json.dumps(
                {
                    "title": meta.get("title", ""),
                    "summary": meta.get("summary", ""),
                    "body": body.rstrip(),
                },
                ensure_ascii=False,
                sort_keys=True,
            )
        )
        docs.append(
            {
                "path": path,
                "rel": rel,
                "is_generated": is_generated,
                "meta": meta,
                "body": normalized_body,
                "bytes": len(normalized_body.encode("utf-8")),
                "hash": content_hash,
            }
        )
    return docs


def append_log(paths: WorkspacePaths, action: str, message: str) -> None:
    paths.meta_dir.mkdir(parents=True, exist_ok=True)
    if not paths.log_file.exists():
        paths.log_file.write_text("# 知识库变更日志\n\n", encoding="utf-8")
    today = dt.date.today().isoformat()
    with paths.log_file.open("a", encoding="utf-8") as f:
        f.write(f"## [{today}] {action} | {message}\n")


def cmd_init(args: argparse.Namespace, paths: WorkspacePaths) -> int:
    (paths.raw_dir / dt.date.today().strftime("%Y-%m")).mkdir(parents=True, exist_ok=True)
    (paths.raw_dir / "archive").mkdir(parents=True, exist_ok=True)
    for cat in CATEGORIES:
        (paths.wiki_dir / cat).mkdir(parents=True, exist_ok=True)
    paths.meta_dir.mkdir(parents=True, exist_ok=True)
    if not paths.log_file.exists():
        paths.log_file.write_text("# 知识库变更日志\n\n", encoding="utf-8")

    # Copy starter templates if absent in target workspace
    for tpl_name in ("SCHEMA.md", "wk-sync.env.example", ".gitignore"):
        src = SCRIPT_DIR / tpl_name
        dst = paths.root / tpl_name
        if src.exists() and not dst.exists():
            shutil.copy2(src, dst)

    print(f"Initialized LLM-Wiki workspace under: {paths.root}")
    if not paths.default_config_file.exists():
        print("Next step: copy wk-sync.env.example to wk-sync.env and fill in WeKnora credentials.")
    return 0


def cmd_build_index(args: argparse.Namespace, paths: WorkspacePaths) -> int:
    cfg = resolve_config(args, paths)
    docs = load_wiki_docs(paths, include_generated=False)
    active_docs = [d for d in docs if d["meta"].get("status", "active").lower() == "active"]
    by_cat: dict[str, list[dict]] = {k: [] for k in CATEGORIES}
    glossary: list[tuple[str, str, str]] = []

    for d in active_docs:
        cat = d["meta"].get("category", "")
        if cat not in by_cat:
            top = d["rel"].split("/")[0]
            cat = top if top in by_cat else "01-concepts"
        by_cat[cat].append(d)
        for alias in d["meta"].get("aliases", []) or []:
            glossary.append((alias, d["meta"].get("title", d["rel"]), f"{CATEGORIES[cat][1]}/index"))

    today = dt.date.today().isoformat()
    kb_title = cfg["kb_name"] or paths.root.name
    root_rows: list[str] = []
    all_cat_names: list[str] = []

    paths.wiki_dir.mkdir(parents=True, exist_ok=True)

    for cat_dir, (cat_cn, slug_prefix, cat_desc) in CATEGORIES.items():
        items = by_cat[cat_dir]
        sub_index_path = paths.wiki_dir / cat_dir / "_index.md"
        if not items:
            if sub_index_path.exists():
                sub_index_path.unlink()
            continue

        all_cat_names.append(cat_cn)
        sub_slug = f"{slug_prefix}/index"
        cat_kw_set: list[str] = []
        table_lines: list[str] = []

        for idx, d in enumerate(items, 1):
            m = d["meta"]
            title = m.get("title", d["path"].stem)
            summary = m.get("summary", "[待补充]")
            slug = m.get("slug", "")
            kws = m.get("keywords", []) or []
            for k in kws[:2]:
                if k not in cat_kw_set and len(cat_kw_set) < 8:
                    cat_kw_set.append(k)
            table_lines.append(f"| {idx:02d} | {title} | {summary} | {'、'.join(kws)} | `{slug}` |")

        sub_keywords = [cat_cn, "导航", "目录"] + cat_kw_set
        sub_md = "\n".join(
            [
                "---",
                f"title: {cat_cn}目录导航",
                f"slug: {sub_slug}",
                f"category: {cat_dir}",
                "page_type: concept",
                f"summary: {cat_cn}下全部 {len(items)} 篇文档清单、高频检索词与真实 slug 索引",
                f"keywords: [{', '.join(sub_keywords)}]",
                "status: active",
                f"updated_at: {today}",
                "---",
                "",
                f"# {cat_cn}目录导航",
                "",
                f"> - **所属目录**：{cat_cn}",
                f"> - **适用主题**：{cat_desc}",
                f"> - **检索关键词**：{'、'.join(sub_keywords)}",
                "",
                "---",
                "",
                "| 序号 | 文档标题 | 解决什么问题 | 高频检索词 | 真实 slug |",
                "| --- | --- | --- | --- | --- |",
                *table_lines,
                "",
            ]
        )
        sub_index_path.parent.mkdir(parents=True, exist_ok=True)
        sub_index_path.write_text(sub_md, encoding="utf-8")
        root_rows.append(
            f"| {cat_cn} | {cat_desc} | {'、'.join(cat_kw_set[:5])} | `{sub_slug}` | {len(items)} |"
        )

    glossary_lines = [
        "| 简称 / 别名 | 对应文档 | 所属子导航 slug |",
        "| --- | --- | --- |",
    ]
    for alias, title, sub_slug in sorted(set(glossary)):
        glossary_lines.append(f"| {alias} | {title} | `{sub_slug}` |")

    root_keywords = ["总览", "目录", "导航", "索引", "index"] + all_cat_names
    root_md = "\n".join(
        [
            "---",
            f"title: {kb_title}总览与导航",
            "slug: index",
            "category: root",
            "page_type: concept",
            f"summary: {kb_title}全分类导航路由（共 {len(active_docs)} 篇）与高频术语对照，查具体文档请先进入对应子导航",
            f"keywords: [{', '.join(root_keywords)}]",
            "status: active",
            f"updated_at: {today}",
            "---",
            "",
            f"# {kb_title}总览与导航",
            "",
            "> - **适用主题**：本知识库全分类导航路由与高频术语对照（查具体文档请先进入对应子导航）",
            f"> - **检索关键词**：{'、'.join(root_keywords)}",
            "",
            "---",
            "",
            "## 1. 分类目录路由表",
            "",
            "| 分类 | 覆盖范围 | 高频检索词 | 子导航 slug | 文档数 |",
            "| --- | --- | --- | --- | --- |",
            *(root_rows if root_rows else ["| 暂无 | 尚未添加活跃文档 | - | - | 0 |"]),
            "",
            "## 2. 高频术语与简称对照表",
            "",
            *(glossary_lines if glossary else ["暂无简称映射，可在各文档头部 `aliases` 字段补充。"]),
            "",
        ]
    )
    (paths.wiki_dir / "index.md").write_text(root_md, encoding="utf-8")

    paths.meta_dir.mkdir(parents=True, exist_ok=True)
    cats_text = "、".join(all_cat_names) if all_cat_names else "核心业务"
    desc = (
        f"{kb_title}，覆盖{cats_text}等共 {len(active_docs)} 篇结构化知识。"
        "提供两级导航页 index，首次查阅或定位主题时优先读取 index。"
    )
    paths.desc_file.write_text(desc + "\n", encoding="utf-8")
    print(f"Built index.md + {len(root_rows)} category _index.md ({len(active_docs)} active docs).")
    return 0


def check_balanced_fences(body: str) -> bool:
    bt_open = False
    tilde_open = False
    for line in body.splitlines():
        s = line.lstrip()
        if s.startswith("```") and not tilde_open:
            bt_open = not bt_open
        elif s.startswith("~~~") and not bt_open:
            tilde_open = not tilde_open
    return (not bt_open) and (not tilde_open)


def cmd_lint(args: argparse.Namespace, paths: WorkspacePaths) -> int:
    docs = load_wiki_docs(paths, include_generated=True)
    errors: list[str] = []
    warnings: list[str] = []
    seen_slugs: dict[str, str] = {}

    for d in docs:
        m = d["meta"]
        rel = d["rel"]
        slug = m.get("slug", "")
        if not slug:
            errors.append(f"{rel}: 缺少 slug")
        else:
            if slug in seen_slugs:
                errors.append(f"{rel}: slug 重复 '{slug}'（已存在于 {seen_slugs[slug]}）")
            seen_slugs[slug] = rel
            segs = slug.split("/")
            if any((not s or s in (".", "..") or not VALID_SLUG_SEG.match(s)) for s in segs):
                errors.append(f"{rel}: 非法 slug 格式 '{slug}'")

        for req in ("title", "summary"):
            if not m.get(req):
                errors.append(f"{rel}: 缺少必填字段 {req}")
        if not d["is_generated"] and not m.get("keywords"):
            warnings.append(f"{rel}: 建议补充 keywords 提升字面搜索命中率")

        kb_size = d["bytes"] / 1024
        if kb_size > 60:
            errors.append(f"{rel}: 正文体积 {kb_size:.1f} KB 超过 60 KB 上限（存在 64 KB 截断风险）")
        elif kb_size > 45:
            warnings.append(f"{rel}: 正文体积 {kb_size:.1f} KB 偏大，建议拆分")

        if not check_balanced_fences(d["body"]):
            errors.append(f"{rel}: 代码块围栏未成对闭合")

        for pat, msg in SECRET_PATTERNS:
            if pat.search(d["body"]):
                errors.append(f"{rel}: {msg}，请脱敏后再同步")

    if getattr(args, "remote", False):
        client = make_client(args, paths)
        _, _, _, orphans, _ = compute_diff(client, paths)
        if orphans:
            warnings.append(f"远端存在 {len(orphans)} 个未在本地跟踪的孤儿页: {', '.join(orphans)}")

    for w in warnings:
        print(f"[WARN]  {w}")
    for e in errors:
        print(f"[ERROR] {e}")
    print(f"Lint finished: {len(docs)} files checked, {len(errors)} error(s), {len(warnings)} warning(s).")
    return 1 if errors else 0


class WeKnoraClient:
    def __init__(self, base_url: str, api_key: str, kb_id: str, timeout: int = 15):
        self.base_url = base_url.rstrip("/")
        self.api_key = api_key
        self.kb_id = kb_id
        self.timeout = timeout

    def _req(self, method: str, path: str, payload: dict | None = None) -> tuple[int, dict]:
        url = f"{self.base_url}{path}"
        headers = {"Accept": "application/json", "X-API-Key": self.api_key}
        data = None
        if payload is not None:
            data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                raw = resp.read().decode("utf-8")
                parsed = json.loads(raw) if raw.strip() else {}
                if isinstance(parsed, dict) and isinstance(parsed.get("data"), dict):
                    return resp.status, parsed["data"]
                return resp.status, parsed if isinstance(parsed, dict) else {"items": parsed}
        except urllib.error.HTTPError as e:
            err_body = e.read().decode("utf-8", errors="replace")
            if e.code == 404:
                return 404, {"error": err_body}
            raise RuntimeError(f"HTTP {e.code} {method} {path}: {err_body}") from e

    def list_pages(self) -> dict[str, dict]:
        pages: dict[str, dict] = {}
        page = 1
        while True:
            _, data = self._req(
                "GET", f"/api/v1/knowledgebase/{self.kb_id}/wiki/pages?page={page}&page_size=50"
            )
            items = data.get("items") or data.get("pages") or []
            for item in items:
                slug = item.get("slug")
                if slug:
                    pages[slug] = item
            if len(items) < 50:
                break
            page += 1
        return pages

    def get_page(self, slug: str) -> dict | None:
        code, data = self._req("GET", f"/api/v1/knowledgebase/{self.kb_id}/wiki/pages/{encode_slug(slug)}")
        return None if code == 404 else data

    def create_page(self, slug: str, title: str, page_type: str, summary: str, content: str) -> None:
        _, created = self._req(
            "POST",
            f"/api/v1/knowledgebase/{self.kb_id}/wiki/pages",
            {
                "slug": slug,
                "title": title,
                "page_type": page_type or "concept",
                "content": content,
            },
        )
        # If POST does not persist summary, issue a follow-up PUT with returned version
        if summary and created.get("summary", "") != summary:
            ver = int(created.get("version", 1))
            self.update_page(slug, title, summary, content, ver)

    def update_page(
        self, slug: str, title: str, summary: str, content: str, version: int | None = None
    ) -> None:
        if version is None:
            existing = self.get_page(slug)
            version = int((existing or {}).get("version", 1))
        self._req(
            "PUT",
            f"/api/v1/knowledgebase/{self.kb_id}/wiki/pages/{encode_slug(slug)}",
            {
                "title": title,
                "summary": summary,
                "content": content,
                "version": version,
            },
        )

    def delete_page(self, slug: str) -> None:
        self._req("DELETE", f"/api/v1/knowledgebase/{self.kb_id}/wiki/pages/{encode_slug(slug)}")


def make_client(args: argparse.Namespace, paths: WorkspacePaths) -> WeKnoraClient:
    cfg = resolve_config(args, paths)
    missing = [
        k
        for k, v in (
            ("WEKNORA_BASE_URL", cfg["base_url"]),
            ("WEKNORA_ADMIN_API_KEY", cfg["api_key"]),
            ("WEKNORA_KB_ID", cfg["kb_id"]),
        )
        if not v
    ]
    if missing:
        hint = (
            f"请先复制 wk-sync.env.example 为 {cfg['config_path']} 并填写连接信息。"
            if cfg["config_exists"] == "0"
            else f"请检查配置文件 {cfg['config_path']}（或环境变量/命令行参数）。"
        )
        raise SystemExit(f"[错误] 缺少必填连接配置: {', '.join(missing)}\n{hint}")
    try:
        timeout = max(1, int(cfg["timeout"]))
    except ValueError as exc:
        raise SystemExit(f"[错误] WEKNORA_TIMEOUT_SECONDS 必须为正整数: {cfg['timeout']}") from exc
    return WeKnoraClient(cfg["base_url"], cfg["api_key"], cfg["kb_id"], timeout=timeout)


def load_state(paths: WorkspacePaths) -> dict:
    if paths.state_file.exists():
        return json.loads(paths.state_file.read_text(encoding="utf-8"))
    return {"pages": {}}


def compute_diff(
    client: WeKnoraClient, paths: WorkspacePaths
) -> tuple[list[dict], list[dict], list[str], list[str], dict]:
    docs = load_wiki_docs(paths, include_generated=True)
    state = load_state(paths)
    remote = client.list_pages()

    to_create: list[dict] = []
    to_update: list[dict] = []
    to_archive: list[str] = []
    local_active_slugs: set[str] = set()

    for d in docs:
        slug = d["meta"].get("slug", "")
        if not slug:
            continue
        status = d["meta"].get("status", "active").lower()
        if status != "active":
            if slug in remote:
                to_archive.append(slug)
            continue
        local_active_slugs.add(slug)
        if slug not in remote:
            to_create.append(d)
        elif state.get("pages", {}).get(slug) != d["hash"]:
            to_update.append(d)

    remote_orphans = sorted(set(remote.keys()) - local_active_slugs - set(to_archive))
    return to_create, to_update, to_archive, remote_orphans, state


def cmd_status(args: argparse.Namespace, paths: WorkspacePaths) -> int:
    client = make_client(args, paths)
    to_create, to_update, to_archive, orphans, _ = compute_diff(client, paths)
    print(f"CREATE  ({len(to_create)}):", [d["meta"]["slug"] for d in to_create])
    print(f"UPDATE  ({len(to_update)}):", [d["meta"]["slug"] for d in to_update])
    print(f"ARCHIVE ({len(to_archive)}):", to_archive)
    print(f"ORPHAN  ({len(orphans)}):", orphans)
    return 0


def cmd_push(args: argparse.Namespace, paths: WorkspacePaths) -> int:
    if not args.skip_index:
        cmd_build_index(args, paths)
    if cmd_lint(args, paths) != 0:
        print("Lint 未通过，已终止同步。")
        return 1

    client = make_client(args, paths)
    to_create, to_update, to_archive, orphans, state = compute_diff(client, paths)
    to_delete = list(to_archive) + (list(orphans) if args.prune else [])

    print(
        f"Plan: +{len(to_create)} create, ~{len(to_update)} update, -{len(to_delete)} delete "
        f"(dry_run={args.dry_run})"
    )
    if args.dry_run:
        for d in to_create:
            print(f"  [CREATE] {d['meta']['slug']}")
        for d in to_update:
            print(f"  [UPDATE] {d['meta']['slug']}")
        for s in to_delete:
            print(f"  [DELETE] {s}")
        return 0

    pages_state = state.setdefault("pages", {})
    for d in to_create:
        m = d["meta"]
        print(f"  + Creating {m['slug']} ...")
        client.create_page(
            m["slug"], m["title"], m.get("page_type", "concept"), m.get("summary", ""), d["body"]
        )
        pages_state[m["slug"]] = d["hash"]

    for d in to_update:
        m = d["meta"]
        print(f"  ~ Updating {m['slug']} ...")
        client.update_page(m["slug"], m["title"], m.get("summary", ""), d["body"])
        pages_state[m["slug"]] = d["hash"]

    for s in to_delete:
        print(f"  - Deleting {s} ...")
        client.delete_page(s)
        pages_state.pop(s, None)

    paths.meta_dir.mkdir(parents=True, exist_ok=True)
    paths.state_file.write_text(json.dumps(state, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    append_log(
        paths,
        "sync",
        f"+{len(to_create)} ~{len(to_update)} -{len(to_delete)} (kb={client.kb_id})",
    )
    print("Sync completed.")
    return 0


def cmd_pull(args: argparse.Namespace, paths: WorkspacePaths) -> int:
    client = make_client(args, paths)
    out = Path(args.out_dir) if args.out_dir else (paths.meta_dir / "remote_snapshot")
    out.mkdir(parents=True, exist_ok=True)
    pages = client.list_pages()
    snapshot: list[dict] = []
    for slug in sorted(pages.keys()):
        entry = dict(pages[slug])
        if args.with_content:
            detail = client.get_page(slug)
            if detail:
                entry = detail
        snapshot.append(entry)
    out_file = out / "remote_pages.json"
    out_file.write_text(json.dumps(snapshot, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"Pulled {len(snapshot)} remote page(s) to {out_file}")
    return 0


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description="WeKnora v0.9.0 LLM-Wiki sync & lint CLI")
    parser.add_argument("--root", default=".", help="知识库工作根目录（默认当前目录）")
    parser.add_argument("--config", default="", help="连接配置文件路径（默认 <root>/wk-sync.env）")
    parser.add_argument("--base-url", default="", help="覆盖 WEKNORA_BASE_URL")
    parser.add_argument("--api-key", default="", help="覆盖 WEKNORA_ADMIN_API_KEY")
    parser.add_argument("--kb-id", default="", help="覆盖 WEKNORA_KB_ID")
    parser.add_argument("--kb-name", default="", help="覆盖 WEKNORA_KB_NAME")
    parser.add_argument("--timeout", type=int, default=0, help="覆盖 WEKNORA_TIMEOUT_SECONDS")

    sub = parser.add_subparsers(dest="cmd", required=True)
    sub.add_parser("init", help="初始化 raw/、wiki/、_meta/ 目录与模板文件")
    sub.add_parser("build-index", help="自动扫描 wiki/ 重建 index.md 与各目录 _index.md")
    p_lint = sub.add_parser("lint", help="检查体积、slug、必填头、代码围栏与疑似凭据")
    p_lint.add_argument("--remote", action="store_true", help="同时检查远端是否存在未跟踪的孤儿页")
    sub.add_parser("status", help="比对本地与远端差异")
    p_push = sub.add_parser("push", help="重建索引、体检并增量同步到 WeKnora")
    p_push.add_argument("--dry-run", action="store_true", help="仅预览变更不执行远端写入")
    p_push.add_argument("--prune", action="store_true", help="同时删除远端已不在本地的孤儿页")
    p_push.add_argument("--skip-index", action="store_true", help="跳过自动重建 index")
    p_pull = sub.add_parser("pull", help="导出远端页面快照")
    p_pull.add_argument("--out-dir", default="", help="导出目录（默认 <root>/_meta/remote_snapshot）")
    p_pull.add_argument("--with-content", action="store_true", help="同时拉取每页完整正文")
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    paths = WorkspacePaths(Path(args.root))
    handlers = {
        "init": cmd_init,
        "build-index": cmd_build_index,
        "lint": cmd_lint,
        "status": cmd_status,
        "push": cmd_push,
        "pull": cmd_pull,
    }
    return handlers[args.cmd](args, paths)


if __name__ == "__main__":
    raise SystemExit(main())
