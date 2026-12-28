package services

import (
	"context"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
	"github.com/DINKIssTyle/macemu-patcher/internal/toolchain"
)

func toolchainCheck(winArch, msys2Path string) model.ToolchainStatus {
	return toolchain.Check(winArch, msys2Path)
}

func toolchainInstall(ctx context.Context, winArch, msys2Path string, logFn toolchain.LogFn) error {
	return toolchain.AutoInstall(ctx, winArch, msys2Path, logFn)
}
