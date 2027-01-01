package settings

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"proxy_dispatcher/internal/outlet"
)

var (
	namePattern        = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	serviceNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]+( [A-Za-z0-9_]+)*$`)
	domainPattern      = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

	// 这些名称已被 mihomo 或本程序占用，重名会让切换作用到错误的对象上
	reservedNames    = []string{"direct", "reject", "default", "global", "pass", "compatible"}
	reservedPrefixes = []string{"service_", "probe_slot_"}
)

// Validate 一次返回全部问题，方便用户集中修改。
func (settings *Settings) Validate() error {
	var problems []error
	if settings.ListenPort < 1 || settings.ListenPort > 65535 {
		problems = append(problems, errors.New("listen_port must be between 1 and 65535"))
	}
	if settings.WebPort < 0 || settings.WebPort > 65535 || settings.WebPort == settings.ListenPort {
		problems = append(problems, errors.New("web_port must be 0 or an unused port different from listen_port"))
	}
	if settings.ProbeSlots < 1 || settings.ProbeSlots > 32 {
		problems = append(problems, errors.New("probe_slots must be between 1 and 32"))
	}
	problems = append(problems, settings.validateSources()...)
	problems = append(problems, settings.validateServices()...)
	return errors.Join(problems...)
}

func (settings *Settings) validateSources() []error {
	var problems []error
	names := make(map[string]struct{})
	for _, source := range settings.Sources {
		report := func(err error) { problems = append(problems, fmt.Errorf("source %q: %w", source.Name, err)) }
		if err := validateSourceName(source.Name); err != nil {
			report(err)
		}
		if _, exists := names[source.Name]; exists {
			report(errors.New("name is used more than once"))
		}
		names[source.Name] = struct{}{}
		switch source.Type {
		case SourceTypeSubscription:
			if err := validateSubscription(source); err != nil {
				report(err)
			}
		case SourceTypeLocalProxy:
			if err := settings.validateLocalProxy(source); err != nil {
				report(err)
			}
		default:
			report(fmt.Errorf("unknown type %q", source.Type))
		}
	}
	return problems
}

func validateSourceName(name string) error {
	if !namePattern.MatchString(name) {
		return errors.New("name may only contain letters, digits and underscores")
	}
	lowered := strings.ToLower(name)
	if slices.Contains(reservedNames, lowered) || slices.ContainsFunc(reservedPrefixes, func(prefix string) bool { return strings.HasPrefix(lowered, prefix) }) {
		return errors.New("name is reserved")
	}
	return nil
}

func validateSubscription(source SourceSettings) error {
	provided := 0
	for _, present := range []bool{source.URL != "", source.Path != "", len(source.Links) > 0} {
		if present {
			provided++
		}
	}
	if provided != 1 {
		return errors.New("exactly one of url, path and links is required")
	}
	if source.URL != "" {
		// 订阅地址等同于密码，错误信息里不能带出原文
		if parsed, err := url.Parse(source.URL); err != nil || !isWebAddress(parsed) {
			return errors.New("url must be a valid http or https address")
		}
	}
	return validateExclude(source.Exclude)
}

func isWebAddress(address *url.URL) bool {
	return address.Host != "" && (address.Scheme == "http" || address.Scheme == "https")
}

func validateExclude(pattern string) error {
	if _, err := regexp.Compile(pattern); err != nil {
		return fmt.Errorf("exclude: %w", err)
	}
	return nil
}

func (settings *Settings) validateLocalProxy(source SourceSettings) error {
	endpoint, err := ParseEndpoint(source.Endpoint)
	if err != nil {
		return err
	}
	if endpoint.IsLoopback() && endpoint.Port == settings.ListenPort {
		return errors.New("endpoint points back to listen_port and would create a loop")
	}
	for _, process := range source.BypassProcesses {
		if process == "" || strings.ContainsAny(process, ",/\\") {
			return errors.New("bypass_processes must contain plain executable names")
		}
	}
	if source.Launch.Command == "" && len(source.Launch.Arguments) > 0 {
		return errors.New("launch.command is required")
	}
	if source.Launch.Command != "" && !endpoint.IsLoopback() {
		return errors.New("launch requires endpoint to be on this computer")
	}
	if source.Client == "" {
		return nil
	}
	if source.Client != ClientNinja && source.Client != ClientNinja2 {
		return fmt.Errorf("unknown client %q", source.Client)
	}
	// 节点端口只开放在本机，远程客户端即使列出节点也连不上
	address, err := ParseEndpoint(source.ClientAddress)
	if err != nil || address.Scheme != "http" || !address.IsLoopback() || !endpoint.IsLoopback() {
		return errors.New("client requires client_address and endpoint to be on this computer, client_address must start with http://")
	}
	if source.Client == ClientNinja2 {
		if source.ClientAddress != fmt.Sprintf("http://127.0.0.1:%d", address.Port) {
			return errors.New("Ninja 2 client_address must be http://127.0.0.1:<port>")
		}
		if address.Port == endpoint.Port || address.Port == settings.ListenPort || address.Port == settings.WebPort || endpoint.Port == settings.WebPort {
			return errors.New("Ninja 2 requires separate controller, proxy and dispatcher ports")
		}
		for _, port := range []int{address.Port, endpoint.Port, settings.ListenPort, settings.WebPort} {
			if isNinja2Port(port) {
				return errors.New("ports 28651-28778 are reserved for Ninja 2 nodes")
			}
		}
	}
	return validateExclude(source.Exclude)
}

func IsSourceName(name string) bool {
	return validateSourceName(name) == nil
}

func IsServiceName(name string) bool {
	return serviceNamePattern.MatchString(name)
}

func (settings *Settings) validateServices() []error {
	var problems []error
	names := make(map[string]struct{})
	domains := make(map[string]string)
	defaultCount := 0
	for _, service := range settings.Services {
		report := func(err error) { problems = append(problems, fmt.Errorf("service %q: %w", service.Name, err)) }
		if !IsServiceName(service.Name) {
			report(errors.New("use letters, digits and underscores with single spaces between words"))
		}
		if _, exists := names[service.Name]; exists {
			report(errors.New("name is used more than once"))
		}
		names[service.Name] = struct{}{}
		if service.IsDefault() {
			defaultCount++
		}
		if len(service.Match) == 0 {
			report(errors.New("match is required"))
		}
		for _, domain := range service.Domains() {
			if !domainPattern.MatchString(domain) {
				report(fmt.Errorf("match %q is not a lowercase domain name", domain))
			}
			if owner, exists := domains[domain]; exists {
				report(fmt.Errorf("match %q is already used by service %q", domain, owner))
			}
			domains[domain] = service.Name
		}
		if !service.Policy.IsKnown() {
			report(fmt.Errorf("unknown policy %q", service.Policy))
		}
		if err := settings.validateOutlets(service); err != nil {
			report(err)
		}
	}
	if defaultCount != 1 {
		problems = append(problems, fmt.Errorf("exactly one service must match %q, found %d", DefaultMatch, defaultCount))
	}
	return problems
}

func (settings *Settings) validateOutlets(service ServiceSettings) error {
	// 来源可以全部在页面上添加，这时配置里没有可写的出口
	if len(service.Outlets) == 0 && len(settings.Sources) > 0 {
		return errors.New("outlets is required")
	}
	selectors, err := service.Selectors()
	if err != nil {
		return err
	}
	manualSelectors, err := service.ManualSelectors()
	if err != nil {
		return fmt.Errorf("manual_only: %w", err)
	}
	for _, selector := range slices.Concat(selectors, manualSelectors) {
		if selector.Source == outlet.DirectName {
			if selector.Pattern != nil {
				return errors.New("outlet direct does not accept a pattern")
			}
			continue
		}
		index := slices.IndexFunc(settings.Sources, func(source SourceSettings) bool { return source.Name == selector.Source })
		if index < 0 {
			return fmt.Errorf("outlet refers to unknown source %q", selector.Source)
		}
		if selector.Pattern != nil && !settings.Sources[index].HasNodes() {
			return fmt.Errorf("outlet pattern needs a source with nodes, %q has none", selector.Source)
		}
	}
	return nil
}
