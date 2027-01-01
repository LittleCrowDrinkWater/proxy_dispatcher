package status

// Update 是更新进行到了哪一步，以及上一次为什么没有成功。
type Update struct {
	Stage UpdateStage `json:"stage"`
	// Version 是要更新到的版本
	Version string `json:"version"`
	// Received 和 Total 是下载的字节数，还不知道大小时 Total 不大于零
	Received int64 `json:"received"`
	Total    int64 `json:"total"`
	// Problem 为空表示没有问题，Reason 是更详细的原因
	Problem UpdateProblem `json:"problem"`
	Reason  string        `json:"reason"`
}
