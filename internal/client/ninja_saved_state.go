package client

// ninjaSavedState 是 Ninja 设置里与启动有关的部分，它启动时按这些设置恢复到上次的状态。
type ninjaSavedState struct {
	StartsKernel   bool `json:"auto_start_kernel"`
	UsesTun        bool `json:"tun_mode"`
	OpensNodePorts bool `json:"connector_enabled"`
}
