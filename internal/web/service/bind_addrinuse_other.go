// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build !windows

package service

import "syscall"

// bindAddrInUseErrno is the kernel's address-in-use errno on this platform.
func bindAddrInUseErrno() syscall.Errno { return syscall.EADDRINUSE }
