"""Single-source version updates survive independent component changes and packaging."""
import json
from pathlib import Path
import re
import runpy
import shutil
import subprocess
import sys

import pytest

ROOT = Path(__file__).resolve().parents[1]
SYNC = runpy.run_path(str(ROOT / 'scripts/sync_versions.py'))['sync']


def checkout(tmp_path):
    for name in ('versions.toml', 'cli-python/pyproject.toml', 'cli-python/src/wiserec_cli/__init__.py',
                 'cli-go/go.mod', 'cli-go/cmd/ml/version.go',
                 'kb-gateway/go.mod', 'kb-gateway/cmd/kb-gateway/version.go',
                 'access-service/VERSION', 'agent-service/pyproject.toml',
                 'permission-notifier/pyproject.toml'):
        target = tmp_path / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / name, target)
    (tmp_path / 'access-service/app').mkdir()
    (tmp_path / 'agent-service/app').mkdir()
    (tmp_path / 'permission-notifier/src/permission_notifier').mkdir(parents=True)
    return tmp_path


def test_repository_has_no_version_drift():
    assert SYNC(ROOT, check=True) == []
    version = runpy.run_path(str(ROOT / 'scripts/sync_versions.py'))['read_versions'](ROOT)[0]['cli_go']
    notes = f'CLI_GO_RELEASE_NOTES_{version}.md'
    assert (ROOT / 'docs/releases' / notes).read_text().startswith(f'# WiseRec CLI v{version} ')
    for readme in ('README.md', 'cli-go/README.md'):
        assert notes in (ROOT / readme).read_text()


def test_independent_component_versions_and_read_only_check(tmp_path):
    root = checkout(tmp_path)
    (root / 'versions.toml').write_text('''[components]
cli = "2.3.4"
cli_go = "2.3.5"
kb_gateway = "0.2.3"
access = "5.6.7.8"
agent = "3.2.1"
notifier = "4.5.6"
[compatibility]
agent_cli = "2.3.4"
''')
    before = (root / 'cli-python/pyproject.toml').read_bytes()
    with pytest.raises(ValueError, match='未同步'):
        SYNC(root, check=True)
    assert (root / 'cli-python/pyproject.toml').read_bytes() == before
    SYNC(root)
    assert SYNC(root, check=True) == []
    assert runpy.run_path(str(root / 'cli-python/src/wiserec_cli/__init__.py'))['__version__'] == '2.3.4'
    assert 'const version = "2.3.5"' in (root / 'cli-go/cmd/ml/version.go').read_text()
    assert 'const version = "0.2.3"' in (root / 'kb-gateway/cmd/kb-gateway/version.go').read_text()
    assert (root / 'access-service/VERSION').read_text().strip() == '5.6.7.8'
    assert runpy.run_path(str(root / 'access-service/app/_version.py'))['__version__'] == '5.6.7.8'
    agent = runpy.run_path(str(root / 'agent-service/app/_version.py'))
    assert agent['__version__'] == '3.2.1'
    assert agent['TESTED_CLI_VERSION'] == '2.3.4'
    assert runpy.run_path(str(root / 'permission-notifier/src/permission_notifier/__init__.py'))['__version__'] == '4.5.6'
    assert 'version = "3.2.1"' in (root / 'agent-service/pyproject.toml').read_text()
    assert 'version = "4.5.6"' in (root / 'permission-notifier/pyproject.toml').read_text()


def test_go_packaging_synchronizes_only_its_version(tmp_path):
    root = checkout(tmp_path)
    for name in ('scripts/sync_versions.py', 'scripts/stage_skill_resources.py',
                 'cli-go/scripts/installer/stage.py', 'cli-go/README.md', 'LICENSE'):
        target = root / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(ROOT / name, target)
    shutil.copytree(ROOT / 'skill', root / 'skill')
    manifest = root / 'versions.toml'
    manifest.write_text(re.sub(r'^cli_go = ".*"$', 'cli_go = "2.3.5"', manifest.read_text(), flags=re.M))
    python_file = root / 'cli-python/pyproject.toml'
    python_before = python_file.read_bytes()
    work = tmp_path / 'package'
    work.mkdir()

    result = subprocess.run([sys.executable, str(root / 'cli-go/scripts/installer/stage.py'), str(work), '--msi'],
                            capture_output=True, text=True)
    assert result.returncode == 0, result.stderr
    assert json.loads(result.stdout)['version'] == '2.3.5'
    assert json.loads((work / 'payload/release.json').read_text())['version'] == '2.3.5'
    assert 'const version = "2.3.5"' in (root / 'cli-go/cmd/ml/version.go').read_text()
    assert python_file.read_bytes() == python_before
    assert not (root / 'access-service/app/_version.py').exists()


def test_invalid_version_cannot_partially_update_files(tmp_path):
    root = checkout(tmp_path)
    manifest = root / 'versions.toml'
    manifest.write_text(manifest.read_text().replace('cli = "1.0.9.6"', 'cli = "bad"', 1))
    before = (root / 'cli-python/pyproject.toml').read_bytes()
    with pytest.raises(ValueError, match='版本'):
        SYNC(root)
    assert (root / 'cli-python/pyproject.toml').read_bytes() == before


@pytest.mark.parametrize('go_version', ['1.0.9.0', '1.0.9.65536', '1.0.9.1.0', '1.256.1', '1.0.65536', '01.0.10', '1.0.9'])
def test_go_version_must_fit_msi_and_differ_from_python(tmp_path, go_version):
    root = checkout(tmp_path)
    manifest = root / 'versions.toml'
    text = manifest.read_text().replace('cli = "1.0.9.6"', 'cli = "1.0.9.0"', 1)
    manifest.write_text(re.sub(r'^cli_go = ".*"$', f'cli_go = "{go_version}"', text, count=1, flags=re.M))
    with pytest.raises(ValueError, match='Go CLI.*版本'):
        SYNC(root)


@pytest.mark.parametrize('component', ['agent-service', 'permission-notifier'])
def test_build_hook_supports_standalone_source_without_root_manifest(tmp_path, component):
    project = tmp_path / component
    project.mkdir()
    for name in ('setup.py', 'pyproject.toml'):
        shutil.copy2(ROOT / component / name, project / name)
    # Running metadata preparation needs no repository manifest or CLI import.
    result = subprocess.run([sys.executable, 'setup.py', '--version'], cwd=project,
                            capture_output=True, text=True)
    assert result.returncode == 0, result.stderr
    assert result.stdout.strip().splitlines()[-1] == '1.0.9.1'
