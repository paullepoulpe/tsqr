// Command npmscan downloads popular npm packages (and their dependencies) and
// runs the safety-web rule set over them, aggregating violations by rule and
// confidence. It is a research tool for understanding the prevalence of unsafe
// web APIs across the npm ecosystem.
package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/rules/safety_web"
	"github.com/paullepoulpe/tsqr/runner"
)

func main() {
	var (
		topN     = flag.Int("n", 100, "number of top packages to scan")
		withDeps = flag.Bool("deps", true, "include direct dependencies of the top packages")
		workers  = flag.Int("workers", 6, "concurrent package workers")
		maxFiles = flag.Int("max-files", 250, "max source files scanned per package")
		maxBytes = flag.Int64("max-bytes", 256*1024, "skip source files larger than this")
		outPath  = flag.String("out", "scan-results.json", "output JSON path")
		cacheDir = flag.String("cache", "", "tarball cache dir (default: temp)")
		typed    = flag.Bool("typed", true, "use type-aware checking")
	)
	flag.Parse()

	if *cacheDir == "" {
		d, _ := os.MkdirTemp("", "npmscan-")
		*cacheDir = d
	}
	sc := &scanner{
		client:   &http.Client{Timeout: 60 * time.Second},
		cacheDir: *cacheDir,
		maxFiles: *maxFiles,
		maxBytes: *maxBytes,
		typed:    *typed,
	}

	fmt.Fprintln(os.Stderr, "resolving popular packages by weekly downloads...")
	pkgs := sc.topPackages(*topN)
	fmt.Fprintf(os.Stderr, "selected %d top packages\n", len(pkgs))

	if *withDeps {
		pkgs = sc.expandDeps(pkgs)
		fmt.Fprintf(os.Stderr, "expanded to %d packages including direct deps\n", len(pkgs))
	}

	results := sc.scanAll(pkgs, *workers)
	report := buildReport(results)

	if err := writeReport(*outPath, report, results); err != nil {
		fmt.Fprintf(os.Stderr, "writing report: %v\n", err)
		os.Exit(1)
	}
	printSummary(os.Stderr, report)
	fmt.Fprintf(os.Stderr, "\nfull results written to %s\n", *outPath)
}

type scanner struct {
	client   *http.Client
	cacheDir string
	maxFiles int
	maxBytes int64
	typed    bool
}

// --- package selection ---

type pkgRef struct {
	Name         string
	Version      string
	Tarball      string
	Downloads    int
	IsDependency bool
}

func (s *scanner) topPackages(n int) []pkgRef {
	type scored struct {
		name string
		dl   int
	}
	var (
		mu         sync.Mutex
		scoredList []scored
		wg         sync.WaitGroup
		sem        = make(chan struct{}, 12)
	)
	for _, name := range seedPackages {
		wg.Add(1)
		sem <- struct{}{}
		go func(name string) {
			defer wg.Done()
			defer func() { <-sem }()
			dl := s.weeklyDownloads(name)
			mu.Lock()
			scoredList = append(scoredList, scored{name, dl})
			mu.Unlock()
		}(name)
	}
	wg.Wait()
	sort.Slice(scoredList, func(i, j int) bool { return scoredList[i].dl > scoredList[j].dl })
	if n > len(scoredList) {
		n = len(scoredList)
	}
	var out []pkgRef
	for _, sc := range scoredList[:n] {
		out = append(out, pkgRef{Name: sc.name, Downloads: sc.dl})
	}
	return out
}

func (s *scanner) weeklyDownloads(name string) int {
	var body struct {
		Downloads int `json:"downloads"`
	}
	url := "https://api.npmjs.org/downloads/point/last-week/" + name
	if err := s.getJSON(url, &body); err != nil {
		return 0
	}
	return body.Downloads
}

func (s *scanner) expandDeps(top []pkgRef) []pkgRef {
	seen := map[string]bool{}
	for _, p := range top {
		seen[p.Name] = true
	}
	var depNames []string
	for i := range top {
		meta := s.latestMeta(top[i].Name)
		if meta == nil {
			continue
		}
		top[i].Version = meta.Version
		top[i].Tarball = meta.Dist.Tarball
		for dep := range meta.Dependencies {
			if !seen[dep] {
				seen[dep] = true
				depNames = append(depNames, dep)
			}
		}
	}
	sort.Strings(depNames)
	out := top
	for _, name := range depNames {
		out = append(out, pkgRef{Name: name, IsDependency: true})
	}
	return out
}

type npmMeta struct {
	Version string `json:"version"`
	Dist    struct {
		Tarball string `json:"tarball"`
	} `json:"dist"`
	Dependencies map[string]string `json:"dependencies"`
}

func (s *scanner) latestMeta(name string) *npmMeta {
	var m npmMeta
	if err := s.getJSON("https://registry.npmjs.org/"+name+"/latest", &m); err != nil {
		return nil
	}
	return &m
}

// --- scanning ---

type finding struct {
	Rule       string `json:"rule"`
	Confidence string `json:"confidence"`
	File       string `json:"file"`
	Line       int    `json:"line"`
}

type pkgResult struct {
	Name         string    `json:"name"`
	Version      string    `json:"version"`
	Downloads    int       `json:"downloads,omitempty"`
	IsDependency bool      `json:"isDependency"`
	Files        int       `json:"files"`
	Findings     []finding `json:"findings,omitempty"`
	Error        string    `json:"error,omitempty"`
}

func (s *scanner) scanAll(pkgs []pkgRef, workers int) []*pkgResult {
	var (
		results = make([]*pkgResult, len(pkgs))
		wg      sync.WaitGroup
		sem     = make(chan struct{}, workers)
		done    int64
	)
	for i := range pkgs {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = s.scanPackage(pkgs[i])
			n := atomic.AddInt64(&done, 1)
			if n%20 == 0 || int(n) == len(pkgs) {
				fmt.Fprintf(os.Stderr, "  scanned %d/%d packages\n", n, len(pkgs))
			}
		}(i)
	}
	wg.Wait()
	return results
}

func (s *scanner) scanPackage(p pkgRef) *pkgResult {
	res := &pkgResult{Name: p.Name, Version: p.Version, Downloads: p.Downloads, IsDependency: p.IsDependency}

	tarball := p.Tarball
	if tarball == "" {
		meta := s.latestMeta(p.Name)
		if meta == nil {
			res.Error = "metadata fetch failed"
			return res
		}
		res.Version = meta.Version
		tarball = meta.Dist.Tarball
	}

	dir, err := s.fetchAndExtract(p.Name, tarball)
	if err != nil {
		res.Error = "extract: " + err.Error()
		return res
	}
	defer os.RemoveAll(dir)

	files := s.sourceFiles(dir)
	res.Files = len(files)
	if len(files) == 0 {
		return res
	}

	// Run with a recover + timeout so a pathological package can't stall the scan.
	type runResult struct{ diags []tsqr.Diagnostic }
	ch := make(chan runResult, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- runResult{}
			}
		}()
		col := &aggregator{}
		r := runner.Runner{Rules: safety_web.AllRules(), Collector: col}
		_ = r.Run(runner.RunOptions{Files: files, Typed: s.typed, RootDir: dir})
		ch <- runResult{diags: col.diags()}
	}()

	select {
	case rr := <-ch:
		for _, d := range rr.diags {
			rel, _ := filepath.Rel(dir, d.File)
			conf := "high"
			if d.LowConfidence {
				conf = "low"
			}
			res.Findings = append(res.Findings, finding{
				Rule: d.Rule, Confidence: conf, File: filepath.ToSlash(rel), Line: lineOf(d),
			})
		}
	case <-time.After(90 * time.Second):
		res.Error = "scan timeout"
	}
	return res
}

func (s *scanner) sourceFiles(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", ".git", "test", "tests", "__tests__", "example", "examples", "docs":
				return filepath.SkipDir
			}
			return nil
		}
		if len(out) >= s.maxFiles {
			return filepath.SkipAll
		}
		if !isScannable(path) {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Size() > s.maxBytes {
			return nil
		}
		out = append(out, path)
		return nil
	})
	return out
}

func isScannable(path string) bool {
	if strings.HasSuffix(path, ".d.ts") || strings.HasSuffix(path, ".min.js") ||
		strings.HasSuffix(path, ".bundle.js") || strings.Contains(path, ".min.") {
		return false
	}
	switch filepath.Ext(path) {
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts":
		return true
	}
	return false
}

// --- tarball fetch / extract ---

func (s *scanner) fetchAndExtract(name, tarball string) (string, error) {
	dest := filepath.Join(s.cacheDir, "pkg", sanitize(name)+"-"+fmt.Sprint(time.Now().UnixNano()))
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", err
	}
	resp, err := s.client.Get(tarball)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("http %d", resp.StatusCode)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		// Tarballs prefix everything with "package/". Strip it and guard traversal.
		rel := strings.TrimPrefix(hdr.Name, "package/")
		if strings.Contains(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		if !isScannable(rel) && !strings.HasSuffix(rel, ".d.ts") && !strings.HasSuffix(rel, ".json") {
			continue // only keep code, declarations, and manifests
		}
		target := filepath.Join(dest, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			continue
		}
		f, err := os.Create(target)
		if err != nil {
			continue
		}
		_, _ = io.Copy(f, io.LimitReader(tr, 4*1024*1024))
		f.Close()
	}
	return dest, nil
}

func sanitize(name string) string {
	return strings.NewReplacer("/", "_", "@", "").Replace(name)
}

// --- HTTP helper with retry ---

func (s *scanner) getJSON(url string, v any) error {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(1<<attempt) * 200 * time.Millisecond)
		}
		resp, err := s.client.Get(url)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			lastErr = fmt.Errorf("http %d", resp.StatusCode)
			if resp.StatusCode == 404 {
				return lastErr
			}
			continue
		}
		err = json.NewDecoder(resp.Body).Decode(v)
		resp.Body.Close()
		return err
	}
	return lastErr
}
