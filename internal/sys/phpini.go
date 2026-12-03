package sys

import (
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "regexp"
    "sort"
    "strings"
)

// PHPExtension merangkum status satu ekstensi PHP untuk tombol sakelar di GUI.
type PHPExtension struct {
    Name       string `json:"name"`
    Enabled    bool   `json:"enabled"`
    Zend       bool   `json:"zend"`
    Available  bool   `json:"available"`
    LineNumber int    `json:"lineNumber,omitempty"`
}

var (
    iniExtensionPattern       = regexp.MustCompile(`(?i)^(\s*)(;?)(\s*)(zend_)?extension\s*=\s*"?([a-zA-Z0-9_.-]+)"?(\s*(?:;.*)?)$`)
    activeExtDirPattern       = regexp.MustCompile(`(?i)^\s*extension_dir\s*=\s*\S+`)
    commentedWinExtDirPattern = regexp.MustCompile(`(?i)^(\s*);(\s*extension_dir\s*=\s*"?ext"?\s*)$`)
    validExtNamePattern       = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
)

// ParsePHPExtensions membaca daftar ekstensi dari php.ini sekaligus memindai
// folder ext/ untuk mengetahui ketersediaan file php_<nama>.dll pada Windows.
func ParsePHPExtensions(iniPath string, phpDir string) ([]PHPExtension, error) {
    if strings.TrimSpace(iniPath) == "" {
        return nil, errors.New("path php.ini tidak boleh kosong")
    }

    raw, err := os.ReadFile(iniPath)
    if err != nil {
        return nil, fmt.Errorf("gagal membaca php.ini %s: %w", iniPath, err)
    }

    availableDLLs := scanAvailableDLLs(phpDir)
    lines, _ := splitLinesPreserveEnding(string(raw))

    byName := make(map[string]PHPExtension)
    for idx, line := range lines {
        match := iniExtensionPattern.FindStringSubmatch(line)
        if match == nil {
            continue
        }

        isCommented := match[2] == ";"
        isZend := strings.EqualFold(match[4], "zend_")
        rawToken := match[5]

        name, ok := normalizeExtensionToken(rawToken)
        if !ok {
            continue
        }

        enabled := !isCommented
        _, dllExists := availableDLLs[name]

        existing, found := byName[name]
        if !found {
            byName[name] = PHPExtension{
                Name:       name,
                Enabled:    enabled,
                Zend:       isZend,
                Available:  dllExists,
                LineNumber: idx + 1,
            }
            continue
        }

        // Jika satu ekstensi muncul ganda (misalnya satu dikomentari, satu aktif), status aktif menang.
        if enabled && !existing.Enabled {
            existing.Enabled = true
            existing.LineNumber = idx + 1
        }
        if isZend {
            existing.Zend = true
        }
        byName[name] = existing
    }

    // Tambahkan DLL yang tersedia di folder ext/ walau belum ditulis di php.ini.
    for name := range availableDLLs {
        if _, found := byName[name]; !found {
            byName[name] = PHPExtension{
                Name:      name,
                Enabled:   false,
                Zend:      name == "opcache" || name == "xdebug",
                Available: true,
            }
        }
    }

    result := make([]PHPExtension, 0, len(byName))
    for _, ext := range byName {
        result = append(result, ext)
    }
    sort.Slice(result, func(i, j int) bool {
        return result[i].Name < result[j].Name
    })

    return result, nil
}

// EnsureExtensionDir memastikan direktif extension_dir = "ext" aktif pada php.ini Windows
// agar ekstensi yang dinyalakan bisa menemukan file DLL di folder ext/.
func EnsureExtensionDir(iniPath string) (bool, error) {
    raw, err := os.ReadFile(iniPath)
    if err != nil {
        return false, fmt.Errorf("gagal membaca php.ini %s: %w", iniPath, err)
    }

    lines, sep := splitLinesPreserveEnding(string(raw))
    for _, line := range lines {
        if activeExtDirPattern.MatchString(line) {
            return false, nil
        }
    }

    updated := false
    for i, line := range lines {
        if match := commentedWinExtDirPattern.FindStringSubmatch(line); match != nil {
            lines[i] = match[1] + strings.TrimLeft(match[2], " \t")
            updated = true
            break
        }
    }

    if !updated {
        lines = append(lines, `extension_dir = "ext"`)
    }

    if err := writeTextAtomic(iniPath, strings.Join(lines, sep)); err != nil {
        return false, fmt.Errorf("gagal menyimpan extension_dir pada php.ini: %w", err)
    }
    return true, nil
}

// SetPHPExtension menyalakan atau mematikan satu ekstensi pada php.ini tanpa merusak
// komentar dan struktur bagian lain dari file konfigurasi.
func SetPHPExtension(iniPath string, extName string, enabled bool) error {
    normalized, err := validateExtensionName(extName)
    if err != nil {
        return err
    }

    if enabled {
        if _, err := EnsureExtensionDir(iniPath); err != nil {
            return err
        }
    }

    raw, err := os.ReadFile(iniPath)
    if err != nil {
        return fmt.Errorf("gagal membaca php.ini %s: %w", iniPath, err)
    }

    lines, sep := splitLinesPreserveEnding(string(raw))
    matchedIndices := make([]int, 0)
    alreadyActive := false

    for i, line := range lines {
        match := iniExtensionPattern.FindStringSubmatch(line)
        if match == nil {
            continue
        }
        name, ok := normalizeExtensionToken(match[5])
        if !ok || name != normalized {
            continue
        }
        matchedIndices = append(matchedIndices, i)
        if match[2] == "" {
            alreadyActive = true
        }
    }

    changed := false
    if enabled {
        if !alreadyActive {
            if len(matchedIndices) > 0 {
                idx := matchedIndices[0]
                match := iniExtensionPattern.FindStringSubmatch(lines[idx])
                directive := "extension"
                if strings.EqualFold(match[4], "zend_") {
                    directive = "zend_extension"
                }
                lines[idx] = fmt.Sprintf("%s%s=%s%s", match[1], directive, match[5], match[6])
                changed = true
            } else {
                directive := "extension"
                if normalized == "opcache" || normalized == "xdebug" {
                    directive = "zend_extension"
                }
                lines = append(lines, fmt.Sprintf("%s=%s", directive, normalized))
                changed = true
            }
        }
    } else {
        for _, idx := range matchedIndices {
            match := iniExtensionPattern.FindStringSubmatch(lines[idx])
            if match[2] == ";" {
                continue
            }
            directive := "extension"
            if strings.EqualFold(match[4], "zend_") {
                directive = "zend_extension"
            }
            lines[idx] = fmt.Sprintf("%s;%s=%s%s", match[1], directive, match[5], match[6])
            changed = true
        }
    }

    if !changed {
        return nil
    }

    if err := writeTextAtomic(iniPath, strings.Join(lines, sep)); err != nil {
        return fmt.Errorf("gagal menyimpan perubahan ekstensi %q ke php.ini: %w", normalized, err)
    }
    return nil
}

// EnableAvailableExtensions menyalakan daftar ekstensi standar hanya untuk ekstensi
// yang file DLL-nya benar-benar tersedia di folder ext/.
func EnableAvailableExtensions(iniPath string, phpDir string, names []string) ([]string, error) {
    if _, err := EnsureExtensionDir(iniPath); err != nil {
        return nil, err
    }

    available := scanAvailableDLLs(phpDir)
    enabledList := make([]string, 0, len(names))
    for _, name := range names {
        normalized := strings.ToLower(strings.TrimSpace(name))
        if _, ok := available[normalized]; !ok {
            continue
        }
        if err := SetPHPExtension(iniPath, normalized, true); err != nil {
            return enabledList, err
        }
        enabledList = append(enabledList, normalized)
    }

    return enabledList, nil
}

func scanAvailableDLLs(phpDir string) map[string]struct{} {
    available := make(map[string]struct{})
    if strings.TrimSpace(phpDir) == "" {
        return available
    }

    entries, err := os.ReadDir(filepath.Join(phpDir, "ext"))
    if err != nil {
        return available
    }

    for _, entry := range entries {
        if entry.IsDir() {
            continue
        }
        lower := strings.ToLower(entry.Name())
        if !strings.HasSuffix(lower, ".dll") {
            continue
        }
        name := strings.TrimSuffix(lower, ".dll")
        name = strings.TrimPrefix(name, "php_")
        if validExtNamePattern.MatchString(name) {
            available[name] = struct{}{}
        }
    }
    return available
}

func normalizeExtensionToken(raw string) (string, bool) {
    lower := strings.ToLower(strings.TrimSpace(raw))
    if lower == "" || lower == "modulename" || strings.HasSuffix(lower, ".so") {
        return "", false
    }
    lower = strings.TrimSuffix(lower, ".dll")
    lower = strings.TrimPrefix(lower, "php_")
    if !validExtNamePattern.MatchString(lower) {
        return "", false
    }
    return lower, true
}

func validateExtensionName(name string) (string, error) {
    normalized, ok := normalizeExtensionToken(name)
    if !ok {
        return "", fmt.Errorf("nama ekstensi PHP %q tidak valid", name)
    }
    return normalized, nil
}

func splitLinesPreserveEnding(content string) ([]string, string) {
    sep := "\n"
    if strings.Contains(content, "\r\n") {
        sep = "\r\n"
    }
    normalized := strings.ReplaceAll(content, "\r\n", "\n")
    return strings.Split(normalized, "\n"), sep
}

func writeTextAtomic(targetPath string, content string) error {
    tmpPath := targetPath + ".tmp"
    if err := os.WriteFile(tmpPath, []byte(content), 0o644); err != nil {
        return err
    }
    if err := os.Rename(tmpPath, targetPath); err != nil {
        _ = os.Remove(tmpPath)
        return err
    }
    return nil
}