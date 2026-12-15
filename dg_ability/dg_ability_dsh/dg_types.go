package dg_ability_dsh

import (
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/0xdevelop/dsh_go/dg_config"
)

type DGManager struct {
	cfg           dg_config.DGDshConfig
	dataRoot      string
	workspaceRoot string
	localURL      string

	runtimeMu   sync.Mutex // 串行启动、停止和关闭，等待进程时不持有 mu。
	shutdown    chan struct{}
	mu          sync.RWMutex
	runtimes    map[string]*DGRuntime
	runtimeLock *os.File
}

type DGRuntime struct {
	RuntimeID   string    `json:"runtime_id"`
	TenantID    string    `json:"tenant_id"`
	UserID      string    `json:"user_id"`
	WorkspaceID string    `json:"workspace_id"`
	Workspace   string    `json:"workspace"`
	DSHHome     string    `json:"dsh_home"`
	TargetURL   string    `json:"-"`
	StartedAt   time.Time `json:"started_at"`

	command  *exec.Cmd
	ownedPID int // 仅用于接管的进程。
	done     chan struct{}
	exitErr  error
}

type DGStatus struct {
	Running      bool   `json:"running"`
	LocalURL     string `json:"local_url"`
	RuntimeCount int    `json:"runtime_count"`
}
