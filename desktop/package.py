#!/usr/bin/env python3
"""Build Bscrcpy installers on Linux x86_64, without installing to the host."""

import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
WORK = ROOT / 'build-desktop'
DIST = ROOT / 'dist'
RES = HERE / 'packaging'
VERSION = '5.2.1'
# From doc/linux.md and doc/windows.md. Never extract an unverified download.
RELEASES = {
    'linux': ('scrcpy-linux-x86_64-v5.2.tar.gz',
              'b5a13b73dd82d39dd2816b68e28c2f1ef8944d116b29b21b7f0ffd4cda174a9d'),
    'windows': ('scrcpy-win64-v5.2.zip',
                'f5f70ed1f7fa09577f1b6d79743623bfd52f325c5e4d3c37eec6771d8234e0fa'),
}


def sha256(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def unpack(platform, work, app, local):
    engine = app / 'engine'
    if local:
        # Use the outputs of this repository's release/build_*.sh scripts.
        release = ROOT / 'release' / 'work'
        target = 'linux-x86_64' if platform == 'linux' else 'win64'
        shutil.copytree(release / f'build-{target}' / 'dist', engine)
        shutil.copy2(release / 'build-server/server/scrcpy-server', engine)
    else:
        name, digest = RELEASES[platform]
        archive = WORK / 'cache' / name
        if not archive.exists():
            url = 'https://github.com/Genymobile/scrcpy/releases/download/v5.2/' + name
            subprocess.run(['curl', '-fLSs', '--retry', '2', '-o', work / name, url], check=True)
            if sha256(work / name) != digest:
                raise SystemExit(f'Invalid SHA-256: {name}')
            (work / name).replace(archive)
        if sha256(archive) != digest:
            raise SystemExit(f'Checksum mismatch. Remove the cached archive: {archive}')
        if platform == 'linux':
            with tarfile.open(archive) as tar:
                tar.extractall(work, filter='data')
            (work / name.removesuffix('.tar.gz')).rename(engine)
        else:
            with zipfile.ZipFile(archive) as archive_file:
                archive_file.extractall(work)
            (work / name.removesuffix('.zip')).rename(engine)
    for filename in ['adb', 'scrcpy']:
        exe = engine / (filename + ('.exe' if platform == 'windows' else ''))
        if not exe.is_file():
            raise SystemExit(f'Missing engine component: {exe}')
        exe.chmod(0o755)
    if not (engine / 'scrcpy-server').is_file():
        raise SystemExit('Missing scrcpy-server')


def build_gui(platform, work, app):
    windows = platform == 'windows'
    tags = 'desktop,production,' + ('wv2runtime.embed' if windows else 'webkit2_41')
    env = dict(os.environ, GOOS=platform, GOARCH='amd64', CGO_ENABLED='0' if windows else '1')
    binary = 'Bscrcpy.exe' if windows else 'bscrcpy'
    source = HERE
    if windows:
        # Keep generated Windows .syso resources out of the source tree.
        source = work / 'src'
        shutil.copytree(HERE, source, ignore=shutil.ignore_patterns('*.syso', '__pycache__'))
        subprocess.run(['go', 'run', 'github.com/tc-hib/go-winres@v0.3.1', 'simply',
                        '--arch', 'amd64', '--manifest', 'gui', '--icon', RES / 'icon.png',
                        '--product-name', 'Bscrcpy', '--file-description', 'Bscrcpy',
                        '--original-filename', binary, '--product-version', VERSION,
                        '--file-version', VERSION], cwd=source, check=True)
    flags = '-s -w' + (' -H windowsgui' if windows else '')
    subprocess.run(['go', 'build', '-trimpath', '-buildvcs=false', '-tags', tags,
                    '-ldflags', flags, '-o', app / binary, '.'], cwd=source, env=env, check=True)
    # Include the licenses of the actual linked modules, not test/build tools.
    template = '{{if and .Module (not .Module.Main)}}{{.Module.Path}} {{.Module.Dir}}{{end}}'
    modules = subprocess.check_output(['go', 'list', '-deps', '-tags', tags, '-f', template, '.'],
                                      cwd=source, env=env, text=True)
    goroot = subprocess.check_output(['go', 'env', 'GOROOT'], cwd=source, text=True).strip()
    with (app / 'NOTICE.txt').open('w', encoding='utf-8') as out:
        out.write((RES / 'NOTICE').read_text())
        for module in ['Go ' + goroot, *sorted(set(modules.strip().splitlines()))]:
            name, directory = module.split(' ', 1)
            license_file = Path(directory) / 'LICENSE'
            if not license_file.exists():
                license_file = license_file.with_suffix('.txt')
            out.write(f'\n--- {name} ---\n\n{license_file.read_text()}\n')


def deb(work, app):
    root = work / 'deb'
    files = {
        'usr/share/applications/bscrcpy.desktop': RES / 'bscrcpy.desktop',
        'usr/share/icons/hicolor/256x256/apps/bscrcpy.png': RES / 'icon.png',
        'usr/share/doc/bscrcpy/copyright': ROOT / 'LICENSE',
    }
    for target, source in files.items():
        (root / target).parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, root / target)
    (root / 'opt').mkdir()
    app.rename(root / 'opt/bscrcpy')
    (root / 'usr/bin').mkdir()
    (root / 'usr/bin/bscrcpy').symlink_to('/opt/bscrcpy/bscrcpy')
    installed = sum((f.stat().st_size + 1023) // 1024 for f in root.rglob('*') if not f.is_symlink())
    (root / 'DEBIAN').mkdir()
    (root / 'DEBIAN/control').write_text(f'''Package: bscrcpy
Version: {VERSION}
Section: utils
Priority: optional
Architecture: amd64
Maintainer: Bscrcpy contributors <holylong@users.noreply.github.com>
Homepage: https://github.com/holylong/bscrcpy
Installed-Size: {installed}
Depends: libc6 (>= 2.35), libudev1, libgtk-3-0t64 | libgtk-3-0, libglib2.0-0t64 | libglib2.0-0, libwebkit2gtk-4.1-0 (>= 2.40), libjavascriptcoregtk-4.1-0, libsoup-3.0-0, libgdk-pixbuf-2.0-0
Recommends: fonts-noto-cjk, android-sdk-platform-tools-common
Description: Chinese desktop launcher for scrcpy
 Mirror and control Android devices over USB or Wi-Fi.
 Includes a private copy of scrcpy 5.2 and adb.
''')
    output = DIST / f'bscrcpy_{VERSION}_amd64.deb'
    subprocess.run(['dpkg-deb', '--root-owner-group', '-Zxz', '--build', root, output], check=True)
    return output


def nsis(work, app):
    from PIL import Image, ImageOps
    icon = Image.open(RES / 'icon.png')
    icon.save(work / 'icon.ico', bitmap_format='bmp')
    gradient = Image.linear_gradient('L').resize((164, 314))
    wizard = ImageOps.colorize(gradient, '#ecf4ff', '#9fb6ff')
    logo = icon.resize((96, 96), Image.Resampling.LANCZOS)
    wizard.paste(logo, (34, 109), logo)
    wizard.save(work / 'wizard.bmp')
    # Uninstall only files we shipped, not unrelated files in the same directory.
    with (work / 'remove.nsh').open('w', encoding='utf-8') as out:
        for path in sorted(app.rglob('*'), reverse=True):
            relative = str(path.relative_to(app)).replace('/', '\\')
            command = 'RMDir' if path.is_dir() else 'Delete'
            out.write(f'{command} "$INSTDIR\\{relative}"\n')
    output = DIST / f'Bscrcpy-{VERSION}-win64-Setup.exe'
    subprocess.run(['makensis', '-V3', '-INPUTCHARSET', 'UTF8', f'-DVERSION={VERSION}',
                    f'-DWORK={work}', f'-DOUTPUT={output}', RES / 'windows.nsi'], check=True)
    return output


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('platform', choices=['linux', 'windows', 'all'], nargs='?', default='all')
    parser.add_argument('--local-engine', action='store_true', help='Use release/work instead of official archives')
    args = parser.parse_args()
    os.umask(0o022)
    (WORK / 'cache').mkdir(exist_ok=True, parents=True)
    DIST.mkdir(exist_ok=True)
    for platform in RELEASES if args.platform == 'all' else [args.platform]:
        with tempfile.TemporaryDirectory(dir=WORK) as tmp:
            work = Path(tmp)
            app = work / 'app'
            app.mkdir()
            unpack(platform, work, app, args.local_engine)
            build_gui(platform, work, app)
            output = deb(work, app) if platform == 'linux' else nsis(work, app)
            checksum = f'{sha256(output)}  {output.name}\n'
            print(checksum, end='')
            (DIST / (output.name + '.sha256')).write_text(checksum)


if __name__ == '__main__':
    main()
