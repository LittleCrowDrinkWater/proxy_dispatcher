package status

// Control 是直连对照的结果。
type Control struct {
	IsUsable     bool     `json:"is_usable"`
	OpenedSites  []string `json:"opened_sites"`
	BlockedSites []string `json:"blocked_sites"`
	ExitAddress  string   `json:"exit_address"`
}
