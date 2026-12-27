package http

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/native/stdlib/json"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

const (
	defaultTimeout   = 30 * time.Second
	maxResponseBytes = 64 << 20
	maxRedirects     = 10
)

func RegisterHttpPreload(v *vm.VM) {
	native.Preload(v, "http", newHttp)
}

func newHttp() *vm.Table {
	methods := native.NewMethods("http:")
	addRequests(methods, "http.", 1, func(opts *vm.Table) *session { return newSession(opts) })

	methods.Add("new_client", func(_ *vm.VM, args []vm.Value) []vm.Value {
		opts := native.OptTable("http.new_client", 1, args)
		s := newSession(opts)
		if opts != nil {
			s.baseURL, _ = opts.Get("base_url").(string)
			s.headers, _ = opts.Get("headers").(*vm.Table)
		}
		methods := native.NewMethods("client:")
		addRequests(methods, "client:", 2, func(*vm.Table) *session { return s })
		c, _ := methods.Object()
		return []vm.Value{c.Table}
	})

	methods.Add("encode_url", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{encodeQuery(vm.TableArg("http.encode_url", 1, args))}
	})

	mod := methods.Module("0.1.0").Table
	for name, method := range map[string]string{
		"MethodGet": http.MethodGet, "MethodPost": http.MethodPost, "MethodPut": http.MethodPut,
		"MethodPatch": http.MethodPatch, "MethodDelete": http.MethodDelete, "MethodHead": http.MethodHead,
		"MethodOptions": http.MethodOptions, "MethodTrace": http.MethodTrace,
	} {
		mod.Set(name, method)
	}
	return mod
}

// session is what a client's requests share; the module-level functions make
// a fresh one per call.
type session struct {
	client  *http.Client
	baseURL string
	headers *vm.Table
}

func newSession(opts *vm.Table) *session {
	s := &session{client: &http.Client{Timeout: defaultTimeout, CheckRedirect: checkRedirect}}
	if opts == nil {
		return s
	}
	if secs, ok := opts.Get("timeout").(int64); ok && secs > 0 {
		s.client.Timeout = native.Duration(float64(secs), time.Second)
	} else if secs, ok := opts.Get("timeout").(float64); ok && secs > 0 {
		s.client.Timeout = native.Duration(secs, time.Second)
	}
	if follow, ok := opts.Get("follow_redirects").(bool); ok && !follow {
		s.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return s
}

// addRequests adds get, post, ... and request. first is the position of the
// URL argument, which follows self on a client.
func addRequests(methods native.Methods, prefix string, first int, sessionFor func(opts *vm.Table) *session) {
	checkSelf := func(site string, args []vm.Value) {
		if first == 2 {
			vm.TableArg(site, 1, args)
		}
	}
	add := func(name string, hasBody bool) {
		site := prefix + name
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			checkSelf(site, args)
			rawURL := vm.StringArg(site, first, args)
			body, optsAt := "", first+1
			if hasBody {
				if len(args) >= optsAt && args[optsAt-1] != nil {
					s, ok := args[optsAt-1].(string)
					if !ok {
						panic(vm.Errorf("bad argument #%d to '%s' (string or nil expected, got %s)", optsAt, site, vm.TypeName(args[optsAt-1])))
					}
					body = s
				}
				optsAt++
			}
			opts := native.OptTable(site, optsAt, args)
			return []vm.Value{sessionFor(opts).do(strings.ToUpper(name), rawURL, body, opts)}
		})
	}
	for _, name := range []string{"get", "delete", "head", "options"} {
		add(name, false)
	}
	for _, name := range []string{"post", "put", "patch"} {
		add(name, true)
	}

	methods.Add("request", func(_ *vm.VM, args []vm.Value) []vm.Value {
		site := prefix + "request"
		checkSelf(site, args)
		opts := vm.TableArg(site, first, args)
		method, _ := opts.Get("method").(string)
		if method == "" {
			method = http.MethodGet
		}
		rawURL, _ := opts.Get("url").(string)
		if rawURL == "" {
			panic(vm.Errorf("%s: 'url' is required", site))
		}
		return []vm.Value{sessionFor(opts).do(method, rawURL, "", opts)}
	})
}

func (s *session) do(method, rawURL, body string, opts *vm.Table) *vm.Table {
	site := "http." + strings.ToLower(method)
	if opts == nil {
		opts = vm.NewTable(0, 0)
	}
	rawURL = joinURL(s.baseURL, rawURL)
	if q, ok := opts.Get("query").(*vm.Table); ok {
		if qs := encodeQuery(q); qs != "" {
			sep := "?"
			if strings.Contains(rawURL, "?") {
				sep = "&"
			}
			rawURL += sep + qs
		}
	}
	if body == "" {
		body, _ = opts.Get("body").(string)
	}
	autoType := ""
	if body == "" {
		if j := opts.Get("json"); j != nil {
			body, autoType = json.Encode(site, j, ""), "application/json"
		} else if f, ok := opts.Get("form").(*vm.Table); ok {
			body, autoType = encodeQuery(f), "application/x-www-form-urlencoded"
		}
	}

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, rawURL, reader)
	if err != nil {
		panic(vm.Errorf("%s: %s", site, err.Error()))
	}

	if s.headers != nil {
		applyHeaders(req, s.headers)
		// The defaults were meant for base_url: an absolute URL elsewhere must
		// not receive its credentials.
		if base, err := url.Parse(s.baseURL); s.baseURL != "" && (err != nil || !keepsCredentials(base, req.URL)) {
			dropCredentials(req)
		}
	}
	if h, ok := opts.Get("headers").(*vm.Table); ok {
		applyHeaders(req, h)
	}
	if u, ok := opts.Get("username").(string); ok && u != "" {
		pw, _ := opts.Get("password").(string)
		req.SetBasicAuth(u, pw)
	}
	if autoType != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", autoType)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		panic(vm.Errorf("%s: %s", site, err.Error()))
	}
	defer resp.Body.Close()
	return responseTable(site, resp)
}

func responseTable(site string, resp *http.Response) *vm.Table {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		panic(vm.Errorf("%s: reading response body: %s", site, err.Error()))
	}
	if len(body) > maxResponseBytes {
		panic(vm.Errorf("%s: response body exceeds %d bytes", site, int64(maxResponseBytes)))
	}

	headers := vm.NewTable(0, len(resp.Header))
	rawHeaders := vm.NewTable(0, len(resp.Header))
	for k, vs := range resp.Header {
		headers.Set(k, strings.Join(vs, ", "))
		list := vm.NewTable(len(vs), 0)
		for _, one := range vs {
			list.Append(one)
		}
		rawHeaders.Set(k, list)
	}

	r := vm.NewTable(0, 7)
	r.Set("status", int64(resp.StatusCode))
	r.Set("status_text", resp.Status)
	r.Set("body", string(body))
	r.Set("ok", resp.StatusCode >= 200 && resp.StatusCode < 300)
	r.Set("headers", headers)
	r.Set("headers_raw", rawHeaders)
	r.Set("url", resp.Request.URL.String())
	return r
}

// checkRedirect is net/http's default policy, except that credentials also do
// not follow a redirect to another port or down from https to http: net/http
// compares host names only.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("stopped after 10 redirects")
	}
	for _, hop := range slices.Concat(via[1:], []*http.Request{req}) {
		if !keepsCredentials(via[0].URL, hop.URL) {
			dropCredentials(req)
			break
		}
	}
	return nil
}

func dropCredentials(req *http.Request) {
	for _, name := range []string{"Authorization", "Cookie", "Proxy-Authorization"} {
		req.Header.Del(name)
	}
}

func keepsCredentials(from, to *url.URL) bool {
	if !strings.EqualFold(from.Hostname(), to.Hostname()) {
		return false
	}
	upgrade := from.Scheme == "http" && to.Scheme == "https" && port(from) == "80" && port(to) == "443"
	return upgrade || from.Scheme == to.Scheme && port(from) == port(to)
}

func port(u *url.URL) string {
	switch {
	case u.Port() != "":
		return u.Port()
	case u.Scheme == "https":
		return "443"
	}
	return "80"
}

func applyHeaders(req *http.Request, h *vm.Table) {
	native.Each(h, func(k, v vm.Value) {
		name, isName := k.(string)
		value, isText := scalarText(v)
		switch {
		case !isName || !isText:
		case strings.EqualFold(name, "Host"): // net/http ignores it in Header
			req.Host = value
		default:
			req.Header.Set(name, value)
		}
	})
}

func scalarText(v vm.Value) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case int64:
		return strconv.FormatInt(x, 10), true
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64), true
	case bool:
		return strconv.FormatBool(x), true
	}
	return "", false
}

func encodeQuery(t *vm.Table) string {
	values := url.Values{}
	native.Each(t, func(k, v vm.Value) {
		name, ok := k.(string)
		if !ok {
			return
		}
		add := func(v vm.Value) {
			if s, ok := scalarText(v); ok {
				values.Add(name, s)
			}
		}
		if list, ok := v.(*vm.Table); ok {
			for i := int64(1); i <= list.Len(); i++ {
				add(list.Get(i))
			}
			return
		}
		add(v)
	})
	return values.Encode()
}

func joinURL(base, path string) string {
	lower := strings.ToLower(path)
	if base == "" || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return path
	}
	if path == "" {
		return base
	}
	return strings.TrimSuffix(base, "/") + "/" + strings.TrimPrefix(path, "/")
}
