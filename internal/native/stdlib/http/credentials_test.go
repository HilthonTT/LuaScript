package http_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	nativejson "github.com/hilthontt/luascript/v3/internal/native/stdlib/json"

	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
	nativehttp "github.com/hilthontt/luascript/v3/internal/native/stdlib/http"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

// recorder answers every request and keeps the headers of the last one.
func recorder(t *testing.T) (*httptest.Server, *http.Header, *string) {
	t.Helper()
	var last http.Header
	var host string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		last, host = r.Header.Clone(), r.Host
	}))
	t.Cleanup(srv.Close)
	return srv, &last, &host
}

func TestRedirectToAnotherPortDropsCredentials(t *testing.T) {
	other, got, _ := recorder(t)
	first := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer first.Close()

	v := runHTTP(t, first.URL, `
		status = require("http").get(BASE, { headers = { Authorization = "Bearer s3cret", Cookie = "sid=1", ["X-Trace"] = 7 } }).status
	`)
	eq(t, v, "status", int64(200))
	if a, c := got.Get("Authorization"), got.Get("Cookie"); a != "" || c != "" {
		t.Errorf("another origin received Authorization=%q Cookie=%q", a, c)
	}
	if got.Get("X-Trace") != "7" {
		t.Errorf("X-Trace = %q, want the numeric header value to be sent as 7", got.Get("X-Trace"))
	}
}

func TestSameOriginRedirectKeepsCredentials(t *testing.T) {
	var auth string
	mux := http.NewServeMux()
	mux.Handle("/start", http.RedirectHandler("/dest", http.StatusFound))
	mux.HandleFunc("/dest", func(_ http.ResponseWriter, r *http.Request) { auth = r.Header.Get("Authorization") })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	runHTTP(t, srv.URL, `require("http").get(BASE .. "/start", { headers = { Authorization = "Bearer x" } })`)
	if auth != "Bearer x" {
		t.Errorf("Authorization = %q, want it kept on the same origin", auth)
	}
}

func TestClientDefaultCredentialsStayOnBaseURL(t *testing.T) {
	home, atHome, _ := recorder(t)
	other, elsewhere, _ := recorder(t)
	runHTTP(t, home.URL, `
		local c = require("http").new_client({ base_url = BASE, headers = { Authorization = "Bearer x", ["X-App"] = "a" } })
		c:get("/")
		c:get("`+other.URL+`/")
	`)
	if atHome.Get("Authorization") != "Bearer x" {
		t.Error("base_url did not receive the default Authorization header")
	}
	if a := elsewhere.Get("Authorization"); a != "" {
		t.Errorf("another host received the default Authorization %q", a)
	}
	if elsewhere.Get("X-App") != "a" {
		t.Error("non-credential default headers should still be sent")
	}
}

func TestHostHeaderIsSent(t *testing.T) {
	srv, _, host := recorder(t)
	runHTTP(t, srv.URL, `require("http").get(BASE, { headers = { Host = "virtual.example" } })`)
	if *host != "virtual.example" {
		t.Errorf("Host = %q, want virtual.example", *host)
	}
}

func TestHugeTimeoutDoesNotOverflow(t *testing.T) {
	srv, _, _ := recorder(t)
	v := runHTTP(t, srv.URL, `status = require("http").get(BASE, { timeout = 9300000000 }).status`)
	eq(t, v, "status", int64(200))
}

func TestJSONOptionKeepsSentinels(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		buf := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(buf)
		body = string(buf)
	}))
	defer srv.Close()

	chunks, err := compiler.CompileToInstructions(`
		local json = require("json")
		require("http").post(BASE, nil, { json = { a = json.null, b = json.empty_array } })
	`, parser.NormalMode)
	if err != nil {
		t.Fatal(err)
	}
	v := vm.New()
	nativehttp.RegisterHttpPreload(v)
	nativejson.RegisterJSONPreload(v)
	v.Globals.Set("BASE", srv.URL)
	if err := v.Run(chunks[0]); err != nil {
		t.Fatal(err)
	}
	if body != `{"a":null,"b":[]}` {
		t.Errorf("body = %s, want the json sentinels encoded as null and []", body)
	}
}

func TestQueryListsAcceptBooleans(t *testing.T) {
	var q url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { q = r.URL.Query() }))
	defer srv.Close()
	runHTTP(t, srv.URL, `require("http").get(BASE, { query = { f = { true, 2, "x" } } })`)
	if got := q["f"]; len(got) != 3 || got[0] != "true" {
		t.Errorf("f = %v, want [true 2 x]", got)
	}
}
