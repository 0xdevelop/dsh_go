package dg_ability_dsh

import (
	"context"
	"errors"
	"time"

	"fmt"
	"github.com/google/uuid"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/0xdevelop/dsh_go/dg_config"
)

var (
	dgGlobalMu      sync.RWMutex
	dgGlobalManager *DGManager
	dgLastConfig    *dg_config.DGDshConfig
)

func DGStart(cfg *dg_config.DGDshConfig) error {
	if cfg == nil || !cfg.Enabled {
		return nil
	}
	dgGlobalMu.Lock()
	defer dgGlobalMu.Unlock()
	if dgGlobalManager != nil {
		return nil
	}
	manager, err := dgNewManager(cfg)
	if err != nil {
		return err
	}
	workspace, err := os.Getwd()
	if err != nil {
		return err
	}
	lock, ownedPID, ownedURL, err := dgAcquireRuntimeLock(manager.dataRoot)
	if err != nil {
		return err
	}
	manager.runtimeLock = lock
	runtimeContext, cancel := context.WithCancel(context.Background())
	run := &DGRuntime{RuntimeID: uuid.NewString(), Workspace: workspace, StartedAt: time.Now().UTC(), cancel: cancel, done: make(chan error, 1)}
	manager.runtimes[run.RuntimeID] = run
	if dgOwnedRuntimeCommand(ownedPID) && ownedURL != "" {
		run.TargetURL = ownedURL
		run.ownedPID = ownedPID
		dgGlobalManager = manager
		copied := *cfg
		dgLastConfig = &copied
		return nil
	}
	if dgOwnedRuntimeCommand(ownedPID) {
		dgStopOwnedPID(ownedPID)
	}
	port := cfg.RuntimePort
	if port == 0 {
		port = -1
	}
	started, err := manager.dgLaunchRuntime(context.Background(), runtimeContext, run, port)
	if err != nil {
		dgReleaseRuntimeLock(lock)
		return err
	}
	if started.command != nil && started.command.Process != nil {
		started.ownedPID = started.command.Process.Pid
		if err = dgWriteRuntimeOwner(lock, started.ownedPID, started.TargetURL); err != nil {
			manager.dgStopRuntime(started)
			dgReleaseRuntimeLock(lock)
			return err
		}
	}
	dgGlobalManager = manager
	copied := *cfg
	dgLastConfig = &copied
	return nil
}

func DGStop() {
	dgGlobalMu.Lock()
	manager := dgGlobalManager
	dgGlobalManager = nil
	dgGlobalMu.Unlock()
	if manager == nil {
		return
	}
	manager.dgStopAllRuntimes()
	dgReleaseRuntimeLock(manager.runtimeLock)
	manager.runtimeLock = nil
}

func DGRestart() error {
	dgGlobalMu.RLock()
	cfg := dgLastConfig
	dgGlobalMu.RUnlock()
	if cfg == nil {
		return errors.New("DG manager has no previous configuration")
	}
	DGStop()
	return DGStart(cfg)
}

func DGCurrentStatus() DGStatus {
	dgGlobalMu.RLock()
	manager := dgGlobalManager
	dgGlobalMu.RUnlock()
	if manager == nil {
		return DGStatus{}
	}
	manager.mu.RLock()
	runtimeCount := len(manager.runtimes)
	manager.mu.RUnlock()
	return DGStatus{Running: true, LocalURL: manager.localURL, RuntimeCount: runtimeCount}
}

func DGLocalURL() string {
	return DGCurrentStatus().LocalURL
}

func dgNewManager(cfg *dg_config.DGDshConfig) (*DGManager, error) {
	normalized := *cfg
	if strings.TrimSpace(normalized.ListenAddress) == "" {
		normalized.ListenAddress = "127.0.0.1"
	}
	if normalized.Port < 1 || normalized.Port > 65535 {
		return nil, fmt.Errorf("dsh_cfg.port must be between 1 and 65535")
	}
	if normalized.RuntimePort < 0 || normalized.RuntimePort > 65535 || normalized.RuntimePort == normalized.Port {
		return nil, errors.New("dsh_cfg.runtime_port must be zero or between 1 and 65535, and differ from dsh_cfg.port")
	}
	if normalized.MaxRuntimes <= 0 {
		normalized.MaxRuntimes = 8
	}
	dataRoot, err := dgAbsoluteRoot(normalized.DataRoot, filepath.Join("data", "dg_dsh"))
	if err != nil {
		return nil, err
	}
	workspaceRoot, err := dgAbsoluteRoot(normalized.WorkspaceRoot, filepath.Join("data", "dg_workspaces"))
	if err != nil {
		return nil, err
	}
	for _, directory := range []string{dataRoot, workspaceRoot} {
		if err = os.MkdirAll(directory, 0750); err != nil {
			return nil, fmt.Errorf("create DG root %s: %w", directory, err)
		}
	}
	scheme := "http"
	secureCookie := normalized.TLSCertFile != "" || normalized.TLSKeyFile != ""
	if secureCookie {
		if normalized.TLSCertFile == "" || normalized.TLSKeyFile == "" {
			return nil, errors.New("dsh_cfg TLS certificate and key must be configured together")
		}
		scheme = "https"
	}
	return &DGManager{
		cfg:           normalized,
		dataRoot:      dataRoot,
		workspaceRoot: workspaceRoot,
		localURL:      fmt.Sprintf("%s://127.0.0.1:%d/", scheme, normalized.Port),
		runtimes:      make(map[string]*DGRuntime),
	}, nil
}

func dgAbsoluteRoot(value string, fallback string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absolute), nil
}
