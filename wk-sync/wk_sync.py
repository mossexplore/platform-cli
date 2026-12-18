#!/usr/bin/env python3
"""WeKnora v0.9.0 LLM-Wiki auto-indexer, linter, and incremental sync tool.

Pure Python 3 standard library implementation (zero third-party dependencies).
"""

from __future__ import annotations

import argparse
import datetime as dt
from dataclasses import dataclass, field
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import sys
import tempfile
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
        self.marker = self.meta_dir / "workspace"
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
    """Accept flat scalar fields and inline arrays only. Never infer a destructive status."""
    lines = text.splitlines()
    if not lines or lines[0].strip() != "---":
        raise ValueError("缺少 Frontmatter 起始标记")
    try:
        end_idx = lines.index("---", 1)
    except ValueError:
        raise ValueError("缺少 Frontmatter 结束标记") from None

    meta = {}
    for line in lines[1:end_idx]:
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        key, sep, val = line.partition(":")
        if not sep or not re.fullmatch(r"[a-z][a-z0-9_]*", key) or key in meta:
            raise ValueError("字段重复或格式不支持，请使用单行 key: value")
        val = val.strip()
        if key in ("aliases", "keywords", "sources"):
            if not (val.startswith("[") and val.endswith("]")):
                raise ValueError(f"{key} 须使用单行数组")
            inner = val[1:-1].strip()
            values = []
            while inner:
                match = re.fullmatch(r"""(?:"([^"]*)"|'([^']*)'|([^,'"\[\]]+?))\s*(?:,\s*(.+))?""", inner)
                if not match:
                    raise ValueError(f"{key} 数组格式错误")
                item = next(x for x in match.groups()[:3] if x is not None).strip()
                if not item:
                    raise ValueError(f"{key} 不允许空项")
                values.append(item)
                inner = match[4] or ""
            meta[key] = values
        else:
            if val.startswith(("'", '"')):
                if len(val) < 2 or val[-1] != val[0]:
                    raise ValueError(f"{key} 引号未闭合")
                val = val[1:-1]
            elif val.startswith(("[", "{", "|", ">")) or " #" in val:
                raise ValueError(f"{key} 不支持嵌套、多行值或行内注释")
            meta[key] = val
    if not meta.get("page_type", "concept").strip():
        raise ValueError("page_type 不能为空")
    if meta.get("status", "active") not in ("active", "archived"):
        raise ValueError("status 仅支持 active 或 archived")
    body = "\n".join(lines[end_idx + 1 :]).lstrip("\n")
    return meta, body


def sha256_text(text: str) -> str:
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def encode_slug(slug: str) -> str:
    return "/".join(urllib.parse.quote(seg, safe="") for seg in slug.split("/"))


def generated_path(rel: str) -> bool:
    return (rel == "index.md" or rel in {f"{cat}/_index.md" for cat in CATEGORIES}
            or bool(re.fullmatch(r"_nav/[a-z]+-[0-9]+\.md", rel)))


def load_wiki_docs(paths: WorkspacePaths, include_generated: bool = False) -> list[dict]:
    docs: list[dict] = []
    if not paths.wiki_dir.exists():
        return docs
    for path in sorted(paths.wiki_dir.rglob("*.md")):
        rel = path.relative_to(paths.wiki_dir).as_posix()
        is_generated = generated_path(rel)
        if is_generated and not include_generated:
            continue
        raw_text = path.read_text(encoding="utf-8")
        docs.append(parse_doc(path, rel, raw_text))
    return docs


def parse_doc(path, rel, raw_text):
    try:
        meta, body = parse_frontmatter(raw_text)
    except ValueError as exc:
        raise ValueError(f"{rel}: {exc}") from exc
    normalized_body = body.rstrip() + "\n"
    content_hash = sha256_text(
        json.dumps(
            {
                "title": meta.get("title", ""),
                "page_type": meta.get("page_type", "concept"),
                "summary": meta.get("summary", ""),
                "body": body.rstrip(),
            },
            ensure_ascii=False,
            sort_keys=True,
        )
    )
    return {
        "path": path, "rel": rel, "is_generated": generated_path(rel),
        "meta": meta, "body": normalized_body, "bytes": len(normalized_body.encode("utf-8")),
        "hash": content_hash,
    }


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

    paths.marker.write_text("wk-sync-v1\n", encoding="utf-8")
    print(f"Initialized LLM-Wiki workspace under: {paths.root}")
    if not paths.default_config_file.exists():
        print("Next step: copy wk-sync.env.example to wk-sync.env and fill in WeKnora credentials.")
    return 0


def paginate(paths, section, title, header, rows, output):
    """Split whole table rows, reserving the repeated heading and header on every page."""
    chunks = []
    current = []
    capacity = 15 * 1024 - len(header.encode())
    remaining = capacity
    for row in rows:
        size = len(row.encode()) + 1
        if size >= remaining:
            if size >= capacity:
                raise ValueError(f"{section} 单行超过导航页容量，请缩短元数据")
            chunks.append(current)
            current = []
            remaining = capacity
        current.append(row)
        remaining -= size
    if current:
        chunks.append(current)
    links = []
    for num, chunk in enumerate(chunks, 1):
        slug = f"{section}/index-{num:03d}"
        path = paths.wiki_dir / "_nav" / f"{section}-{num:03d}.md"
        caption = f"{title} 第 {num} 页"
        front = f"---\ntitle: {caption}\nslug: {slug}\nsummary: {caption}\nstatus: active\n---\n\n"
        output[path] = front + header + "\n".join(chunk) + "\n"
        links.append(f"- {caption}（{len(chunk)} 条） `{slug}`")
    return "\n".join(links) + "\n"


def array_text(items):
    return "[" + ", ".join("'" + item + "'" if "'" not in item else '"' + item + '"' for item in items) + "]"


def render_index(args, paths, docs):
    cfg = resolve_config(args, paths)
    output = {}
    active_docs = [d for d in docs if d["meta"].get("status", "active").lower() == "active"]
    by_cat: dict[str, list[dict]] = {k: [] for k in CATEGORIES}
    glossary: list[tuple[str, str, str]] = []

    for d in active_docs:
        cat = d["meta"].get("category", "")
        if cat not in by_cat or not d["rel"].startswith(cat + "/"):
            raise ValueError(f"{d['rel']}: category 须与一级目录一致")
        by_cat[cat].append(d)
        for alias in d["meta"].get("aliases", []) or []:
            glossary.append((alias, d["meta"].get("title", d["rel"]), f"{CATEGORIES[cat][1]}/index"))

    today = dt.date.today().isoformat()
    kb_title = cfg["kb_name"] or paths.root.name
    root_rows: list[str] = []
    all_cat_names: list[str] = []

    for cat_dir, (cat_cn, slug_prefix, cat_desc) in CATEGORIES.items():
        items = by_cat[cat_dir]
        sub_index_path = paths.wiki_dir / cat_dir / "_index.md"
        if not items:
            continue

        all_cat_names.append(cat_cn)
        sub_slug = f"{slug_prefix}/index"
        cat_kw_set: list[str] = []
        sub_groups: dict[str, list[dict]] = {}

        for d in items:
            m = d["meta"]
            kws = m.get("keywords", []) or []
            for k in kws[:2]:
                if k not in cat_kw_set and len(cat_kw_set) < 8:
                    cat_kw_set.append(k)
            rel_inside = d["rel"][len(cat_dir) + 1 :]
            parts = rel_inside.split("/")
            sub = "/".join(parts[:-1])
            sub_groups.setdefault(sub, []).append(d)

        ordered_subs = ([""] if "" in sub_groups else []) + sorted(s for s in sub_groups if s)
        has_subdirs = any(s != "" for s in ordered_subs)

        sub_keywords = [cat_cn, "导航", "目录"]
        for s in ordered_subs:
            if s and s not in sub_keywords:
                sub_keywords.append(s)
        for k in cat_kw_set:
            if k not in sub_keywords:
                sub_keywords.append(k)

        sub_header_lines = [
            "---",
            f"title: {cat_cn}目录导航",
            f"slug: {sub_slug}",
            f"category: {cat_dir}",
            "page_type: concept",
            f"summary: {cat_cn}下全部 {len(items)} 篇文档清单、高频检索词与真实 slug 索引",
            f"keywords: {array_text(sub_keywords)}",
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
        ]
        sub_prefix = "\n".join(sub_header_lines)

        def fmt_row(idx: int, d: dict, sub_label: str | None = None) -> str:
            m = d["meta"]
            title = m.get("title", d["path"].stem)
            summary = m.get("summary", "[待补充]")
            slug = m.get("slug", "")
            kws = m.get("keywords", []) or []
            if sub_label is not None:
                return f"| {idx:02d} | {sub_label} | {title} | {summary} | {'、'.join(kws)} | `{slug}` |"
            return f"| {idx:02d} | {title} | {summary} | {'、'.join(kws)} | `{slug}` |"

        if not has_subdirs:
            table_lines = [fmt_row(idx, d) for idx, d in enumerate(items, 1)]
            table_block = "\n".join(
                [
                    "| 序号 | 文档标题 | 解决什么问题 | 高频检索词 | 真实 slug |",
                    "| --- | --- | --- | --- | --- |",
                    *table_lines,
                    "",
                ]
            )
            sub_md = sub_prefix + table_block
            if len(parse_frontmatter(sub_md)[1].encode()) >= 15 * 1024:
                header = (
                    f"# {cat_cn}目录导航\n\n"
                    "| 序号 | 文档标题 | 解决什么问题 | 高频检索词 | 真实 slug |\n"
                    "| --- | --- | --- | --- | --- |\n"
                )
                sub_md = sub_prefix + paginate(paths, slug_prefix, cat_cn, header, table_lines, output)
        else:
            section_blocks: list[str] = []
            paged_rows: list[str] = []
            global_idx = 0
            for s in ordered_subs:
                label = s if s else "通用"
                group_docs = sub_groups[s]
                group_rows = [fmt_row(idx, d) for idx, d in enumerate(group_docs, 1)]
                for d in group_docs:
                    global_idx += 1
                    paged_rows.append(fmt_row(global_idx, d, sub_label=label))
                section_blocks.append(
                    "\n".join(
                        [
                            f"## {label}",
                            "",
                            "| 序号 | 文档标题 | 解决什么问题 | 高频检索词 | 真实 slug |",
                            "| --- | --- | --- | --- | --- |",
                            *group_rows,
                        ]
                    )
                )
            sub_md = sub_prefix + "\n\n".join(section_blocks) + "\n"
            if len(parse_frontmatter(sub_md)[1].encode()) >= 15 * 1024:
                header = (
                    f"# {cat_cn}目录导航\n\n"
                    "| 序号 | 子目录 | 文档标题 | 解决什么问题 | 高频检索词 | 真实 slug |\n"
                    "| --- | --- | --- | --- | --- | --- |\n"
                )
                sub_md = sub_prefix + paginate(paths, slug_prefix, cat_cn, header, paged_rows, output)

        output[sub_index_path] = sub_md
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
            f"keywords: {array_text(root_keywords)}",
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
    if len(parse_frontmatter(root_md)[1].encode()) >= 5 * 1024:
        header = "# 高频术语与简称对照表\n\n" + "\n".join(glossary_lines[:2]) + "\n"
        root_md = root_md.split("| 简称 / 别名 |", 1)[0] + paginate(
            paths, "glossary", "术语对照", header, glossary_lines[2:], output
        )
    output[paths.wiki_dir / "index.md"] = root_md
    cats_text = "、".join(all_cat_names) if all_cat_names else "核心业务"
    desc = (
        f"{kb_title}，覆盖{cats_text}等共 {len(active_docs)} 篇结构化知识。"
        "提供两级导航页 index，首次查阅或定位主题时优先读取 index。"
    )
    return output, desc


def write_index(paths, output, desc):
    for path, content in output.items():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
    for old in paths.wiki_dir.rglob("*.md"):
        if generated_path(old.relative_to(paths.wiki_dir).as_posix()) and old not in output:
            old.unlink()
    paths.meta_dir.mkdir(parents=True, exist_ok=True)
    paths.desc_file.write_text(desc + "\n", encoding="utf-8")
    print(f"Built {len(output)} navigation pages.")


def prepare_docs(args, paths, *, write):
    docs = load_wiki_docs(paths)
    if not docs and args.cmd != "build-index":
        raise ValueError("没有业务文档，拒绝同步空目录")
    output, desc = render_index(args, paths, docs)
    generated = [parse_doc(path, path.relative_to(paths.wiki_dir).as_posix(), text)
                 for path, text in output.items()]
    if getattr(args, "skip_index", False):
        existing = [d for d in load_wiki_docs(paths, include_generated=True) if d["is_generated"]]
        if {d["rel"]: d["hash"] for d in existing} != {d["rel"]: d["hash"] for d in generated}:
            raise ValueError("导航缺失或已过期，请先执行 build-index")
    docs.extend(generated)
    if cmd_lint(args, paths, docs):
        return None
    if write and not getattr(args, "skip_index", False):
        write_index(paths, output, desc)
    return docs


def cmd_build_index(args, paths):
    return 0 if prepare_docs(args, paths, write=True) is not None else 1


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


def cmd_lint(args: argparse.Namespace, paths: WorkspacePaths, docs=None) -> int:
    if docs is None:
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
            if not m.get(req, "").strip():
                errors.append(f"{rel}: 缺少必填字段 {req}")
        if not d["is_generated"]:
            if m.get("category") not in CATEGORIES or not rel.startswith(m["category"] + "/"):
                errors.append(f"{rel}: category 须与一级目录一致")
            if re.fullmatch(r"index|(?:concepts|guides|reference|troubleshooting|glossary)/index(?:-\d+)?", slug):
                errors.append(f"{rel}: slug 为导航保留")
            if len(m.get("summary", "")) > 80:
                errors.append(f"{rel}: summary 超过 80 字")
            if not 3 <= len(m.get("keywords", [])) <= 8:
                errors.append(f"{rel}: keywords 须有 3 至 8 项")
        kb_size = d["bytes"] / 1024
        limit = 5 if rel == "index.md" else 15
        if d["is_generated"] and kb_size >= limit:
            errors.append(f"{rel}: 导航正文须小于 {limit} KB，请缩短元数据或拆分目录")
        if kb_size > 60:
            errors.append(f"{rel}: 正文体积 {kb_size:.1f} KB 超过 60 KB 上限（存在 64 KB 截断风险）")
        elif kb_size > 45:
            warnings.append(f"{rel}: 正文体积 {kb_size:.1f} KB 偏大，建议拆分")

        if not check_balanced_fences(d["body"]):
            errors.append(f"{rel}: 代码块围栏未成对闭合")

        for pat, msg in SECRET_PATTERNS:
            if any(pat.search(str(value)) for value in [d["body"], *m.values()]):
                errors.append(f"{rel}: {msg}，请脱敏后再同步")

    if not errors and getattr(args, "remote", False):
        client = make_client(args, paths)
        orphans = compute_diff(client, paths, docs).orphans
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

    def _req(self, method: str, path: str, payload: dict | None = None, *, allow_missing=False) -> tuple[int, dict]:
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
                if isinstance(parsed, dict) and parsed.get("success") is False:
                    raise ValueError(f"{method} {path} 业务请求失败")
                if isinstance(parsed, dict) and isinstance(parsed.get("data"), dict):
                    return resp.status, parsed["data"]
                return resp.status, parsed if isinstance(parsed, dict) else {"items": parsed}
        except urllib.error.HTTPError as e:
            if allow_missing and e.code == 404:
                return 404, {}
            raise RuntimeError(f"HTTP {e.code} {method} {path}") from e

    def list_pages(self) -> dict[str, dict]:
        pages: dict[str, dict] = {}
        page = 1
        while True:
            _, data = self._req(
                "GET", f"/api/v1/knowledgebase/{self.kb_id}/wiki/pages?page={page}&page_size=50"
            )
            items = data.get("items", data.get("pages"))
            if not isinstance(items, list):
                raise ValueError("远端列表缺少 items/pages")
            for item in items:
                if (not isinstance(item, dict) or not isinstance(item.get("slug"), str)
                        or not item["slug"] or item["slug"] in pages):
                    raise ValueError("远端列表含无效或重复页面")
                pages[item["slug"]] = item
            if len(items) < 50:
                if data.get("total", len(pages)) != len(pages):
                    raise ValueError("远端分页总数不一致")
                break
            page += 1
        return pages

    def get_page(self, slug: str, *, allow_missing=False) -> dict | None:
        code, data = self._req("GET", f"/api/v1/knowledgebase/{self.kb_id}/wiki/pages/{encode_slug(slug)}",
                               allow_missing=allow_missing)
        if code == 404:
            return None
        if data.get("slug") != slug:
            raise ValueError(f"{slug} 远端详情不匹配")
        return data

    def create_page(self, slug: str, title: str, page_type: str, content: str) -> None:
        self._req(
            "POST",
            f"/api/v1/knowledgebase/{self.kb_id}/wiki/pages",
            {
                "slug": slug,
                "title": title,
                "page_type": page_type or "concept",
                "content": content,
            },
        )

    def update_page(self, slug: str, title: str, summary: str, content: str, version: int) -> None:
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


def version_of(page):
    version = page.get("version")
    if type(version) is not int or version < 1:
        raise ValueError("远端缺少有效 version")
    return version


def state_path(paths, client):
    target = sha256_text(json.dumps([client.base_url, client.kb_id]))
    return paths.meta_dir / "targets" / f"{target}.json"


def save_state(path, pages):
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = tempfile.NamedTemporaryFile("w", encoding="utf-8", dir=path.parent, delete=False)
    try:
        with tmp:
            json.dump(pages, tmp, ensure_ascii=False, indent=2)
            tmp.write("\n")
            tmp.flush()
            os.fsync(tmp.fileno())
        os.replace(tmp.name, path)
    finally:
        Path(tmp.name).unlink(missing_ok=True)


@dataclass
class Plan:
    pages: dict
    writes: list = field(default_factory=list)
    deletes: dict = field(default_factory=dict)
    conflicts: list = field(default_factory=list)
    orphans: list = field(default_factory=list)
    removed_missing: bool = False


def compute_diff(client, paths, docs, *, prune=False, force=False):
    path = state_path(paths, client)
    pages = json.loads(path.read_text(encoding="utf-8")) if path.exists() else {}
    if not isinstance(pages, dict) or not all(
        isinstance(v, dict) and {"hash", "version", "page_type", "generated"} <= v.keys()
        and type(v["generated"]) is bool and version_of(v) > 0 for v in pages.values()
    ):
        raise ValueError("同步状态损坏，请恢复备份")
    plan = Plan(pages)
    remote = client.list_pages()
    local = {d["meta"]["slug"]: d for d in docs}

    for slug in sorted(set(local) | set(remote) | set(pages)):
        doc = local.get(slug)
        old = pages.get(slug)
        exists = slug in remote
        active = doc and doc["meta"].get("status", "active") == "active"
        if not active and not exists:
            if pages.pop(slug, None) is not None:
                plan.removed_missing = True
            continue
        if not active and (not old or (not doc and not prune and not old["generated"])):
            plan.orphans.append(slug)
            continue
        if not exists:
            if old and not force:
                plan.conflicts.append(f"{slug} 远端已删除")
            else:
                plan.writes.append((doc, None))
            continue

        item = remote[slug]
        if "version" not in item or (old and old.get("id") and not item.get("id")):
            item = client.get_page(slug)
        version = version_of(item)
        drift = old and (
            version != old["version"] or (old.get("id") and old["id"] != item.get("id"))
            or item.get("status", "published") != "published"
        )
        if not active:
            if drift:
                plan.conflicts.append(f"{slug} 远端已修改，禁止删除")
            else:
                plan.deletes[slug] = old
            continue

        kind = doc["meta"].get("page_type", "concept")
        if not old or drift:
            if not force:
                reason = "未接管的同名页" if not old else "远端已修改"
                plan.conflicts.append(f"{slug} {reason}")
                continue
            item = client.get_page(slug)
            version = version_of(item)
        elif old["hash"] == doc["hash"]:
            continue
        remote_kind = item.get("page_type") or (old or {}).get("page_type")
        if not remote_kind:
            remote_kind = client.get_page(slug).get("page_type")
        if kind != remote_kind:
            plan.conflicts.append(f"{slug} 页面类型不一致，请使用新 slug 迁移")
            continue
        plan.writes.append((doc, version))

    def order(change):
        doc, _ = change
        if not doc["is_generated"]:
            return 0
        if doc["rel"].startswith("_nav/"):
            return 1
        return 3 if doc["rel"] == "index.md" else 2

    plan.writes.sort(key=order)
    return plan


def cmd_status(args, paths):
    return sync(args, paths, preview=True)


def cmd_push(args, paths):
    return sync(args, paths, preview=args.dry_run)


def sync(args, paths, preview):
    if not paths.marker.is_file() or paths.marker.read_text().strip() != "wk-sync-v1" or not paths.wiki_dir.is_dir():
        raise ValueError("工作目录未初始化或 wiki/ 缺失，请核对 --root 后执行 init")
    docs = prepare_docs(args, paths, write=not preview)
    if docs is None:
        return 1

    client = make_client(args, paths)
    print(f"Target: {client.base_url} kb={client.kb_id}")
    plan = compute_diff(client, paths, docs, prune=getattr(args, "prune", False),
                        force=getattr(args, "force", False))
    for doc, version in plan.writes:
        print(f"  [{'CREATE' if version is None else 'UPDATE'}] {doc['meta']['slug']}")
    for slug in plan.deletes:
        print(f"  [DELETE] {slug}")
    for slug in plan.orphans:
        print(f"  [KEEP] {slug}")
    for reason in plan.conflicts:
        print(f"  [CONFLICT] {reason}")
    creates = sum(ver is None for _, ver in plan.writes)
    print(f"Plan: +{creates} create, ~{len(plan.writes)-creates} update, -{len(plan.deletes)} delete")
    if plan.conflicts:
        return 1
    if preview:
        return 0
    if len(plan.deletes) >= 5 and args.confirm_delete != client.kb_id:
        raise ValueError("删除至少 5 页，核对清单后请加 --confirm-delete KB_ID")

    path = state_path(paths, client)
    path.parent.mkdir(parents=True, exist_ok=True)
    for doc, version in plan.writes:
        m = doc["meta"]
        slug = m["slug"]
        kind = m.get("page_type", "concept")
        if version is None:
            client.create_page(slug, m["title"], kind, doc["body"])
            page = client.get_page(slug)
            verify_page(doc, page, check_summary=False)
            version = version_of(page)
            if page.get("summary") != m["summary"]:
                # Keep ownership if the follow-up summary PUT fails.
                plan.pages[slug] = record(doc, page, pending=True)
                save_state(path, plan.pages)
            else:
                version = None
        if version is not None:
            client.update_page(slug, m["title"], m["summary"], doc["body"], version)
            page = client.get_page(slug)
            verify_page(doc, page)
            if version_of(page) <= version:
                raise ValueError(f"{slug} 更新后版本未递增")
        plan.pages[slug] = record(doc, page)
        save_state(path, plan.pages)

    for slug, old in plan.deletes.items():
        current = client.get_page(slug)
        if (version_of(current) != old["version"] or current.get("status") != "published"
                or (old.get("id") and old["id"] != current.get("id"))):
            raise ValueError(f"{slug} 版本已变化，停止删除")
        client.delete_page(slug)
        if client.get_page(slug, allow_missing=True) is not None:
            raise ValueError(f"{slug} 删除后仍存在")
        del plan.pages[slug]
        save_state(path, plan.pages)

    if plan.removed_missing and not (plan.writes or plan.deletes):
        save_state(path, plan.pages)
    append_log(paths, "sync", f"+{creates} ~{len(plan.writes)-creates} -{len(plan.deletes)} (kb={client.kb_id})")
    print("Sync completed.")
    return 0


def record(doc, page, pending=False):
    return {"id": page.get("id"), "version": version_of(page), "hash": None if pending else doc["hash"],
            "page_type": doc["meta"].get("page_type", "concept"), "generated": doc["is_generated"]}


def verify_page(doc, page, check_summary=True):
    m = doc["meta"]
    expected = {"slug": m["slug"], "title": m["title"], "content": doc["body"],
                "page_type": m.get("page_type", "concept"), "status": "published"}
    if check_summary:
        expected["summary"] = m["summary"]
    for key, value in expected.items():
        if page.get(key) != value:
            raise ValueError(f"{m['slug']} 回读校验失败，字段 {key} 不一致")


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
    p_push.add_argument("--prune", action="store_true", help="清理本目标已管理且本地已移除的页面")
    p_push.add_argument("--force", action="store_true", help="以本地活跃页覆盖冲突或接管同名页，不能强制删除")
    p_push.add_argument("--confirm-delete", metavar="KB_ID", help="删除至少 5 页时指定目标知识库 ID 确认")
    p_push.add_argument("--skip-index", action="store_true", help="复用现有导航，缺失或过期时中止")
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
    try:
        return handlers[args.cmd](args, paths)
    except (ValueError, RuntimeError, OSError) as exc:
        print(f"[ERROR] {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
