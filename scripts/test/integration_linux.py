# Purpose: Run native Linux clipboard and installation recovery in disposable Docker resources.
# Pattern: Unique container/image ownership and explicit fixture construction.
# Usage: The linux integration profile runs on macOS or Linux with a local Linux Docker engine.
# Related: scripts/test/integration.py, scripts/test/clipboard.Dockerfile, scripts/install/test-linux.sh.
import random
import shutil
import struct
import uuid
import zlib

from integration_process import require_passes


def write_png(path):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    pixels = random.Random(7563)
    rows = b"".join(b"\0" + pixels.randbytes(64 * 3) for _ in range(64))
    path.write_bytes(
        b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 64, 64, 8, 2, 0, 0, 0))
        + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b"")
    )


def linux(commands, resources):
    architecture = commands.run([
        "docker", "version", "--format", "{{.Server.Os}}/{{.Server.Arch}}",
    ], quiet=True).strip()
    if architecture not in ("linux/amd64", "linux/arm64"):
        raise ValueError("A local amd64/arm64 Linux Docker engine is required")
    work = commands.directory / "clipboard"
    case, image = work / "case", work / "image"
    case.mkdir(parents=True)
    image.mkdir()
    commands.run([
        "go", "test", "-c", "-tags=godbus_no_tcp", "-o", case / "clipboard.test",
        "./internal/tui/clipboard",
    ], env={"GOOS": "linux", "GOARCH": architecture.split("/")[1], "CGO_ENABLED": "0"}, timeout=300)
    write_png(case / "fixture.png")
    source = commands.repository / "scripts/test"
    shutil.copy2(source / "clipboard-display.sh", case / "run.sh")
    shutil.copy2(source / "clipboard.Dockerfile", image / "Dockerfile")
    name = "meca-integration-" + uuid.uuid4().hex

    def remove_image():
        found = commands.run([
            "docker", "image", "ls", "--filter", "reference=" + name, "--format", "{{.ID}}",
        ], quiet=True, timeout=30).strip()
        if found:
            commands.run(["docker", "image", "rm", name], timeout=30)

    def remove_container():
        found = commands.run([
            "docker", "container", "ls", "-aq", "--filter", "name=^/" + name + "$",
        ], quiet=True, timeout=30).strip()
        if found:
            commands.run(["docker", "rm", "-f", name], timeout=30)

    resources.callback(remove_image)
    commands.run(["docker", "build", "-t", name, image], timeout=600)
    resources.callback(remove_container)
    output = commands.run([
        "docker", "run", "--rm", "--init", "--name", name, "--network", "none",
        "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
        "--user", "1000:1000", "--tmpfs", "/tmp:rw,exec,mode=1777,size=256m",
        "--mount", f"type=bind,src={case},dst=/case,readonly", name, "sh", "/case/run.sh",
    ], timeout=120)
    require_passes(output, ["TestFixtureNativeClipboard", "TestFixtureWSLClipboard", "TestFixtureTextCopy"])
    commands.run(["sh", "scripts/install/test-linux.sh"], timeout=300)
