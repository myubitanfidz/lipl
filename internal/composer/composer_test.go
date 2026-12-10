package composer

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validFakePhar = "#!/usr/bin/env php\n<?php\nPhar::mapPhar('composer.phar');\n__HALT_COMPILER(); ?>\n"

func TestEnsureDownloadsValidatesAndCreatesWrapper(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(validFakePhar)))
		_, _ = w.Write([]byte(validFakePhar))
	}))
	defer srv.Close()

	dir := filepath.Join(t.TempDir(), "composer")
	mgr := NewManager(dir, filepath.Join(t.TempDir(), "php", "php.exe"))
	mgr.downloadURL = srv.URL + "/composer.phar"

	var events []Progress
	pharPath, err := mgr.Ensure(context.Background(), func(p Progress) {
		events = append(events, p)
	})
	if err != nil {
		t.Fatalf("Ensure failed: %v", err)
	}
	if pharPath != mgr.PharPath() {
		t.Fatalf("unexpected phar path: got %q, want %q", pharPath, mgr.PharPath())
	}
	if !mgr.IsInstalled() {
		t.Fatalf("IsInstalled should be true after Ensure")
	}

	wrapperRaw, err := os.ReadFile(mgr.WrapperPath())
	if err != nil {
		t.Fatalf("read composer.bat failed: %v", err)
	}
	wantWrapper := "@echo off\r\n\"%~dp0..\\php\\current\\php.exe\" \"%~dp0composer.phar\" %*\r\n"
	if string(wrapperRaw) != wantWrapper {
		t.Fatalf("unexpected wrapper content:\ngot:  %q\nwant: %q", string(wrapperRaw), wantWrapper)
	}

	if len(events) == 0 || events[len(events)-1].Percent != 100 || events[len(events)-1].Stage != "downloading" {
		t.Fatalf("expected final 100%% downloading progress event, got %+v", events)
	}
}

func TestEnsureSkipsDownloadWhenValidPharExists(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	dir := t.TempDir()
	mgr := NewManager(dir, "")
	mgr.downloadURL = srv.URL

	if err := os.WriteFile(mgr.PharPath(), []byte(validFakePhar), 0o644); err != nil {
		t.Fatalf("write preinstalled phar: %v", err)
	}

	got, err := mgr.Ensure(context.Background(), nil)
	if err != nil {
		t.Fatalf("Ensure with valid existing phar failed: %v", err)
	}
	if got != mgr.PharPath() {
		t.Fatalf("got %q, want %q", got, mgr.PharPath())
	}
	if called {
		t.Fatalf("should not download when valid composer.phar already exists")
	}
	if _, err := os.Stat(mgr.WrapperPath()); err != nil {
		t.Fatalf("composer.bat should be ensured even when phar pre-exists: %v", err)
	}
}

func TestEnsureRejectsInvalidPharAndOversizedDownload(t *testing.T) {
	t.Run("invalid phar payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("not a valid phar archive"))
		}))
		defer srv.Close()

		mgr := NewManager(t.TempDir(), "")
		mgr.downloadURL = srv.URL

		if _, err := mgr.Ensure(context.Background(), nil); err == nil {
			t.Fatalf("Ensure should reject non-phar payload")
		}
		if mgr.IsInstalled() {
			t.Fatalf("composer.phar must not exist after validation failure")
		}
		if _, err := os.Stat(mgr.PharPath() + ".tmp"); !os.IsNotExist(err) {
			t.Fatalf("temporary .tmp file should be cleaned up")
		}
	})

	t.Run("exceeds maxBytes", func(t *testing.T) {
		payload := validFakePhar + strings.Repeat("A", 512)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(payload))
		}))
		defer srv.Close()

		mgr := NewManager(t.TempDir(), "")
		mgr.downloadURL = srv.URL
		mgr.maxBytes = 100

		if _, err := mgr.Ensure(context.Background(), nil); err == nil {
			t.Fatalf("Ensure should fail when payload exceeds maxBytes")
		}
		if mgr.IsInstalled() {
			t.Fatalf("composer.phar must not be saved when size limit exceeded")
		}
	})
}

func TestValidateDownloadURLAndRedirectGuard(t *testing.T) {
	allowed := []string{
		"https://getcomposer.org/download/latest-stable/composer.phar",
		"https://github.com/composer/composer/releases/download/2.8.0/composer.phar",
		"https://objects.githubusercontent.com/abc",
		"https://release-assets.githubusercontent.com/xyz",
		"http://127.0.0.1:8080/composer.phar",
		"http://localhost:9000/composer.phar",
	}
	for _, u := range allowed {
		if err := validateDownloadURL(u); err != nil {
			t.Fatalf("expected URL %q to be allowed, got: %v", u, err)
		}
	}

	rejected := []string{
		"",
		"http://getcomposer.org/composer.phar",
		"https://evil.example.com/composer.phar",
		"https://user:pass@getcomposer.org/composer.phar",
		"ftp://getcomposer.org/composer.phar",
	}
	for _, u := range rejected {
		if err := validateDownloadURL(u); err == nil {
			t.Fatalf("expected URL %q to be rejected", u)
		}
	}

	// Test redirect count limit (> 5 redirects rejected) and disallowed redirect host blocked.
	t.Run("too many redirects", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/loop", http.StatusFound)
		}))
		defer srv.Close()

		mgr := NewManager(t.TempDir(), "")
		mgr.downloadURL = srv.URL + "/start"
		if _, err := mgr.Ensure(context.Background(), nil); err == nil {
			t.Fatalf("expected error after exceeding max redirects")
		}
	})

	t.Run("redirect to disallowed host", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://evil.example.com/composer.phar", http.StatusFound)
		}))
		defer srv.Close()

		mgr := NewManager(t.TempDir(), "")
		mgr.downloadURL = srv.URL + "/start"
		if _, err := mgr.Ensure(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "redirect blocked") {
			t.Fatalf("expected redirect blocked error, got: %v", err)
		}
	})
}
