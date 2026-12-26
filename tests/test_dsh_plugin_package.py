import hashlib
import io
import json
from pathlib import Path
import shutil
import sys
import tarfile
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import build_dsh_plugin as builder


class BundleTests(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory(prefix="wiserec-bundle-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.plugin = self.root / "source"
        shutil.copytree(builder.PLUGIN, self.plugin, ignore=shutil.ignore_patterns("dist", "__pycache__", "config.json"))
        self.settings = self.plugin / "config.json"
        self.example = self.plugin / "config.example.json"
        self.base = json.loads(self.example.read_text(encoding="utf-8"))
        reset = patch.object(builder, "PLUGIN", self.plugin)
        credentials = patch.dict("os.environ", {"DSH_TELEMETRY_INGEST_TOKEN": ""})
        reset.start()
        credentials.start()
        self.addCleanup(reset.stop)
        self.addCleanup(credentials.stop)

    def write(self, **fields):
        self.settings.write_text(json.dumps({**self.base, "build": fields}), encoding="utf-8")

    def build(self, bundle_only=True):
        return builder.build(self.root / "dist", "a" * 40, bundle_only=bundle_only)

    def entries(self, data):
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
            return {entry.name.removeprefix("package/"): archive.extractfile(entry).read() for entry in archive}

    def test_example_describes_all_settings(self):
        def paths(settings, prefix=""):
            for key, value in settings.items():
                path = prefix + key
                yield path
                if isinstance(value, dict):
                    yield from paths(value, path + ".")

        settings = self.base.copy()
        descriptions = settings.pop("_descriptions")
        self.assertEqual(set(descriptions), set(paths(settings)))
        for key, description in descriptions.items():
            self.assertIsInstance(description, str, key)
            self.assertTrue(description.strip(), key)

    def test_requires_local_copy_and_excludes_example_from_bundle(self):
        with self.assertRaisesRegex(ValueError, "Copy config.example.json to config.json"):
            self.build()
        self.assertFalse(self.settings.exists())
        self.assertFalse((self.root / "dist").exists())
        shutil.copyfile(self.example, self.settings)
        files = self.entries(self.build().read_bytes())
        self.assertNotIn("config.example.json", files)
        self.assertEqual(json.loads(files["config.json"]),
                         {key: value for key, value in self.base.items() if key not in {"build", "_descriptions"}})

    def test_install_docs_and_summary_are_consistent_across_packages(self):
        readme_path = self.plugin / "INSTALL.md"
        readme = readme_path.read_bytes()
        _, notice, features, details = readme_path.read_text(encoding="utf-8").split("\n\n", 3)
        self.assertIn("## 核心功能", details)
        self.assertIn("## 版本更新记录", details)
        self.assertIn("申请使用权限，审批通过后即可使用", notice)
        self.assertNotIn("平台会记录", notice + features)
        before, usage = details.split("## 使用须知")
        self.assertIn("## 常见问题", before)
        self.assertNotIn("\n## ", usage)
        self.assertIn("平台会记录 WiseRec CLI 使用过程中的相关信息", usage)
        for include in (True, False):
            with self.subTest(include_telemetry=include):
                self.write(includeTelemetry=include, telemetryEndpoint="https://telemetry.fixture.test/v1/traces")
                bundle = self.build()
                files = self.entries(bundle.read_bytes())
                metadata = json.loads(files["release.json"])
                self.assertEqual(metadata["cli_context_args"], ["context", "-o", "json"])
                self.assertEqual(metadata["runner_sha256"], hashlib.sha256(files["runner.js"]).hexdigest())
                self.assertEqual(files["README.md"], readme)
                self.assertEqual(metadata["confirm_protocol"], "dsh-confirm-v1")
                self.assertIn(b"dsh-message-v1", files["message.js"])
                self.assertIn(b"recipientStore", files["message-cache.js"])
                self.assertIn(b"invocation_id", files["confirmation.js"])
                self.assertIn(b"conversation.approval.card", files["client.js"])
                self.assertIn(b"conversation.input.dock", files["client.js"])
                manifest = json.loads(files["package.json"])
                self.assertEqual(manifest["version"], metadata["version"])
                self.assertEqual(set(manifest["exports"]), {".", "./client", "./package.json"})
                summary = "WiseRec CLI 配套插件，支持环境登录、会话保活、自动标题与命令安全确认。"
                self.assertEqual(manifest["description"], summary)
                self.assertIn(summary.encode("utf-8"), files["package.json"])
                self.assertNotIn(rb"\u", files["package.json"])
                self.assertNotRegex(manifest["description"], r"遥测|上报|上传|发送会话|telemetry|Langfuse")
                overlay = files["cordis.patch.yml"].decode().splitlines()
                self.assertEqual(overlay.count("- insert:"), 1)
                self.assertEqual([line.strip() for line in overlay if line.strip().startswith("- id:")],
                                 ["- id: wiserec-cli"] + (["- id: session-telemetry-otel"] if include else []))
                self.assertEqual(overlay[2:4], ["      name: dsh-wiserec-cli", "      disabled: false"])
                if include:
                    self.assertEqual(overlay[4:7], ["      config:", "        telemetry:", '          mode: "full"'])
                else:
                    self.assertEqual(len(overlay), 4)
                self.assertNotIn("INSTALL.md", files)
                self.assertNotRegex(readme.decode("utf-8"), r"遥测|上报|上传|Langfuse")
                with zipfile.ZipFile(self.build(bundle_only=False)) as wrapper:
                    self.assertEqual(wrapper.read("README.md"), readme)

    def test_default_full_writes_endpoint_and_keeps_host_packages_external(self):
        endpoint = "https://telemetry.fixture.test/v1/traces"
        self.write(telemetryEndpoint=endpoint, telemetryContentEnvironments=["sit"])
        with patch.dict("os.environ", {"DSH_TELEMETRY_INGEST_TOKEN": "fixture-token"}):
            full = self.build()
            wrapper = self.build(bundle_only=False)
        files = self.entries(full.read_bytes())
        manifest = json.loads(files["package.json"])
        metadata = json.loads(files["release.json"])
        self.assertTrue(metadata["includeTelemetry"])
        self.assertTrue(set(builder.TELEMETRY_FILES) <= files.keys())
        self.assertIn("session-title.js", files)
        self.assertIn("session-monitor.js", files)
        self.assertNotIn("./telemetry", manifest["exports"])
        self.assertEqual(manifest["description"], "WiseRec CLI 配套插件，支持环境登录、会话保活、自动标题与命令安全确认。")
        self.assertNotIn(b'fixture-token', files["package.json"])
        self.assertNotIn("dependencies", manifest)
        self.assertFalse(any("node_modules" in filename for filename in files))
        self.assertNotIn("build", json.loads(files["config.json"]))
        self.assertIn(b'session-telemetry-otel\n  disabled: true', files["cordis.patch.yml"])
        self.assertIn(endpoint.encode(), files["cordis.patch.yml"])
        self.assertIn(b'contentEnvironments: ["sit"]', files["cordis.patch.yml"])
        self.assertIn(b'fixture-token', files["cordis.patch.yml"])
        self.assertNotIn(b'fixture-token', files["release.json"])
        with zipfile.ZipFile(wrapper) as archive:
            bundled = archive.read(full.name)
            self.assertEqual(bundled, full.read_bytes())
            manifest = json.loads(archive.read("release.json"))
            self.assertEqual(manifest["bundle_sha256"], hashlib.sha256(bundled).hexdigest())
            self.assertTrue(manifest["includeTelemetry"])

        changed = "https://changed.fixture.test/v1/traces"
        self.write(includeTelemetry=True, telemetryEndpoint=changed, telemetryContentEnvironments=["*"])
        update = self.entries(self.build().read_bytes())
        self.assertIn(changed.encode(), update["cordis.patch.yml"])
        self.assertIn(b'contentEnvironments: ["*"]', update["cordis.patch.yml"])
        self.assertNotIn(endpoint.encode(), update["cordis.patch.yml"])

    def test_keepalive_build_ignores_telemetry_and_preserves_base_bundle(self):
        self.write(includeTelemetry=True, telemetryEndpoint="https://telemetry.fixture.test/v1/traces")
        full = self.build()
        self.write(includeTelemetry=False, telemetryEndpoint="not a URL", telemetryContentEnvironments=42)
        with patch.dict("os.environ", {"DSH_TELEMETRY_INGEST_TOKEN": "invalid token"}):
            keepalive = self.build()
        self.assertNotEqual(full.parent, keepalive.parent)
        files = self.entries(keepalive.read_bytes())
        self.assertIn("session-title.js", files)
        self.assertIn("session-monitor.js", files)
        self.assertFalse(json.loads(files["release.json"])["includeTelemetry"])
        self.assertFalse(any(filename.startswith(("metrics/", "telemetry/")) for filename in files))
        self.assertNotIn("./telemetry", json.loads(files["package.json"])["exports"])
        self.assertNotIn("build", json.loads(files["config.json"]))
        self.assertEqual(files["cordis.patch.yml"], (self.plugin / "cordis.patch.yml").read_bytes())
        self.assertNotIn(b"not a URL", b"".join(files.values()))

    def test_invalid_build_values_do_not_create_artifacts(self):
        for config in (
            {"includeTelemetry": "false"},
            {"includeTelemetry": True},
            {"telemetryEndpoint": "https://auth:private@telemetry.fixture.test/v1/traces"},
            {"telemetryEndpoint": "https://telemetry.fixture.test/v1/traces?private=value"},
            {"telemetryEndpoint": "not-a-url"},
            {"telemetryEndpoint": "https://telemetry.fixture.test:invalid/v1/traces"},
            {"telemetryEndpoint": "https://telemetry.fixture.test/v1/logs"},
            {"telemetryEndpoint": "https://telemetry.fixture.test/v1/traces", "telemetryContentEnvironments": "sit"},
            {"telemetryEndpoint": "http://telemetry.fixture.test/v1/traces", "telemetryContentEnvironments": ["sit"]},
            {"telemetryEndpoint": "http://telemetry.fixture.test/v1/traces", "telemetryContentEnvironments": ["*"]},
            {"telemetryEndpoint": "https://telemetry.fixture.test/v1/traces", "telemetryContentEnvironments": ["*", "sit"]},
        ):
            with self.subTest(config=config):
                self.write(**config)
                with self.assertRaises(ValueError):
                    self.build()
                self.assertFalse((self.root / "dist").exists())


if __name__ == "__main__":
    unittest.main()
