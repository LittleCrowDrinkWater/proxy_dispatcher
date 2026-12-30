package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"proxy_dispatcher/internal/platform"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/starter"
)

// start 在后台启动本程序并打开页面，双击时就是这样运行的。失败时让窗口留着，否则看不到原因。
func start(ctx context.Context, arguments []string) error {
	err := startInBackground(ctx, arguments)
	if err != nil && !errors.Is(err, flag.ErrHelp) && platform.OwnsConsole() {
		fmt.Printf("没有启动成功：%v\n按回车键关闭这个窗口。", err)
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	return err
}

func startInBackground(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet(starter.Subcommand, flag.ContinueOnError)
	configPath := flags.String("config", "", "path of the settings file, config.yaml next to the program by default")
	isQuiet := flags.Bool(strings.TrimPrefix(starter.QuietFlag, "-"), false, "return at once and do not open the page")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	loaded, err := loadBesideProgram(*configPath)
	if err != nil {
		return err
	}
	started := starter.Starter{Arguments: []string{"run", noConfigFlag}, DataDir: loaded.DataDir, Open: platform.OpenAddress}
	if loaded.ConfigPath != "" {
		started.Arguments = []string{"run", "-config", loaded.ConfigPath}
	}
	// 没有启用页面时没有可以等待和打开的网址
	if *isQuiet || loaded.WebPort == 0 {
		return started.StartQuietly()
	}
	fmt.Println("正在后台启动，准备好之后会打开页面。")
	return started.Start(ctx)
}

// loadBesideProgram 使用程序旁边的配置文件，没有的话使用内置的设置。用户指定的配置文件必须存在，否则写错了路径也发现不了。
func loadBesideProgram(specified string) (*settings.Settings, error) {
	if specified != "" {
		return settings.Load(specified)
	}
	path, err := settings.BesideProgram()
	if err != nil {
		return nil, err
	}
	loaded, err := settings.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		return settings.Default()
	}
	return loaded, err
}
