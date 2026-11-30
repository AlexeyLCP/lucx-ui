// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

//go:build windows

package service

import "syscall"

// bindAddrInUseErrno is the kernel's address-in-use errno on this platform:
// Windows bind reports WSAEADDRINUSE (10048), not the invented syscall
// EADDRINUSE, and Errno.Is does not map between them.
func bindAddrInUseErrno() syscall.Errno { return syscall.Errno(10048) }
