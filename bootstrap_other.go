//go:build !linux

package main

import "syscall"

func tagBootstrapSocket(_, _ string, _ syscall.RawConn) error {
	return nil
}
