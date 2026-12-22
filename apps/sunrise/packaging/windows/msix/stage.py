#!/usr/bin/env python3
"""Stage an unsigned Windows Store payload; never sign, install, or publish."""
# SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC
# SPDX-License-Identifier: GPL-3.0-or-later

from __future__ import annotations

import argparse
import hashlib
import os
from pathlib import Path
import re
import shutil
import stat
import struct
import xml.etree.ElementTree as ET

PRODUCT = 'HB SunRise'
EXE = 'hb-sunrise.exe'
BACKEND = None
NOTICE = 'NOTICE-HB.md'
THIRD_PARTY_NOTICE = 'THIRD-PARTY-NOTICES.txt'
DESCRIPTION = 'Inspect and extract Microsoft Money financial data locally.'

ROOT = Path(__file__).resolve().parents[3]
HERE = Path(__file__).resolve().parent
FOUNDATION = "http://schemas.microsoft.com/appx/manifest/foundation/windows10"
UAP = "http://schemas.microsoft.com/appx/manifest/uap/windows10"
UAP10 = UAP + "/10"
RESCAP = "http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities"
MACHINES = {"arm64": 0xAA64, "x64": 0x8664}
LOGOS = {"Square44x44Logo.png": 44, "Square150x150Logo.png": 150, "StoreLogo.png": 50}


def q(ns, name):
    return f"{{{ns}}}{name}"


def version(value):
    if not re.fullmatch(r"[0-9]{1,5}(?:\.[0-9]{1,5}){3}", value):
        raise ValueError("Expected four numeric version components")
    parts = tuple(map(int, value.split(".")))
    if any(n > 65535 for n in parts):
        raise ValueError("Version component exceeds 65535")
    return parts


def verify_pe(path, arch):
    with path.open("rb") as f:
        if f.read(2) != b"MZ":
            raise ValueError(f"Not a PE executable: {path}")
        f.seek(0x3C)
        field = f.read(4)
        if len(field) != 4:
            raise ValueError(f"Truncated PE: {path}")
        f.seek(struct.unpack("<I", field)[0])
        if f.read(4) != b"PE\0\0":
            raise ValueError(f"Invalid PE signature: {path}")
        machine = f.read(2)
        if len(machine) != 2 or struct.unpack("<H", machine)[0] != MACHINES[arch]:
            raise ValueError(f"Architecture mismatch: {path} ({arch})")


def reject_link(path):
    info = path.lstat()
    if path.is_symlink() or getattr(info, "st_file_attributes", 0) & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0):
        raise ValueError(f"Links/reparse points are not allowed in the payload: {path}")


def validate_assets():
    for name, size in LOGOS.items():
        data = (HERE / "Assets" / name).read_bytes()
        if data[:8] != b"\x89PNG\r\n\x1a\n" or data[12:16] != b"IHDR" or struct.unpack(">II", data[16:24]) != (size, size):
            raise ValueError(f"Invalid PNG dimensions: {name}")


def validate_payload(payload, arch):
    reject_link(payload)
    if BACKEND:
        if not payload.is_dir():
            raise ValueError("Pass the exact electron-builder unpacked application directory")
        for root, dirs, files in os.walk(payload, followlinks=False):
            for name in dirs + files:
                path = Path(root) / name
                reject_link(path)
                if name.lower() in {"appxmanifest.xml", "appxblockmap.xml", "appxsignature.p7x", "app-update.yml", "latest.yml"}:
                    raise ValueError(f"Unexpected package/update metadata: {path}")
        verify_pe(payload / EXE, arch)
        verify_pe(payload / BACKEND, arch)
        for name in ("LICENSE", NOTICE):
            if sha256(payload / "resources" / name) != sha256(ROOT / name):
                raise ValueError(f"Packaged attribution mismatch: {name}")
        if (payload / "Assets").exists():
            raise ValueError("Payload collides with manifest assets directory")
    else:
        if not payload.is_file() or payload.name.lower() != EXE.lower():
            raise ValueError(f"Pass the tested application executable ({EXE}), not its setup EXE")
        verify_pe(payload, arch)


def build_manifest(args):
    for prefix, ns in (("", FOUNDATION), ("uap", UAP), ("uap10", UAP10), ("rescap", RESCAP)):
        ET.register_namespace(prefix, ns)
    root = ET.Element(q(FOUNDATION, "Package"), {"IgnorableNamespaces": "uap uap10 rescap"})
    ET.SubElement(root, q(FOUNDATION, "Identity"), {
        "Name": args.identity_name,
        "Publisher": args.publisher,
        "Version": args.version,
        "ProcessorArchitecture": args.arch,
    })
    props = ET.SubElement(root, q(FOUNDATION, "Properties"))
    for key, val in (("DisplayName", PRODUCT), ("PublisherDisplayName", args.publisher_display_name), ("Logo", r"Assets\StoreLogo.png")):
        ET.SubElement(props, q(FOUNDATION, key)).text = val
    deps = ET.SubElement(root, q(FOUNDATION, "Dependencies"))
    ET.SubElement(deps, q(FOUNDATION, "TargetDeviceFamily"), {
        "Name": "Windows.Desktop", "MinVersion": "10.0.22000.0",
        "MaxVersionTested": args.max_version_tested,
    })
    resources = ET.SubElement(root, q(FOUNDATION, "Resources"))
    ET.SubElement(resources, q(FOUNDATION, "Resource"), {"Language": "en-us"})
    apps = ET.SubElement(root, q(FOUNDATION, "Applications"))
    app = ET.SubElement(apps, q(FOUNDATION, "Application"), {
        "Id": "App", "Executable": EXE,
        q(UAP10, "RuntimeBehavior"): "packagedClassicApp",
        q(UAP10, "TrustLevel"): "mediumIL",
    })
    ET.SubElement(app, q(UAP, "VisualElements"), {
        "DisplayName": PRODUCT, "Description": DESCRIPTION,
        "Square150x150Logo": r"Assets\Square150x150Logo.png",
        "Square44x44Logo": r"Assets\Square44x44Logo.png",
        "BackgroundColor": "transparent",
    })
    caps = ET.SubElement(root, q(FOUNDATION, "Capabilities"))
    ET.SubElement(caps, q(RESCAP, "Capability"), {"Name": "runFullTrust"})
    ET.indent(root, space="  ")
    return ET.ElementTree(root)


def sha256(path):
    digest = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def validate(args):
    if not re.fullmatch(r"[A-Za-z0-9.-]{3,50}", args.identity_name):
        raise ValueError("Use the exact Microsoft Partner Center package identity name")
    if not args.publisher.startswith("CN=") or not args.publisher_display_name.strip():
        raise ValueError("Use the exact Microsoft Partner Center publisher subject and display name")
    ver = version(args.version)
    if ver[0] == 0 or ver[3] != 0:
        raise ValueError("Store versions require a nonzero major and a zero reserved fourth component")
    tested = version(args.max_version_tested)
    if tested[:2] != (10, 0) or tested < (10, 0, 22000, 0):
        raise ValueError("Enter the actual tested Windows 11 OS version")
    if args.output.exists() or args.output.is_symlink():
        raise ValueError("Refusing to overwrite an existing staging directory")
    reject_link(args.payload)
    payload = args.payload.resolve(strict=True)
    output = args.output.resolve()
    if BACKEND and output.is_relative_to(payload):
        raise ValueError("Staging may not be inside the input payload")
    validate_assets()
    validate_payload(payload, args.arch)
    return payload, output


def stage(args):
    payload, output = validate(args)
    manifest = build_manifest(args)
    if BACKEND:
        shutil.copytree(payload, output)
    else:
        output.mkdir(parents=False)
        shutil.copy2(payload, output / EXE)
        for name in ("LICENSE", NOTICE, THIRD_PARTY_NOTICE):
            shutil.copy2(ROOT / name, output / name)
    shutil.copytree(HERE / "Assets", output / "Assets")
    manifest.write(output / "AppxManifest.xml", encoding="utf-8", xml_declaration=True)
    for name in (EXE, BACKEND, "AppxManifest.xml"):
        if name:
            print(f"{sha256(output / name)}  {name}")
    print(f"UNSIGNED staging only: {output}")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--payload", type=Path, required=True)
    p.add_argument("--output", type=Path, required=True)
    p.add_argument("--arch", choices=tuple(MACHINES), required=True)
    p.add_argument("--identity-name", required=True, help="Exact Partner Center package name")
    p.add_argument("--publisher", required=True, help="Exact Partner Center publisher subject")
    p.add_argument("--publisher-display-name", required=True)
    p.add_argument("--version", required=True)
    p.add_argument("--max-version-tested", required=True, help="Verified Windows OS version, four components")
    try:
        stage(p.parse_args())
    except (ValueError, OSError) as exc:
        p.exit(1, f"Staging failed: {exc}\n")


if __name__ == "__main__":
    main()
