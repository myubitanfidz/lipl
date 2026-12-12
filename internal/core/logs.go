package core

import (
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "slices"
    "strings"
    "sync"
    "unsafe"

    "golang.org/x/sys/windows"
)

const (
    defaultLogTailLines = 200
    maxLogReadBytes     = 256 * 1024 // Batasi pembacaan ke 256 KB terakhir agar file log besar tetap ringan
    maxLogTailCacheSize = 64
)

type logTailCacheKey struct {
    path     string
    maxLines int
}

type logTailCacheEntry struct {
    utf16Path *uint16
    size      int64
    lastWrite windows.Filetime
    lines     []string
}

var (
    logTailCacheMu sync.RWMutex
    logTailCache   = make(map[logTailCacheKey]logTailCacheEntry)
)

func statLogFileMeta(utf16Path *uint16) (int64, windows.Filetime, error) {
    var data windows.Win32FileAttributeData
    if err := windows.GetFileAttributesEx(utf16Path, windows.GetFileExInfoStandard, (*byte)(unsafe.Pointer(&data))); err != nil {
        return 0, windows.Filetime{}, err
    }
    size := int64(data.FileSizeHigh)<<32 | int64(data.FileSizeLow)
    return size, data.LastWriteTime, nil
}

// ReadLogTail membaca sejumlah baris terakhir dari file log secara aman.
// Jika file belum ada, fungsi mengembalikan slice kosong tanpa error.
func ReadLogTail(filePath string, maxLines int) ([]string, error) {
    if strings.TrimSpace(filePath) == "" {
        return nil, errors.New("path file log tidak boleh kosong")
    }
    if maxLines <= 0 {
        maxLines = defaultLogTailLines
    }

    cleanPath := filepath.Clean(filePath)
    key := logTailCacheKey{path: cleanPath, maxLines: maxLines}

    logTailCacheMu.RLock()
    cached, hit := logTailCache[key]
    logTailCacheMu.RUnlock()

    if hit && cached.utf16Path != nil {
        size, lastWrite, err := statLogFileMeta(cached.utf16Path)
        if err == nil {
            if size == 0 {
                invalidateLogTailCache(cleanPath)
                return []string{}, nil
            }
            if size == cached.size && lastWrite == cached.lastWrite {
                return slices.Clone(cached.lines), nil
            }
        } else if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
            invalidateLogTailCache(cleanPath)
            return []string{}, nil
        }
    }

    utf16Path, err := windows.UTF16PtrFromString(cleanPath)
    if err != nil {
        return nil, fmt.Errorf("path file log tidak valid %s: %w", filePath, err)
    }

    size, lastWrite, err := statLogFileMeta(utf16Path)
    if err != nil {
        if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
            invalidateLogTailCache(cleanPath)
            return []string{}, nil
        }
        return nil, fmt.Errorf("gagal memeriksa ukuran log %s: %w", filePath, err)
    }
    if size == 0 {
        invalidateLogTailCache(cleanPath)
        return []string{}, nil
    }

    file, err := os.Open(cleanPath)
    if err != nil {
        if errors.Is(err, os.ErrNotExist) {
            invalidateLogTailCache(cleanPath)
            return []string{}, nil
        }
        return nil, fmt.Errorf("gagal membuka file log %s: %w", filePath, err)
    }
    defer func() {
        _ = file.Close()
    }()

    startOffset := int64(0)
    truncatedHead := false
    if size > maxLogReadBytes {
        startOffset = size - maxLogReadBytes
        truncatedHead = true
    }

    if _, err := file.Seek(startOffset, io.SeekStart); err != nil {
        return nil, fmt.Errorf("gagal memposisikan pembacaan log %s: %w", filePath, err)
    }

    raw, err := io.ReadAll(io.LimitReader(file, maxLogReadBytes))
    if err != nil {
        return nil, fmt.Errorf("gagal membaca isi log %s: %w", filePath, err)
    }

    text := strings.ReplaceAll(string(raw), "\r\n", "\n")
    text = strings.TrimRight(text, "\n")
    if text == "" {
        storeLogTailCache(key, utf16Path, size, lastWrite, []string{})
        return []string{}, nil
    }

    lines := strings.Split(text, "\n")
    if truncatedHead && len(lines) > 1 {
        // Buang baris pertama yang terpotong di tengah akibat batas baca 256 KB.
        lines = lines[1:]
    }
    if len(lines) > maxLines {
        lines = lines[len(lines)-maxLines:]
    }

    // Putuskan referensi backing array 256 KB agar memori segera dapat dikumpulkan GC.
    cloned := make([]string, len(lines))
    for i, line := range lines {
        cloned[i] = strings.Clone(line)
    }

    storeLogTailCache(key, utf16Path, size, lastWrite, cloned)
    return slices.Clone(cloned), nil
}

// ClearLogFile mengosongkan isi file log tanpa menghapus file jika sudah ada.
func ClearLogFile(filePath string) error {
    if strings.TrimSpace(filePath) == "" {
        return errors.New("path file log tidak boleh kosong")
    }

    cleanPath := filepath.Clean(filePath)
    if _, err := os.Stat(cleanPath); errors.Is(err, os.ErrNotExist) {
        invalidateLogTailCache(cleanPath)
        return nil
    }
    if err := os.Truncate(cleanPath, 0); err != nil {
        return fmt.Errorf("gagal mengosongkan log %s: %w", filePath, err)
    }
    invalidateLogTailCache(cleanPath)
    return nil
}

func storeLogTailCache(key logTailCacheKey, utf16Path *uint16, size int64, lastWrite windows.Filetime, lines []string) {
    logTailCacheMu.Lock()
    if len(logTailCache) >= maxLogTailCacheSize {
        clear(logTailCache)
    }
    logTailCache[key] = logTailCacheEntry{
        utf16Path: utf16Path,
        size:      size,
        lastWrite: lastWrite,
        lines:     lines,
    }
    logTailCacheMu.Unlock()
}

func invalidateLogTailCache(cleanPath string) {
    logTailCacheMu.Lock()
    for key := range logTailCache {
        if key.path == cleanPath {
            delete(logTailCache, key)
        }
    }
    logTailCacheMu.Unlock()
}