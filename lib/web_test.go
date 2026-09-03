//go:build !js

package lib_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"contin/desugar"
	"contin/interp"
	"contin/lib"
	"contin/parser"
)

func startApp(t *testing.T, src string) {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	prog = desugar.Program(prog)
	vm := interp.New()
	var buf bytes.Buffer
	vm.Out = &buf
	lib.Install(vm)
	go func() {
		_ = vm.Run(prog)
	}()
}

func waitOK(t *testing.T, client *http.Client, raw string) *http.Response {
	t.Helper()
	var last error
	for i := 0; i < 50; i++ {
		resp, err := client.Get(raw)
		if err == nil && resp.StatusCode == 200 {
			return resp
		}
		if err != nil {
			last = err
		} else {
			resp.Body.Close()
			last = nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("server never came up: %v", last)
	return nil
}

func TestSeasideCounter(t *testing.T) {
	src := `
function app(session) {
    var n = 0;
    function loop() {
        var act <- web_page(function(p, done) {
            p.title("t");
            p.p("Count: " + n);
            p.button("plus", "inc");
            done();
        });
        if (act == "inc") { n = n + 1; }
        loop();
    }
    loop();
}
web_listen(18080, app, halt);
`
	startApp(t, src)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 3 * time.Second}
	resp := waitOK(t, c, "http://127.0.0.1:18080/")
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	body := string(b)
	if !strings.Contains(body, "Count: 0") {
		t.Fatalf("want Count: 0, got %s", body)
	}
	re := regexp.MustCompile(`name="_act" value="([^"]+)"`)
	m := re.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no action id in %s", body)
	}
	resp, err := c.PostForm("http://127.0.0.1:18080/", url.Values{"_act": {m[1]}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(b), "Count: 1") {
		t.Fatalf("want Count: 1 after click, got %s", b)
	}
}
