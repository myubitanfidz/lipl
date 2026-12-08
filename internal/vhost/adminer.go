package vhost

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed adminer.css
var adminerThemeCSS []byte

const (
	// DefaultAdminerDomain adalah domain lokal standar untuk mengakses Adminer di lipl.
	DefaultAdminerDomain = "db.test"

	adminerLauncherMarker = "// LIPL_ADMINER_LAUNCHER"
)

// adminerLauncherPHP membungkus adminer.php agar login root lokal tanpa password
// diizinkan khusus dari 127.0.0.1 / ::1 dan mendukung Adminer 4.x maupun 5.x/6.x (namespaced).
const adminerLauncherPHP = `<?php
// LIPL_ADMINER_LAUNCHER
$remoteAddr = $_SERVER['REMOTE_ADDR'] ?? '';
if ($remoteAddr !== '127.0.0.1' && $remoteAddr !== '::1') {
    http_response_code(403);
    exit('Akses Adminer lokal hanya diizinkan dari 127.0.0.1.');
}

function adminer_object() {
    if (class_exists('\Adminer\Adminer')) {
        return new class extends \Adminer\Adminer {
            public function login($login, $password): bool {
                return true;
            }
        };
    }
    if (class_exists('\Adminer')) {
        return new class extends \Adminer {
            public function login($login, $password): bool {
                return true;
            }
        };
    }
    return null;
}

include __DIR__ . '/adminer.php';
`

// HasAdminerBinary memeriksa apakah file adminer.php tersedia di direktori adminerDir.
func HasAdminerBinary(adminerDir string) bool {
	if strings.TrimSpace(adminerDir) == "" {
		return false
	}
	return fileExists(filepath.Join(adminerDir, "adminer.php"))
}

func ensureAdminerCSS(adminerDir string) error {
	cssPath := filepath.Join(adminerDir, "adminer.css")
	if existing, err := os.ReadFile(cssPath); err == nil && bytes.Equal(existing, adminerThemeCSS) {
		return nil
	}
	if err := writeFileAtomic(cssPath, adminerThemeCSS); err != nil {
		return fmt.Errorf("gagal membuat tema Adminer %s: %w", cssPath, err)
	}
	return nil
}

// EnsureAdminerLauncher membuat atau menyinkronkan file index.php peluncur lokal
// dan adminer.css di sebelah adminer.php tanpa menimpa file index.php kustom milik pengguna.
func EnsureAdminerLauncher(adminerDir string) (bool, error) {
	if !HasAdminerBinary(adminerDir) {
		return false, nil
	}

	if err := ensureAdminerCSS(adminerDir); err != nil {
		return false, err
	}

	indexPath := filepath.Join(adminerDir, "index.php")
	if existing, err := os.ReadFile(indexPath); err == nil {
		if !strings.Contains(string(existing), adminerLauncherMarker) {
			// Hormati file index.php buatan pengguna sendiri.
			return true, nil
		}
		if string(existing) == adminerLauncherPHP {
			return true, nil
		}
	}

	if err := writeFileAtomic(indexPath, []byte(adminerLauncherPHP)); err != nil {
		return false, fmt.Errorf("gagal membuat peluncur Adminer %s: %w", indexPath, err)
	}
	return true, nil
}
