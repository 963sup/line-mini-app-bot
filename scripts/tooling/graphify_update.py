"""Run the pinned Graphify extractor with pnpm/Turbo workspace-root resolution."""
from pathlib import Path

from graphify.__main__ import main
from graphify.extractors import json_config


resolve_config_reference = json_config._local_extends_target


def resolve_extends(config: Path, ref: str):
    if config.name == "turbo.json" and ref == "//":
        for directory in config.parents:
            if (directory / "pnpm-workspace.yaml").is_file():
                target = directory / "turbo.json"
                return target if target != config and target.is_file() else None
        return None
    return resolve_config_reference(config, ref)


# Install before dispatch so extraction workers load the same resolver.
json_config._local_extends_target = resolve_extends

if __name__ == "__main__":
    raise SystemExit(main())
