package vhost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderProjectConfigLaravelPublicRootAndTryFiles(t *testing.T) {
	base := t.TempDir()
	laravelRoot := filepath.Join(base, "my-laravel")
	publicDir := filepath.Join(laravelRoot, "public")
	if err := os.MkdirAll(publicDir, 0o755); err != nil {
		t.Fatalf("mkdir public: %v", err)
	}
	if err := os.WriteFile(filepath.Join(laravelRoot, "artisan"), []byte("#!/usr/bin/env php\n"), 0o644); err != nil {
		t.Fatalf("write artisan: %v", err)
	}
	if err := os.WriteFile(filepath.Join(publicDir, "index.php"), []byte("<?php echo 'ok';\n"), 0o644); err != nil {
		t.Fatalf("write public/index.php: %v", err)
	}

	docRoot, framework := DetectProjectRoot(laravelRoot)
	if framework != FrameworkLaravel {
		t.Fatalf("DetectProjectRoot framework = %q, want %q", framework, FrameworkLaravel)
	}
	if filepath.Clean(docRoot) != filepath.Clean(publicDir) {
		t.Fatalf("DetectProjectRoot docRoot = %q, want %q", docRoot, publicDir)
	}

	gen, err := NewNginxGenerator(NginxGeneratorConfig{
		SitesEnabledDir: filepath.Join(base, "sites-enabled"),
		NginxConfDir:    filepath.Join(base, "nginx", "conf"),
		HTTPPort:        80,
		UpstreamName:    "havenamp_php_pool",
	})
	if err != nil {
		t.Fatalf("NewNginxGenerator: %v", err)
	}

	conf, err := gen.RenderProjectConfig(Project{
		Name:         "my-laravel",
		Domain:       "my-laravel.test",
		RootPath:     laravelRoot,
		DocumentRoot: docRoot,
		Framework:    framework,
		AutoManaged:  true,
	})
	if err != nil {
		t.Fatalf("RenderProjectConfig(Laravel) failed: %v", err)
	}

	wantRoot := `root "` + filepath.ToSlash(filepath.Clean(publicDir)) + `";`
	for _, want := range []string{
		"listen 127.0.0.1:80;",
		"server_name my-laravel.test *.my-laravel.test;",
		wantRoot,
		"try_files $uri $uri/ /index.php?$query_string;",
		`location ~ \.php$`,
	} {
		if !strings.Contains(conf, want) {
			t.Fatalf("Laravel vhost config missing %q:\n%s", want, conf)
		}
	}

	staticConf, err := gen.RenderProjectConfig(Project{
		Name:         "static-site",
		Domain:       "static-site.test",
		RootPath:     filepath.Join(base, "static-site"),
		DocumentRoot: filepath.Join(base, "static-site"),
		Framework:    FrameworkStatic,
		AutoManaged:  true,
	})
	if err != nil {
		t.Fatalf("RenderProjectConfig(Static) failed: %v", err)
	}
	if !strings.Contains(staticConf, "try_files $uri $uri/ =404;") {
		t.Fatalf("Static vhost config should use =404 fallback:\n%s", staticConf)
	}
}
