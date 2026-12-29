#!/bin/bash
# 构建和发布共用同一份项目标识与附件名。
product_name=$(sed -nE 's/^[[:space:]]*ProjectName[[:space:]]*=[[:space:]]*"([^"]+)".*/\1/p' ./dg_config/dg_config.go | head -n1)
VersionFile=./dg_config/dg_config.go
CURRENT_VERSION=$(sed -nE "s/^[[:space:]]*ProjectVersion[[:space:]]*=[[:space:]]*\"([^\"]+)\".*/\\1/p" "$VersionFile" | head -n1)

if [[ ! "$product_name" =~ ^[a-zA-Z0-9][a-zA-Z0-9._-]*$ || ! "$CURRENT_VERSION" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+([+-][0-9A-Za-z.-]+)?$ ]]; then
    echo "failed to read ProjectName or ProjectVersion from ${VersionFile}" >&2
    exit 1
fi

build_path=./build
UPLOAD_TMP_DIR=upload_tmp_dir
package_dir="${build_path}/${UPLOAD_TMP_DIR}"
package_name=$(printf '%s' "$product_name" | tr '[:upper:]_' '[:lower:]-')
package_version=${CURRENT_VERSION#v}
package_repo=${GITHUB_REPOSITORY:-$(sed -nE 's|^module[[:space:]]+github\.com/([^[:space:]]+)[[:space:]]*$|\1|p' go.mod)}
if [[ ! "$package_repo" =~ ^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+$ ]]; then
    package_repo=""
fi
package_publisher=${package_repo%%/*}
package_homepage="https://github.com/$package_repo"

# Linux 服务包和桌面包文件名保持既有发布名。正式版另附安装清单。
package_assets() {
    local os=$1 arch=$2 mode=$3 target=${4:-}
    case "$os:$target" in
        linux:server|linux:desktop)
            assets=("${product_name}_linux_${arch}_${target}_${mode}_${CURRENT_VERSION}.zip")
            if [[ $target == server && $mode == release ]]; then
                assets+=("${package_name}_${package_version}_${arch}.deb")
            fi ;;
        darwin:)
            assets=("${product_name}_${mode}_${CURRENT_VERSION}_darwin_${arch}.dmg")
            if [[ $mode == release && -n $package_repo ]]; then assets+=("$package_name.rb"); fi ;;
        windows:)
            assets=("${product_name}_${mode}_${CURRENT_VERSION}_windows_${arch}.zip")
            if [[ $mode == release && -n $package_repo ]]; then
                assets+=("$package_publisher.$package_name.yaml")
            fi ;;
        *) echo "unknown package target $os $target" >&2; return 1 ;;
    esac
}

package_release_files() {
    local mode arch CURRENT_VERSION=${1:-$CURRENT_VERSION} package_version
    package_version=${CURRENT_VERSION#v}
    for mode in release test; do
        for arch in amd64 arm64; do
            package_assets linux "$arch" "$mode" server; printf '%s\n' "${assets[@]}"
            package_assets linux "$arch" "$mode" desktop; printf '%s\n' "${assets[@]}"
        done
        package_assets darwin arm64 "$mode"; printf '%s\n' "${assets[@]}"
        package_assets windows amd64 "$mode"; printf '%s\n' "${assets[@]}"
    done
}

package_sha256() {
    if command -v sha256sum >/dev/null; then sha256sum -b
    else shasum -a 256 -b; fi < "$1" | cut -d' ' -f1
}

function package_linux_deb() (
    local arch="$1" work root depends=libc6
    local source_dir="$build_path/$RUN_MODE/$product_name"
    local deb="${assets[1]}"
    mkdir -p tmp "$package_dir"
    work=$(mktemp -d ./tmp/deb-build.XXXXXXXX)
    trap 'rm -rf "$work"' EXIT
    root="$work/root"
    mkdir -p "$root/DEBIAN" "$root/$product_name/conf" "$root/usr/bin" "$root/usr/lib/systemd/system"
    install -m 755 "$source_dir/$product_name" "$root/$product_name/$product_name"
    install -m 600 "$source_dir/conf/config.yaml" "$root/$product_name/conf/config.yaml"
    install -m 644 "$source_dir/$product_name.service" "$root/usr/lib/systemd/system/"
    ln -s "/$product_name/$product_name" "$root/usr/bin/$product_name"
    printf '/%s/conf/config.yaml\n' "$product_name" > "$root/DEBIAN/conffiles"
    if [[ -f LICENSE ]]; then
        mkdir -p "$root/usr/share/doc/$package_name"
        install -m 644 LICENSE "$root/usr/share/doc/$package_name/copyright"
    fi
    if [[ "$OS_TYPE" == Linux ]]; then
        mkdir -p "$work/debian"
        printf 'Source: %s\n\nPackage: %s\nArchitecture: %s\n' "$package_name" "$package_name" "$arch" > "$work/debian/control"
        depends=$(cd "$work" && dpkg-shlibdeps -O "root/$product_name/$product_name")
        depends=${depends#shlibs:Depends=}
    fi
    cat > "$root/DEBIAN/control" <<EOF
Package: $package_name
Version: $package_version
Architecture: $arch
Maintainer: ${package_publisher:-$product_name} <${package_publisher:-$product_name}@users.noreply.github.com>
Section: utils
Priority: optional
Depends: systemd${depends:+, $depends}
Description: $product_name service
EOF
    cat > "$root/DEBIAN/preinst" <<EOF
#!/bin/sh
set -e
if [ "\$1" = install ] && { [ -e /$product_name/$product_name ] || [ -e /etc/systemd/system/$product_name.service ]; }; then
    echo "已有 $product_name 手动安装，请先备份配置和数据并迁移旧安装。" >&2
    exit 1
fi
EOF
    cat > "$root/DEBIAN/postinst" <<EOF
#!/bin/sh
set -e
if [ "\$1" = configure ] && [ -d /run/systemd/system ]; then
    systemctl daemon-reload
    systemctl try-restart $product_name.service
fi
EOF
    cat > "$root/DEBIAN/prerm" <<EOF
#!/bin/sh
set -e
if [ "\$1" = remove ] && [ -d /run/systemd/system ]; then
    systemctl disable --now $product_name.service
fi
EOF
    chmod 755 "$root/DEBIAN/"{preinst,postinst,prerm}
    dpkg-deb --build --root-owner-group -Zgzip "$root" "$work/$deb"
    mv "$work/$deb" "$package_dir/"
)

function package_macos_cask() {
    local dmg="$1" digest
    [[ -n "$package_repo" ]] || { echo "go.mod 未指定 GitHub 发布仓库，跳过 Cask。" >&2; return; }
    digest=$(package_sha256 "$package_dir/$dmg")
    cat > "$package_dir/${assets[1]}" <<EOF
cask "$package_name" do
  version "$package_version"
  sha256 "$digest"

  url "$package_homepage/releases/download/$CURRENT_VERSION/$dmg"
  name "$product_name"
  homepage "$package_homepage"

  depends_on arch: :arm64
  app "$product_name.app"
  binary "#{appdir}/$product_name.app/Contents/MacOS/$product_name"
end
EOF
}

function package_windows_manifest() {
    local archive="$1" digest license="Unspecified"
    [[ -n "$package_repo" ]] || { echo "go.mod 未指定 GitHub 发布仓库，跳过 WinGet 清单。" >&2; return; }
    digest=$(package_sha256 "$package_dir/$archive")
    if [[ -f LICENSE ]] && grep -qi 'BSD 3-Clause License' LICENSE; then
        license="BSD-3-Clause"
    elif [[ -f LICENSE ]]; then
        license="$package_homepage/blob/$CURRENT_VERSION/LICENSE"
    fi
    cat > "$package_dir/${assets[1]}" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.singleton.1.10.0.schema.json
PackageIdentifier: "$package_publisher.$package_name"
PackageVersion: "$package_version"
PackageLocale: en-US
Publisher: "$package_publisher"
PackageName: "$product_name"
License: "$license"
ShortDescription: "$product_name desktop application"
Installers:
  - Architecture: x64
    InstallerType: zip
    NestedInstallerType: portable
    NestedInstallerFiles:
      - RelativeFilePath: "$product_name/$product_name.exe"
        PortableCommandAlias: "$product_name"
    InstallerUrl: "$package_homepage/releases/download/$CURRENT_VERSION/$archive"
    InstallerSha256: "$digest"
ManifestType: singleton
ManifestVersion: 1.10.0
EOF
}

package_verify() {
    local os=$1 arch=$2 target=${3:-} file main binary info manifest digest
    package_assets "$os" "$arch" "$RUN_MODE" "$target"
    # 本机没有 dpkg 时，Linux 服务正式包只验收 ZIP。CI 设置 TARGET_OS 后仍要求 DEB。
    if [[ $os == linux && $target == server && $RUN_MODE == release && ${#assets[@]} -gt 1 && ! -s "$package_dir/${assets[1]}" && -z ${TARGET_OS:-} ]] && ! command -v dpkg-deb >/dev/null; then
        assets=("${assets[0]}")
    fi
    main="$package_dir/${assets[0]}"
    for file in "${assets[@]}"; do
        [[ -s "$package_dir/$file" ]] || { echo "缺少产物 $file" >&2; return 1; }
    done
    case "$os" in
        darwin)
            binary="$build_path/$RUN_MODE/darwin/$arch/$product_name.app/Contents/MacOS/$product_name"
            hdiutil verify "$main" >/dev/null ;;
        windows)
            binary="$build_path/$RUN_MODE/windows/$arch/$product_name/$product_name.exe"
            7z t "$main" >/dev/null
            7z x -so "$main" "$product_name/$product_name.exe" | cmp - "$binary" ;;
        linux)
            binary="$build_path/$RUN_MODE/$product_name/$product_name"
            unzip -tq "$main"
            unzip -p "$main" "$product_name/$product_name" | cmp - "$binary"
            for member in "$product_name.service" "install_$product_name.sh" conf/config.yaml; do
                [[ -e "$build_path/$RUN_MODE/$product_name/$member" ]]
                unzip -p "$main" "$product_name/$member" | cmp - "$build_path/$RUN_MODE/$product_name/$member"
            done ;;
    esac
    info=$(go version -m "$binary")
    grep -Fq "GOOS=$os" <<< "$info"
    grep -Fq "GOARCH=$arch" <<< "$info"
    if (( ${#assets[@]} > 1 )) && [[ -s "$package_dir/${assets[1]}" || -n ${TARGET_OS:-} ]]; then
        manifest="$package_dir/${assets[1]}"
        digest=$(package_sha256 "$main")
        if [[ $os == linux ]]; then
            [[ $(dpkg-deb -f "$manifest" Architecture) == "$arch" ]]
            [[ $(dpkg-deb -f "$manifest" Package) == "$package_name" ]]
            [[ $(dpkg-deb -f "$manifest" Version) == "$package_version" ]]
            dpkg-deb --fsys-tarfile "$manifest" | tar -xOf - "./$product_name/$product_name" | cmp - "$binary"
        else
            grep -Fq "$package_homepage/releases/download/$CURRENT_VERSION/${assets[0]}" "$manifest"
            if [[ $os == darwin ]]; then
                ruby -c "$manifest"
                grep -Fq "sha256 \"$digest\"" "$manifest"
            else
                grep -Fq "InstallerSha256: \"$digest\"" "$manifest"
                grep -Fq "RelativeFilePath: \"$product_name/$product_name.exe\"" "$manifest"
            fi
        fi
    fi
    printf 'Verified %s\n' "${assets[@]}"
}
