package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCLIFlagsHelpVersionValidationAndDelimiter(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/item/27":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i27"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/27">Meta</a></h2></div></article></section>
				<section class="comments"></section>
			</main></body></html>`))
		case "/search":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main"><div class="empty">None</div></main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	var out, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"-v"}, &out, &errBuf); err != nil {
		t.Fatalf("-v failed: %v", err)
	}
	if !strings.Contains(out.String(), "mz ") {
		t.Fatalf("expected version on stdout, got %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	err := run(context.Background(), []string{"thread", "--help"}, &out, &errBuf)
	if !errors.Is(err, flag.ErrHelp) || out.Len() != 0 {
		t.Fatalf("expected flag.ErrHelp with empty stdout, got err=%v out=%q", err, out.String())
	}

	out.Reset()
	errBuf.Reset()
	err = run(context.Background(), []string{
		"--base-url", upstream.URL, "--delay", "-1ns",
		"thread", "--flat", "27", "--json",
	}, &out, &errBuf)
	if err != nil || !strings.Contains(out.String(), `"title": "Meta"`) {
		t.Fatalf("mixed positional and flags failed: err=%v out=%q", err, out.String())
	}

	if err := run(context.Background(), []string{"top", "--format", "jsno"}, &out, &errBuf); err == nil {
		t.Fatalf("expected error on invalid --format")
	}
	if err := run(context.Background(), []string{"top", "--json", "--format", "jsonl"}, &out, &errBuf); err == nil {
		t.Fatalf("expected error on conflicting --json and --format jsonl")
	}
	if err := run(context.Background(), []string{"top", "--rss", "--page", "2"}, &out, &errBuf); err == nil {
		t.Fatalf("expected error on --rss with --page 2")
	}

	out.Reset()
	errBuf.Reset()
	err = run(context.Background(), []string{
		"--base-url", upstream.URL, "--delay", "-1ns",
		"search", "--", "--help",
	}, &out, &errBuf)
	if err != nil {
		t.Fatalf("search -- --help should search literal '--help', got err=%v", err)
	}
}
