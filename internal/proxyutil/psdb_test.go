package proxyutil

import (
	"context"
	"errors"
	"io"
	"testing"

	"connectrpc.com/connect"
	qt "github.com/frankban/quicktest"
)

func TestConnectionError(t *testing.T) {
	c := qt.New(t)
	for _, err := range []error{
		connect.NewError(connect.CodeUnavailable, io.ErrUnexpectedEOF),
		connect.NewError(connect.CodeUnimplemented, errors.New("unary response has zero messages")),
	} {
		got := ConnectionError(err)
		c.Assert(got, qt.ErrorIs, err)
		c.Assert(got.Error(), qt.Contains, err.Error())
		c.Assert(got.Error(), qt.Contains, "Check your network connection, VPN, or firewall settings")
	}
}

func TestConnectionErrorPassThrough(t *testing.T) {
	c := qt.New(t)
	for _, err := range []error{
		nil,
		context.Canceled,
		connect.NewError(connect.CodeUnauthenticated, errors.New("invalid credentials")),
		connect.NewError(connect.CodeUnimplemented, errors.New("unsupported method")),
		connect.NewWireError(connect.CodeUnimplemented, errors.New("unary response has zero messages")),
	} {
		c.Assert(ConnectionError(err), qt.Equals, err)
	}
}
