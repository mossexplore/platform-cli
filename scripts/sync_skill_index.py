"""Render the skill index and check its command examples against the CLI contract, without calls."""
import argparse
from pathlib import Path
import re

import click

ROOT = Path(__file__).resolve().parents[1]
CONTRACT = ROOT / "cli-go/internal/command/testdata/python-cli.tsv"
TEMPLATE = ROOT / "scripts/skill_index/commands.md.in"
OUTPUT = ROOT / "skill/wiserec-platform/references/commands.md"


def go_cli_tree(contract_path=CONTRACT):
    root = click.Group(params=[click.Option(["--version"], is_flag=True)])
    for raw_line in contract_path.read_text(encoding="utf-8").splitlines():
        line = raw_line.rstrip("\r")
        if not line:
            continue
        parts = line.split("\t")
        path = parts[0].split()
        if path == ["offline", "experiment", "trial", "list"]:
            continue
        if path[:2] == ["offline", "experiment"] and path[2:] in (["list"], ["clone"]):
            path[:2] = ["model-build", "exp"]
        options = parts[2].split() if len(parts) > 2 else []
        if path in (["login"], ["business", "refresh"]):
            options += ["--skip-preflight"]
        if path == ["tree"]:
            options += ["--level", "-l", "--search", "-s"]
        if path == ["train", "list"]:
            options += ["--status", "--task-id", "--job-id", "--sort-field", "--sort-order"]
        # These service options are only available in Go.
        if path == ["service", "list"]:
            options += ["--infra-type"]
        if path == ["service", "host", "list"]:
            options += ["--page", "--page-size", "--status", "--cluster-name"]
        if path == ["service", "deployment", "list"]:
            options += ["--page", "--page-size"]
        group = root
        for segment in path[:-1]:
            child = group.commands.get(segment)
            if not isinstance(child, click.Group):
                child = click.Group(segment)
                group.add_command(child)
            group = child
        params = [click.Option([opt], is_flag=True) for opt in options if opt.startswith("-")]
        group.add_command(click.Command(path[-1], params=params))
    root.add_command(click.Command("upgrade", params=[
        click.Option([flag], is_flag=True) for flag in ("--check", "--diagnose", "--force")
    ]))
    service_deployment = root.commands["service"].commands["deployment"]
    for action, flags in {
        "env": [], "hosts": [],
        "block": ["--infra-type", "--page", "--page-size"],
        "yaml": ["--infra-type", "--deploy-id", "--workload-name", "--file"],
    }.items():
        service_deployment.add_command(click.Command(action, params=[
            click.Argument(["service_id"]), click.Option(["--block-id"]),
            click.Option(["--cluster-name"]), click.Option(["--output", "-o"]),
            *(click.Option([flag]) for flag in flags),
        ]))
    root.commands["env"].add_command(click.Command("connect", params=[click.Argument(["name"], required=False), click.Option(["--skip-preflight"], is_flag=True)]))
    history_logs = root.commands["train"].commands["history"].commands["logs"]
    history_logs.add_command(click.Command("show", params=[
        click.Argument(["job_id"]), click.Option(["--page"]), click.Option(["--page-size"]),
        click.Option(["--output", "-o"]),
    ]))
    ping = root.commands["auth"].commands["ping"]
    ping.add_command(click.Command("tick", params=[
        click.Option(["--capabilities"], is_flag=True),
        click.Option(["--json"], is_flag=True),
    ]))
    dependency = click.Group("dependency")
    root.commands["train"].add_command(dependency)
    for direction in ("up", "down"):
        dependency.add_command(click.Command(direction, params=[click.Option(["--output", "-o"])]))
    root.commands["model"].add_command(click.Command("trace", params=[click.Option(["--output", "-o"])]))
    trial = click.Group("trial")
    root.commands["model-build"].commands["exp"].add_command(trial)
    trial.add_command(click.Command("list", params=[
        click.Argument(["project_id"]), click.Option(["--page"]), click.Option(["--page-size"]),
        click.Option(["--output", "-o"]),
    ]))
    continuous = click.Group("ct")
    root.commands["model-build"].add_command(continuous)
    def add_execution_commands(parent, *, is_trial):
        def selector():
            if is_trial:
                return [click.Argument(["trial_id"])]
            return [click.Argument(["experiment_id"], required=False), click.Option(["--name"])]

        execution = click.Group("exec")
        parent.add_command(execution)
        execution.add_command(click.Command("list", params=[
            *selector(),
            click.Option(["--status"], multiple=True), click.Option(["--sort-field"]), click.Option(["--sort-order"]),
            click.Option(["--page"]), click.Option(["--page-size"]), click.Option(["--output", "-o"]),
        ]))
        detail = click.Group("detail", params=[
            click.Argument(["job_id"]), click.Option(["--output-dir"]), click.Option(["--mermaid"], is_flag=True),
        ])
        execution.add_command(detail)
        node_logs = click.Group("logs")
        execution.add_command(node_logs)
        node_logs.add_command(click.Command("show", params=[
            click.Argument(["job_id"]), click.Argument(["node_job_id"]),
            click.Option(["--page"]), click.Option(["--page-size"]), click.Option(["--output", "-o"]),
        ]))
        detail.add_command(click.Command("latest", params=[
            *selector(), click.Option(["--output-dir"]),
            click.Option(["--mermaid"], is_flag=True),
        ]))

    add_execution_commands(continuous, is_trial=False)
    add_execution_commands(trial, is_trial=True)
    continuous.add_command(click.Command("list", params=[
        click.Option(["--name"]), click.Option(["--type"]), click.Option(["--creator"]), click.Option(["--updater"]),
        click.Option(["--page"]), click.Option(["--page-size"]), click.Option(["--output", "-o"]),
    ]))
    msg = click.Group("msg")
    root.add_command(msg)
    msg.add_command(click.Command("list", params=[
        click.Option(["--name"]), click.Option(["--status"]), click.Option(["--business-id"]),
        click.Option(["--all-business", "-A"], is_flag=True), click.Option(["--page"]),
        click.Option(["--page-size"]), click.Option(["--output", "-o"]),
    ]))
    msg_host = click.Group("host")
    msg.add_command(msg_host)
    msg_host.add_command(click.Command("list", params=[
        click.Argument(["gateway_id"]), click.Option(["--status"]), click.Option(["--cluster-name"]),
        click.Option(["--host"], multiple=True), click.Option(["--page"]), click.Option(["--page-size"]),
        click.Option(["--output", "-o"]), click.Option(["--all-business", "-A"], is_flag=True),
    ]))

    def msg_log_search(target):
        params = [click.Argument([target]), click.Option(["--pod"]), click.Option(["--cluster-name"])]
        if target == "deploy_id":
            params.append(click.Option(["--block-id"]))
        params.extend([
            click.Option(["--type"]), click.Option(["--list"], is_flag=True), click.Option(["--file"]),
            click.Option(["--keyword", "-k"], multiple=True), click.Option(["--lines", "-n"]),
            click.Option(["--search-order"]), click.Option(["--grep-scope"]), click.Option(["--grep-line"]),
            click.Option(["--no-input"], is_flag=True), click.Option(["--all-business", "-A"], is_flag=True),
        ])
        return click.Command("log-search", params=params)

    msg_host.add_command(msg_log_search("gateway_id"))
    msg_deployment = click.Group("deployment")
    msg.add_command(msg_deployment)
    for name in ("list", "env", "hosts", "yaml"):
        params = [click.Argument(["gateway_id"]), click.Option(["--output", "-o"]),
                  click.Option(["--all-business", "-A"], is_flag=True)]
        if name != "list":
            params.extend([click.Option(["--block-id"]), click.Option(["--cluster-name"])])
        if name == "yaml":
            params.append(click.Option(["--file"]))
        msg_deployment.add_command(click.Command(name, params=params))
    for group_name, id_name in (("block", "block_id"), ("node", "deploy_id")):
        child = click.Group(group_name)
        msg_deployment.add_command(child)
        params = [click.Argument([id_name]), click.Option(["--page"]), click.Option(["--page-size"]),
                  click.Option(["--output", "-o"]), click.Option(["--all-business", "-A"], is_flag=True)]
        if group_name == "node":
            child.add_command(msg_log_search(id_name))
            params.extend([click.Option(["--status"]), click.Option(["--host"], multiple=True)])
        else:
            child.add_command(click.Command("yaml", params=[
                click.Argument(["block_id"]), click.Option(["--deploy-id"], required=True),
                click.Option(["--file"]), click.Option(["--output", "-o"]),
                click.Option(["--all-business", "-A"], is_flag=True),
            ]))
        child.add_command(click.Command("list", params=params))
    yaml = click.Group("yaml")
    root.add_command(yaml)
    for name in ("list", "detail", "risk"):
        params = [click.Option(["--" + flag]) for flag in ("run-type", "region", "version", "business-id")]
        params.extend([click.Option(["--all-business", "-A"], is_flag=True), click.Option(["--output", "-o"])])
        if name == "list":
            params.extend(click.Option(["--" + flag]) for flag in ("name", "status", "risk-item", "page", "page-size"))
        else:
            params.extend([click.Argument(["yaml_name"]), click.Option(["--no-input"], is_flag=True)])
            if name == "detail":
                params.append(click.Option(["--file"]))
        yaml.add_command(click.Command(name, params=params))
    clusters = click.Group("mep-cluster")
    root.add_command(clusters)
    clusters.add_command(click.Command("list", params=[
        click.Option(["--name"]), click.Option(["--region"]), click.Option(["--env"]),
        click.Option(["--host"], multiple=True), click.Option(["--provider-type"]),
        click.Option(["--page"]), click.Option(["--page-size"]), click.Option(["--output", "-o"]),
    ]))
    for name, filters in {
        "node": ["schedule", "service-name", "service-version", "lm-service-name", "lm-service-version", "host"],
        "assign": ["business-id"],
        "pv": [],
    }.items():
        group = click.Group(name)
        clusters.add_command(group)
        group.add_command(click.Command("list", params=[
            click.Argument(["cluster_name"]),
            *(click.Option(["--" + flag], multiple=flag == "host") for flag in filters),
            click.Option(["--page"]), click.Option(["--page-size"]), click.Option(["--output", "-o"]),
        ]))
    for name in ("team", "service", "lm-service"):
        group = click.Group(name)
        clusters.commands["assign"].add_command(group)
        params = [click.Argument(["cluster_name"]), click.Argument(["business_id"])]
        if name != "team":
            params.append(click.Option(["--team-id"]))
        params.extend([click.Option(["--page"]), click.Option(["--page-size"]), click.Option(["--output", "-o"])])
        group.add_command(click.Command("list", params=params))
    lm_service = click.Group("lm-service")
    root.add_command(lm_service)
    for group in (root.commands["service"], lm_service):
        group.add_command(click.Command("metrics", params=[click.Option(["--output", "-o"]), click.Option(["--keep-history"], is_flag=True)]))
    lm_service.add_command(click.Command("list", params=[
        click.Option(["--name"]), click.Option(["--model-name"]), click.Option(["--service-type"]),
        click.Option(["--service-version"]), click.Option(["--infra-type"]), click.Option(["--inference-type"]),
        click.Option(["--owner"]), click.Option(["--page"]), click.Option(["--page-size"]),
        click.Option(["--output", "-o"]), click.Option(["--all-business", "-A"], is_flag=True),
    ]))
    lm_service.add_command(click.Command("detail", params=[
        click.Argument(["lms_id"]), click.Option(["--output", "-o"]),
    ]))
    lm_group = click.Group("group")
    lm_service.add_command(lm_group)
    pod = click.Group("pod")
    deployment = click.Group("deployment")
    lm_service.add_command(pod)
    lm_service.add_command(deployment)
    for group in (pod, lm_group, deployment):
        params = [click.Argument(["lms_id"]), click.Option(["--page"]), click.Option(["--page-size"]),
                  click.Option(["--output", "-o"])]
        if group is pod:
            params.extend(click.Option([flag]) for flag in (
                "--lms-cluster-id", "--lms-group-id", "--status", "--cluster-name", "--instance-name", "--pod-ip",
            ))
            params.append(click.Option(["--all-pages"], is_flag=True))
        else:
            params.append(click.Option(["--show-id"], is_flag=True))
        group.add_command(click.Command("list", params=params))
    pod.add_command(click.Command("log-search", params=[
        click.Argument(["lms_id"]), click.Option(["--pod"]), click.Option(["--cluster-name"]),
        click.Option(["--type"]), click.Option(["--list"], is_flag=True), click.Option(["--file"]),
        click.Option(["--keyword", "-k"], multiple=True), click.Option(["--lines", "-n"]),
        click.Option(["--search-order"]), click.Option(["--grep-scope"]), click.Option(["--grep-line"]),
        click.Option(["--no-input"], is_flag=True),
    ]))
    pod.add_command(click.Command("log-stdout", params=[
        click.Argument(["lms_id"]), click.Option(["--pod"]), click.Option(["--container", "-c"]),
        click.Option(["--list-containers"], is_flag=True), click.Option(["--no-input"], is_flag=True),
        click.Option(["--output", "-o"]),
    ]))
    deployment.add_command(click.Command("yaml", params=[
        click.Argument(["lms_id"]), click.Option(["--lms-cluster-id"]), click.Option(["--lms-cluster-name"]),
        click.Option(["--file"]), click.Option(["--no-input"], is_flag=True), click.Option(["--output", "-o"]),
    ]))
    publish = click.Group("model-publish")
    root.add_command(publish)
    versions = click.Group("version")
    publish.add_command(versions)

    def publish_options():
        return [click.Option(["--page"]), click.Option(["--page-size"]), click.Option(["--output", "-o"])]

    publish.add_command(click.Command("list", params=[
        click.Option(["--name"], multiple=True), click.Option(["--exact"], is_flag=True),
        click.Option(["--updater"]), click.Option(["--all-business", "-A"], is_flag=True),
        *publish_options(),
    ]))
    versions.add_command(click.Command("list", params=[click.Argument(["output_id"]), *publish_options()]))
    related = click.Group("related")
    root.commands["dataset"].add_command(related)
    for kind in ("task", "data-task"):
        related.add_command(click.Command(kind, params=[
            click.Argument(["dataset_id"]), click.Option(["--page"]), click.Option(["--page-size"]),
            click.Option(["--output", "-o"]),
        ]))
    data_task = click.Group("data-task")
    root.add_command(data_task)
    data_dependency = click.Group("dependency")
    data_task.add_command(data_dependency)
    for direction in ("up", "down"):
        data_dependency.add_command(click.Command(direction, params=[click.Option(["--output", "-o"])]))
    data_task.add_command(click.Command("detail", params=[click.Option(["--output", "-o"])]))
    data_task.add_command(click.Command("list", params=[
        click.Option(["--name"]), click.Option(["--exact"], is_flag=True),
        click.Option(["--category"]), click.Option(["--create-user"]), click.Option(["--update-user"]),
        click.Option(["--sort-field"]), click.Option(["--sort-order"]),
        click.Option(["--page"]), click.Option(["--page-size"]),
        click.Option(["--all-business", "-A"], is_flag=True), click.Option(["--output", "-o"]),
    ]))
    # Go also accepts a tenant ID directly on the business command group.
    business = root.commands.get("business")
    if isinstance(business, click.Group):
        business.params.append(click.Argument(["tenant_id"]))
    message = click.Group("message")
    root.add_command(message)
    search, send = click.Group("search"), click.Group("send")
    message.add_command(search)
    message.add_command(send)
    for group, name, flags in (
        (message, "status", []), (message, "login", []),
        (message, "install", ["--yes", "--upgrade", "--reinstall"]),
        (message, "pick", ["--type", "--text-stdin", "--image", "--file"]),
        (search, "person", ["--select"]), (search, "group", ["--select"]),
        (send, "user", ["--text", "--text-stdin", "--image", "--file", "--sender-uid", "--confirm"]),
        (send, "group", ["--text", "--text-stdin", "--image", "--file", "--sender-uid", "--at", "--at-all"]),
    ):
        group.add_command(click.Command(name, params=[click.Option(["--output", "-o"]),
                                                      *(click.Option([flag]) for flag in flags)]))
    wiki = click.Group("wiki")
    root.add_command(wiki)
    wiki.add_command(click.Command("install", params=[
        click.Option(["--yes"], is_flag=True),
        click.Option(["--reinstall"], is_flag=True), click.Option(["--output", "-o"]),
    ]))
    for name in ("login", "logout", "status"):
        wiki.add_command(click.Command(name, params=[click.Option(["--output", "-o"])]))
    wiki.add_command(click.Command("get", params=[click.Argument(["url"]), click.Option(["--output", "-o"])]))
    kb = click.Group('kb')
    pages = click.Group('page')
    files = click.Group('file')
    root.add_command(kb)
    kb.add_command(pages)
    kb.add_command(files)
    for group, name, flags in ((kb, 'list', []), (kb, 'search', ['--kb', '--all-kb', '--limit', '--include-content']),
                               (pages, 'list', ['--kb', '--page', '--page-size']),
                               (pages, 'show', ['--kb']),
                               (files, 'list', ['--kb', '--page', '--page-size', '--all'])):
        group.add_command(click.Command(name, params=[click.Option([flag]) for flag in flags]
                                        + [click.Option(['--output', '-o'])]))
    files.add_command(click.Command('download', params=[click.Option(['--kb']), click.Option(['--file'])]))
    return root


def leaves(command, prefix=()):
    if isinstance(command, click.Group):
        paths = {path: leaf for name, child in command.commands.items()
                 for path, leaf in leaves(child, prefix + (name,)).items()}
        if any(isinstance(param, click.Argument) for param in command.params):
            paths[prefix] = command
        return paths
    return {prefix: command}


def resolve_example(root, example, parent):
    tokens = example.split()
    if tokens[0] == "ml":
        tokens = tokens[1:]
    else:
        tokens = list(parent) + tokens
    command, path = root, []
    while tokens and isinstance(command, click.Group) and tokens[0] in command.commands:
        name = tokens.pop(0)
        path.append(name)
        command = command.commands[name]
    if isinstance(command, click.Group):
        argument_count = sum(isinstance(param, click.Argument) for param in command.params)
        version_option = not path and tokens == ["--version"]
        has_arguments = argument_count > 0 and len(tokens) == argument_count
        if not version_option and not has_arguments:
            raise ValueError(f"Unknown or incomplete command: {example}")
    declared = {option for parameter in command.params
                for option in parameter.opts + parameter.secondary_opts
                if option.startswith("-")}
    used = set(re.findall(r"(?<![\w-])--?[a-zA-Z][\w-]*", " ".join(tokens)))
    if used - declared:
        raise ValueError(f"Unknown options in {example}: {sorted(used - declared)}")
    return tuple(path), command, declared


def render(root, template):
    seen, rendered = set(), []
    for line in template.splitlines():
        if not line.startswith("| `"):
            rendered.append(line)
            continue
        cells = re.split(r"(?<!\\)\|", line)
        if len(cells) != 6 or cells[3].strip() != "{{confirm}}":
            raise ValueError(f"Index row needs four columns and a confirm placeholder: {line}")
        examples = re.findall(r"`([^`]+)`", cells[1])
        parent, confirmations = (), set()
        for example in examples:
            path, command, options = resolve_example(root, example, parent)
            if path:
                seen.add(path)
                parent = path[:-1]
            kind = " 是 " if "--yes" in options else " "
            confirmations.add(kind)
        if len(confirmations) != 1:
            raise ValueError(f"Split rows with different confirmation options: {line}")
        cells[3] = confirmations.pop()
        rendered.append("|".join(cells))
    missing = set(leaves(root)) - seen
    if missing:
        raise ValueError(f"Missing commands: {sorted(' '.join(path) for path in missing)}")
    notice = "<!-- Generated by scripts/sync_skill_index.py; edit scripts/skill_index/commands.md.in -->"
    return notice + "\n\n" + "\n".join(rendered) + "\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="Reject drift without writing")
    args = parser.parse_args()
    result = render(go_cli_tree(), TEMPLATE.read_text(encoding="utf-8"))
    if args.check:
        if not OUTPUT.is_file() or OUTPUT.read_text(encoding="utf-8") != result:
            raise SystemExit("Skill command index is stale; run python scripts/sync_skill_index.py")
    else:
        OUTPUT.write_text(result, encoding="utf-8")


if __name__ == "__main__":
    main()
