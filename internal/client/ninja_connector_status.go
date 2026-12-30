package client

import (
	"errors"
	"fmt"
)

type ninjaConnectorStatus struct {
	Running   bool `json:"running"`
	Endpoints []struct {
		Name string `json:"name"`
		Port int    `json:"port"`
	} `json:"endpoints"`
}

func (status ninjaConnectorStatus) nodePorts() ([]NodePort, error) {
	if !status.Running {
		return nil, errors.New("ninja did not open per-node ports")
	}
	names := make(map[string]struct{}, len(status.Endpoints))
	ports := make([]NodePort, 0, len(status.Endpoints))
	for _, endpoint := range status.Endpoints {
		if endpoint.Name == "" || endpoint.Port < 1 || endpoint.Port > 65535 {
			return nil, errors.New("ninja returned an unexpected node list")
		}
		// mihomo 不接受重名节点，会拒绝整个列表
		name := endpoint.Name
		if _, exists := names[name]; exists {
			name = fmt.Sprintf("%s (%d)", name, endpoint.Port)
		}
		names[name] = struct{}{}
		ports = append(ports, NodePort{Name: name, Port: endpoint.Port})
	}
	if len(ports) == 0 {
		return nil, errors.New("ninja has no nodes")
	}
	return ports, nil
}
