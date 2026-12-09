#!/usr/bin/env python3
"""Assemble a linux-x64 / linux-arm64 .dbxp candidate without the CLI host check.

The official `dbx-plugin package` refuses cross-target builds ("Native plugin
target does not match build host"), but the .dbxp format is a plain zip of the
package whitelist plus a sha256 manifest, so a Linux candidate for the DBX
Docker/web host can be produced from Windows with `GOOS=linux go build`.

Format (verified against a CLI-built windows-x64 package):
  zip entries: <whitelist files...> then checksums.json
  checksums.json: {"algorithm":"sha256","files":{path: hex}}
  artifact.json: {target,url,sha256,size,source:{revision,dirty}}

Usage: GOOS=linux GOARCH=amd64 go build -o /tmp/activemq backend/ && \
       python3 scripts/package-linux.py /tmp/activemq --target linux-x64
       GOOS=linux GOARCH=arm64 go build -o /tmp/activemq backend/ && \
       python3 scripts/package-linux.py /tmp/activemq --target linux-arm64
"""
import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
import zipfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
# target name -> ELF e_machine (must match the GOARCH the binary was built for)
TARGETS = {"linux-x64": 62, "linux-arm64": 183}
BINARY_NAME = "activemq"  # must match dbx-plugin.toml [backend].binary


def git(*args):
    return subprocess.run(["git", *args], cwd=ROOT, capture_output=True, text=True, check=True).stdout.strip()


def main():
    parser = argparse.ArgumentParser(description="Assemble a Linux .dbxp candidate")
    parser.add_argument("binary", help="path to the cross-compiled linux backend binary")
    parser.add_argument("--target", default="linux-x64", choices=sorted(TARGETS),
                        help="artifact target (default: linux-x64)")
    args = parser.parse_args()
    binary, target = args.binary, args.target
    with open(binary, "rb") as fh:
        header = fh.read(20)
    machine = int.from_bytes(header[18:20], "little")
    if header[:4] != b"\x7fELF" or header[4] != 2 or machine != TARGETS[target]:
        sys.exit(f"input is not a 64-bit {target} ELF binary (e_machine={machine})")

    with open(os.path.join(ROOT, "manifest.json"), encoding="utf-8") as fh:
        manifest = json.load(fh)
    if manifest["entrypoints"]["backend"]["executable"] != "bin/" + BINARY_NAME:
        sys.exit("manifest backend executable does not match dbx-plugin.toml binary")

    # Mirror the CLI's manifest rewrite: packaged backend.executable points at
    # the target-specific binary path (protocol_versions/transport are obsolete
    # in manifest v1 and are dropped by the CLI as well).
    packaged = json.loads(json.dumps(manifest))
    packaged["entrypoints"]["backend"] = {
        "executable": f"bin/{target}/{BINARY_NAME}"
    }

    with open(os.path.join(ROOT, "dbx-plugin.toml"), encoding="utf-8") as fh:
        toml = fh.read()
    include_match = re.search(r'include\s*=\s*\[([^\]]*)\]', toml)
    if not include_match:
        sys.exit("dbx-plugin.toml [package].include not found")
    include = [part.strip().strip('"') for part in include_match.group(1).split(",") if part.strip()]

    # Collect whitelist files (manifest.json is always packaged by the CLI).
    files = {}
    for entry in ["manifest.json", *include]:
        path = os.path.join(ROOT, entry)
        if entry == "manifest.json":
            files[entry] = (json.dumps(packaged, indent=2) + "\n").encode("utf-8")
            continue
        if os.path.isdir(path):
            for base, dirs, names in os.walk(path):
                dirs[:] = [d for d in dirs if d not in {"node_modules", ".dbx-dev"}]
                for name in names:
                    full = os.path.join(base, name)
                    rel = os.path.relpath(full, ROOT).replace(os.sep, "/")
                    files[rel] = open(full, "rb").read()
        elif os.path.isfile(path):
            files[entry.replace(os.sep, "/")] = open(path, "rb").read()
        else:
            sys.exit(f"missing package input: {entry}")

    files[f"bin/{target}/{BINARY_NAME}"] = open(binary, "rb").read()

    checksums = {
        "algorithm": "sha256",
        "files": {name: hashlib.sha256(data).hexdigest() for name, data in sorted(files.items())},
    }
    ordered = sorted(files) + ["checksums.json"]

    out_dir = os.path.join(ROOT, "dist")
    os.makedirs(out_dir, exist_ok=True)
    version = manifest["version"]
    dbxp = os.path.join(out_dir, f"{manifest['id']}-{version}-{target}.dbxp")
    with zipfile.ZipFile(dbxp, "w", zipfile.ZIP_DEFLATED) as zf:
        for name in ordered:
            data = files[name] if name in files else json.dumps(checksums, indent=2).encode()
            zf.writestr(name, data)

    artifact = {
        "target": target,
        "url": os.path.basename(dbxp),
        "sha256": hashlib.sha256(open(dbxp, "rb").read()).hexdigest(),
        "size": os.path.getsize(dbxp),
        "source": {"revision": git("rev-parse", "HEAD"), "dirty": bool(git("status", "--porcelain"))},
    }
    artifact_path = os.path.join(out_dir, f"{manifest['id']}-{version}-{target}.artifact.json")
    with open(artifact_path, "w", encoding="utf-8") as fh:
        json.dump(artifact, fh, indent=2)
        fh.write("\n")

    print(f"Packaged: {dbxp}")
    print(f"Metadata: {artifact_path}")
    print(f"sha256:   {artifact['sha256']}")


if __name__ == "__main__":
    main()
