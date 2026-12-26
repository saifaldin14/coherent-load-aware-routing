// Command tracetool analyses samples of the public Twitter cache traces
// (Yang et al., OSDI'20). It writes the empirical value-size distribution used
// by the synthetic workload and checks that the synthetic Zipfian skew is
// realistic by fitting the same rank-frequency exponent to both.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"

	"chash/internal/stats"
	"chash/workload"
)

// fitAlpha fits log(freq) = c - alpha*log(rank) over ranks 1..top.
func fitAlpha(counts []int, top int) float64 {
	sort.Sort(sort.Reverse(sort.IntSlice(counts)))
	if top > len(counts) {
		top = len(counts)
	}
	var sx, sy, sxx, sxy float64
	n := 0.0
	for i := 0; i < top; i++ {
		if counts[i] == 0 {
			break
		}
		x := math.Log(float64(i + 1))
		y := math.Log(float64(counts[i]))
		sx, sy, sxx, sxy = sx+x, sy+y, sxx+x*x, sxy+x*y
		n++
	}
	return -(n*sxy - sx*sy) / (n*sxx - sx*sx)
}

// topShare is the fraction of requests that go to the most popular 1% of keys.
func topShare(counts []int, total int) float64 {
	sort.Sort(sort.Reverse(sort.IntSlice(counts)))
	k := len(counts) / 100
	if k == 0 {
		k = 1
	}
	s := 0
	for _, c := range counts[:k] {
		s += c
	}
	return float64(s) / float64(total)
}

func main() {
	traces := flag.String("traces", "data/twitter/cluster12.sample.csv,data/twitter/cluster34.sample.csv,data/twitter/cluster52.sample.csv", "trace samples")
	sizesOut := flag.String("sizes-out", "data/value_sizes_cluster34.txt", "write value sizes of this cluster")
	sizesFrom := flag.String("sizes-from", "cluster34", "cluster whose value sizes are written")
	out := flag.String("out", "results/trace_validation.csv", "validation table")
	surveyName := flag.String("survey", "", "simulate delete against update on the trace on stdin and write CSV rows under this name")
	rows := flag.Int("rows", 5_000_000, "-survey: trace rows read")
	warm := flag.Int("warm", 2_400_000, "-survey: requests that warm the cache")
	measure := flag.Int("measure", 0, "-survey: requests measured after -warm (0: all)")
	windows := flag.String("windows", "1,10,-1", "-survey: refill windows in seconds (negative: no refills)")
	sizesIn := flag.String("sizes-in", "data/value_sizes_cluster34.txt", "-survey: sizes of values the trace never shows")
	minCap := flag.Int64("min-cap", 0, "-survey: smallest total cache capacity in bytes")
	fracs := flag.String("explore", "", "-survey: run the exploratory policies at these cache fractions instead")
	flag.BoolVar(&exploreCauses, "causes", false, "with -explore: classify delete's misses and vary the adaptive policy's settings")
	flag.BoolVar(&exploreRobust, "robust", false, "with -explore: repeat the comparison with causal sizes and with TTLs")
	flag.BoolVar(&exploreMargin, "margin", false, "with -explore: vary the margin by which another action must beat delete")
	flag.BoolVar(&explorePolicies, "policies", false, "with -explore: the fixed actions, the online policy and object-level policies in one pass")
	splitDir := flag.String("meta-split", "", "split Meta's kvcache/202401 trace on stdin by application into this directory")
	splitMid := flag.Int64("meta-mid", 0, "-meta-split: op_time at which the second half begins")
	metaRun := flag.String("meta-run", "", "with -explore: run -policies on this file of -meta-split")
	metaVariant := flag.String("meta-variant", "", "-meta-run: interpretation of the trace (shuffled, allsets, nosets, same or prior)")
	metaAnchored := flag.Bool("meta-anchored", false, "-meta-run: measure the reads and use the byte budget of the main interpretation")
	switchOf := flag.String("switch", "", "two Twitter trace files a.csv,b.csv, replayed one after the other")
	header := flag.Bool("header", false, "print the -survey CSV header and exit")
	flag.Parse()
	for _, x := range strings.Split(*fracs, ",") {
		if x == "" {
			continue
		}
		v, err := strconv.ParseFloat(x, 64)
		if err != nil {
			log.Fatal(err)
		}
		exploreFracs = append(exploreFracs, v)
	}
	if *header {
		if exploreFracs != nil {
			if explorePolicies {
				fmt.Println(policiesHeader)
			} else if exploreMargin {
				fmt.Println(marginHeader)
			} else if exploreRobust {
				fmt.Println(robustHeader)
			} else if exploreCauses {
				fmt.Println(causesHeader)
			} else {
				fmt.Println(exploreHeader)
			}
			return
		}
		fmt.Println(surveyHeader)
		return
	}
	if *splitDir != "" {
		metaSplit(os.Stdin, *splitDir, *splitMid, int64(*rows), 1_000_000)
		return
	}
	if *metaRun != "" || *switchOf != "" {
		sizes, err := workload.LoadSizes(*sizesIn)
		if err != nil {
			log.Fatal(err)
		}
		if *metaRun != "" {
			switch *metaVariant {
			case "", "shuffled", "allsets", "nosets", "same", "prior":
			default:
				log.Fatalf("unknown Meta interpretation: %q", *metaVariant)
			}
			name := strings.TrimSuffix((*metaRun)[strings.LastIndex(*metaRun, "/")+1:], ".bin")
			if *metaAnchored {
				if *metaVariant == "shuffled" {
					log.Fatal("a shuffled second has no fixed position to start measuring from")
				}
				reqs, from, data := readMetaAnchored(*metaRun, *metaVariant, sizes)
				_, keys := dataOf(reqs)
				policies(os.Stdout, name, reqs, data, keys, from, exploreFracs)
				return
			}
			reqs := readMeta(*metaRun, *metaVariant, sizes)
			data, keys := dataOf(reqs)
			policies(os.Stdout, name, reqs, data, keys, len(reqs)*48/100, exploreFracs)
			return
		}
		var in [2][]workload.Request
		var names [2]string
		for i, path := range strings.SplitN(*switchOf, ",", 2) {
			recs, err := workload.ReadTrace(path, *rows)
			if err != nil {
				log.Fatal(err)
			}
			view, _ := workload.Interpret(recs, 1)
			names[i] = strings.TrimSuffix(path[strings.LastIndex(path, "/")+1:], ".csv")
			in[i] = workload.NewReplay(view, sizes.WithMin(8), names[i]+":").Requests()
		}
		switchRun(os.Stdout, names[0], names[1], in[0], in[1])
		return
	}
	if *surveyName != "" {
		sizes, err := workload.LoadSizes(*sizesIn)
		if err != nil {
			log.Fatal(err)
		}
		var ws []int64
		for _, x := range strings.Split(*windows, ",") {
			v, err := strconv.ParseInt(x, 10, 64)
			if err != nil {
				log.Fatal(err)
			}
			ws = append(ws, v)
		}
		recs, err := workload.ScanTrace(os.Stdin, *rows)
		if err != nil {
			log.Fatal(err)
		}
		survey(os.Stdout, *surveyName, recs, sizes.WithMin(8), ws, *warm, *measure, *minCap)
		return
	}

	fh, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	w := csv.NewWriter(fh)
	_ = w.Write([]string{"source", "requests", "distinct_keys", "read_ratio", "value_p50", "value_p90", "value_p99", "value_mean", "alpha_fit_top1000", "alpha_fit_top10000", "top1pct_share"})
	for _, path := range strings.Split(*traces, ",") {
		recs, err := workload.ReadTrace(path, 0)
		if err != nil {
			log.Fatal(err)
		}
		freq := map[string]int{}
		reads := 0
		var sizes []float64
		for _, r := range recs {
			freq[r.Key]++
			if r.Op == "get" || r.Op == "gets" {
				reads++
			}
			if r.ValueSize > 0 {
				sizes = append(sizes, float64(r.ValueSize))
			}
		}
		counts := make([]int, 0, len(freq))
		for _, c := range freq {
			counts = append(counts, c)
		}
		name := strings.TrimSuffix(path[strings.LastIndex(path, "/")+1:], ".sample.csv")
		mean := 0.0
		for _, s := range sizes {
			mean += s
		}
		mean /= float64(len(sizes))
		_ = w.Write([]string{name, fmt.Sprint(len(recs)), fmt.Sprint(len(freq)), fmt.Sprintf("%.4f", float64(reads)/float64(len(recs))),
			fmt.Sprint(stats.Percentile(sizes, 0.5)), fmt.Sprint(stats.Percentile(sizes, 0.9)), fmt.Sprint(stats.Percentile(sizes, 0.99)),
			fmt.Sprintf("%.1f", mean), fmt.Sprintf("%.3f", fitAlpha(append([]int(nil), counts...), 1000)),
			fmt.Sprintf("%.3f", fitAlpha(append([]int(nil), counts...), 10000)), fmt.Sprintf("%.3f", topShare(counts, len(recs)))})
		if name == *sizesFrom {
			sf, err := os.Create(*sizesOut)
			if err != nil {
				log.Fatal(err)
			}
			// Keep an evenly strided subsample of at most 50k sizes.
			stride := len(sizes)/50000 + 1
			fmt.Fprintf(sf, "# non-zero value sizes from %s (every %d-th of %d samples)\n", path, stride, len(sizes))
			for i := 0; i < len(sizes); i += stride {
				fmt.Fprintf(sf, "%d\n", int(sizes[i]))
			}
			sf.Close()
		}
		log.Printf("%s: %d requests, %d keys", name, len(recs), len(freq))

		// Synthetic comparison: same number of requests and distinct keys.
		for _, alpha := range []float64{0.6, 0.9, 0.99, 1.2} {
			z := workload.NewZipf(len(freq), alpha)
			rng := rand.New(rand.NewSource(1))
			sc := make([]int, len(freq))
			for i := 0; i < len(recs); i++ {
				sc[z.Next(rng)]++
			}
			nz := []int{}
			for _, c := range sc {
				if c > 0 {
					nz = append(nz, c)
				}
			}
			_ = w.Write([]string{fmt.Sprintf("zipf%.2f-like-%s", alpha, name), fmt.Sprint(len(recs)), fmt.Sprint(len(nz)), "", "", "", "", "",
				fmt.Sprintf("%.3f", fitAlpha(append([]int(nil), nz...), 1000)), fmt.Sprintf("%.3f", fitAlpha(append([]int(nil), nz...), 10000)),
				fmt.Sprintf("%.3f", topShare(nz, len(recs)))})
		}
	}
	w.Flush()
	fh.Close()
}
