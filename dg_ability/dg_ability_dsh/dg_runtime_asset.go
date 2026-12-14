package dg_ability_dsh

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

const dgRuntimeArchivePath = "dg_runtime/dist/dg_dsh_runtime.tar.gz"

//go:embed dg_runtime/dist/*
var dgRuntimeAssets embed.FS

var dgRuntimeAssetMu sync.Mutex

func (m *DGManager) dgEmbeddedRuntimeCommand() (string, []string, bool, error) {
	archive, err := dgRuntimeAssets.ReadFile(dgRuntimeArchivePath)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, true, err
	}
	dgRuntimeAssetMu.Lock()
	defer dgRuntimeAssetMu.Unlock()

	digestBytes := sha256.Sum256(archive)
	digest := hex.EncodeToString(digestBytes[:])
	runtimeRoot := filepath.Join(m.dataRoot, "runtime")
	target := filepath.Join(runtimeRoot, digest[:16])
	marker := filepath.Join(target, ".dg_ready")
	if markerContent, readErr := os.ReadFile(marker); readErr == nil && strings.TrimSpace(string(markerContent)) == digest {
		dgRemoveStaleRuntimeTrees(runtimeRoot, digest[:16])
		return dgPackagedRuntimeCommand(target)
	}
	if err = os.MkdirAll(runtimeRoot, 0750); err != nil {
		return "", nil, true, err
	}
	partial := filepath.Join(runtimeRoot, "."+digest[:16]+".partial-"+strconv.Itoa(os.Getpid()))
	if err = dgRequirePathBelow(runtimeRoot, partial); err != nil {
		return "", nil, true, err
	}
	_ = os.RemoveAll(partial)
	defer os.RemoveAll(partial)
	if err = os.MkdirAll(partial, 0750); err != nil {
		return "", nil, true, err
	}
	if err = dgExtractRuntimeArchive(archive, partial); err != nil {
		return "", nil, true, err
	}
	if err = os.WriteFile(filepath.Join(partial, ".dg_ready"), []byte(digest+"\n"), 0600); err != nil {
		return "", nil, true, err
	}
	if err = os.Rename(partial, target); err != nil {
		if markerContent, readErr := os.ReadFile(marker); readErr != nil || strings.TrimSpace(string(markerContent)) != digest {
			return "", nil, true, fmt.Errorf("publish embedded DG runtime: %w", err)
		}
	}
	dgRemoveStaleRuntimeTrees(runtimeRoot, digest[:16])
	return dgPackagedRuntimeCommand(target)
}

func dgRemoveStaleRuntimeTrees(runtimeRoot, current string) {
	entries, err := os.ReadDir(runtimeRoot)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == current || !dgRuntimeTreeName(name) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(runtimeRoot, name))
	}
}

func dgRuntimeTreeName(name string) bool {
	if len(name) != 16 {
		return false
	}
	for _, char := range name {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}

func dgAppleDoublePath(name string) bool {
	return strings.HasPrefix(path.Base(name), "._")
}

func dgPackagedRuntimeCommand(root string) (string, []string, bool, error) {
	nodeName := "node"
	if runtime.GOOS == "windows" {
		nodeName = "node.exe"
	}
	node := filepath.Join(root, "bin", nodeName)
	entry := filepath.Join(root, "lib", "bin.js")
	for _, required := range []string{node, entry} {
		if info, err := os.Stat(required); err != nil || info.IsDir() {
			return "", nil, true, fmt.Errorf("embedded DG runtime is incomplete: %s", required)
		}
	}
	return node, []string{entry}, true, nil
}

func dgExtractRuntimeArchive(archive []byte, destination string) error {
	gzipReader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return fmt.Errorf("open embedded DG runtime: %w", err)
	}
	defer gzipReader.Close()
	tarReader := tar.NewReader(gzipReader)
	var totalSize int64
	fileCount := 0
	for {
		header, readErr := tarReader.Next()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return fmt.Errorf("read embedded DG runtime: %w", readErr)
		}
		fileCount++
		if fileCount > 200000 || header.Size < 0 || header.Size > 2<<30 {
			return errors.New("embedded DG runtime exceeds extraction limits")
		}
		totalSize += header.Size
		if totalSize > 4<<30 {
			return errors.New("embedded DG runtime exceeds total extraction limit")
		}
		name := path.Clean(strings.TrimPrefix(header.Name, "./"))
		if name == "." || dgAppleDoublePath(name) {
			if header.Typeflag == tar.TypeReg || header.Typeflag == tar.TypeRegA {
				_, _ = io.CopyN(io.Discard, tarReader, header.Size)
			}
			continue
		}
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("embedded DG runtime contains unsafe path %q", header.Name)
		}
		target := filepath.Join(destination, filepath.FromSlash(name))
		if err = dgRequirePathBelow(destination, target); err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err = os.MkdirAll(target, 0750); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err = os.MkdirAll(filepath.Dir(target), 0750); err != nil {
				return err
			}
			mode := os.FileMode(header.Mode) & 0777
			if mode == 0 {
				mode = 0640
			}
			file, openErr := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if openErr != nil {
				return openErr
			}
			_, copyErr := io.CopyN(file, tarReader, header.Size)
			closeErr := file.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		default:
			return fmt.Errorf("embedded DG runtime contains unsupported archive entry %q", header.Name)
		}
	}
	return nil
}
