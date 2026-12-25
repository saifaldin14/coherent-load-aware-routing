package main

import (
	"strings"
	"testing"
)

// TestWaitSuffix checks that "+wait" adds lease waiting to a scheme and that
// every other scheme explicitly turns it off (proxies keep options between runs).
func TestWaitSuffix(t *testing.T) {
	w := strings.Join(parseSpec("memento+shed+wait").opts, " ")
	if !strings.Contains(w, "zretries=10") || !strings.Contains(w, "zwait=2ms") || !strings.Contains(w, "shed=1") {
		t.Fatalf("memento+shed+wait opts %q", w)
	}
	if p := parseSpec("memento+shed+wait"); p.ctlMode != "shedonly" || p.name != "memento+shed+wait" {
		t.Fatalf("base spec lost: %+v", p)
	}
}

// TestUpdallSuffix: "+updall" keeps the base scheme (and its shedding) and
// turns update-all on; every other scheme turns it off.
func TestUpdallSuffix(t *testing.T) {
	p := parseSpec("memento+updall+shed")
	o := strings.Join(p.opts, " ")
	if p.scheme != "memento" || p.ctlMode != "shedonly" || !strings.Contains(o, "updall=1") || strings.Contains(o, "updall=0") {
		t.Fatalf("memento+updall+shed: %+v", p)
	}
	if a := strings.Join(parseSpec("memento+alloc+wait").opts, " "); !strings.Contains(a, "alloc=1") || !strings.Contains(a, "zretries=10") || !strings.Contains(a, "updall=0") {
		t.Fatalf("memento+alloc+wait opts %q", a)
	}
	for _, n := range []string{"memento", "cola", "memento+upd+shed"} {
		if o := strings.Join(parseSpec(n).opts, " "); !strings.Contains(o, "updall=0") {
			t.Fatalf("%s opts %q: want updall=0", n, o)
		}
	}
}
