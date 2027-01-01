package web

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strconv"
	"time"

	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/scope"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/transfer"
)

// 页面只使用自带的文件，不加载任何外部资源。换了页面端口之后，要等本机的新地址能打开再跳转，所以允许连接本机的其他端口
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self' http://127.0.0.1:*; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// 粘贴的节点链接可能有几百条
const requestLimit = 1 << 20

// 导出的设置可能带有几份完整的订阅文件
const transferLimit = 32 << 20

//go:embed static
var staticFiles embed.FS

// NewServer 创建本地网页，调用方负责监听 127.0.0.1。
func NewServer(port int, backend Backend) (*http.Server, error) {
	files, err := fs.Sub(staticFiles, "static")
	if err != nil {
		return nil, err
	}
	routes := http.NewServeMux()
	routes.Handle("GET /", serveStaticFiles(files))
	addReadingRoutes(routes, backend)
	addChangingRoutes(routes, backend)
	return &http.Server{Handler: protect(port, http.NewCrossOriginProtection().Handler(routes)), ReadHeaderTimeout: 5 * time.Second}, nil
}

func addReadingRoutes(routes *http.ServeMux, backend Backend) {
	routes.HandleFunc("GET /api/status", func(writer http.ResponseWriter, _ *http.Request) {
		answerWith(writer, backend.Snapshot(), nil)
	})
	routes.HandleFunc("GET /api/traffic", func(writer http.ResponseWriter, _ *http.Request) {
		answerWith(writer, backend.Traffic(), nil)
	})
	routes.HandleFunc("GET /api/logs", func(writer http.ResponseWriter, request *http.Request) {
		// 没有填写或格式不对时从头开始
		after, _ := strconv.ParseInt(request.URL.Query().Get("after"), 10, 64)
		answerWith(writer, backend.Logs(after), nil)
	})
	routes.HandleFunc("GET /api/connections", func(writer http.ResponseWriter, request *http.Request) {
		connections, err := backend.Connections(request.Context())
		answerWith(writer, connections, err)
	})
	routes.HandleFunc("GET /api/rules", func(writer http.ResponseWriter, request *http.Request) {
		rules, err := backend.Rules(request.Context())
		answerWith(writer, rules, err)
	})
	routes.HandleFunc("GET /api/page_rules", func(writer http.ResponseWriter, _ *http.Request) {
		rules, err := backend.PageRules()
		answerWith(writer, rules, err)
	})
	routes.HandleFunc("GET /api/service_settings", func(writer http.ResponseWriter, _ *http.Request) {
		services, err := backend.ServiceSettings()
		answerWith(writer, services, err)
	})
	routes.HandleFunc("GET /api/preferences", func(writer http.ResponseWriter, _ *http.Request) {
		preferences, err := backend.Preferences()
		answerWith(writer, preferences, err)
	})
	routes.HandleFunc("GET /api/program", func(writer http.ResponseWriter, _ *http.Request) {
		program, err := backend.Program()
		answerWith(writer, program, err)
	})
	routes.HandleFunc("GET /api/browser_protection", func(writer http.ResponseWriter, _ *http.Request) {
		state, err := backend.BrowserProtection()
		answerWith(writer, map[string]status.BrowserProtection{"state": state}, err)
	})
}

// addChangingRoutes 登记会产生影响的操作，它们都不能使用 GET：跨站检查不拦 GET 请求。
func addChangingRoutes(routes *http.ServeMux, backend Backend) {
	routes.HandleFunc("PUT /api/services/{service}/outlet", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Outlet string `json:"outlet"`
		}
		if decode(writer, request, &body) {
			answer(writer, backend.SelectOutlet(request.Context(), request.PathValue("service"), body.Outlet))
		}
	})
	routes.HandleFunc("DELETE /api/services/{service}/outlet", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.ReleaseOutlet(request.Context(), request.PathValue("service")))
	})
	routes.HandleFunc("PUT /api/autostart", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			IsOn bool `json:"is_on"`
		}
		if decode(writer, request, &body) {
			answer(writer, backend.SetAutostart(body.IsOn))
		}
	})
	routes.HandleFunc("PUT /api/browser_protection", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			IsOn bool `json:"is_on"`
		}
		if decode(writer, request, &body) {
			answer(writer, backend.SetBrowserProtection(body.IsOn))
		}
	})
	routes.HandleFunc("POST /api/privacy_check", func(writer http.ResponseWriter, request *http.Request) {
		report, err := backend.CheckPrivacy(request.Context())
		answerWith(writer, report, err)
	})
	routes.HandleFunc("POST /api/address_regions", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Addresses []string `json:"addresses"`
		}
		if decode(writer, request, &body) {
			regions, err := backend.DescribeAddresses(body.Addresses)
			answerWith(writer, regions, err)
		}
	})
	// 查询会访问 GitHub，所以也不用 GET
	routes.HandleFunc("POST /api/latest_release", func(writer http.ResponseWriter, request *http.Request) {
		release, err := backend.LatestRelease(request.Context())
		answerWith(writer, release, err)
	})
	routes.HandleFunc("POST /api/update", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Version string `json:"version"`
		}
		if decode(writer, request, &body) {
			answer(writer, backend.StartUpdate(body.Version))
		}
	})
	routes.HandleFunc("POST /api/exit", func(writer http.ResponseWriter, _ *http.Request) {
		backend.Exit()
		answer(writer, nil)
	})
	routes.HandleFunc("POST /api/speed", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Outlet string `json:"outlet"`
		}
		if decode(writer, request, &body) {
			answer(writer, backend.MeasureSpeed(request.Context(), body.Outlet))
		}
	})
	routes.HandleFunc("PUT /api/source_order", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Sources []string `json:"sources"`
		}
		if decode(writer, request, &body) {
			answer(writer, backend.SetSourceOrder(request.Context(), body.Sources))
		}
	})
	routes.HandleFunc("PUT /api/sources/{source}", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Kind     settings.SourceKind `json:"kind"`
			Value    string              `json:"value"`
			Services []string            `json:"services"`
		}
		if decode(writer, request, &body) {
			added := settings.AddedSource{Name: request.PathValue("source"), Kind: body.Kind, Value: body.Value}
			answer(writer, backend.AddSource(request.Context(), added, body.Services))
		}
	})
	routes.HandleFunc("PUT /api/sources/{source}/value", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Value string `json:"value"`
		}
		if decode(writer, request, &body) {
			answer(writer, backend.ChangeSource(request.Context(), request.PathValue("source"), body.Value))
		}
	})
	routes.HandleFunc("POST /api/sources/{source}/update", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.UpdateSource(request.Context(), request.PathValue("source")))
	})
	routes.HandleFunc("DELETE /api/sources/{source}", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.DeleteSource(request.Context(), request.PathValue("source")))
	})
	routes.HandleFunc("PUT /api/page_rules", func(writer http.ResponseWriter, request *http.Request) {
		var rule routing.Rule
		if decode(writer, request, &rule) {
			answer(writer, backend.SavePageRule(request.Context(), rule))
		}
	})
	// IP 段里有斜杠，所以取剩下的整段路径
	routes.HandleFunc("DELETE /api/page_rules/{kind}/{value...}", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.DeletePageRule(request.Context(), routing.Kind(request.PathValue("kind")), request.PathValue("value")))
	})
	routes.HandleFunc("DELETE /api/page_rules", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.DeletePageRules(request.Context()))
	})
	routes.HandleFunc("PUT /api/services/{service}/settings", func(writer http.ResponseWriter, request *http.Request) {
		var change scope.Change
		if decode(writer, request, &change) {
			answer(writer, backend.ChangeService(request.Context(), request.PathValue("service"), change))
		}
	})
	routes.HandleFunc("PUT /api/services/{service}/name", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if decode(writer, request, &body) {
			answer(writer, backend.RenameService(request.Context(), request.PathValue("service"), body.Name))
		}
	})
	routes.HandleFunc("PUT /api/services/{service}", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.AddService(request.Context(), request.PathValue("service")))
	})
	routes.HandleFunc("DELETE /api/services/{service}", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.DeleteService(request.Context(), request.PathValue("service")))
	})
	routes.HandleFunc("PUT /api/preferences", func(writer http.ResponseWriter, request *http.Request) {
		var values settings.Preferences
		if decode(writer, request, &values) {
			answer(writer, backend.SavePreferences(request.Context(), values))
		}
	})
	routes.HandleFunc("DELETE /api/preferences", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.ResetPreferences(request.Context()))
	})
	// 内容里有订阅地址，不能用 GET，否则会留在浏览器的历史记录里
	routes.HandleFunc("POST /api/configuration_export", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			ValidHours int `json:"valid_hours"`
		}
		if decode(writer, request, &body) {
			file, err := backend.ExportConfiguration(time.Duration(body.ValidHours) * time.Hour)
			answerWith(writer, file, err)
		}
	})
	routes.HandleFunc("POST /api/configuration_import", func(writer http.ResponseWriter, request *http.Request) {
		var file transfer.File
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, transferLimit)).Decode(&file); err != nil {
			answer(writer, settings.ProblemTransferInvalid)
			return
		}
		report, err := backend.ImportConfiguration(request.Context(), file)
		answerWith(writer, report, err)
	})
	routes.HandleFunc("PUT /api/system_proxy", changeSwitch(backend.SetSystemProxy))
	routes.HandleFunc("PUT /api/tun", changeSwitch(backend.SetTun))
	routes.HandleFunc("DELETE /api/connections", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.CloseConnections(request.Context()))
	})
	routes.HandleFunc("DELETE /api/connections/{id}", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.CloseConnection(request.Context(), request.PathValue("id")))
	})
	routes.HandleFunc("POST /api/check", func(writer http.ResponseWriter, request *http.Request) {
		answer(writer, backend.CheckNow(request.Context()))
	})
	routes.HandleFunc("POST /api/visits", func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Addresses []string `json:"addresses"`
		}
		if decode(writer, request, &body) {
			results, err := backend.VisitSites(request.Context(), body.Addresses)
			answerWith(writer, results, err)
		}
	})
}

func changeSwitch(change func(ctx context.Context, isOn bool) error) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			IsOn bool `json:"is_on"`
		}
		if decode(writer, request, &body) {
			answer(writer, change(request.Context(), body.IsOn))
		}
	}
}

// decode 在请求内容不合要求时直接应答，并返回假。
func decode(writer http.ResponseWriter, request *http.Request, body any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, requestLimit)).Decode(body); err != nil {
		http.Error(writer, "invalid request", http.StatusBadRequest)
		return false
	}
	return true
}

func answerWith(writer http.ResponseWriter, value any, err error) {
	if err != nil {
		answer(writer, err)
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(writer).Encode(value)
}

func answer(writer http.ResponseWriter, err error) {
	if problem, isRuleProblem := errors.AsType[routing.Problem](err); isRuleProblem {
		http.Error(writer, string(problem), http.StatusUnprocessableEntity)
		return
	}
	if problem, isServiceProblem := errors.AsType[scope.Problem](err); isServiceProblem {
		http.Error(writer, string(problem), http.StatusUnprocessableEntity)
		return
	}
	if problem, isSettingsProblem := errors.AsType[settings.Problem](err); isSettingsProblem {
		http.Error(writer, string(problem), http.StatusUnprocessableEntity)
		return
	}
	if problem, isUpdateProblem := errors.AsType[status.UpdateProblem](err); isUpdateProblem {
		http.Error(writer, string(problem), http.StatusUnprocessableEntity)
		return
	}
	switch {
	case err == nil:
		writer.WriteHeader(http.StatusNoContent)
	case errors.Is(err, status.ErrInvalidAddress):
		http.Error(writer, err.Error(), http.StatusBadRequest)
	case errors.Is(err, status.ErrUnknownService), errors.Is(err, status.ErrUnknownOutlet):
		http.Error(writer, err.Error(), http.StatusNotFound)
	case errors.Is(err, status.ErrSpeedUnknown):
		http.Error(writer, err.Error(), http.StatusBadGateway)
	case errors.Is(err, status.ErrElevationRefused):
		http.Error(writer, err.Error(), http.StatusForbidden)
	case errors.Is(err, status.ErrOutletNotAllowed), errors.Is(err, status.ErrTunConflict), errors.Is(err, status.ErrSourcesChanged):
		http.Error(writer, err.Error(), http.StatusConflict)
	case errors.Is(err, status.ErrRegionUnsupported):
		http.Error(writer, err.Error(), http.StatusUnavailableForLegalReasons)
	case errors.Is(err, status.ErrSystemProxyManaged):
		http.Error(writer, err.Error(), http.StatusLocked)
	case errors.Is(err, status.ErrNotReady):
		http.Error(writer, err.Error(), http.StatusServiceUnavailable)
	default:
		http.Error(writer, err.Error(), http.StatusInternalServerError)
	}
}

// protect 检查 Host，否则外部网站可以把自己的域名解析到 127.0.0.1，借浏览器读取本机的状态。
// 解析后的页面与本页面同源，跨站检查拦不住它，所以两种检查都需要。
func protect(port int, next http.Handler) http.Handler {
	allowedHosts := []string{"127.0.0.1:" + strconv.Itoa(port), "localhost:" + strconv.Itoa(port)}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !slices.Contains(allowedHosts, request.Host) {
			http.Error(writer, "unexpected host", http.StatusForbidden)
			return
		}
		header := writer.Header()
		header.Set("Content-Security-Policy", contentSecurityPolicy)
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Cache-Control", "no-store")
		next.ServeHTTP(writer, request)
	})
}
