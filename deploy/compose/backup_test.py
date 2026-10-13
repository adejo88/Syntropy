"""Offline failure-path tests; fake Docker never connects to a database."""
import gzip
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("backup.sh").resolve()

class BackupTests(unittest.TestCase):
    def run_backup(self, docker_exit, upload_exit=None):
        root = Path(self.tmp.name)
        binary = root / "bin"
        binary.mkdir(exist_ok=True)
        docker = binary / "docker"
        docker.write_text("#!/bin/sh\nprintf 'test SQL dump\\n'\nexit " + str(docker_exit) + "\n")
        docker.chmod(0o700)
        destination = root / "backups"
        destination.mkdir(exist_ok=True)
        env = dict(os.environ, PATH=str(binary) + os.pathsep + os.environ["PATH"], BACKUP_DIR=str(destination))
        env.pop("BACKUP_UPLOAD_COMMAND", None)
        if upload_exit is not None:
            uploader = binary / "upload"
            uploader.write_text("#!/bin/sh\ntest -s \"$1\" || exit 9\nexit " + str(upload_exit) + "\n")
            uploader.chmod(0o700)
            env["BACKUP_UPLOAD_COMMAND"] = str(uploader)
        result = subprocess.run(["/bin/sh", str(SCRIPT)], env=env, capture_output=True, text=True)
        return result, list(destination.glob("*.sql.gz")), list(destination.glob(".syntropy-backup.*"))

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix="syntropy-backup-test-")
        self.addCleanup(self.tmp.cleanup)

    def test_dump_failure_never_publishes(self):
        result, files, work = self.run_backup(2)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(files, [])
        self.assertEqual(work, [])
        self.assertNotIn("validated backup", result.stdout)

    def test_success_publishes_valid_private_gzip(self):
        result, files, work = self.run_backup(0, 0)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(files), 1)
        self.assertEqual(gzip.decompress(files[0].read_bytes()), b"test SQL dump\n")
        self.assertEqual(files[0].stat().st_mode & 0o777, 0o600)
        self.assertEqual(work, [])

    def test_upload_failure_is_reported_and_keeps_local_dump(self):
        result, files, work = self.run_backup(0, 3)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(len(files), 1)
        self.assertEqual(work, [])
        self.assertNotIn("validated backup", result.stdout)

if __name__ == "__main__":
    unittest.main()
