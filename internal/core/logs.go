package core

import (
    "errors"
    "fmt"
    "io"
    "os"
    "strings"
)

const (
    defaultLogTailLines = 200
    maxLogReadBytes     = 256 * 1024 // Batasi pembacaan ke 256 KB terakhir agar file log besar tetap ringan
)

// ReadLogTail membaca sejumlah baris terakhir dari file log secara aman.
// Jika file belum ada, fungsi mengembalikan slice kosong tanpa error.
func ReadLogTail(filePath string, maxLines int) ([]string, error) {
    if strings.TrimSpace(filePath) == "" {
        return nil, errors.New("path file log tidak boleh kosong")
    }
    if maxLines <= 0 {
        maxLines = defaultLogTailLines
    }

    file, err := os.Open(filePath)
    if err != nil {
        if errors.Is(err, os.ErrNotExist) {
            return []string{}, nil
        }
        return nil, fmt.Errorf("gagal membuka file log %s: %w", filePath, err)
    }
    defer func() {
        _ = file.Close()
    }()

    info, err := file.Stat()
    if err != nil {
        return nil, fmt.Errorf("gagal memeriksa ukuran log %s: %w", filePath, err)
    }

    size := info.Size()
    if size == 0 {
        return []string{}, nil
    }

    startOffset := int64(0)
    truncatedHead := false
    if size > maxLogReadBytes {
        startOffset = size - maxLogReadBytes
        truncatedHead = true
    }

    if _, err := file.Seek(startOffset, io.SeekStart); err != nil {
        return nil, fmt.Errorf("gagal memposisikan pembacaan log %s: %w", filePath, err)
    }

    raw, err := io.ReadAll(file)
    if err != nil {
        return nil, fmt.Errorf("gagal membaca isi log %s: %w", filePath, err)
    }

    text := strings.ReplaceAll(string(raw), "\r\n", "\n")
    text = strings.TrimRight(text, "\n")
    if text == "" {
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

    return lines, nil
}

// ClearLogFile mengosongkan isi file log tanpa menghapus file jika sudah ada.
func ClearLogFile(filePath string) error {
    if strings.TrimSpace(filePath) == "" {
        return errors.New("path file log tidak boleh kosong")
    }

    if _, err := os.Stat(filePath); errors.Is(err, os.ErrNotExist) {
        return nil
    }
    if err := os.Truncate(filePath, 0); err != nil {
        return fmt.Errorf("gagal mengosongkan log %s: %w", filePath, err)
    }
    return nil
}