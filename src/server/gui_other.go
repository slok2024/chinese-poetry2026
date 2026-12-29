//go:build !windows

package main

// 非 Windows 平台不提供图形界面，直接走命令行模式。
const useGUI = false

func runGUI(cfg Config) int {
	return runCLI(cfg)
}
