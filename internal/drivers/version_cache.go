//go:build windows

package drivers

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

const versionProbeTimeout = 2 * time.Second

var semverRegex = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?`)

type versionCacheEntry struct {
	modTimeUnixNano int64
	size            int64
	version         string
}

// BinaryVersionCache menyimpan versi bersih binary (Nginx, MySQL) secara thread-safe
// agar ekstraksi subprocess hanya terjadi maksimal sekali per path/perubahan binary.
type BinaryVersionCache struct {
	mu      sync.Mutex
	entries map[string]versionCacheEntry
	probeFn func(ctx context.Context, binaryPath string, args ...string) (string, error)
}

// NewBinaryVersionCache membuat cache versi binary dengan eksekutor tersembunyi default.
func NewBinaryVersionCache() *BinaryVersionCache {
	return &BinaryVersionCache{
		entries: make(map[string]versionCacheEntry, 2),
		probeFn: func(ctx context.Context, binaryPath string, args ...string) (string, error) {
			return runHiddenCommand(ctx, filepath.Dir(binaryPath), binaryPath, args...)
		},
	}
}

// Lookup mengembalikan versi ter-cache bila tersedia dan file belum berubah.
func (c *BinaryVersionCache) Lookup(binaryPath string) (string, bool) {
	if c == nil || binaryPath == "" {
		return "", false
	}
	cleaned := filepath.Clean(binaryPath)
	info, err := os.Stat(cleaned)
	if err != nil || info.IsDir() {
		return "", false
	}

	c.mu.Lock()
	entry, ok := c.entries[cleaned]
	c.mu.Unlock()

	if !ok || entry.modTimeUnixNano != info.ModTime().UnixNano() || entry.size != info.Size() {
		return "", false
	}
	return entry.version, true
}

// Resolve mengambil versi dari cache atau menjalankan binary maksimal satu kali dengan timeout 2 detik.
func (c *BinaryVersionCache) Resolve(binaryPath string, args ...string) string {
	if c == nil || binaryPath == "" {
		return ""
	}
	cleaned := filepath.Clean(binaryPath)
	info, err := os.Stat(cleaned)
	if err != nil || info.IsDir() {
		c.Invalidate(cleaned)
		return ""
	}

	modNano := info.ModTime().UnixNano()
	size := info.Size()

	c.mu.Lock()
	if entry, ok := c.entries[cleaned]; ok && entry.modTimeUnixNano == modNano && entry.size == size {
		c.mu.Unlock()
		return entry.version
	}
	probe := c.probeFn
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), versionProbeTimeout)
	raw, _ := probe(ctx, cleaned, args...)
	cancel()

	ver := ParseCleanVersion(raw)

	c.mu.Lock()
	c.entries[cleaned] = versionCacheEntry{
		modTimeUnixNano: modNano,
		size:            size,
		version:         ver,
	}
	c.mu.Unlock()
	return ver
}

// Invalidate menghapus satu entri cache berdasarkan path binary.
func (c *BinaryVersionCache) Invalidate(binaryPath string) {
	if c == nil || binaryPath == "" {
		return
	}
	cleaned := filepath.Clean(binaryPath)
	c.mu.Lock()
	delete(c.entries, cleaned)
	c.mu.Unlock()
}

// Reset mengosongkan seluruh cache versi binary.
func (c *BinaryVersionCache) Reset() {
	if c == nil {
		return
	}
	c.mu.Lock()
	clear(c.entries)
	c.mu.Unlock()
}

// ParseCleanVersion mengekstrak nomor versi bersih (mis. "1.30.8" atau "8.4.13") dari output CLI.
func ParseCleanVersion(raw string) string {
	return semverRegex.FindString(raw)
}
