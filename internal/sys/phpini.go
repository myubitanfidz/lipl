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
    iniDirectivePattern       = regexp.MustCompile(`(?i)^(\s*)(;?)(\s*)([a-zA-Z0-9_.]+)\s*=\s*([^;\r\n]*?)(\s*(?:;.*)?)$`)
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
    lines, changed := ensureExtensionDirLines(lines)
    if !changed {
        return false, nil
    }

    if err := writeTextAtomic(iniPath, strings.Join(lines, sep)); err != nil {
        return false, fmt.Errorf("gagal menyimpan extension_dir pada php.ini: %w", err)
    }
    return true, nil
}

// EnsurePHPDevDefaults mengaktifkan extension_dir = "ext" serta menyelaraskan batas
// unggahan dan revalidate_freq OPcache hanya bila masih memakai nilai bawaan PHP.
func EnsurePHPDevDefaults(iniPath string) (bool, error) {
    raw, err := os.ReadFile(iniPath)
    if err != nil {
        return false, fmt.Errorf("gagal membaca php.ini %s: %w", iniPath, err)
    }

    lines, sep := splitLinesPreserveEnding(string(raw))
    lines, changed := ensureExtensionDirLines(lines)

    defaults := []struct {
        key          string
        stockDefault string
        targetValue  string
    }{
        {key: "upload_max_filesize", stockDefault: "2M", targetValue: "64M"},
        {key: "post_max_size", stockDefault: "8M", targetValue: "64M"},
        {key: "opcache.revalidate_freq", stockDefault: "2", targetValue: "0"},
    }

    for _, item := range defaults {
        var dirChanged bool
        lines, dirChanged = ensureINIDefaultDirective(lines, item.key, item.stockDefault, item.targetValue)
        if dirChanged {
            changed = true
        }
    }

    if !changed {
        return false, nil
    }

    if err := writeTextAtomic(iniPath, strings.Join(lines, sep)); err != nil {
        return false, fmt.Errorf("gagal menyimpan tuning dev pada php.ini: %w", err)
    }
    return true, nil
}

func ensureExtensionDirLines(lines []string) ([]string, bool) {
    for _, line := range lines {
        if activeExtDirPattern.MatchString(line) {
            return lines, false
        }
    }

    for i, line := range lines {
        if match := commentedWinExtDirPattern.FindStringSubmatch(line); match != nil {
            lines[i] = match[1] + strings.TrimLeft(match[2], " \t")
            return lines, true
        }
    }

    return append(lines, `extension_dir = "ext"`), true
}

func ensureINIDefaultDirective(lines []string, key, stockDefault, targetValue string) ([]string, bool) {
    lastActiveIdx := -1
    var lastActiveMatch []string
    firstCommentedIdx := -1
    var firstCommentedMatch []string

    for i, line := range lines {
        match := iniDirectivePattern.FindStringSubmatch(line)
        if match == nil || !strings.EqualFold(match[4], key) {
            continue
        }
        if match[2] == "" {
            lastActiveIdx = i
            lastActiveMatch = match
        } else if firstCommentedIdx == -1 {
            firstCommentedIdx = i
            firstCommentedMatch = match
        }
    }

    if lastActiveIdx >= 0 {
        currentVal := strings.TrimSpace(lastActiveMatch[5])
        if !strings.EqualFold(currentVal, stockDefault) {
            return lines, false
        }
        lines[lastActiveIdx] = fmt.Sprintf("%s%s = %s%s", lastActiveMatch[1], key, targetValue, lastActiveMatch[6])
        return lines, true
    }

    if firstCommentedIdx >= 0 {
        lines[firstCommentedIdx] = fmt.Sprintf("%s%s = %s%s", firstCommentedMatch[1], key, targetValue, firstCommentedMatch[6])
        return lines, true
    }

    return append(lines, fmt.Sprintf("%s = %s", key, targetValue)), true
}

// SetPHPExtension menyalakan atau mematikan satu ekstensi pada php.ini tanpa merusak
// komentar dan struktur bagian lain dari file konfigurasi.
func SetPHPExtension(iniPath string, extName string, enabled bool) error {
    normalized, err := validateExtensionName(extName)
    if err != nil {
        return err
    }

    raw, err := os.ReadFile(iniPath)
    if err != nil {
        return fmt.Errorf("gagal membaca php.ini %s: %w", iniPath, err)
    }

    lines, sep := splitLinesPreserveEnding(string(raw))
    changed := false
    if enabled {
        lines, changed = ensureExtensionDirLines(lines)
    }

    lines, extChanged := applyPHPExtensionLines(lines, normalized, enabled)
    if extChanged {
        changed = true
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
// yang file DLL-nya benar-benar tersedia di folder ext/ dalam 1x baca dan 1x tulis atomik.
func EnableAvailableExtensions(iniPath string, phpDir string, names []string) ([]string, error) {
    raw, err := os.ReadFile(iniPath)
    if err != nil {
        return nil, fmt.Errorf("gagal membaca php.ini %s: %w", iniPath, err)
    }

    lines, sep := splitLinesPreserveEnding(string(raw))
    lines, changed := ensureExtensionDirLines(lines)

    available := scanAvailableDLLs(phpDir)
    enabledList := make([]string, 0, len(names))
    for _, name := range names {
        normalized := strings.ToLower(strings.TrimSpace(name))
        if _, ok := available[normalized]; !ok {
            continue
        }
        validName, err := validateExtensionName(normalized)
        if err != nil {
            return enabledList, err
        }
        var extChanged bool
        lines, extChanged = applyPHPExtensionLines(lines, validName, true)
        if extChanged {
            changed = true
        }
        enabledList = append(enabledList, validName)
    }

    if !changed {
        return enabledList, nil
    }

    if err := writeTextAtomic(iniPath, strings.Join(lines, sep)); err != nil {
        return enabledList, fmt.Errorf("gagal menyimpan ekstensi php.ini: %w", err)
    }
    return enabledList, nil
}

func applyPHPExtensionLines(lines []string, normalized string, enabled bool) ([]string, bool) {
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

    return lines, changed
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