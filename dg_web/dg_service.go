// Package dg_web serves the manager page and transports browser requests.
package dg_web

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_dsh"
	"github.com/0xdevelop/dsh_go/dg_config"
	"github.com/george012/gtbox/gtbox_log"
)

var serverMu sync.Mutex
var server *http.Server

func Start(cfg *dg_config.DGDshConfig) error {
	serverMu.Lock()
	defer serverMu.Unlock()
	if cfg == nil || !cfg.Enabled || server != nil {
		return nil
	}
	var tlsConfig *tls.Config
	if cfg.TLSCertFile != "" || cfg.TLSKeyFile != "" {
		certificate, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			return err
		}
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}
	}
	if err := dg_ability_dsh.DGStart(cfg); err != nil {
		return err
	}
	address := strings.TrimSpace(cfg.ListenAddress)
	if address == "" {
		address = "127.0.0.1"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(address, fmt.Sprint(cfg.Port)))
	if err != nil {
		dg_ability_dsh.DGStop()
		return err
	}
	if tlsConfig != nil {
		listener = tls.NewListener(listener, tlsConfig)
	}
	current := &http.Server{Handler: handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 90 * time.Second}
	server = current
	go func() {
		if err := current.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			gtbox_log.LogErrorf("DG web server: %v", err)
		}
	}()
	gtbox_log.LogInfof("DG manager Run On [%s]", dg_ability_dsh.DGLocalURL())
	return nil
}

func Stop() {
	serverMu.Lock()
	defer serverMu.Unlock()
	for _, current := range []*http.Server{server} {
		if current == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := current.Shutdown(ctx); err != nil {
			_ = current.Close()
		}
		cancel()
	}
	server = nil
	dg_ability_dsh.DGStop()
}
