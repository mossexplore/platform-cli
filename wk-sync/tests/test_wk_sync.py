"""Unit and end-to-end HTTP mock tests for wk-sync."""

from __future__ import annotations

import io
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch
import urllib.error
import urllib.parse

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import wk_sync  # noqa: E402


class FakeHTTPResponse:
    def __init__(self, status: int, body: dict):
        self.status = status
        self._raw = json.dumps(body, ensure_ascii=False).encode("utf-8")

    def read(self) -> bytes:
        return self._raw

    def __enter__(self) -> "FakeHTTPResponse":
        return self

    def __exit__(self, exc_type, exc, tb) -> None:
        return None


class FakeWeKnoraTransport:
    """In-memory transport emulating WeKnora v0.9.0 Wiki Pages REST API."""

    def __init__(self, kb_id: str, api_key: str, base_url: str = "http://weknora.local:8089"):
        self.kb_id = kb_id
        self.api_key = api_key
        self.base_url = base_url.rstrip("/")
        self.pages: dict[str, dict] = {}
        self.calls: list[tuple[str, str]] = []
        self.prefix = f"/api/v1/knowledgebase/{kb_id}/wiki/pages"

    def _http_error(self, url: str, code: int, body: dict) -> urllib.error.HTTPError:
        raw = json.dumps(body, ensure_ascii=False).encode("utf-8")
        return urllib.error.HTTPError(url, code, f"HTTP {code}", {}, io.BytesIO(raw))

    def urlopen(self, req, timeout: int = 15):  # noqa: ARG002
        url = req.full_url
        method = req.get_method()
        parsed = urllib.parse.urlsplit(url)
        self.calls.append((method, parsed.path))

        headers = {k.lower(): v for k, v in req.header_items()}
        if headers.get("x-api-key") != self.api_key:
            raise self._http_error(url, 401, {"error": "unauthorized"})

        payload = json.loads(req.data.decode("utf-8")) if req.data else {}

        if method == "GET" and parsed.path == self.prefix:
            qs = urllib.parse.parse_qs(parsed.query)
            page = int(qs.get("page", ["1"])[0])
            page_size = int(qs.get("page_size", ["50"])[0])
            all_items = [
                {
                    "slug": p["slug"],
                    "title": p["title"],
                    "summary": p["summary"],
                    "status": p["status"],
                    "version": p["version"],
                }
                for p in sorted(self.pages.values(), key=lambda x: x["slug"])
            ]
            start = (page - 1) * page_size
            sliced = all_items[start : start + page_size]
            return FakeHTTPResponse(
                200,
                {"data": {"items": sliced, "page": page, "page_size": page_size, "total": len(all_items)}},
            )

        if method == "GET" and parsed.path.startswith(self.prefix + "/"):
            slug = urllib.parse.unquote(parsed.path[len(self.prefix) + 1 :])
            p = self.pages.get(slug)
            if not p:
                raise self._http_error(url, 404, {"error": "not found"})
            return FakeHTTPResponse(200, {"data": dict(p)})

        if method == "POST" and parsed.path == self.prefix:
            slug = payload["slug"]
            if slug in self.pages:
                raise self._http_error(url, 409, {"error": "already exists"})
            # Mirror real WeKnora v0.9.0 behavior: POST defaults status=published, summary=""
            page = {
                "slug": slug,
                "title": payload["title"],
                "page_type": payload.get("page_type", "concept"),
                "summary": "",
                "content": payload["content"],
                "status": "published",
                "version": 1,
            }
            self.pages[slug] = page
            return FakeHTTPResponse(201, {"data": dict(page)})

        if method == "PUT" and parsed.path.startswith(self.prefix + "/"):
            slug = urllib.parse.unquote(parsed.path[len(self.prefix) + 1 :])
            existing = self.pages.get(slug)
            if not existing:
                raise self._http_error(url, 404, {"error": "not found"})
            if payload.get("version") != existing["version"]:
                raise self._http_error(url, 409, {"error": "version conflict"})
            existing["title"] = payload["title"]
            existing["summary"] = payload.get("summary", "")
            existing["content"] = payload["content"]
            existing["version"] += 1
            return FakeHTTPResponse(200, {"data": dict(existing)})

        if method == "DELETE" and parsed.path.startswith(self.prefix + "/"):
            slug = urllib.parse.unquote(parsed.path[len(self.prefix) + 1 :])
            if slug not in self.pages:
                raise self._http_error(url, 404, {"error": "not found"})
            del self.pages[slug]
            return FakeHTTPResponse(200, {"data": {"deleted": True}})

        raise self._http_error(url, 404, {"error": "unknown route"})


def write_doc(
    root: Path,
    rel: str,
    *,
    title: str,
    slug: str,
    category: str,
    summary: str = "测试摘要",
    keywords: list[str] | None = None,
    aliases: list[str] | None = None,
    status: str = "active",
    body: str = "# 正文\n\n测试内容。\n",
) -> Path:
    kw = ", ".join(keywords or ["测试", "关键词", "示例"])
    al = ", ".join(aliases or [])
    content = "\n".join(
        [
            "---",
            f"title: {title}",
            f"slug: {slug}",
            f"category: {category}",
            "page_type: concept",
            f"summary: {summary}",
            f"keywords: [{kw}]",
            f"aliases: [{al}]",
            f"status: {status}",
            "updated_at: 2026-12-18",
            "---",
            "",
            body,
        ]
    )
    path = root / "wiki" / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")
    return path


class TestWkSync(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name) / "demo-kb"
        self.root.mkdir(parents=True)

    def tearDown(self) -> None:
        self.tmp.cleanup()

    def test_init_creates_structure_and_templates(self) -> None:
        rc = wk_sync.main(["--root", str(self.root), "init"])
        self.assertEqual(rc, 0)
        for cat in wk_sync.CATEGORIES:
            self.assertTrue((self.root / "wiki" / cat).is_dir())
        self.assertTrue((self.root / "raw" / "archive").is_dir())
        self.assertTrue((self.root / "_meta" / "log.md").is_file())
        self.assertTrue((self.root / "SCHEMA.md").is_file())
        self.assertTrue((self.root / "wk-sync.env.example").is_file())
        self.assertTrue((self.root / ".gitignore").is_file())

    def test_config_priority_and_missing_hint(self) -> None:
        wk_sync.main(["--root", str(self.root), "init"])
        env_file = self.root / "wk-sync.env"
        env_file.write_text(
            "\n".join(
                [
                    "# comment",
                    "WEKNORA_BASE_URL='http://from-file:8089'",
                    'WEKNORA_ADMIN_API_KEY="file-key"',
                    "export WEKNORA_KB_ID=kb-from-file",
                    "WEKNORA_TIMEOUT_SECONDS=20",
                ]
            ),
            encoding="utf-8",
        )
        paths = wk_sync.WorkspacePaths(self.root)
        parser = wk_sync.build_parser()

        with patch.dict(os.environ, {}, clear=True):
            args = parser.parse_args(["--root", str(self.root), "status"])
            cfg = wk_sync.resolve_config(args, paths)
            self.assertEqual(cfg["base_url"], "http://from-file:8089")
            self.assertEqual(cfg["api_key"], "file-key")
            self.assertEqual(cfg["kb_id"], "kb-from-file")
            self.assertEqual(cfg["timeout"], "20")

        with patch.dict(os.environ, {"WEKNORA_KB_ID": "kb-from-env"}, clear=True):
            args = parser.parse_args(
                ["--root", str(self.root), "--kb-id", "kb-from-cli", "status"]
            )
            cfg = wk_sync.resolve_config(args, paths)
            self.assertEqual(cfg["kb_id"], "kb-from-cli")

        # Missing required config raises helpful hint pointing to example
        env_file.unlink()
        with patch.dict(os.environ, {}, clear=True):
            args = parser.parse_args(["--root", str(self.root), "status"])
            with self.assertRaises(SystemExit) as ctx:
                wk_sync.make_client(args, paths)
            self.assertIn("wk-sync.env.example", str(ctx.exception))

        # Explicit --config missing raises clear error
        with patch.dict(os.environ, {}, clear=True):
            args = parser.parse_args(["--root", str(self.root), "--config", "nonexistent.env", "status"])
            with self.assertRaises(SystemExit) as ctx:
                wk_sync.resolve_config(args, paths)
            self.assertIn("wk-sync.env.example", str(ctx.exception))

    def test_build_index_and_cleanup_empty_category(self) -> None:
        wk_sync.main(["--root", str(self.root), "init"])
        write_doc(
            self.root,
            "04-troubleshooting/train-logs.md",
            title="训练日志下载失败排障",
            slug="troubleshooting/train-logs",
            category="04-troubleshooting",
            summary="排查归档超时与代理拦截",
            keywords=["日志下载", "dps-train", "排障"],
            aliases=["plog失败", "日志拉不下来"],
        )
        write_doc(
            self.root,
            "01-concepts/legacy.md",
            title="已下线旧概念",
            slug="concepts/legacy",
            category="01-concepts",
            status="archived",
        )

        rc = wk_sync.main(["--root", str(self.root), "--kb-name", "WiseRec知识库", "build-index"])
        self.assertEqual(rc, 0)

        root_index = (self.root / "wiki" / "index.md").read_text(encoding="utf-8")
        sub_index = (self.root / "wiki" / "04-troubleshooting" / "_index.md").read_text(encoding="utf-8")
        desc = (self.root / "_meta" / "kb_description.txt").read_text(encoding="utf-8")

        self.assertIn("troubleshooting/index", root_index)
        self.assertIn("plog失败", root_index)
        self.assertNotIn("已下线旧概念", root_index)
        self.assertIn("`troubleshooting/train-logs`", sub_index)
        self.assertFalse((self.root / "wiki" / "01-concepts" / "_index.md").exists())
        self.assertIn("提供两级导航页 index", desc)

        # Archiving the last doc in a category removes its stale _index.md
        write_doc(
            self.root,
            "04-troubleshooting/train-logs.md",
            title="训练日志下载失败排障",
            slug="troubleshooting/train-logs",
            category="04-troubleshooting",
            status="archived",
        )
        wk_sync.main(["--root", str(self.root), "build-index"])
        self.assertFalse((self.root / "wiki" / "04-troubleshooting" / "_index.md").exists())

    def test_lint_catches_errors(self) -> None:
        wk_sync.main(["--root", str(self.root), "init"])
        write_doc(
            self.root,
            "01-concepts/a.md",
            title="A",
            slug="concepts/dup",
            category="01-concepts",
            body="```bash\necho hi\n",
        )
        write_doc(
            self.root,
            "01-concepts/b.md",
            title="B",
            slug="concepts/dup",
            category="01-concepts",
            body="api_key = sk-1234567890abcdef\n" + ("x" * 62000),
        )
        write_doc(
            self.root,
            "01-concepts/bad_slug.md",
            title="Bad",
            slug="concepts/../escape",
            category="01-concepts",
        )
        buf = io.StringIO()
        with patch("sys.stdout", buf):
            rc = wk_sync.main(["--root", str(self.root), "lint"])
        out = buf.getvalue()
        self.assertEqual(rc, 1)
        self.assertIn("slug 重复", out)
        self.assertIn("非法 slug 格式", out)
        self.assertIn("超过 60 KB 上限", out)
        self.assertIn("代码块围栏未成对闭合", out)
        self.assertIn("疑似明文凭据", out)

    def test_end_to_end_push_update_archive_prune_and_pull(self) -> None:
        kb_id = "5e05d09f-0e67-499a-9ef6-aaa7f9129233"
        api_key = "test-admin-key"
        transport = FakeWeKnoraTransport(kb_id=kb_id, api_key=api_key)

        wk_sync.main(["--root", str(self.root), "init"])
        (self.root / "wk-sync.env").write_text(
            "\n".join(
                [
                    f"WEKNORA_BASE_URL={transport.base_url}",
                    f"WEKNORA_ADMIN_API_KEY={api_key}",
                    f"WEKNORA_KB_ID={kb_id}",
                    "WEKNORA_KB_NAME=测试知识库",
                ]
            ),
            encoding="utf-8",
        )
        transport.pages["legacy/orphan"] = {
            "slug": "legacy/orphan",
            "title": "旧孤儿页",
            "summary": "",
            "content": "old",
            "status": "published",
            "version": 1,
        }
        write_doc(
            self.root,
            "02-guides/中文-guide.md",
            title="快速接入指南",
            slug="guides/快速接入",
            category="02-guides",
            summary="新业务接入完整步骤",
            keywords=["接入", "上线", "指南"],
            body="# 快速接入\n\n步骤 1。\n",
        )

        with patch("urllib.request.urlopen", side_effect=transport.urlopen):
            # 1) dry-run does not mutate remote
            rc = wk_sync.main(["--root", str(self.root), "push", "--dry-run"])
            self.assertEqual(rc, 0)
            self.assertNotIn("index", transport.pages)
            self.assertNotIn("guides/快速接入", transport.pages)

            # 2) real push creates index, guides/index, guides/快速接入 and persists summary via PUT
            rc = wk_sync.main(["--root", str(self.root), "push"])
            self.assertEqual(rc, 0)
            self.assertIn("index", transport.pages)
            self.assertIn("guides/index", transport.pages)
            self.assertIn("guides/快速接入", transport.pages)
            self.assertEqual(transport.pages["guides/快速接入"]["summary"], "新业务接入完整步骤")
            self.assertEqual(transport.pages["guides/快速接入"]["version"], 2)
            self.assertIn("legacy/orphan", transport.pages)

            # 3) lint --remote warns about orphan page
            buf = io.StringIO()
            with patch("sys.stdout", buf):
                rc = wk_sync.main(["--root", str(self.root), "lint", "--remote"])
            self.assertEqual(rc, 0)
            self.assertIn("legacy/orphan", buf.getvalue())

            # 4) second push with no changes performs zero POST/PUT/DELETE
            transport.calls.clear()
            rc = wk_sync.main(["--root", str(self.root), "push"])
            self.assertEqual(rc, 0)
            mutating = [c for c in transport.calls if c[0] in ("POST", "PUT", "DELETE")]
            self.assertEqual(mutating, [])

            # 5) update doc triggers PUT with optimistic locking version
            write_doc(
                self.root,
                "02-guides/中文-guide.md",
                title="快速接入指南",
                slug="guides/快速接入",
                category="02-guides",
                summary="新业务接入完整步骤V2",
                keywords=["接入", "上线", "V2"],
                body="# 快速接入\n\n步骤 1 和步骤 2。\n",
            )
            rc = wk_sync.main(["--root", str(self.root), "push"])
            self.assertEqual(rc, 0)
            self.assertEqual(transport.pages["guides/快速接入"]["summary"], "新业务接入完整步骤V2")
            self.assertEqual(transport.pages["guides/快速接入"]["version"], 3)

            # 6) archive removes managed navigation but preserves unmanaged pages
            write_doc(
                self.root,
                "02-guides/中文-guide.md",
                title="快速接入指南",
                slug="guides/快速接入",
                category="02-guides",
                status="archived",
            )
            rc = wk_sync.main(["--root", str(self.root), "push", "--prune"])
            self.assertEqual(rc, 0)
            self.assertNotIn("guides/快速接入", transport.pages)
            self.assertNotIn("guides/index", transport.pages)
            self.assertIn("legacy/orphan", transport.pages)
            self.assertIn("index", transport.pages)

            # 7) pull exports snapshot with content
            rc = wk_sync.main(["--root", str(self.root), "pull", "--with-content"])
            self.assertEqual(rc, 0)
            snap = json.loads(
                (self.root / "_meta" / "remote_snapshot" / "remote_pages.json").read_text(encoding="utf-8")
            )
            self.assertEqual(len(snap), 2)
            self.assertEqual(snap[0]["slug"], "index")
            self.assertIn("content", snap[0])

            log_text = (self.root / "_meta" / "log.md").read_text(encoding="utf-8")
            self.assertIn("] sync |", log_text)

    def test_pagination_over_50_remote_pages(self) -> None:
        kb_id = "kb-paged"
        api_key = "test-key"
        transport = FakeWeKnoraTransport(kb_id=kb_id, api_key=api_key)
        for i in range(65):
            slug = f"concepts/doc-{i:03d}"
            transport.pages[slug] = {
                "slug": slug,
                "title": f"Doc {i}",
                "summary": "s",
                "content": "c",
                "status": "published",
                "version": 1,
            }
        client = wk_sync.WeKnoraClient(transport.base_url, api_key, kb_id)
        with patch("urllib.request.urlopen", side_effect=transport.urlopen):
            pages = client.list_pages()
        self.assertEqual(len(pages), 65)

    def test_build_index_groups_by_second_level_subdirs(self) -> None:
        wk_sync.main(["--root", str(self.root), "init"])
        write_doc(
            self.root,
            "02-guides/overview.md",
            title="通用入门",
            slug="guides/overview",
            category="02-guides",
            summary="通用入门说明",
            keywords=["入门", "通用", "指南"],
        )
        write_doc(
            self.root,
            "02-guides/cli/01-login.md",
            title="CLI 登录指南",
            slug="guides/cli/login",
            category="02-guides",
            summary="登录与环境切换",
            keywords=["ml login", "登录", "环境切换"],
        )
        write_doc(
            self.root,
            "02-guides/ops/01-release.md",
            title="发布与回滚",
            slug="guides/ops/release",
            category="02-guides",
            summary="标准发布流程",
            keywords=["发布", "回滚", "灰度"],
        )

        rc = wk_sync.main(["--root", str(self.root), "build-index"])
        self.assertEqual(rc, 0)
        rc = wk_sync.main(["--root", str(self.root), "lint"])
        self.assertEqual(rc, 0)

        sub_index = (self.root / "wiki" / "02-guides" / "_index.md").read_text(encoding="utf-8")
        self.assertIn("## 通用\n", sub_index)
        self.assertIn("## cli\n", sub_index)
        self.assertIn("## ops\n", sub_index)
        self.assertLess(sub_index.index("## 通用"), sub_index.index("## cli"))
        self.assertLess(sub_index.index("## cli"), sub_index.index("## ops"))
        self.assertIn("`guides/cli/login`", sub_index)
        self.assertIn("`guides/ops/release`", sub_index)
        meta, _ = wk_sync.parse_frontmatter(sub_index)
        self.assertIn("cli", meta["keywords"])
        self.assertIn("ops", meta["keywords"])

    def test_build_index_paginates_with_subdirs(self) -> None:
        wk_sync.main(["--root", str(self.root), "init"])
        for i in range(95):
            sub = "cli" if i % 2 == 0 else "ops"
            write_doc(
                self.root,
                f"02-guides/{sub}/doc-{i:03d}.md",
                title=f"操作指南文档名称示例 {i:03d}",
                slug=f"guides/{sub}/doc-{i:03d}",
                category="02-guides",
                summary=f"这是用于测试二级目录导航自动分页的较长摘要内容编号 {i:03d}",
                keywords=[f"关键词{i}", "操作指引", "自动化分页"],
            )

        rc = wk_sync.main(["--root", str(self.root), "build-index"])
        self.assertEqual(rc, 0)
        rc = wk_sync.main(["--root", str(self.root), "lint"])
        self.assertEqual(rc, 0)

        sub_index = (self.root / "wiki" / "02-guides" / "_index.md").read_text(encoding="utf-8")
        self.assertIn("guides/index-001", sub_index)
        self.assertIn("guides/index-002", sub_index)
        page1 = (self.root / "wiki" / "_nav" / "guides-001.md").read_text(encoding="utf-8")
        self.assertIn("| 序号 | 子目录 | 文档标题 |", page1)
        self.assertIn("| cli |", page1)
        self.assertIn("| ops |", page1)

    def test_force_adopts_default_remote_index_page(self) -> None:
        kb_id = "kb-default-index"
        api_key = "test-key"
        transport = FakeWeKnoraTransport(kb_id=kb_id, api_key=api_key)
        # WeKnora creates a default root index page with page_type="index"
        transport.pages["index"] = {
            "slug": "index",
            "title": "Index",
            "page_type": "index",
            "summary": "",
            "content": "",
            "status": "published",
            "version": 1,
        }
        wk_sync.main(["--root", str(self.root), "init"])
        (self.root / "wk-sync.env").write_text(
            "\n".join(
                [
                    f"WEKNORA_BASE_URL={transport.base_url}",
                    f"WEKNORA_ADMIN_API_KEY={api_key}",
                    f"WEKNORA_KB_ID={kb_id}",
                ]
            ),
            encoding="utf-8",
        )
        write_doc(
            self.root,
            "02-guides/a.md",
            title="指南A",
            slug="guides/a",
            category="02-guides",
            summary="指南A摘要",
            keywords=["指南", "接入", "示例"],
        )
        with patch("urllib.request.urlopen", side_effect=transport.urlopen):
            rc = wk_sync.main(["--root", str(self.root), "push", "--force"])
        self.assertEqual(rc, 0)
        self.assertEqual(transport.pages["index"]["page_type"], "index")
        self.assertEqual(transport.pages["index"]["version"], 2)
        self.assertIn("guides/index", transport.pages["index"]["content"])


if __name__ == "__main__":
    unittest.main()
