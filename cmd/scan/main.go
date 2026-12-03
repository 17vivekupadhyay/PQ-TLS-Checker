// Command scan checks every site in data/sites.csv with the same probe the
// server uses and writes data/report.json.
//
//	go run ./cmd/scan
//	go run ./cmd/scan -compare data/report-previous.json   # list verdict changes
package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"pqtls/internal/netguard"
	"pqtls/internal/probe"
)

const methodNote = "Each site was checked with up to three TLS handshakes to port 443 from a single " +
	"location, without sending any HTTP request. A site counts as supporting hybrid post-quantum " +
	"key exchange when, offered X25519MLKEM768 alongside classical groups as a browser would, it " +
	"negotiates X25519MLKEM768. This measures key exchange only, not certificates or authentication."

type Report struct {
	ScanDate  time.Time    `json:"scanDate"`
	GoVersion string       `json:"goVersion"`
	Method    string       `json:"method"`
	Sites     []SiteResult `json:"sites"`
}

type SiteResult struct {
	Domain string        `json:"domain"`
	Name   string        `json:"name"`
	Sector string        `json:"sector"`
	Result *probe.Result `json:"result"`
}

func main() {
	sitesPath := flag.String("sites", "data/sites.csv", "CSV of domain,name,sector")
	outPath := flag.String("out", "data/report.json", "where to write the report")
	parallel := flag.Int("parallel", 4, "maximum checks in flight")
	interval := flag.Duration("interval", time.Second, "delay between starting checks")
	compare := flag.String("compare", "", "previous report.json; print sites whose verdict changed")
	flag.Parse()

	sites, err := readSites(*sitesPath)
	if err != nil {
		log.Fatal(err)
	}

	prober := probe.New()
	results := make([]SiteResult, len(sites))
	sem := make(chan struct{}, *parallel)
	var wg sync.WaitGroup
	for i, s := range sites {
		if i > 0 {
			time.Sleep(*interval)
		}
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			s.Result = prober.Check(context.Background(), s.Domain)
			results[i] = s
			log.Printf("%-28s %s", s.Domain, s.Result.Verdict)
		}()
	}
	wg.Wait()

	rep := Report{
		ScanDate:  time.Now().UTC().Truncate(time.Second),
		GoVersion: runtime.Version(),
		Method:    methodNote,
		Sites:     results,
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*outPath, append(b, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %s (%d sites)", *outPath, len(results))

	if *compare != "" {
		if err := printChanges(*compare, rep); err != nil {
			log.Fatal(err)
		}
	}
}

func readSites(path string) ([]SiteResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = 3
	var sites []SiteResult
	seen := map[string]bool{}
	for line := 1; ; line++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if line == 1 && strings.EqualFold(rec[0], "domain") {
			continue
		}
		host, err := netguard.ValidateHost(rec[0])
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %q: %w", path, line, rec[0], err)
		}
		if seen[host] {
			return nil, fmt.Errorf("%s line %d: duplicate domain %s", path, line, host)
		}
		seen[host] = true
		sites = append(sites, SiteResult{Domain: host, Name: strings.TrimSpace(rec[1]), Sector: strings.TrimSpace(rec[2])})
	}
	return sites, nil
}

// printChanges lists sites whose verdict differs from a previous scan. CDN
// edges can vary, so rerun these before publishing.
func printChanges(prevPath string, cur Report) error {
	b, err := os.ReadFile(prevPath)
	if err != nil {
		return err
	}
	var prev Report
	if err := json.Unmarshal(b, &prev); err != nil {
		return err
	}
	old := map[string]probe.Verdict{}
	for _, s := range prev.Sites {
		old[s.Domain] = s.Result.Verdict
	}
	changed := 0
	for _, s := range cur.Sites {
		if v, ok := old[s.Domain]; ok && v != s.Result.Verdict {
			fmt.Printf("CHANGED %-28s %s -> %s\n", s.Domain, v, s.Result.Verdict)
			changed++
		}
	}
	fmt.Printf("%d of %d sites changed verdict since %s\n", changed, len(cur.Sites), prev.ScanDate.Format("2006-01-02"))
	return nil
}
