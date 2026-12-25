package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"

	"fnmusic-tui/internal/config"
	"fnmusic-tui/internal/feiniu"
	"fnmusic-tui/internal/player"
	"fnmusic-tui/internal/ui"
)

var (
	version = "0.1.0-dev"
	commit  = ""
	date    = ""
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "update" {
		return installUpdate(args[1:])
	}
	if len(args) > 0 && args[0] == "login" {
		path, err := config.Path()
		if err != nil {
			return err
		}
		ok, err := login(path, args[1:])
		if err != nil || !ok {
			return err
		}
		args = nil
	}
	flags := flag.NewFlagSet("fnmusic-tui", flag.ContinueOnError)
	demo := flags.Bool("demo", false, "使用示例曲库，无音频输出")
	snapshot := flags.Bool("snapshot", false, "输出一帧界面后退出（配合 --demo）")
	showVersion := flags.Bool("version", false, "显示版本信息")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *showVersion {
		fmt.Println(versionText())
		return nil
	}
	if flags.NArg() > 0 {
		return errors.New("用法: fnmusic-tui [--demo] [--version]、fnmusic-tui login 或 fnmusic-tui update")
	}
	if *snapshot && !*demo {
		return errors.New("--snapshot 需要配合 --demo")
	}
	var path string
	var err error
	if !*demo {
		path, err = config.Path()
		if err != nil {
			return err
		}
	}
	var api *feiniu.Client
	var engine *player.MPV
	var account config.Config
	var resume config.ResumePoint
	if !*demo {
		c, err := config.Load(path)
		if err != nil {
			return err
		}
		if c.Token == "" {
			ok, err := loginForm(path, c)
			if err != nil || !ok {
				return err
			}
			c, err = config.Load(path)
			if err != nil {
				return err
			}
		}
		account = c
		resume, err = config.LoadResume(path, account)
		if err != nil {
			fmt.Fprintln(os.Stderr, "无法读取续播记录:", err)
		}
		api, err = feiniu.New(c.Server, c.Token)
		if err != nil {
			return err
		}
		engine, err = player.Start()
		if err != nil {
			return err
		}
		defer engine.Close()
	}
	buildVersion, buildCommit, buildDate := buildVersion()
	label := buildVersion
	if buildCommit != "" {
		label += " " + buildCommit
	}
	if strings.Contains(buildVersion, "dev") && len(buildDate) >= 19 {
		label += " " + buildDate[:19]
	}
	model := ui.New(api, engine, *demo).WithVisualMode(account.VisualMode).WithResume(resume).WithPlaybackMode(account.PlaybackMode).WithVersion(label, buildVersion)
	if *snapshot {
		updated, _ := model.Update(tea.WindowSizeMsg{Width: 110, Height: 30})
		fmt.Println(updated.View().Content)
		return nil
	}
	result, err := tea.NewProgram(model).Run()
	if err != nil {
		return err
	}
	final := result.(ui.Model)
	if !*demo && (final.PlaybackMode() != account.PlaybackMode || final.VisualMode() != account.VisualMode) {
		account.VisualMode = final.VisualMode()
		account.PlaybackMode = final.PlaybackMode()
		if err := config.Save(path, account); err != nil {
			return fmt.Errorf("无法保存播放设置: %w", err)
		}
	}
	if point, changed := final.ResumePoint(); changed {
		if err := config.SaveResume(path, account, point); err != nil {
			return fmt.Errorf("无法保存续播记录: %w", err)
		}
	}
	return nil
}

func login(path string, args []string) (bool, error) {
	flags := flag.NewFlagSet("login", flag.ContinueOnError)
	server := flags.String("server", "", "飞牛服务器地址")
	user := flags.String("user", "", "用户名")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return false, nil
		}
		return false, err
	}
	c, err := config.Load(path)
	if err != nil {
		return false, err
	}
	if flags.NArg() != 0 {
		return false, errors.New("用法: fnmusic-tui login [--server URL --user USER]")
	}
	if *server == "" && *user == "" {
		return loginForm(path, c)
	}
	if *server == "" || *user == "" {
		return false, errors.New("--server 和 --user 需要一起提供")
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false, errors.New("请在交互终端登录，以隐藏密码输入")
	}
	fmt.Fprint(os.Stdout, "密码: ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return false, err
	}
	err = saveLogin(context.Background(), path, c, *server, *user, string(password))
	clear(password)
	if err != nil {
		return false, err
	}
	fmt.Println("登录成功，正在进入播放器…")
	return true, nil
}

func loginForm(path string, c config.Config) (bool, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false, errors.New("请在交互终端运行 fnmusic-tui 登录")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	model := ui.NewLogin(c.Server, c.Username, func(server, user, password string) error {
		return saveLogin(ctx, path, c, server, user, password)
	})
	result, err := tea.NewProgram(model).Run()
	if err != nil {
		return false, err
	}
	return result.(ui.Login).Success, nil
}

func saveLogin(ctx context.Context, path string, c config.Config, server, user, password string) error {
	api, err := feiniu.New(server, "")
	if err != nil {
		return err
	}
	if err := c.EnsureDeviceID(); err != nil {
		return err
	}
	token, err := api.Login(ctx, user, password, c.DeviceID)
	if err != nil {
		return err
	}
	c.Server, c.Username, c.Token = api.Server(), user, token
	return config.Save(path, c)
}
