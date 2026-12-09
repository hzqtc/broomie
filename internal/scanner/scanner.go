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
	size10M = 10 * 1024 * 1024
	size1M  = 1024 * 1024
	size1K  = 1024
)

type scanner interface {
	scan() []*ScanResult
}

type scannerTask struct {
	scanner     scanner
	description string
}

func ScanForJunk(progress *ScanProgress) []*ScanResult {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		log.Printf("failed to get user's home dir: %v", err)
		return nil
	}

	tasks := buildScannerTasks(homeDir)
	for _, t := range tasks {
		progress.AddTask(t.scanner, t.description)
	}

	results := []*ScanResult{}
	var wg sync.WaitGroup
	ch := make(chan []*ScanResult, len(tasks))

	for _, t := range tasks {
		wg.Add(1)
		go func(s scanner) {
			defer wg.Done()
			res := s.scan()
			progress.CompleteTask(s)
			ch <- res
		}(t.scanner)
	}

	go func() {
		wg.Wait()
		close(ch)
	}()

	for result := range ch {
		results = append(results, result...)
	}

	return results
}

func buildScannerTasks(homeDir string) []scannerTask {
	goModCache := os.Getenv("GOMODCACHE")
	if goModCache == "" {
		goModCache = filepath.Join(homeDir, "go", "pkg", "mod")
	}

	return []scannerTask{
		{
			description: "System & application cache",
			scanner: &pathScannerWithFilter{
				paths: []string{
					filepath.Join(homeDir, "Library", "Caches"),
					filepath.Join(homeDir, ".cache"),
					"/Library/Caches",
				},
				filters: []filter{
					sizeFilter(size10M),
					prefixExclusionFilter("com.apple."), // Exclude Apple built-in apps
				},
				reason: Cache,
			},
		},
		{
			description: "Sandboxed & Electron app caches",
			scanner: &targetPathScanner{
				patterns: []string{
					// Sandboxed Mac App Store & Group Container caches
					filepath.Join(homeDir, "Library", "Containers", "*", "Data", "Library", "Caches"),
					filepath.Join(homeDir, "Library", "Group Containers", "*", "Library", "Caches"),
					// Electron / Chromium app caches stored in Application Support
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
		},
		{
			description: "Developer & package manager caches",
			scanner: &targetPathScanner{
				patterns: []string{
					// JS / Node
					filepath.Join(homeDir, ".npm", "_cacache"),
					filepath.Join(homeDir, "Library", "pnpm", "store"),
					filepath.Join(homeDir, ".yarn", "cache"),
					filepath.Join(homeDir, ".bun", "install", "cache"),
					// Go
					filepath.Join(goModCache, "cache"),
					// Rust
					filepath.Join(homeDir, ".cargo", "registry", "cache"),
					filepath.Join(homeDir, ".cargo", "registry", "src"),
					filepath.Join(homeDir, ".cargo", "git", "checkouts"),
					// Java / Android
					filepath.Join(homeDir, ".gradle", "caches"),
					filepath.Join(homeDir, ".m2", "repository"),
					filepath.Join(homeDir, "Library", "Android", "sdk", ".downloadIntermediates"),
					// Python / Ruby
					filepath.Join(homeDir, ".conda", "pkgs"),
					filepath.Join(homeDir, ".pyenv", "cache"),
					filepath.Join(homeDir, ".gem", "specs"),
				},
				filters: []filter{
					sizeFilter(size10M),
				},
				reason: DevCache,
			},
		},
		{
			description: "System & application logs",
			scanner: &pathScannerWithFilter{
				paths: []string{
					filepath.Join(homeDir, "Library", "Logs"),
					"/Library/Logs",
					filepath.Join(homeDir, "Library", "Application Support", "CrashReporter"),
				},
				filters: []filter{
					sizeFilter(size1M),
				},
				reason: Log,
			},
		},
		{
			description: "Temporary files",
			scanner: &pathScannerWithFilter{
				paths: []string{
					"/private/tmp",
					"/private/var/tmp",
				},
				filters: []filter{
					sizeFilter(size1M),
				},
				reason: Temp,
			},
		},
		{
			description: "Downloaded installers",
			scanner: &pathScannerWithFilter{
				paths: []string{
					filepath.Join(homeDir, "Downloads"),
				},
				filters: []filter{
					extensionFilter(".dmg", ".pkg"),
					sizeFilter(size1M),
				},
				reason: Installer,
			},
		},
		{
			description: "Mail attachment downloads",
			scanner: &pathScannerWithFilter{
				paths: []string{
					filepath.Join(homeDir, "Library", "Containers", "com.apple.mail", "Data", "Library", "Mail Downloads"),
				},
				filters: []filter{
					sizeFilter(size1M),
				},
				reason: MailDownloads,
			},
		},
		{
			description: "Deleted application leftover data",
			scanner: &pathScannerWithFilter{
				paths: []string{
					filepath.Join(homeDir, "Library", "Application Support"),
					filepath.Join(homeDir, "Library", "Containers"),
					filepath.Join(homeDir, "Library", "Saved Application State"),
					filepath.Join(homeDir, "Library", "Preferences"),
				},
				filters: []filter{
					sizeFilter(size1K),
					prefixExclusionFilter("com.apple."), // Exclude Apple built-in apps
					deletedAppDataFilter(homeDir),       // Only keep app data of deleted apps
				},
				reason: DeletedAppData,
			},
		},
		{
			description: "Leftover system updates",
			scanner: &pathScannerWithFilter{
				paths: []string{
					"/macOS Install Data",
					filepath.Join(homeDir, "Library", "InstallerSandboxes"),
					filepath.Join(homeDir, "Library", "iTunes", "iPhone Software Updates"),
				},
				reason: LeftOverUpdateData,
			},
		},
		{
			description: "iPhone backup",
			scanner: &pathScannerWithFilter{
				paths: []string{
					filepath.Join(homeDir, "Library", "Application Support", "MobileSync", "Backup"),
				},
				reason: IphoneBackup,
			},
		},
		{
			description: "Xcode derived data, device support & cache",
			scanner: &pathScannerWithFilter{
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
				filters: []filter{
					sizeFilter(size1M),
				},
				reason: XcodeCache,
			},
		},
		{
			description: "Xcode simulator devices & caches",
			scanner: &pathScannerWithFilter{
				paths: []string{
					filepath.Join(homeDir, "Library", "Developer", "CoreSimulator", "Devices"),
					filepath.Join(homeDir, "Library", "Developer", "CoreSimulator", "Caches"),
				},
				filters: []filter{
					sizeFilter(size1M),
				},
				reason: XcodeSimulator,
			},
		},
	}
}

type filter func(*ScanResult) bool

// pathScannerWithFilter scans the immediate children of each directory in paths.
type pathScannerWithFilter struct {
	paths   []string
	filters []filter
	reason  Reason
}

// targetPathScanner expands glob patterns and treats each matched path itself as a scan result.
type targetPathScanner struct {
	patterns []string
	filters  []filter
	reason   Reason
}

func sizeFilter(size uint64) filter {
	return func(s *ScanResult) bool {
		return s.Size >= size
	}
}

func prefixExclusionFilter(prefix string) filter {
	lowerPrefix := strings.ToLower(prefix)
	return func(s *ScanResult) bool {
		return !strings.HasPrefix(strings.ToLower(filepath.Base(s.Path)), lowerPrefix)
	}
}

// containerPrefixExclusionFilter excludes paths inside Containers/Group Containers
// whose container bundle ID starts with prefix (e.g. "com.apple.").
func containerPrefixExclusionFilter(prefix string) filter {
	lowerPrefix := strings.ToLower(prefix)
	return func(s *ScanResult) bool {
		parts := strings.Split(filepath.Clean(s.Path), string(os.PathSeparator))
		for i, part := range parts {
			if (part == "Containers" || part == "Group Containers") && i+1 < len(parts) {
				if strings.HasPrefix(strings.ToLower(parts[i+1]), lowerPrefix) {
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

// macOSSystemAppSupportDirs lists built-in macOS directories in ~/Library/Application Support
// and ~/Library/Preferences that do not start with "com.apple." and should not be flagged as deleted apps.
var macOSSystemAppSupportDirs = map[string]struct{}{
	"addressbook":             {},
	"app store":               {},
	"apple":                   {},
	"caches":                  {},
	"callhistorydb":           {},
	"callhistorytransactions": {},
	"clouddocs":               {},
	"crashreporter":           {},
	"default":                 {},
	"dock":                    {},
	"fileprovider":            {},
	"icloud":                  {},
	"knowledge":               {},
	"mobilesync":              {},
	"quick look":              {},
	"syncservices":            {},
}

type installedApp struct {
	nameLower        string
	compactName      string
	bundleIDLower    string
	bundleNameLower  string
	displayNameLower string
	vendorLower      string
	words            []string
}

func newInstalledApp(name, bundleID, bundleName, displayName string) installedApp {
	nameLower := strings.ToLower(strings.TrimSpace(name))
	bundleIDLower := strings.ToLower(strings.TrimSpace(bundleID))
	bundleNameLower := strings.ToLower(strings.TrimSpace(bundleName))
	displayNameLower := strings.ToLower(strings.TrimSpace(displayName))

	var words []string
	for _, w := range strings.FieldsFunc(nameLower, func(r rune) bool {
		return r == ' ' || r == '-' || r == '_' || r == '.'
	}) {
		if len(w) >= 4 {
			words = append(words, w)
		}
	}

	return installedApp{
		nameLower:        nameLower,
		compactName:      strings.ReplaceAll(nameLower, " ", ""),
		bundleIDLower:    bundleIDLower,
		bundleNameLower:  bundleNameLower,
		displayNameLower: displayNameLower,
		vendorLower:      extractVendorFromBundleID(bundleIDLower),
		words:            words,
	}
}

func extractVendorFromBundleID(bundleIDLower string) string {
	parts := strings.Split(bundleIDLower, ".")
	if len(parts) < 3 {
		return ""
	}
	vendor := parts[1]
	if len(vendor) < 3 {
		return ""
	}
	return vendor
}

func getInstalledCLITools() map[string]struct{} {
	tools := make(map[string]struct{})
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				tools[strings.ToLower(entry.Name())] = struct{}{}
			}
		}
	}
	return tools
}

// Returns true if the ScanResult belongs to a deleted app.
func deletedAppDataFilter(homeDir string) filter {
	apps := getInstalledApps(homeDir)
	cliTools := getInstalledCLITools()
	return func(s *ScanResult) bool {
		return isDeletedAppData(filepath.Base(s.Path), apps, cliTools)
	}
}

func isDeletedAppData(base string, apps []installedApp, cliTools map[string]struct{}) bool {
	baseLower := strings.ToLower(base)
	if _, isSystem := macOSSystemAppSupportDirs[baseLower]; isSystem {
		return false
	}
	if _, isCLI := cliTools[baseLower]; isCLI {
		return false
	}

	stem := strings.TrimSuffix(baseLower, ".plist")
	stem = strings.TrimSuffix(stem, ".savedstate")

	for _, app := range apps {
		if app.bundleIDLower != "" && (stem == app.bundleIDLower || strings.HasPrefix(stem, app.bundleIDLower+".")) {
			return false
		}
		if stem == app.nameLower ||
			(app.bundleNameLower != "" && stem == app.bundleNameLower) ||
			(app.displayNameLower != "" && stem == app.displayNameLower) ||
			(len(app.compactName) >= 4 && stem == app.compactName) {
			return false
		}
		// Match vendor folders (e.g., ~/Library/Application Support/Google for com.google.Chrome)
		// only on exact folder name equality so uninstalled sibling bundle IDs are still detected.
		if app.vendorLower != "" && stem == app.vendorLower {
			return false
		}
		for _, w := range app.words {
			if stem == w {
				return false
			}
		}
		// Require a minimum length for substring checks to avoid false matches like "R" or "Go".
		if len(app.nameLower) >= 4 && strings.Contains(stem, app.nameLower) {
			return false
		}
		if len(app.compactName) >= 5 && strings.Contains(stem, app.compactName) {
			return false
		}
	}
	return true
}

func getInstalledApps(homeDir string) []installedApp {
	paths := []string{
		"/Applications",
		"/System/Applications",
		filepath.Join(homeDir, "Applications"),
	}
	var apps []installedApp
	for _, root := range paths {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			if name, isApp := strings.CutSuffix(d.Name(), ".app"); isApp {
				bundleID, bundleName, displayName := readBundleInfo(filepath.Join(p, "Contents", "Info.plist"))
				apps = append(apps, newInstalledApp(name, bundleID, bundleName, displayName))
				// Don't descend inside an .app bundle
				return filepath.SkipDir
			}
			return nil
		})
	}
	return apps
}

// readBundleInfo extracts CFBundleIdentifier, CFBundleName, and CFBundleDisplayName
// from an XML Info.plist file. Returns empty strings if the file cannot be read or is binary.
func readBundleInfo(plistPath string) (bundleID, bundleName, displayName string) {
	data, err := os.ReadFile(plistPath)
	if err != nil || bytes.HasPrefix(data, []byte("bplist")) {
		return "", "", ""
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var currentKey string
	for {
		tok, err := dec.Token()
		if err != nil {
			return bundleID, bundleName, displayName
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "key":
			var keyName string
			if err := dec.DecodeElement(&keyName, &start); err == nil {
				currentKey = keyName
			}
		case "string":
			if currentKey != "" {
				var val string
				if err := dec.DecodeElement(&val, &start); err == nil {
					val = strings.TrimSpace(val)
					switch currentKey {
					case "CFBundleIdentifier":
						bundleID = val
					case "CFBundleName":
						bundleName = val
					case "CFBundleDisplayName":
						displayName = val
					}
				}
				currentKey = ""
			}
		default:
			currentKey = ""
		}
	}
}

func (s *pathScannerWithFilter) scan() []*ScanResult {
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
				if r := s.processEntry(filepath.Join(cleanPath, entry.Name()), entry, sizes[entry.Name()]); r != nil {
					ch <- r
				}
			}
		}(p)
	}

	go func() {
		wg.Wait()
		close(ch)
	}()

	for result := range ch {
		results = append(results, result)
	}

	return results
}

func (s *pathScannerWithFilter) processEntry(path string, entry fs.DirEntry, dirSize uint64) *ScanResult {
	info, err := entry.Info()
	if err != nil {
		log.Printf("failed to stat path %s: %v", path, err)
		return nil
	}
	if isSIPProtected(info) {
		return nil
	}

	var size uint64
	if info.IsDir() {
		size = dirSize
	} else if info.Mode().IsRegular() {
		size = uint64(info.Size())
	} else {
		// Skip symlinks, sockets, pipes, etc.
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

func (s *targetPathScanner) scan() []*ScanResult {
	seen := make(map[string]struct{})
	var targets []string
	for _, pattern := range s.patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			log.Printf("invalid glob pattern %s: %v", pattern, err)
			continue
		}
		for _, m := range matches {
			clean := filepath.Clean(m)
			if _, ok := seen[clean]; ok {
				continue
			}
			seen[clean] = struct{}{}
			targets = append(targets, clean)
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
			log.Printf("failed to stat target %s: %v", p, err)
			continue
		}
		if isSIPProtected(info) {
			continue
		}
		var size uint64
		if info.IsDir() {
			size = sizes[p]
		} else if info.Mode().IsRegular() {
			size = uint64(info.Size())
		} else {
			continue
		}

		r := ScanResult{
			Path:         p,
			Size:         size,
			ModifiedDate: info.ModTime(),
			Reason:       s.reason,
		}
		keep := true
		for _, f := range s.filters {
			if !f(&r) {
				keep = false
				break
			}
		}
		if keep {
			results = append(results, &r)
		}
	}
	return results
}

// Fetch subdir sizes using `du`, which is faster than filepath.WalkDir().
func fetchSubDirSizes(path string) map[string]uint64 {
	sizes := make(map[string]uint64)
	cleanPath := filepath.Clean(path)
	// Resolve symlinks (e.g., /tmp -> /private/tmp) so `du` traverses into the directory.
	duPath := cleanPath
	if resolved, err := filepath.EvalSymlinks(cleanPath); err == nil {
		duPath = resolved
	}

	// -k: output in 1024-byte blocks
	// -d1: depth = 1 -> immediate subdirectories
	cmd := exec.Command("du", "-k", "-d1", duPath)
	output, err := cmd.Output()
	if err != nil {
		// `du` exits non-zero if any single subdirectory has a permission error,
		// while still printing valid sizes for all other readable entries.
		log.Printf("du returned error for %s (using partial output): %v", duPath, err)
	}

	prefix := duPath + string(os.PathSeparator)
	for line := range strings.SplitSeq(string(output), "\n") {
		sizeBytes, fullPath, ok := parseDuLine(line)
		if !ok {
			continue
		}
		if entry, found := strings.CutPrefix(fullPath, prefix); found && len(entry) > 0 {
			sizes[entry] = sizeBytes
		}
	}
	return sizes
}

// fetchTargetSizes runs batched `du -sk` calls for explicit target paths.
func fetchTargetSizes(paths []string) map[string]uint64 {
	sizes := make(map[string]uint64, len(paths))
	const batchSize = 100
	for i := 0; i < len(paths); i += batchSize {
		end := min(i+batchSize, len(paths))
		batch := paths[i:end]
		args := append([]string{"-sk"}, batch...)
		cmd := exec.Command("du", args...)
		output, err := cmd.Output()
		if err != nil {
			log.Printf("du -sk returned error for batch (using partial output): %v", err)
		}
		for line := range strings.SplitSeq(string(output), "\n") {
			sizeBytes, fullPath, ok := parseDuLine(line)
			if !ok {
				continue
			}
			sizes[filepath.Clean(fullPath)] = sizeBytes
		}
	}
	return sizes
}

func parseDuLine(line string) (uint64, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return 0, "", false
	}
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

const sfRestricted = 0x00080000 // macOS SIP restricted flag (SF_RESTRICTED)

func isSIPProtected(info fs.FileInfo) bool {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return stat.Flags&sfRestricted != 0
	}
	return false
}
