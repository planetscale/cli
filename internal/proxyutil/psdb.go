package proxyutil

import (
	"errors"
	"fmt"
	"io"
	"log/slog"

	"connectrpc.com/connect"
	"github.com/planetscale/psdb/auth"
	"github.com/planetscale/psdbproxy"
	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"
)

type Config struct {
	Logger       *zap.Logger
	LocalAddr    string
	UpstreamAddr string
	Username     string
	Password     string
}

func New(cfg Config) *psdbproxy.Server {
	return &psdbproxy.Server{
		Addr:          cfg.LocalAddr,
		Logger:        slog.New(zapslog.NewHandler(cfg.Logger.Core())),
		UpstreamAddr:  cfg.UpstreamAddr,
		Authorization: auth.NewBasicAuth(cfg.Username, cfg.Password),
	}
}

// ConnectionError adds a hint when the proxy loses its upstream connection during startup.
func ConnectionError(err error) error {
	if connect.IsWireError(err) {
		return err
	}

	// Older versions of Connect reported an early EOF as a missing unary response.
	rpcErr, ok := errors.AsType[*connect.Error](err)
	missingResponse := ok && rpcErr.Code() == connect.CodeUnimplemented &&
		rpcErr.Message() == "unary response has zero messages"
	if errors.Is(err, io.ErrUnexpectedEOF) || missingResponse {
		return fmt.Errorf("could not connect to PlanetScale: %w. Check your network connection, VPN, or firewall settings", err)
	}
	return err
}
