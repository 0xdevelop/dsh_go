#!/bin/bash
set -e

project_root=$(cd "$(dirname "$0")" && pwd)
cd "${project_root}"

product_name=$(sed -nE 's/^[[:space:]]*ProjectName[[:space:]]*=[[:space:]]*"([^"]+)".*/\1/p' ./dg_config/dg_config.go | head -n1)
Product_version_key="ProjectVersion"
VersionFile=./dg_config/dg_config.go
CURRENT_VERSION=$(sed -nE "s/^[[:space:]]*${Product_version_key}[[:space:]]*=[[:space:]]*\"([^\"]+)\".*/\\1/p" "$VersionFile" | head -n1)

if [[ -z "$product_name" || -z "$CURRENT_VERSION" ]]; then
    echo "failed to read ProjectName or ProjectVersion from ${VersionFile}" >&2
    exit 1
fi

build_path="${project_root}/build"
RUN_MODE=release

UPLOAD_TMP_DIR=upload_tmp_dir

extend_app_names=()

OS_TYPE="Unknown"
GetOSType(){
    uNames=`uname -s`
    osName=${uNames: 0: 4}
    if [ "$osName" == "Darw" ] # Darwin
    then
        OS_TYPE="Darwin"
    elif [ "$osName" == "Linu" ] # Linux
    then
        OS_TYPE="Linux"
    elif [ "$osName" == "MING" ] # MINGW, windows, git-bash
    then
        OS_TYPE="Windows"
    else
        OS_TYPE="Unknown"
    fi
}
GetOSType

function toBuild() {

    # 保留准备阶段取得的文件锁，直到编译和打包退出。
    if [[ "${dg_package_only}" != 1 ]]; then
        source "${project_root}/build_prepare.sh"
    fi
    mkdir -p "${project_root}/tmp/go-tmp"
    printf 'module github.com/0xdevelop/dsh_go/tmp\n\ngo 1.26.10\n' > "${project_root}/tmp/go.mod"

    rm -rf ${build_path}/${RUN_MODE}
    mkdir -p ${build_path}/${RUN_MODE}

    go_version=$(go version | awk '{print $3}')
    commit_hash=$(git show -s --format=%H)
    commit_date=$(git show -s --format="%ci")

    if [[ "$OS_TYPE" == "Darwin" ]]; then
        # macOS
        formatted_time=$(date -u -j -f "%Y-%m-%d %H:%M:%S %z" "${commit_date}" "+%Y-%m-%d_%H:%M:%S")
    else
        # Linux
        formatted_time=$(date -u -d "${commit_date}" "+%Y-%m-%d_%H:%M:%S")
    fi

    build_time=$(date +"%Y-%m-%d_%H:%M:%S")

    ld_flag_master="-X main.mGitCommitHash=${commit_hash} -X main.mGitCommitTime=${formatted_time} -X main.mGoVersion=${go_version} -X main.mPackageOS=${OS_TYPE} -X main.mPackageTime=${build_time} -X main.mRunMode=${RUN_MODE} -s -w"

    local dg_go_tags=()
    local dg_cgo_ldflags=""
    local dg_binary="${product_name}"
    local dg_goos=""
    local dg_goarch=""
    case "$(uname -m)" in
        x86_64|amd64) TARGET_ARCH="amd64" ;;
        arm64|aarch64) TARGET_ARCH="arm64" ;;
        *)
            echo "unsupported architecture: $(uname -m)" >&2
            return 1
            ;;
    esac
    if [[ "${OS_TYPE}" == "Linux" && "${DG_DESKTOP:-0}" == "1" ]]; then
        dg_go_tags=(-tags desktop)
    fi
    if [[ "${OS_TYPE}" == "Darwin" ]]; then
        dg_goos="darwin"
        dg_goarch="${TARGET_ARCH}"
        dg_cgo_ldflags="-framework OpenGL"
    elif [[ "${OS_TYPE}" == "Linux" ]]; then
        dg_goos="linux"
        dg_goarch="${TARGET_ARCH}"
    elif [[ "${OS_TYPE}" == "Windows" ]]; then
        dg_binary="${product_name}.exe"
        dg_goos="windows"
        dg_goarch="amd64"
        TARGET_ARCH="amd64"
        dg_cgo_ldflags="-static -static-libgcc -static-libstdc++ -lglu32 -lopengl32 -lgdiplus -lole32 -luuid -lcomctl32 -lws2_32 -lmsvcrt"
        ld_flag_master="${ld_flag_master} -H windowsgui"
        export CC="${CC:-x86_64-w64-mingw32-gcc}"
        export CXX="${CXX:-x86_64-w64-mingw32-g++}"
    fi

    local dg_output=""
    if [[ "${OS_TYPE}" == "Darwin" ]]; then
        dg_output="${build_path}/${RUN_MODE}/darwin/${TARGET_ARCH}/${product_name}"
        mkdir -p "${build_path}/${RUN_MODE}/darwin/${TARGET_ARCH}"
        create_mac_resource
    elif [[ "${OS_TYPE}" == "Windows" ]]; then
        dg_output="${build_path}/${RUN_MODE}/windows/amd64/${dg_binary}"
        mkdir -p "${build_path}/${RUN_MODE}/windows/amd64"
        generate_windows_icon_file
        generate_windows_package_file
        windres -i main.rc -o main.syso -O coff
    else
        dg_output="${build_path}/${RUN_MODE}/${product_name}/${dg_binary}"
        mkdir -p "${build_path}/${RUN_MODE}/${product_name}"
    fi

    echo "build ${product_name} ${dg_goos} ${dg_goarch}"
    TMPDIR="${project_root}/tmp/go-tmp" \
    GOTMPDIR="${project_root}/tmp/go-tmp" \
    GOOS="${dg_goos}" GOARCH="${dg_goarch}" CGO_ENABLED=1 CGO_LDFLAGS="${dg_cgo_ldflags}" \
    go build "${dg_go_tags[@]}" -o "${dg_output}" -trimpath -ldflags "${ld_flag_master}" main.go
    chmod a+x "${dg_output}"
    if [[ "${OS_TYPE}" == "Windows" ]]; then
        rm -f ./main.rc ./main.syso ./favicon.ico
    fi

    if [[ "${OS_TYPE}" == "Linux" ]]; then
        [[ -f "./example_files/${product_name}.service" ]] && cp "./example_files/${product_name}.service" "${build_path}/${RUN_MODE}/${product_name}/"
        [[ -f "./example_files/install_${product_name}.sh" ]] && cp "./example_files/install_${product_name}.sh" "${build_path}/${RUN_MODE}/${product_name}/install_${product_name}.sh"
        mkdir -p "${build_path}/${RUN_MODE}/${product_name}/conf"
        # 安装器需要配置文件；空文件由 SyncConfigFile 首启生成。
        : > "${build_path}/${RUN_MODE}/${product_name}/conf/config.yaml"
    elif [[ "${OS_TYPE}" == "Windows" ]]; then
        mkdir -p "${build_path}/${RUN_MODE}/windows/amd64/${product_name}/conf"
        mv "${dg_output}" "${build_path}/${RUN_MODE}/windows/amd64/${product_name}/"
        : > "${build_path}/${RUN_MODE}/windows/amd64/${product_name}/conf/config.yaml"
    fi

    package_files
    package_installers
}

function package_files(){
    local OS_TYPE_LOWER=$(echo "${OS_TYPE}" | awk '{print tolower($0)}')
    mkdir -p "${build_path}/${UPLOAD_TMP_DIR}"
    if [[ "${OS_TYPE}" == "Darwin" ]]; then
        package_macos_app "${build_path}/${RUN_MODE}/darwin/${TARGET_ARCH}" "${TARGET_ARCH}"
    elif [[ "${OS_TYPE}" == "Windows" ]]; then
        (
            cd "${build_path}/${RUN_MODE}/windows/amd64"
            7z a "./${product_name}_${RUN_MODE}_${CURRENT_VERSION}_windows_amd64.zip" "./${product_name}" >/dev/null
        )
        mv "${build_path}/${RUN_MODE}/windows/amd64/${product_name}_${RUN_MODE}_${CURRENT_VERSION}_windows_amd64.zip" "${build_path}/${UPLOAD_TMP_DIR}/"
    else
        local DG_PACKAGE_VARIANT="_server"
        if [[ "${DG_DESKTOP:-0}" == "1" ]]; then
            DG_PACKAGE_VARIANT="_desktop"
        fi
        (
            cd "${build_path}/${RUN_MODE}"
            zip -r "./${product_name}_${OS_TYPE_LOWER}_${TARGET_ARCH}${DG_PACKAGE_VARIANT}_${RUN_MODE}_${CURRENT_VERSION}.zip" "./${product_name}"
        )
        mv "${build_path}/${RUN_MODE}/${product_name}_${OS_TYPE_LOWER}_${TARGET_ARCH}${DG_PACKAGE_VARIANT}_${RUN_MODE}_${CURRENT_VERSION}.zip" "${build_path}/${UPLOAD_TMP_DIR}/"
    fi
}

function generate_windows_icon_file() {
    if ! command -v magick >/dev/null 2>&1; then
        echo "ImageMagick magick command not found; cannot generate Windows icon" >&2
        return 1
    fi
    magick ./resources/imgs/Icon.png -define icon:auto-resize=256,128,64,48,32,16 ./favicon.ico
}

function generate_windows_package_file() {
    cat <<EOL > main.rc
#include "winver.h"

1 ICON "favicon.ico"

VS_VERSION_INFO VERSIONINFO
FILEVERSION 1,0,0,0
PRODUCTVERSION 1,0,0,0
FILEFLAGSMASK 0x3fL
#ifdef _DEBUG
FILEFLAGS 0x1L
#else
FILEFLAGS 0x0L
#endif
FILEOS 0x4L
FILETYPE 0x1L
FILESUBTYPE 0x0L
BEGIN
    BLOCK "StringFileInfo"
    BEGIN
        BLOCK "040904E4"
        BEGIN
            VALUE "CompanyName", "Free"
            VALUE "FileDescription", "${product_name} Application"
            VALUE "FileVersion", "${CURRENT_VERSION}"
            VALUE "InternalName", "${product_name}"
            VALUE "LegalCopyright", "Free. All rights reserved."
            VALUE "OriginalFilename", "${product_name}.exe"
            VALUE "ProductName", "${product_name}"
            VALUE "ProductVersion", "${CURRENT_VERSION}"
        END
    END
    BLOCK "VarFileInfo"
    BEGIN
        VALUE "Translation", 0x409, 1252
    END
END
EOL
}

function package_macos_app() {
    local build_dir="$1"
    local arch="$2"
    local bundle_id
    bundle_id=$(sed -nE 's/^[[:space:]]*ProjectBundleID[[:space:]]*=[[:space:]]*"([^"]+)".*/\1/p' "${project_root}/dg_config/dg_config.go" | head -n1)
    if [[ -z "${bundle_id}" ]]; then
        echo "failed to read ProjectBundleID" >&2
        return 1
    fi

    local app_dir="${build_dir}/${product_name}.app"
    local contents_dir="${app_dir}/Contents"
    local macos_dir="${contents_dir}/MacOS"
    local resources_dir="${contents_dir}/Resources"
    mkdir -p "${macos_dir}" "${resources_dir}"
    mv "${build_dir}/${product_name}" "${macos_dir}/${product_name}"
    mkdir -p "${macos_dir}/conf"
    : > "${macos_dir}/conf/config.yaml"
    cp "${build_path}/${RUN_MODE}/darwin/AppIcon.icns" "${resources_dir}/AppIcon.icns"

    cat > "${contents_dir}/Info.plist" <<EOL
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple Computer//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleExecutable</key>
    <string>${product_name}</string>
    <key>CFBundleIdentifier</key>
    <string>${bundle_id}</string>
    <key>CFBundleName</key>
    <string>${product_name}</string>
    <key>CFBundleVersion</key>
    <string>${CURRENT_VERSION}</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleSignature</key>
    <string>????</string>
    <key>CFBundleInfoDictionaryVersion</key>
    <string>6.0</string>
    <key>CFBundleIconFile</key>
    <string>AppIcon.icns</string>
</dict>
</plist>
EOL

    package_macos_dmg "${build_dir}" "${arch}"
}

function package_macos_dmg() {
    local build_dir="$1"
    local arch="$2"
    if ! command -v SetFile >/dev/null 2>&1; then
        echo "SetFile is required to mark the disk image volume icon" >&2
        return 1
    fi

    local dmg_name="${product_name}_${RUN_MODE}_${CURRENT_VERSION}_darwin_${arch}.dmg"
    local volume_name="${product_name}_${RUN_MODE}_${CURRENT_VERSION}_darwin_${arch}_Installer"
    local app_dir="${build_dir}/${product_name}.app"
    local work_dir="${build_dir}/dmg_work"
    local sparse="${work_dir}/rw.sparsebundle"
    local attach_plist="${work_dir}/attach.plist"
    local finder_script="${work_dir}/finder.applescript"
    local final_dmg="${build_dir}/${dmg_name}"
    local blocks size_mb mount_dir=""
    blocks=$(du -sk "${app_dir}" | awk '{print $1}')
    size_mb=$(( blocks / 1024 + 128 ))

    if [[ -d "/Volumes/${volume_name}" ]]; then
        diskutil eject "/Volumes/${volume_name}" >/dev/null || diskutil unmount force "/Volumes/${volume_name}" >/dev/null
    fi
    rm -rf "${work_dir}" "${final_dmg}"
    mkdir -p "${work_dir}"
    diskutil image create blank --format UDSB --size "${size_mb}m" --volumeName "${volume_name}" --fs APFS "${sparse}"
    diskutil image attach --nobrowse --plist "${sparse}" > "${attach_plist}"

    local entity=0
    while /usr/libexec/PlistBuddy -c "Print :system-entities:${entity}" "${attach_plist}" >/dev/null 2>&1; do
        local point
        point=$(/usr/libexec/PlistBuddy -c "Print :system-entities:${entity}:mount-point" "${attach_plist}" 2>/dev/null || true)
        if [[ -n "${point}" ]]; then
            mount_dir="${point}"
        fi
        entity=$((entity + 1))
    done
    if [[ -z "${mount_dir}" || ! -d "${mount_dir}" ]]; then
        echo "diskutil did not mount ${sparse}" >&2
        return 1
    fi

    cleanup_dmg() {
        if [[ -n "${mount_dir}" && -d "${mount_dir}" ]]; then
            diskutil eject "${mount_dir}" >/dev/null || diskutil unmount force "${mount_dir}" >/dev/null || true
            mount_dir=""
        fi
    }
    trap cleanup_dmg RETURN

    ditto "${app_dir}" "${mount_dir}/${product_name}.app"
    mkdir -p "${mount_dir}/.background"
    cp "${project_root}/resources/imgs/dmg_bg.png" "${mount_dir}/.background/dmg_bg.png"
    ln -s /Applications "${mount_dir}/Applications"
    cp "${build_path}/${RUN_MODE}/darwin/AppIcon.icns" "${mount_dir}/.VolumeIcon.icns"
    SetFile -c icnC "${mount_dir}/.VolumeIcon.icns"
    SetFile -a C "${mount_dir}"

    cat > "${finder_script}" <<'EOL'
on run {diskName, mountDir, appName}
	tell application "Finder"
		tell disk diskName
			open
			set theXOrigin to 435
			set theYOrigin to 160
			set theWidth to 512
			set theHeight to 490
			set theBottomRightX to (theXOrigin + theWidth)
			set theBottomRightY to (theYOrigin + theHeight)
			tell container window
				set current view to icon view
				set toolbar visible to false
				set statusbar visible to false
				set the bounds to {theXOrigin, theYOrigin, theBottomRightX, theBottomRightY}
				set position of every item to {theBottomRightX + 100, 100}
			end tell
			set opts to the icon view options of container window
			tell opts
				set icon size to 128
				set text size to 16
				set arrangement to not arranged
			end tell
			set background picture of opts to (POSIX file (mountDir & "/.background/dmg_bg.png") as alias)
			set position of item appName to {190, 128}
			set the extension hidden of item appName to true
			set position of item "Applications" to {382, 128}
			close
			open
			delay 1
			tell container window
				set statusbar visible to false
				set the bounds to {theXOrigin, theYOrigin, theBottomRightX - 10, theBottomRightY - 10}
			end tell
			delay 1
			tell container window
				set statusbar visible to false
				set the bounds to {theXOrigin, theYOrigin, theBottomRightX, theBottomRightY}
			end tell
			delay 3
		end tell
	end tell
end run
EOL
    osascript "${finder_script}" "$(basename "${mount_dir}")" "${mount_dir}" "${product_name}.app"
    local waited=0
    while [[ ! -f "${mount_dir}/.DS_Store" && "${waited}" -lt 10 ]]; do
        sleep 1
        waited=$((waited + 1))
    done
    if [[ ! -f "${mount_dir}/.DS_Store" ]]; then
        echo "Finder did not write .DS_Store for ${volume_name}" >&2
        return 1
    fi
    chmod -R go-w "${mount_dir}" || true
    rm -rf "${mount_dir}/.fseventsd"
    diskutil eject "${mount_dir}"
    mount_dir=""
    diskutil image create from --format UDZO "${sparse}" "${final_dmg}"
    mkdir -p "${build_path}/${UPLOAD_TMP_DIR}"
    mv "${final_dmg}" "${build_path}/${UPLOAD_TMP_DIR}/${dmg_name}"
    rm -rf "${work_dir}"
}

function create_mac_resource() {
    local app_icons="${build_path}/${RUN_MODE}/AppIcon.iconset"
    mkdir -p "${app_icons}" "${build_path}/${RUN_MODE}/darwin"
    sips -z 16 16     ./resources/imgs/Icon.png --out "${app_icons}/icon_16x16.png" >/dev/null
    sips -z 32 32     ./resources/imgs/Icon.png --out "${app_icons}/icon_16x16@2x.png" >/dev/null
    sips -z 32 32     ./resources/imgs/Icon.png --out "${app_icons}/icon_32x32.png" >/dev/null
    sips -z 64 64     ./resources/imgs/Icon.png --out "${app_icons}/icon_32x32@2x.png" >/dev/null
    sips -z 128 128   ./resources/imgs/Icon.png --out "${app_icons}/icon_128x128.png" >/dev/null
    sips -z 256 256   ./resources/imgs/Icon.png --out "${app_icons}/icon_128x128@2x.png" >/dev/null
    sips -z 256 256   ./resources/imgs/Icon.png --out "${app_icons}/icon_256x256.png" >/dev/null
    sips -z 512 512   ./resources/imgs/Icon.png --out "${app_icons}/icon_256x256@2x.png" >/dev/null
    sips -z 512 512   ./resources/imgs/Icon.png --out "${app_icons}/icon_512x512.png" >/dev/null
    sips -z 1024 1024 ./resources/imgs/Icon.png --out "${app_icons}/icon_512x512@2x.png" >/dev/null
    iconutil -c icns "${app_icons}" -o "${build_path}/${RUN_MODE}/darwin/AppIcon.icns"
    rm -rf "${app_icons}"
}


function package_installers() {
    source "${project_root}/scripts/package_release.sh"
    local target=""
    if [[ "${OS_TYPE}" == "Linux" ]]; then
        target=server
        if [[ "${DG_DESKTOP:-0}" == "1" ]]; then
            target=desktop
        fi
    fi
    local os_name
    os_name=$(echo "${OS_TYPE}" | awk '{print tolower($0)}')
    package_assets "${os_name}" "${TARGET_ARCH}" "${RUN_MODE}" "${target}"
    if [[ "${RUN_MODE}" == release && "${OS_TYPE}" == "Linux" && "${target}" == server ]]; then
        if command -v dpkg-deb >/dev/null && { [[ "${OS_TYPE}" != Linux ]] || command -v dpkg-shlibdeps >/dev/null; }; then
            package_linux_deb "${TARGET_ARCH}"
        elif [[ -n ${TARGET_OS:-} ]]; then
            echo "缺少 Debian 打包工具" >&2
            return 1
        else
            echo "缺少 Debian 打包工具，Linux 服务仅生成 ZIP。" >&2
        fi
    elif [[ "${RUN_MODE}" == release && "${OS_TYPE}" == "Darwin" ]]; then
        package_macos_cask "${assets[0]}"
    elif [[ "${RUN_MODE}" == release && "${OS_TYPE}" == "Windows" ]]; then
        package_windows_manifest "${assets[0]}"
    fi
    package_verify "${os_name}" "${TARGET_ARCH}" "${target}"
}

function handlerunMode() {
    if [[ "$1" == "release" || "$1" == "" ]]; then
        RUN_MODE=release
    elif [[ "$1" == "test" ]]; then
        RUN_MODE=test
    elif [[ "$1" == "debug" ]]; then
        RUN_MODE=debug
    else
        echo "Usage: bash build.sh [--package-only] [release|test],default with:release"
        exit 0
    fi
}

dg_package_only=0
if [[ ${1:-} == --package-only ]]; then
    dg_package_only=1
    shift
fi
handlerunMode "${1:-}" && toBuild
