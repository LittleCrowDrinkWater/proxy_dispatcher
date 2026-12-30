package settings

// TunSettings 只包含 TUN 的选项，是否打开由用户在页面上决定。
type TunSettings struct {
	StrictRoute bool `yaml:"strict_route"`
}
