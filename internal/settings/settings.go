package settings

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"go.yaml.in/yaml/v3"
)

const (
	// 机场常把公告写成节点放进订阅，参与检测只会浪费时间并干扰选择
	defaultExclude = `实时负载|剩余|到期|官网|网址|套餐|防失联|超时|^-+$`

	defaultNinjaAddress = "http://127.0.0.1:9190"
	defaultNinjaAdapter = "ninja-tun"

	defaultServiceName = "global"
	configFileName     = "config.yaml"
	coreFileName       = "mihomo.exe"
)

type Settings struct {
	// ConfigPath 是配置文件的绝对路径，没有配置文件时为空
	ConfigPath    string   `yaml:"-"`
	ListenPort    int      `yaml:"listen_port"`
	WebPort       int      `yaml:"web_port"`
	TrayIcon      bool     `yaml:"tray_icon"`
	DataDir       string   `yaml:"data_dir"`
	InterfaceName string   `yaml:"interface_name"`
	DirectDNS     []string `yaml:"direct_dns"`
	ChinaDirect   bool     `yaml:"china_direct"`
	// ForeignDNSViaProxy 只在 ChinaDirect 开启时有作用，关闭时本机不需要查询国外域名
	ForeignDNSViaProxy bool              `yaml:"foreign_dns_via_proxy"`
	ProbeSlots         int               `yaml:"probe_slots"`
	Tun                TunSettings       `yaml:"tun"`
	Core               CoreSettings      `yaml:"core"`
	Sources            []SourceSettings  `yaml:"sources"`
	Services           []ServiceSettings `yaml:"services"`
}

// Load 读取并校验配置文件，其中的相对路径以配置文件所在目录为准。
func Load(path string) (*Settings, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	return Parse(content, path)
}

// Parse 和 Load 一样，只是内容还没有写进 path 指向的文件。
func Parse(content []byte, path string) (*Settings, error) {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve settings path: %w", err)
	}
	loaded, err := parse(content, filepath.Dir(absolutePath))
	if err != nil {
		return nil, err
	}
	loaded.ConfigPath = absolutePath
	return loaded, nil
}

// Default 返回没有配置文件时使用的设置，来源由用户在页面上添加，运行数据放在程序旁边。
func Default() (*Settings, error) {
	directory, err := programDirectory()
	if err != nil {
		return nil, err
	}
	return parse(nil, directory)
}

// BesideProgram 返回程序旁边的配置文件，不检查它是否存在。
func BesideProgram() (string, error) {
	directory, err := programDirectory()
	return filepath.Join(directory, configFileName), err
}

func programDirectory() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate this program: %w", err)
	}
	return filepath.Dir(executable), nil
}

func parse(content []byte, baseDir string) (*Settings, error) {
	loaded := Settings{ListenPort: 17900, WebPort: 17901, TrayIcon: true, DataDir: "data", ChinaDirect: true, ForeignDNSViaProxy: true, ProbeSlots: 6, Tun: TunSettings{StrictRoute: true}}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&loaded); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	if err := loaded.applyDefaults(baseDir); err != nil {
		return nil, err
	}
	if err := loaded.Validate(); err != nil {
		return nil, err
	}
	return &loaded, nil
}

func (settings *Settings) applyDefaults(baseDir string) error {
	settings.DataDir = resolvePath(baseDir, settings.DataDir)
	settings.Core.Path = resolvePath(baseDir, settings.Core.Path)
	if settings.Core.Path == "" {
		directory, err := programDirectory()
		if err != nil {
			return err
		}
		settings.Core.Path = filepath.Join(directory, coreFileName)
	}
	if len(settings.Services) == 0 {
		settings.Services = []ServiceSettings{settings.defaultService()}
	}
	for i := range settings.Sources {
		source := &settings.Sources[i]
		source.Path = resolvePath(baseDir, source.Path)
		source.Launch.Command = resolvePath(baseDir, source.Launch.Command)
		if source.HasNodes() && source.Exclude == "" {
			source.Exclude = defaultExclude
		}
		if source.Client == ClientNinja {
			source.ClientAddress = cmp.Or(source.ClientAddress, defaultNinjaAddress)
			source.TunAdapter = cmp.Or(source.TunAdapter, defaultNinjaAdapter)
			if source.Launch.Command != "" && source.Launch.Arguments == nil {
				source.Launch.Arguments = ninjaArguments(source.ClientAddress)
			}
		}
		if source.Client == ClientNinja2 {
			source.ClientAddress = cmp.Or(source.ClientAddress, "http://127.0.0.1:29799")
			source.Endpoint = cmp.Or(source.Endpoint, "socks5://127.0.0.1:28797")
		}
	}
	for i := range settings.Services {
		if settings.Services[i].Policy == "" {
			settings.Services[i].Policy = PolicyPreferOrder
		}
	}
	return nil
}

// defaultService 接收全部流量，按配置里的顺序使用全部来源。
func (settings *Settings) defaultService() ServiceSettings {
	service := ServiceSettings{Name: defaultServiceName, Match: []string{DefaultMatch}}
	for _, source := range settings.Sources {
		service.Outlets = append(service.Outlets, source.Name)
	}
	return service
}

// ninjaArguments 让 Ninja 以后台方式运行，没有窗口和托盘图标。
func ninjaArguments(clientAddress string) []string {
	address, err := ParseEndpoint(clientAddress)
	if err != nil {
		return nil
	}
	return []string{"--mode=webui", "--listen", "127.0.0.1", "--port", strconv.Itoa(address.Port)}
}

func resolvePath(baseDir, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(baseDir, path)
}
