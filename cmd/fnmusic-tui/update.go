package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"fnmusic-tui/internal/update"
)

func installUpdate(args []string) error {
	if len(args) != 0 {
		return errors.New("用法: fnmusic-tui update")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	current, _, _ := buildVersion()
	client := update.New()
	fmt.Println("正在检查 GitHub Release…")
	release, err := client.Check(ctx, current)
	if err != nil {
		return fmt.Errorf("检查更新失败: %w", err)
	}
	if release == nil {
		fmt.Println("暂无可安装的新版本。")
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	fmt.Printf("正在下载并校验 %s…\n", release.Version)
	if err := client.Install(ctx, *release, executable); err != nil {
		return fmt.Errorf("更新失败: %w", err)
	}
	fmt.Printf("已更新到 %s，重新运行 fnmusic-tui 即可。\n", release.Version)
	return nil
}
