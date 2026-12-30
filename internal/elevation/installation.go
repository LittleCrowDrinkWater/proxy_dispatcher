package elevation

import (
	"os"
	"path/filepath"
)

const (
	// HostSubcommand 由计划任务使用，后面是数据目录
	HostSubcommand = "core_host"
	// InstallSubcommand 由主程序在取得授权后使用，后面依次是数据目录、mihomo 的位置和用户标识
	InstallSubcommand = "install_tun"
	// UninstallSubcommand 供用户使用，删除计划任务和安装的文件
	UninstallSubcommand = "uninstall_tun"

	hostFileName     = "proxy_dispatcher_core_host.exe"
	coreFileName     = "mihomo.exe"
	manifestFileName = "installed.json"
)

// Installation 是以管理员权限运行 mihomo 所需的文件和计划任务。
//
// 文件放在只有管理员能改动的目录里。计划任务启动它们时不再询问，如果普通程序能替换它们，就等于能随意获得管理员权限。
type Installation struct {
	directory string
	dataDir   string
	corePath  string
}

func HostLogPath(dataDir string) string {
	return filepath.Join(dataDir, "core_host.log")
}

func installLogPath(dataDir string) string {
	return filepath.Join(dataDir, "install_tun.log")
}

// InstalledCorePath 返回宿主进程要启动的 mihomo，它和宿主放在一起。
func InstalledCorePath() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(executable), coreFileName), nil
}

func (installation Installation) IsSupported() bool {
	return installation.directory != ""
}

// IsUsable 表示不需要再次授权就能启动。mihomo 有更新时仍然可用，只是继续使用安装时的版本。
func (installation Installation) IsUsable() bool {
	installed, err := loadManifest(installation.path(manifestFileName))
	if err != nil || installed.HostVersion != hostVersion || installed.DataDir != installation.dataDir {
		return false
	}
	for _, name := range []string{hostFileName, coreFileName} {
		if _, err := os.Stat(installation.path(name)); err != nil {
			return false
		}
	}
	return true
}

// isCurrent 在可用的基础上，还要求安装的 mihomo 与配置里的相同。
func (installation Installation) isCurrent() bool {
	if !installation.IsUsable() {
		return false
	}
	installed, err := loadManifest(installation.path(manifestFileName))
	if err != nil {
		return false
	}
	digest, err := digestOf(installation.corePath)
	return err == nil && digest == installed.CoreDigest
}

func (installation Installation) path(name string) string {
	return filepath.Join(installation.directory, name)
}
