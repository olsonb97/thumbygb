"""Build one desktop package and verify the embedded v0.1.0 firmware."""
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

from prepare import BASE, prepare

os.chdir(BASE)
PROJECT = json.loads(Path("wails.json").read_text(encoding="utf-8"))
VERSION = PROJECT["info"]["productVersion"]
if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", VERSION):
    raise SystemExit("Expected a numeric major.minor.patch in wails.json")
NAME = PROJECT["name"]
STEM = f"{NAME}-{VERSION}"
MACOS_MIN = "13.0"  # Match the Go toolchain deployment target.
TARGETS = {"windows/amd64": "Windows-x64", "linux/amd64": "Linux-x64",
           "darwin/universal": "macOS-Universal"}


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


def build(target, archive):
    prepare(archive)
    windows, mac = target.startswith("windows/"), target.startswith("darwin/")
    executable = STEM + (".exe" if windows else "")
    args = ["wails", "build", "-platform", target, "-o", executable, "-trimpath",
            "-clean", "-m", "-skipbindings", "-nosyncgomod"]
    if target.startswith("linux/"):
        args.extend(["-tags", "webkit2_41"])
    env = os.environ.copy()
    if mac:
        for key in ("CGO_CFLAGS", "CGO_LDFLAGS"):
            env[key] = (env.get(key, "") + " -mmacosx-version-min=" + MACOS_MIN).strip()
    subprocess.run(args, env=env, check=True)
    firmware = Path("firmware.bin").read_bytes()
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
                if firmware not in binary.read_bytes():
                    raise SystemExit(f"Missing original firmware in {arch}")
                print(f"Verified original firmware in {arch}")
    elif firmware not in built.read_bytes():
        raise SystemExit("Built companion does not contain the original firmware")
    out = Path("../build/packages").resolve()
    out.mkdir(parents=True, exist_ok=True)
    dest = out / f"{STEM}-{TARGETS[target]}.zip"
    with tempfile.TemporaryDirectory() as temp:
        stage = Path(temp)
        if mac:
            shutil.copytree(bundle, stage / f"{STEM}.app")
        else:
            shutil.copy2(built, stage / executable)
        for doc in ("LICENSE", "NOTICES.txt", "README.md"):
            shutil.copy2(BASE.parent / doc, stage)
        licenses(target, stage / "DEPENDENCIES.txt")
        with zipfile.ZipFile(dest, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as pack:
            for f in sorted(stage.rglob("*")):
                if f.is_file():
                    pack.write(f, f.relative_to(stage))
    print(dest, hashlib.sha256(dest.read_bytes()).hexdigest())


if __name__ == "__main__":
    host = subprocess.check_output(["go", "env", "GOOS"], text=True).strip()
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", choices=TARGETS,
                        default="darwin/universal" if host == "darwin" else host+"/amd64")
    parser.add_argument("--archive", help="Local copy of the v0.1.0 Windows zip")
    args = parser.parse_args()
    build(args.target, args.archive)
