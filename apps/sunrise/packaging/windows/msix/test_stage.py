# SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC
# SPDX-License-Identifier: GPL-3.0-or-later
from pathlib import Path
from types import SimpleNamespace
import contextlib
import io
import struct
import tempfile
import unittest
import xml.etree.ElementTree as ET

import stage


def fixture(path, machine):
    path.parent.mkdir(parents=True, exist_ok=True)
    buf = bytearray(134)
    buf[:2] = b"MZ"
    struct.pack_into("<I", buf, 0x3C, 128)
    buf[128:132] = b"PE\0\0"
    struct.pack_into("<H", buf, 132, machine)
    path.write_bytes(buf)


class StageTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)

    def args(self, arch):
        path = self.root / "payload"
        if stage.BACKEND:
            fixture(path / stage.EXE, stage.MACHINES[arch])
            fixture(path / stage.BACKEND, stage.MACHINES[arch])
            for name in ("LICENSE", stage.NOTICE):
                (path / "resources" / name).write_bytes((stage.ROOT / name).read_bytes())
        else:
            path = path / stage.EXE
            fixture(path, stage.MACHINES[arch])
        return SimpleNamespace(payload=path, output=self.root / f"staged-{arch}", arch=arch,
            identity_name="Synthetic.QA.Test", publisher="CN=Synthetic QA & Test",
            publisher_display_name="Synthetic publisher", version="1.2.3.0",
            max_version_tested="10.0.26100.0")

    def test_stage_both_architectures(self):
        for arch in stage.MACHINES:
            with self.subTest(arch=arch):
                args = self.args(arch)
                with contextlib.redirect_stdout(io.StringIO()):
                    stage.stage(args)
                tree = ET.parse(args.output / "AppxManifest.xml")
                self.assertEqual(tree.find(stage.q(stage.FOUNDATION, "Identity")).attrib["Publisher"], args.publisher)
                self.assertEqual(tree.find(stage.q(stage.FOUNDATION, "Identity")).attrib["ProcessorArchitecture"], arch)
                app = tree.find(".//" + stage.q(stage.FOUNDATION, "Application"))
                self.assertEqual(app.attrib["Executable"], stage.EXE)
                self.assertEqual(app.attrib[stage.q(stage.UAP10, "TrustLevel")], "mediumIL")
                self.assertEqual(tree.find(".//" + stage.q(stage.RESCAP, "Capability")).attrib["Name"], "runFullTrust")
                stage.verify_pe(args.output / stage.EXE, arch)
                if not stage.BACKEND:
                    for name in ("LICENSE", stage.NOTICE, stage.THIRD_PARTY_NOTICE):
                        self.assertEqual((args.output / name).read_bytes(), (stage.ROOT / name).read_bytes())
                if stage.BACKEND:
                    stage.verify_pe(args.output / stage.BACKEND, arch)
                for file in stage.LOGOS:
                    self.assertEqual((args.output / "Assets" / file).read_bytes(), (stage.HERE / "Assets" / file).read_bytes())
                with self.assertRaisesRegex(ValueError, "overwrite"):
                    stage.stage(args)

    def test_wrong_architecture_stops_before_output(self):
        args = self.args("arm64")
        args.arch = "x64"
        with self.assertRaisesRegex(ValueError, "Architecture mismatch"):
            stage.stage(args)
        self.assertFalse(args.output.exists())

    def test_wrong_backend_stops_before_output(self):
        if not stage.BACKEND:
            self.skipTest("single-executable product")
        args = self.args("arm64")
        fixture(args.payload / stage.BACKEND, stage.MACHINES["x64"])
        with self.assertRaisesRegex(ValueError, "Architecture mismatch"):
            stage.stage(args)
        self.assertFalse(args.output.exists())

    def test_reject_invalid_store_version(self):
        args = self.args("x64")
        args.version = "1.2.3.4"
        with self.assertRaisesRegex(ValueError, "reserved"):
            stage.stage(args)
        self.assertFalse(args.output.exists())

    def test_reject_missing_publisher_identity(self):
        args = self.args("x64")
        args.publisher = "Honey Badger Universe LLC"
        with self.assertRaisesRegex(ValueError, "publisher"):
            stage.stage(args)
        self.assertFalse(args.output.exists())


if __name__ == "__main__":
    unittest.main()
