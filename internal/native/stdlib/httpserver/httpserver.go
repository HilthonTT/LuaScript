package httpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

const (
	maxBodyBytes = 8 << 20

	jobChBuffer = 64

	stopGraceTimeout = 5 * time.Second
)

func RegisterHTTPServerPreload(v *vm.VM) {
	native.Preload(v, "httpserver", func() *vm.Table {
		methods := native.NewMethods("httpserver:")
		methods.Add("new", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{newServer()} })
		return methods.Module("0.1.0").Table
	})
}

type job struct {
	route string
	req   *vm.Table
	reply chan resp
}

type resp struct {
	status  int
	body    string
	headers map[string]string
}

func newServer() *vm.Table {
	routes := map[string]vm.Value{}
	var notFound vm.Value
	var stop func()

	methods := native.NewMethods("server:")
	methods.Method("route", func(_ *vm.VM, a []vm.Value) []vm.Value {
		method := vm.StringArg("server:route", 2, a)
		path := vm.StringArg("server:route", 3, a)
		routes[strings.ToUpper(method)+" "+path] = native.FuncArg("server:route", 4, a)
		return nil
	})
	for _, verb := range []string{"get", "post", "put", "patch", "delete", "head", "options"} {
		site := "server:" + verb
		methods.Method(verb, func(_ *vm.VM, a []vm.Value) []vm.Value {
			path := vm.StringArg(site, 2, a)
			routes[strings.ToUpper(verb)+" "+path] = native.FuncArg(site, 3, a)
			return nil
		})
	}
	methods.Method("set_not_found", func(_ *vm.VM, a []vm.Value) []vm.Value {
		notFound = native.FuncArg("server:set_not_found", 2, a)
		return nil
	})

	methods.Method("listen", func(machine *vm.VM, a []vm.Value) []vm.Value {
		addr := vm.StringArg("server:listen", 2, a)
		jobs := make(chan job, jobChBuffer)
		done := make(chan struct{}) // closed once nothing serves jobs any more
		defer close(done)

		srv := &http.Server{
			Addr:              addr,
			Handler:           handler(jobs, done),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
		stopped := make(chan struct{})
		var once sync.Once
		stop = func() {
			once.Do(func() {
				go func() {
					defer close(stopped)
					ctx, cancel := context.WithTimeout(context.Background(), stopGraceTimeout)
					defer cancel()
					if srv.Shutdown(ctx) != nil {
						srv.Close()
					}
				}()
			})
		}

		errs := make(chan error, 1)
		go func() { errs <- srv.ListenAndServe() }()
		for {
			select {
			case err := <-errs:
				// ErrServerClosed arrives as soon as :stop() begins; requests
				// already accepted still need this goroutine to answer them.
				if !errors.Is(err, http.ErrServerClosed) {
					panic(vm.Errorf("server:listen: %s", err.Error()))
				}
			case <-stopped:
				return nil
			case j := <-jobs:
				j.reply <- dispatch(machine, routes[j.route], notFound, j.req)
			}
		}
	})

	methods.Method("stop", func(*vm.VM, []vm.Value) []vm.Value {
		if stop != nil {
			stop()
		}
		return nil
	})

	o, _ := methods.Object()
	return o.Table
}

// handler hands each request to the VM goroutine and waits for its reply.
func handler(jobs chan<- job, done <-chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "bad request body", http.StatusBadRequest)
			}
			return
		}
		j := job{route: r.Method + " " + r.URL.Path, req: buildRequest(r, string(body)), reply: make(chan resp, 1)}
		var res resp
		select {
		case jobs <- j:
		case <-done:
		}
		select {
		case res = <-j.reply:
		case <-done:
			http.Error(w, "server is stopping", http.StatusServiceUnavailable)
			return
		}
		for k, v := range res.headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(res.status)
		io.WriteString(w, res.body)
	}
}

func textResponse(status int, body string) resp {
	return resp{status: status, body: body, headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"}}
}

func dispatch(machine *vm.VM, handler, notFound vm.Value, req *vm.Table) resp {
	if handler == nil {
		if notFound == nil {
			return textResponse(http.StatusNotFound, "404 page not found\n")
		}
		handler = notFound
	}
	results, errVal, failed := machine.SafeCall(handler, []vm.Value{req})
	if failed {
		// The message names script paths and values: it is for the operator,
		// not for whoever sent the request.
		fmt.Fprintf(os.Stderr, "httpserver: handler failed: %s\n", vm.ToString(errVal))
		return textResponse(http.StatusInternalServerError, "500 internal server error\n")
	}
	if len(results) == 0 {
		return normalize(nil)
	}
	return normalize(results[0])
}

func normalize(result vm.Value) resp {
	switch v := result.(type) {
	case nil:
		return resp{status: http.StatusOK}
	case string:
		return textResponse(http.StatusOK, v)
	case *vm.Table:
		out := resp{status: http.StatusOK, headers: map[string]string{}}
		if raw := v.Get("status"); raw != nil {
			// net/http panics on a status outside 100..999, which drops the
			// connection with no response; report the handler bug instead.
			s, ok := vm.ToInteger(raw)
			if !ok || s < 100 || s > 999 {
				return textResponse(http.StatusInternalServerError,
					fmt.Sprintf("server handler returned invalid status %s\n", vm.ToString(raw)))
			}
			out.status = int(s)
		}
		out.body, _ = scalarText(v.Get("body"))
		if h, ok := v.Get("headers").(*vm.Table); ok {
			native.Each(h, func(k, hv vm.Value) {
				name, isName := k.(string)
				if value, ok := scalarText(hv); ok && isName {
					out.headers[name] = value
				}
			})
		}
		return out
	}
	return textResponse(http.StatusInternalServerError,
		fmt.Sprintf("server handler must return a string or table, got %s\n", vm.TypeName(result)))
}

func scalarText(v vm.Value) (string, bool) {
	switch v.(type) {
	case string, int64, float64:
		return vm.ToString(v), true
	}
	return "", false
}

func buildRequest(r *http.Request, body string) *vm.Table {
	t := vm.NewTable(0, 7)
	t.Set("method", r.Method)
	t.Set("path", r.URL.Path)
	t.Set("query", r.URL.RawQuery)
	t.Set("body", body)
	t.Set("host", r.Host)
	t.Set("remote_addr", r.RemoteAddr)

	headers := vm.NewTable(0, len(r.Header))
	for k, vs := range r.Header {
		headers.Set(k, strings.Join(vs, ", "))
	}
	t.Set("headers", headers)
	return t
}
