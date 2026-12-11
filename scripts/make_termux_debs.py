#!/usr/bin/env python3
"""打包 Termux 原生 deb。CI 与本地构建共用此实现，产物逐字节一致。

用法: make_termux_debs.py <bindir> <work> <outdir> <version>
  bindir  含 go-cqhttp_linux_{amd64,arm64,386,armv7} 的目录
  work    源码树根（取 LICENSE 与默认配置）
  outdir  输出目录
  version 不含 v 前缀，如 1.3.0

stdout 逐行输出生成的 deb 文件名，供调用方汇总 checksums。
"""
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile

# (Termux 的 dpkg 架构名, 复用的 linux 二进制 GOARCH)
TERMUX = [
    ("aarch64", "arm64"),
    ("arm", "armv7"),
    ("i686", "386"),
    ("x86_64", "amd64"),
]

# 包内路径必须写成 data/data/...，Termux 的 dpkg 解到 / 下。
# 绝不能写 usr/bin/...，那会落到只读 /usr 且越出 $PREFIX 被拒绝。
PREFIX = pathlib.Path("data/data/com.termux/files/usr")

# 固定时间戳，避免 stage 文件 mtime 进入 deb 导致每次构建哈希都不同。
# 同时作为 SOURCE_DATE_EPOCH 传给 dpkg-deb 固定 ar 头；CI 与本地默认值一致即可复现。
FIXED_MTIME = int(os.environ.get("SOURCE_DATE_EPOCH", "1765411200"))


def build_one(src: pathlib.Path, st: pathlib.Path, pkg: pathlib.Path,
              work: pathlib.Path, tarch: str, version: str) -> None:
    if st.exists():
        shutil.rmtree(st)
    bin_dst = st / PREFIX / "bin"
    doc_dst = st / PREFIX / "share/doc/go-cqhttp"
    debdir = st / "DEBIAN"
    for d in (bin_dst, doc_dst, debdir):
        d.mkdir(parents=True, exist_ok=True)

    binary = bin_dst / "go-cqhttp"
    shutil.copyfile(src, binary)
    binary.chmod(0o755)
    shutil.copyfile(work / "LICENSE", doc_dst / "copyright")
    shutil.copyfile(work / "modules/config/default_config.yml", doc_dst / "config.yml")

    installed_size = -(-sum(
        f.stat().st_size for f in (st / "data").rglob("*") if f.is_file()
    ) // 1024)
    (debdir / "control").write_text(
        "Package: go-cqhttp\n"
        f"Version: {version}-1\n"
        f"Architecture: {tarch}\n"
        "Maintainer: KudouShinnyan <KudouShinnyan@users.noreply.github.com>\n"
        f"Installed-Size: {installed_size}\n"
        "Homepage: https://github.com/KudouShinnyan/go-cqhttp\n"
        "Section: net\n"
        "Priority: optional\n"
        f"Description: go-cqhttp {version} for Termux (Android)\n"
        " Statically linked Go binary; installs into $PREFIX.\n"
        " A sample config is at $PREFIX/share/doc/go-cqhttp/config.yml.\n",
        encoding="utf8",
    )
    debdir.chmod(0o755)
    for f in st.rglob("*"):
        os.utime(f, (FIXED_MTIME, FIXED_MTIME), follow_symlinks=False)
    os.utime(st, (FIXED_MTIME, FIXED_MTIME))

    if pkg.exists():
        pkg.unlink()
    # --root-owner-group 让包内 owner 为 root/root，效果等同 fakeroot 且零额外工具。
    env = dict(os.environ, SOURCE_DATE_EPOCH=str(FIXED_MTIME))
    subprocess.run(
        ["dpkg-deb", "-b", "-Zgzip", "--root-owner-group", str(st), str(pkg)],
        check=True, stdout=subprocess.DEVNULL, env=env,
    )
    print(pkg.name)


def main() -> None:
    if len(sys.argv) != 5:
        raise SystemExit(__doc__)
    bindir, work, outdir = map(pathlib.Path, sys.argv[1:4])
    version = sys.argv[4]
    outdir.mkdir(parents=True, exist_ok=True)
    # stage 放系统临时目录：输出目录可能在 virtiofs 上，os.utime 会 EPERM。
    stage_root = pathlib.Path(tempfile.mkdtemp(prefix="termux-stage-"))
    try:
        for tarch, linux_arch in TERMUX:
            src = bindir / f"go-cqhttp_linux_{linux_arch}"
            if not src.exists():
                raise SystemExit(f"[FAIL] 缺二进制: {src}")
            build_one(src, stage_root / tarch,
                      outdir / f"go-cqhttp_{version}_termux_{tarch}.deb",
                      work, tarch, version)
    finally:
        shutil.rmtree(stage_root, ignore_errors=True)


if __name__ == "__main__":
    main()
