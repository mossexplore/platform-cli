"""Integration checks using the same in-memory HTTP transport as the CLI tests."""
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from test_wk_sync import FakeWeKnoraTransport, write_doc, wk_sync


class SyncSafety(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.target = FakeWeKnoraTransport("prod", "test-key")
        for mock in (patch.dict(os.environ, {}, clear=True), patch("sys.stdout", io.StringIO()),
                     patch("sys.stderr", io.StringIO())):
            mock.start()
            self.addCleanup(mock.stop)
        self.cli("init")
        self.doc()

    def doc(self, name="a", **kwargs):
        return write_doc(self.root, f"02-guides/{name}.md", title=name, slug=f"guides/{name}",
                         category="02-guides", **kwargs)

    def cli(self, *args, target=None, handler=None, expected=0, root=None):
        target = target or self.target
        cmd = ["--root", str(root or self.root), "--base-url", target.base_url,
               "--kb-id", target.kb_id, "--api-key", target.api_key, *args]
        with patch("urllib.request.urlopen", side_effect=handler or target.urlopen):
            self.assertEqual(wk_sync.main(cmd), expected, cmd)

    def test_target_isolation(self):
        targets = [self.target, FakeWeKnoraTransport("preview", "test-key"),
                   FakeWeKnoraTransport("prod", "test-key", "https://other.local")]
        for target in targets:
            self.cli("push", target=target)
        self.doc(body="changed")
        for target in reversed(targets):
            self.cli("push", target=target)
            self.assertEqual(target.pages["guides/a"]["content"], "changed\n")
        self.assertEqual(len(list((self.root / "_meta/targets").glob("*.json"))), 3)

    def test_bad_status_and_frontmatter_never_write(self):
        self.cli("push")
        self.target.calls.clear()
        for status in ("actvie", "active # note", "", "draft", "active\nstatus: archived",
                       "active\naliases:\n  - unsupported"):
            self.doc(status=status)
            self.cli("push", "--prune", expected=1)
        self.doc(summary="password=abcdefghijkl")
        self.cli("push", "--skip-index", expected=1)
        self.cli("lint", expected=1)
        self.assertFalse(self.target.calls)

    def test_empty_and_wrong_root(self):
        wrong = self.root / "missing"
        self.cli("push", "--prune", root=wrong, expected=1)
        self.assertFalse(wrong.exists())
        self.doc().unlink()
        self.cli("push", "--prune", expected=1)
        self.assertFalse(self.target.calls)

    def test_drift_blocks_full_plan_and_force_never_deletes(self):
        self.cli("push")
        page = self.target.pages["guides/a"]
        page.update(version=3, content="remote edit")
        self.cli("status", expected=1)
        self.doc(body="local edit")
        self.doc("b")
        self.cli("push", expected=1)
        self.assertNotIn("guides/b", self.target.pages)
        self.cli("push", "--force")
        self.assertEqual(page["content"], "local edit\n")
        page["version"] += 1
        self.doc(status="archived")
        self.cli("push", "--force", "--prune", expected=1)
        self.assertIn("guides/a", self.target.pages)

    def test_legacy_state_cannot_authorize_deletes_or_overwrite(self):
        self.cli("push")
        for path in (self.root / "_meta/targets").glob("*.json"):
            path.unlink()
        (self.root / "_meta/sync_state.json").write_text(json.dumps({"pages": {"guides/a": "old"}}))
        self.cli("push", expected=1)
        self.doc(status="archived")
        self.cli("push", "--prune", "--force")
        self.assertIn("guides/a", self.target.pages)

    def test_archive_last_without_prune_and_write_order(self):
        self.cli("push")
        self.assertEqual([path[len(self.target.prefix) + 1:] for method, path in self.target.calls
                          if method == "PUT"], ["guides/a", "guides/index", "index"])
        self.doc(status="archived")
        self.cli("push", "--skip-index", expected=1)
        self.cli("push")
        self.assertEqual(list(self.target.pages), ["index"])

    def test_threshold_and_managed_prune(self):
        removed = [self.doc(str(i)) for i in range(5)]
        self.cli("push")
        for path in removed:
            path.unlink()
        self.cli("push", "--prune", "--dry-run")
        self.cli("push", "--prune", "--confirm-delete", "other", expected=1)
        self.assertEqual(len(self.target.pages), 8)
        self.cli("push", "--prune", "--confirm-delete", "prod")
        self.assertEqual(len(self.target.pages), 3)

    def test_http_errors_and_resume_pending_summary(self):
        def fail(req, timeout):
            if req.get_method() == method:
                raise self.target._http_error(req.full_url, 404, {})
            return self.target.urlopen(req, timeout)
        for method in ("GET", "POST", "PUT"):
            self.cli("push", handler=fail, expected=1)
        self.assertEqual(list(self.target.pages), ["guides/a"])
        self.assertEqual(self.target.pages["guides/a"]["summary"], "")
        self.cli("push")
        self.assertEqual(self.target.pages["guides/a"]["summary"], "测试摘要")
        method = "DELETE"
        self.doc(status="archived")
        self.cli("push", handler=fail, expected=1)
        self.assertIn("guides/a", self.target.pages)
        self.cli("push")

    def test_interrupted_batch_preserves_verified_page(self):
        def interrupt(req, timeout):
            if req.get_method() == "POST" and "guides/a" in self.target.pages:
                raise OSError("offline")
            return self.target.urlopen(req, timeout)
        self.cli("push", handler=interrupt, expected=1)
        self.cli("push")
        self.assertEqual(self.target.pages["guides/a"]["version"], 2)

    def test_changed_type_requires_migration(self):
        self.cli("push")
        path = self.doc()
        path.write_text(path.read_text().replace("page_type: concept", "page_type: entity"))
        self.cli("push", "--force", expected=1)

    def test_navigation_splits_and_shrinks(self):
        for i in range(210):
            self.doc(str(i), aliases=[f"常见业务简称{i}"], summary="操作指南及测试步骤" * 4)
        self.cli("build-index")
        paths = wk_sync.WorkspacePaths(self.root)
        nav = {d["meta"]["slug"]: d for d in wk_sync.load_wiki_docs(paths, True) if d["is_generated"]}
        self.assertIn("guides/index-002", nav)
        self.assertIn("glossary/index-001", nav)
        for slug, doc in nav.items():
            self.assertLess(doc["bytes"], (5 if slug == "index" else 15) * 1024)
        for path in (paths.wiki_dir / "02-guides").glob("[0-9]*.md"):
            path.unlink()
        self.cli("build-index")
        self.assertFalse(list((paths.wiki_dir / "_nav").glob("*.md")))

    def test_concurrent_edit_after_plan_rejected(self):
        self.cli("push")
        self.doc(body="changed")
        def race(req, timeout):
            if req.get_method() == "PUT":
                self.target.pages["guides/a"].update(version=3, content="external")
            return self.target.urlopen(req, timeout)
        self.cli("push", handler=race, expected=1)
        self.assertEqual(self.target.pages["guides/a"]["content"], "external")

    def test_failed_verification_not_recorded_as_success(self):
        self.cli("push")
        path, = (self.root / "_meta/targets").glob("*.json")
        before = path.read_bytes()
        self.doc(body="changed")
        def mismatch(req, timeout):
            result = self.target.urlopen(req, timeout)
            if req.get_method() == "PUT":
                self.target.pages["guides/a"]["content"] = "different"
            return result
        self.cli("push", handler=mismatch, expected=1)
        self.assertEqual(path.read_bytes(), before)
        self.cli("push", expected=1)

    def test_preview_readonly_and_version_fallback(self):
        self.cli("status")
        self.cli("push", "--dry-run")
        self.assertFalse((self.root / "_meta/targets").exists())
        self.assertFalse((self.root / "wiki/index.md").exists())
        self.cli("push")
        self.target.calls.clear()
        def no_versions(req, timeout):
            result = self.target.urlopen(req, timeout)
            if "page_size" in req.full_url:
                body = json.loads(result.read())
                data = body["data"]
                data["pages"] = data.pop("items")
                for item in data["pages"]:
                    del item["version"]
                return type(result)(200, body)
            return result
        self.cli("push", handler=no_versions)
        self.assertEqual([method for method, _ in self.target.calls], ["GET"] * 4)

    def test_inline_array_quotes_and_multiline_rejection(self):
        meta, _ = wk_sync.parse_frontmatter('---\naliases: ["a,b", c]\n---')
        self.assertEqual(meta["aliases"], ["a,b", "c"])
        with self.assertRaises(ValueError):
            wk_sync.parse_frontmatter("---\nkeywords:\n  - a\n---")

    def test_replaced_page_with_same_version_is_protected(self):
        def create_with_id(req, timeout):
            response = self.target.urlopen(req, timeout)
            if req.get_method() == "POST":
                self.target.pages["guides/a"]["id"] = "original"
            return response
        self.cli("push", handler=create_with_id)
        self.target.pages["guides/a"]["id"] = "replacement"
        self.doc(status="archived")
        self.cli("push", "--force", expected=1)
        self.assertIn("guides/a", self.target.pages)
