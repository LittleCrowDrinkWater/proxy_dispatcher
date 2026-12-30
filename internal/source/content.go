package source

// Content 是读取一次订阅得到的内容。
type Content struct {
	Nodes []byte
	// Usage 为空表示机场没有提供
	Usage *Usage
}
