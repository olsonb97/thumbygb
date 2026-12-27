"""Build and verify the firmware and companion package from this checkout."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import plistlib
import re
import shutil
import subprocess
import tempfile
import zipfile

from firmware import BASE, FIRMWARE_DIR, build_firmware, read_firmware
from prepare import prepare

os.chdir(BASE)
PROJECT = json.loads(Path("wails.json").read_text(encoding="utf-8"))
VERSION = PROJECT["info"]["productVersion"]
if (not re.fullmatch(r"(0|[1-9][0-9]{0,4})(\.(0|[1-9][0-9]{0,4})){2}", VERSION)
        or any(int(part) > 65535 for part in VERSION.split("."))):
    raise SystemExit("Expected major.minor.patch with three Windows-compatible integers in wails.json")
NAME = PROJECT["name"]
STEM = f"{NAME}-{VERSION}"
MACOS_MIN = "13.1"  # macOS 13.0 had an RP2040 UF2 copy bug.
TARGETS = {"windows/amd64": "Windows-x64", "linux/amd64": "Linux-x64",
           "darwin/universal": "macOS-Universal"}


def copy_docs(stage):
    repo = BASE.parent
    for name in ("LICENSE", "NOTICES.txt"):
        shutil.copy2(repo / name, stage)
    readme = (repo / "README.md").read_text(encoding="utf-8")
    guide = readme.split("\n## Build the companion\n", 1)[0]
    guide = guide.replace(" · [Add a game](PROFILES.md)", "")
    guide = re.sub(r"\[([^\]]+)\]\(profiles/[a-z0-9_-]+/\)", r"\1", guide)
    (stage / "README.md").write_text(guide.rstrip() + "\n", encoding="utf-8")
    # Copy only the screenshots referenced by the guide.
    for name in sorted(set(re.findall(r"docs/screens/[\w-]+\.png", guide))):
        screenshot = stage / name
        screenshot.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(repo / name, screenshot)


def licenses(target, output):
    goos, arch = target.split("/")
    env = dict(os.environ, GOOS=goos, GOARCH="arm64" if arch == "universal" else arch)
    # Match Wails even when listing arm64 dependencies on an Intel Mac.
    # Go otherwise omits cgo-only imports during cross-compilation.
    env["CGO_ENABLED"] = "0" if goos == "windows" else "1"
    modules = subprocess.check_output([
        "go", "list", "-deps", "-tags=desktop,production,webkit2_41",
        "-f", "{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}", "."
    ], env=env, text=True).splitlines()
    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
    parts = ["Go runtime\n" + (goroot / "LICENSE").read_text(encoding="utf-8")]
    for module in sorted(set(filter(None, modules))):
        path, version, directory = module.split("|")
        files = [f for f in Path(directory).iterdir()
                 if f.is_file() and f.stem.upper() in ("LICENSE", "LICENCE", "COPYING", "NOTICE")]
        if not files:
            raise SystemExit(f"Check the distribution license of {path}")
        parts.append(f"{path} {version}\n" + "\n".join(
            f.read_text(encoding="utf-8") for f in sorted(files)))
    output.write_text("\n\n".join(parts), encoding="utf-8")


def build(target, firmware_dir=None, expected_sha256=None):
    # Validate with the app's own save validators and settings registry.
    subprocess.run(["go", "test", "-run", "^TestCatalog$", "./internal/device"], check=True)
    if firmware_dir is None:
        build_firmware()
        firmware_dir = FIRMWARE_DIR
    binaries = prepare(firmware_dir, expected_sha256)
    windows, mac = target.startswith("windows/"), target.startswith("darwin/")
    executable = STEM + (".exe" if windows else "")
    args = ["wails", "build", "-platform", target, "-o", executable, "-trimpath",
            "-clean", "-m", "-skipbindings", "-nosyncgomod"]
    if target.startswith("linux/"):
        args.extend(["-tags", "webkit2_41"])
    env = os.environ.copy()
    if mac:
        env["MACOSX_DEPLOYMENT_TARGET"] = MACOS_MIN
        for key in ("CGO_CFLAGS", "CGO_LDFLAGS"):
            env[key] = (env.get(key, "") + " -mmacosx-version-min=" + MACOS_MIN).strip()
    subprocess.run(args, env=env, check=True)
    if read_firmware(firmware_dir, expected_sha256) != binaries or any(
            (Path("firmware") / name).read_bytes() != data for name, data in binaries.items()):
        raise SystemExit("Firmware changed during compilation")
    folder = Path("build/bin")
    built = folder / executable
    if mac:
        bundle = folder / (NAME + ".app")
        built = bundle / "Contents/MacOS" / executable
        plist = bundle / "Contents/Info.plist"
        # Wails starts with a DOCTYPE, which plistlib cannot auto-detect.
        info = plistlib.loads(plist.read_bytes(), fmt=plistlib.FMT_XML)
        info.update(CFBundleIdentifier="com.olsonb97.thumbygb",
                    CFBundleExecutable=executable, CFBundleShortVersionString=VERSION,
                    CFBundleVersion=VERSION, LSMinimumSystemVersion=MACOS_MIN,
                    NSRemovableVolumesUsageDescription="Write verified UF2 files to your Thumby boot drive.")
        plist.write_bytes(plistlib.dumps(info))
        subprocess.run(["plutil", "-lint", plist], check=True)
        subprocess.run(["codesign", "--force", "--sign", "-", bundle], check=True)
        subprocess.run(["codesign", "--verify", "--strict", bundle], check=True)
        with tempfile.TemporaryDirectory() as temp:
            for arch in ("arm64", "x86_64"):
                binary = Path(temp) / arch
                subprocess.run(["lipo", built, "-thin", arch, "-output", binary], check=True)
                content = binary.read_bytes()
                if any(data not in content for data in binaries.values()):
                    raise SystemExit(f"Missing profile firmware in {arch}")
                print(f"Verified firmware in {arch}")
    else:
        content = built.read_bytes()
        if any(data not in content for data in binaries.values()):
            raise SystemExit("Built companion does not contain the firmware built from this checkout")
    out = Path("../build/packages").resolve()
    out.mkdir(parents=True, exist_ok=True)
    dest = out / f"{STEM}-{TARGETS[target]}.zip"
    # Keep the previous ZIP intact until the entire replacement is verified.
    with tempfile.TemporaryDirectory(dir=out) as temp:
        stage = Path(temp) / "package"
        stage.mkdir()
        archive_path = Path(temp) / dest.name
        if mac:
            shutil.copytree(bundle, stage / f"{STEM}.app")
            entry = f"{STEM}.app/Contents/MacOS/{executable}"
        else:
            shutil.copy2(built, stage / executable)
            entry = executable
        copy_docs(stage)
        licenses(target, stage / "DEPENDENCIES.txt")
        with zipfile.ZipFile(archive_path, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as pack:
            for f in sorted(stage.rglob("*")):
                if f.is_file():
                    pack.write(f, f.relative_to(stage))
        with zipfile.ZipFile(archive_path) as pack:
            if pack.testzip() or pack.read(entry) != built.read_bytes():
                raise SystemExit("Archive integrity check failed")
            if not windows and not (pack.getinfo(entry).external_attr >> 16) & 0o111:
                raise SystemExit("Packaged binary has no executable bit")
            for doc in ("LICENSE", "NOTICES.txt", "README.md", "DEPENDENCIES.txt"):
                if not pack.getinfo(doc).file_size:
                    raise SystemExit(f"Empty document: {doc}")
        archive_path.replace(dest)
        print(f"Verified archive and executable: {entry}")
    print(dest, hashlib.sha256(dest.read_bytes()).hexdigest())


if __name__ == "__main__":
    host = subprocess.check_output(["go", "env", "GOOS"], text=True).strip()
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", choices=TARGETS,
                        default="darwin/universal" if host == "darwin" else host+"/amd64")
    parser.add_argument("--firmware-dir", type=Path, help="Use a verified bundle already built from this checkout")
    parser.add_argument("--firmware-sha256", help="Expected SHA-256 of the supplied bundle manifest")
    args = parser.parse_args()
    if (args.firmware_dir is None) != (args.firmware_sha256 is None):
        parser.error("--firmware-dir and --firmware-sha256 must be used together")
    build(args.target, args.firmware_dir, args.firmware_sha256)
