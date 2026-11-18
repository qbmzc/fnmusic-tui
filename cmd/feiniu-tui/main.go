package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"

	"feiniu-tui/internal/config"
	"feiniu-tui/internal/feiniu"
	"feiniu-tui/internal/player"
	"feiniu-tui/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	path, err := config.Path()
	if err != nil {
		return err
	}
	if len(os.Args) > 1 && os.Args[1] == "login" {
		return login(path, os.Args[2:])
	}
	flags := flag.NewFlagSet("feiniu-tui", flag.ContinueOnError)
	demo := flags.Bool("demo", false, "使用示例曲库，无音频输出")
	snapshot := flags.Bool("snapshot", false, "输出一帧界面后退出（配合 --demo）")
	if err := flags.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() > 0 {
		return errors.New("用法: feiniu-tui [--demo] 或 feiniu-tui login --server URL --user USER")
	}
	if *snapshot && !*demo {
		return errors.New("--snapshot 需要配合 --demo")
	}
	var api *feiniu.Client
	var engine *player.MPV
	if !*demo {
		c, err := config.Load(path)
		if err != nil {
			return err
		}
		if c.Token == "" {
			return errors.New("请先运行: feiniu-tui login --server https://服务器地址 --user 用户名")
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
	model := ui.New(api, engine, *demo)
	if *snapshot {
		updated, _ := model.Update(tea.WindowSizeMsg{Width: 110, Height: 30})
		fmt.Println(updated.View().Content)
		return nil
	}
	_, err = tea.NewProgram(model).Run()
	return err
}

func login(path string, args []string) error {
	flags := flag.NewFlagSet("login", flag.ContinueOnError)
	server := flags.String("server", "", "飞牛服务器地址")
	user := flags.String("user", "", "用户名")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *server == "" || *user == "" {
		return errors.New("用法: feiniu-tui login --server https://服务器地址 --user 用户名")
	}
	api, err := feiniu.New(*server, "")
	if err != nil {
		return err
	}
	c, err := config.Load(path)
	if err != nil {
		return err
	}
	if err := c.EnsureDeviceID(); err != nil {
		return err
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("请在交互终端登录，以隐藏密码输入")
	}
	fmt.Fprint(os.Stdout, "密码: ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return err
	}
	token, err := api.Login(context.Background(), *user, string(password), c.DeviceID)
	clear(password)
	if err != nil {
		return err
	}
	c.Server = api.Server()
	c.Username = *user
	c.Token = token
	if err := config.Save(path, c); err != nil {
		return err
	}
	fmt.Println("登录成功。会话已保存，运行 feiniu-tui 开始播放。")
	return nil
}
