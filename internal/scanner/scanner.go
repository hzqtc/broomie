package scanner

import (
	"bytes"
	"encoding/xml"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Reason string

const (
	Cache              Reason = "Cache"
	AppCache           Reason = "App Cache"
	DevCache           Reason = "Dev Cache"
	Log                Reason = "Log"
	Temp               Reason = "Temporary Files"
	Installer          Reason = "Installer"
	MailDownloads      Reason = "Mail Downloads"
	DeletedAppData     Reason = "Deleted App Data"
	LeftOverUpdateData Reason = "Leftover Update Data"
	IphoneBackup       Reason = "iPhone Backup"
	XcodeCache         Reason = "Xcode Cache"
	XcodeSimulator     Reason = "Xcode Simulator"
)

type ScanResult struct {
	Selected     bool
	Path         string
	Size         uint64
	ModifiedDate time.Time
	Reason       Reason
}

const (
	size10M      = 10 * 1024 * 1024
	size1M       = 1024 * 1024
	size1K       = 1024
	sfRestricted = 0x00080000 // macOS SIP restricted flag (SF_RESTRICTED)
)

type filter func(*ScanResult) bool

// pathScanner scans either the immediate children of paths (globTargets == false)
// or glob-expanded target paths directly (globTargets == true).
type pathScanner struct {
	description string
	paths       []string
	globTargets bool
	filters     []filter
	reason      Reason
}

func ScanForJunk(progress *ScanProgress) []*ScanResult {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		log.Printf("failed to get user's home dir: %v", err)
		return nil
	}

	scanners := buildScanners(homeDir)
	for _, s := range scanners {
		progress.AddTask(s, s.description)
	}

	var results []*ScanResult
	var wg sync.WaitGroup
	ch := make(chan []*ScanResult, len(scanners))

	for _, s := range scanners {
		wg.Add(1)
		go func(s *pathScanner) {
			defer wg.Done()
			res := s.scan()
			progress.CompleteTask(s)
			ch <- res
		}(s)
	}

	go func() {
		wg.Wait()
		close(ch)
	}()

	for res := range ch {
		results = append(results, res...)
	}
	return results
}

func buildScanners(homeDir string) []*pathScanner {
	goModCache := os.Getenv("GOMODCACHE")
	if goModCache == "" {
		goModCache = filepath.Join(homeDir, "go", "pkg", "mod")
	}

	return []*pathScanner{
		{
			description: "System & application cache",
			paths: []string{
				filepath.Join(homeDir, "Library", "Caches"),
				filepath.Join(homeDir, ".cache"),
				"/Library/Caches",
			},
			filters: []filter{
				sizeFilter(size10M),
				prefixExclusionFilter("com.apple."),
			},
			reason: Cache,
		},
		{
			description: "Sandboxed & Electron app caches",
			globTargets: true,
			paths: []string{
				filepath.Join(homeDir, "Library", "Containers", "*", "Data", "Library", "Caches"),
				filepath.Join(homeDir, "Library", "Group Containers", "*", "Library", "Caches"),
				filepath.Join(homeDir, "Library", "Application Support", "*", "Cache"),
				filepath.Join(homeDir, "Library", "Application Support", "*", "CachedData"),
				filepath.Join(homeDir, "Library", "Application Support", "*", "Code Cache"),
				filepath.Join(homeDir, "Library", "Application Support", "*", "GPUCache"),
				filepath.Join(homeDir, "Library", "Application Support", "*", "DawnCache"),
				filepath.Join(homeDir, "Library", "Application Support", "*", "Service Worker", "CacheStorage"),
				filepath.Join(homeDir, "Library", "Application Support", "Code", "CachedExtensionVSIXs"),
				filepath.Join(homeDir, "Library", "Application Support", "Code", "CachedProfilesData"),
			},
			filters: []filter{
				sizeFilter(size10M),
				containerPrefixExclusionFilter("com.apple."),
			},
			reason: AppCache,
		},
		{
			description: "Developer & package manager caches",
			globTargets: true,
			paths: []string{
				filepath.Join(homeDir, ".npm", "_cacache"),
				filepath.Join(homeDir, "Library", "pnpm", "store"),
				filepath.Join(homeDir, ".yarn", "cache"),
				filepath.Join(homeDir, ".bun", "install", "cache"),
				filepath.Join(goModCache, "cache"),
				filepath.Join(homeDir, ".cargo", "registry", "cache"),
				filepath.Join(homeDir, ".cargo", "registry", "src"),
				filepath.Join(homeDir, ".cargo", "git", "checkouts"),
				filepath.Join(homeDir, ".gradle", "caches"),
				filepath.Join(homeDir, ".m2", "repository"),
				filepath.Join(homeDir, "Library", "Android", "sdk", ".downloadIntermediates"),
				filepath.Join(homeDir, ".conda", "pkgs"),
				filepath.Join(homeDir, ".pyenv", "cache"),
				filepath.Join(homeDir, ".gem", "specs"),
			},
			filters: []filter{sizeFilter(size10M)},
			reason:  DevCache,
		},
		{
			description: "System & application logs",
			paths: []string{
				filepath.Join(homeDir, "Library", "Logs"),
				"/Library/Logs",
				filepath.Join(homeDir, "Library", "Application Support", "CrashReporter"),
			},
			filters: []filter{sizeFilter(size1M)},
			reason:  Log,
		},
		{
			description: "Temporary files",
			paths: []string{
				"/private/tmp",
				"/private/var/tmp",
			},
			filters: []filter{sizeFilter(size1M)},
			reason:  Temp,
		},
		{
			description: "Downloaded installers",
			paths:       []string{filepath.Join(homeDir, "Downloads")},
			filters: []filter{
				extensionFilter(".dmg", ".pkg"),
				sizeFilter(size1M),
			},
			reason: Installer,
		},
		{
			description: "Mail attachment downloads",
			paths:       []string{filepath.Join(homeDir, "Library", "Containers", "com.apple.mail", "Data", "Library", "Mail Downloads")},
			filters:     []filter{sizeFilter(size1M)},
			reason:      MailDownloads,
		},
		{
			description: "Deleted application leftover data",
			paths: []string{
				filepath.Join(homeDir, "Library", "Containers"),
				filepath.Join(homeDir, "Library", "Saved Application State"),
			},
			filters: []filter{
				sizeFilter(size1K),
				prefixExclusionFilter("com.apple."),
				deletedBundleFilter(homeDir),
			},
			reason: DeletedAppData,
		},
		{
			description: "Leftover system updates",
			paths: []string{
				"/macOS Install Data",
				filepath.Join(homeDir, "Library", "InstallerSandboxes"),
				filepath.Join(homeDir, "Library", "iTunes", "iPhone Software Updates"),
			},
			reason: LeftOverUpdateData,
		},
		{
			description: "iPhone backup",
			paths:       []string{filepath.Join(homeDir, "Library", "Application Support", "MobileSync", "Backup")},
			reason:      IphoneBackup,
		},
		{
			description: "Xcode derived data, device support & cache",
			paths: []string{
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "DerivedData"),
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "DocumentationCache"),
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "DocumentationIndex"),
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "iOS DeviceSupport"),
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "watchOS DeviceSupport"),
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "tvOS DeviceSupport"),
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "visionOS DeviceSupport"),
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "Products"),
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "UserData", "Previews"),
				filepath.Join(homeDir, "Library", "Developer", "Xcode", "Archives"),
			},
			filters: []filter{sizeFilter(size1M)},
			reason:  XcodeCache,
		},
		{
			description: "Xcode simulator devices & caches",
			paths: []string{
				filepath.Join(homeDir, "Library", "Developer", "CoreSimulator", "Devices"),
				filepath.Join(homeDir, "Library", "Developer", "CoreSimulator", "Caches"),
			},
			filters: []filter{sizeFilter(size1M)},
			reason:  XcodeSimulator,
		},
	}
}

func sizeFilter(minBytes uint64) filter {
	return func(s *ScanResult) bool { return s.Size >= minBytes }
}

func prefixExclusionFilter(prefix string) filter {
	lower := strings.ToLower(prefix)
	return func(s *ScanResult) bool {
		return !strings.HasPrefix(strings.ToLower(filepath.Base(s.Path)), lower)
	}
}

func containerPrefixExclusionFilter(prefix string) filter {
	lower := strings.ToLower(prefix)
	return func(s *ScanResult) bool {
		parts := strings.Split(filepath.Clean(s.Path), string(os.PathSeparator))
		for i, part := range parts {
			if (part == "Containers" || part == "Group Containers") && i+1 < len(parts) {
				if strings.HasPrefix(strings.ToLower(parts[i+1]), lower) {
					return false
				}
			}
		}
		return true
	}
}

func extensionFilter(exts ...string) filter {
	allowed := make(map[string]struct{}, len(exts))
	for _, ext := range exts {
		allowed[strings.ToLower(ext)] = struct{}{}
	}
	return func(s *ScanResult) bool {
		_, ok := allowed[strings.ToLower(filepath.Ext(s.Path))]
		return ok
	}
}

// deletedBundleFilter matches reverse-DNS bundle-ID entries (e.g. Containers,
// Saved Application State) deterministically against installed CFBundleIdentifiers.
func deletedBundleFilter(homeDir string) filter {
	installed := getInstalledBundleIDs(homeDir)
	return func(s *ScanResult) bool {
		return isDeletedBundle(filepath.Base(s.Path), installed)
	}
}

func isDeletedBundle(base string, installedBundleIDs map[string]struct{}) bool {
	stem := strings.TrimSuffix(strings.ToLower(base), ".savedstate")
	// Only evaluate reverse-DNS bundle IDs (e.g. com.vendor.app).
	if strings.Count(stem, ".") < 2 {
		return false
	}
	for id := range installedBundleIDs {
		if stem == id || strings.HasPrefix(stem, id+".") {
			return false
		}
	}
	return true
}

func getInstalledBundleIDs(homeDir string) map[string]struct{} {
	roots := []string{
		"/Applications",
		"/System/Applications",
		filepath.Join(homeDir, "Applications"),
	}
	ids := make(map[string]struct{})
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if strings.HasSuffix(d.Name(), ".app") {
				if id := readBundleIdentifier(filepath.Join(p, "Contents", "Info.plist")); id != "" {
					ids[strings.ToLower(id)] = struct{}{}
				}
				return filepath.SkipDir
			}
			return nil
		})
	}
	return ids
}

func readBundleIdentifier(plistPath string) string {
	data, err := os.ReadFile(plistPath)
	if err != nil || bytes.HasPrefix(data, []byte("bplist")) {
		return ""
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var wantString bool
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "key":
			var keyName string
			if err := dec.DecodeElement(&keyName, &start); err == nil {
				wantString = (keyName == "CFBundleIdentifier")
			}
		case "string":
			if wantString {
				var val string
				if err := dec.DecodeElement(&val, &start); err == nil {
					return strings.TrimSpace(val)
				}
				return ""
			}
		default:
			wantString = false
		}
	}
}

func (s *pathScanner) scan() []*ScanResult {
	if s.globTargets {
		return s.scanTargets()
	}
	return s.scanChildren()
}

func (s *pathScanner) scanChildren() []*ScanResult {
	var results []*ScanResult
	var wg sync.WaitGroup
	ch := make(chan *ScanResult)

	for _, p := range s.paths {
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			cleanPath := filepath.Clean(p)
			entries, err := os.ReadDir(cleanPath)
			if err != nil {
				log.Printf("failed to read dir %s: %v", cleanPath, err)
				return
			}
			sizes := fetchSubDirSizes(cleanPath)
			for _, entry := range entries {
				info, err := entry.Info()
				if err != nil {
					continue
				}
				fullPath := filepath.Join(cleanPath, entry.Name())
				if r := s.buildResult(fullPath, info, sizes[entry.Name()]); r != nil {
					ch <- r
				}
			}
		}(p)
	}

	go func() {
		wg.Wait()
		close(ch)
	}()

	for r := range ch {
		results = append(results, r)
	}
	return results
}

func (s *pathScanner) scanTargets() []*ScanResult {
	seen := make(map[string]struct{})
	var targets []string
	for _, pattern := range s.paths {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			log.Printf("invalid glob pattern %s: %v", pattern, err)
			continue
		}
		for _, m := range matches {
			clean := filepath.Clean(m)
			if _, ok := seen[clean]; !ok {
				seen[clean] = struct{}{}
				targets = append(targets, clean)
			}
		}
	}
	if len(targets) == 0 {
		return nil
	}

	sizes := fetchTargetSizes(targets)
	var results []*ScanResult
	for _, p := range targets {
		info, err := os.Lstat(p)
		if err != nil {
			continue
		}
		if r := s.buildResult(p, info, sizes[p]); r != nil {
			results = append(results, r)
		}
	}
	return results
}

func (s *pathScanner) buildResult(path string, info fs.FileInfo, dirSize uint64) *ScanResult {
	if isSIPProtected(info) {
		return nil
	}
	var size uint64
	if info.IsDir() {
		size = dirSize
	} else if info.Mode().IsRegular() {
		size = uint64(info.Size())
	} else {
		return nil
	}

	r := ScanResult{
		Path:         path,
		Size:         size,
		ModifiedDate: info.ModTime(),
		Reason:       s.reason,
	}
	for _, f := range s.filters {
		if !f(&r) {
			return nil
		}
	}
	return &r
}

func fetchSubDirSizes(path string) map[string]uint64 {
	sizes := make(map[string]uint64)
	duPath := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(duPath); err == nil {
		duPath = resolved
	}

	output, err := exec.Command("du", "-k", "-d1", duPath).Output()
	if err != nil {
		log.Printf("du returned error for %s (using partial output): %v", duPath, err)
	}

	prefix := duPath + string(os.PathSeparator)
	for line := range strings.SplitSeq(string(output), "\n") {
		if sizeBytes, fullPath, ok := parseDuLine(line); ok {
			if entry, found := strings.CutPrefix(fullPath, prefix); found && len(entry) > 0 {
				sizes[entry] = sizeBytes
			}
		}
	}
	return sizes
}

func fetchTargetSizes(paths []string) map[string]uint64 {
	sizes := make(map[string]uint64, len(paths))
	const batchSize = 100
	for i := 0; i < len(paths); i += batchSize {
		batch := paths[i:min(i+batchSize, len(paths))]
		output, err := exec.Command("du", append([]string{"-sk"}, batch...)...).Output()
		if err != nil {
			log.Printf("du -sk returned error for batch (using partial output): %v", err)
		}
		for line := range strings.SplitSeq(string(output), "\n") {
			if sizeBytes, fullPath, ok := parseDuLine(line); ok {
				sizes[filepath.Clean(fullPath)] = sizeBytes
			}
		}
	}
	return sizes
}

func parseDuLine(line string) (uint64, string, bool) {
	line = strings.TrimSpace(line)
	sizeStr, fullPath, ok := strings.Cut(line, "\t")
	if !ok {
		return 0, "", false
	}
	kb, err := strconv.ParseUint(strings.TrimSpace(sizeStr), 10, 64)
	if err != nil {
		return 0, "", false
	}
	return kb * 1024, fullPath, true
}

func isSIPProtected(info fs.FileInfo) bool {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return stat.Flags&sfRestricted != 0
	}
	return false
}
