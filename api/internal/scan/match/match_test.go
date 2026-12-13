package match

import (
	"fmt"
	"testing"

	"modelshelf/api/internal/scan/detect"
)

func fe(rel string, size int64) detect.FileEntry {
	return detect.FileEntry{RelPath: rel, Size: size, Kind: detect.KindOf(rel)}
}

func five(dir string) []detect.FileEntry {
	var out []detect.FileEntry
	for i := 1; i <= 5; i++ {
		out = append(out, fe(fmt.Sprintf("%s/part%d.stl", dir, i), int64(i*100)))
	}
	return out
}

func TestJaccardIdenticalRenamed(t *testing.T) {
	a := FingerprintOf(five("old/files"))
	b := FingerprintOf(five("new/stl"))
	if got := Jaccard(a, b); got != 1.0 {
		t.Fatalf("got %v want 1.0", got)
	}
}

func TestJaccardPartial(t *testing.T) {
	a := FingerprintOf(five("a"))
	b := FingerprintOf([]detect.FileEntry{
		fe("b/part1.stl", 100), fe("b/part2.stl", 200), fe("b/part3.stl", 300),
		fe("b/other.stl", 999),
	})
	if got := Jaccard(a, b); got != 0.5 {
		t.Fatalf("got %v want 0.5", got)
	}
}

func TestFingerprintIgnoresImagesAndOther(t *testing.T) {
	base := five("m")
	want := FingerprintOf(base)
	got := FingerprintOf(append(base, fe("m/x.png", 5), fe("m/x.pdf", 5)))
	if Jaccard(want, got) != 1.0 || len(want) != len(got) {
		t.Fatalf("fingerprint changed: %v vs %v", want, got)
	}
}

func TestFingerprintMultiset(t *testing.T) {
	fp := FingerprintOf([]detect.FileEntry{fe("a/part.stl", 10), fe("b/part.stl", 10)})
	if fp["part.stl\x0010"] != 2 || len(fp) != 1 {
		t.Fatalf("got %v", fp)
	}
}

func TestJaccardEmpty(t *testing.T) {
	if got := Jaccard(Fingerprint{}, Fingerprint{}); got != 0 {
		t.Fatalf("got %v want 0", got)
	}
	if got := Jaccard(nil, FingerprintOf(nil)); got != 0 {
		t.Fatalf("got %v want 0", got)
	}
}

// fpN builds a fingerprint of n distinct files, starting at index off.
func fpN(off, n int) Fingerprint {
	fp := Fingerprint{}
	for i := off; i < off+n; i++ {
		fp[fmt.Sprintf("f%d.stl\x001", i)] = 1
	}
	return fp
}

func TestSuggestThreshold(t *testing.T) {
	missing := []Candidate{{ModelID: 1, FP: fpN(0, 4)}}
	half := []Candidate{{ModelID: 10, FP: fpN(2, 2)}} // shares f2,f3; union 4 => 0.5
	if got := Suggest(missing, half, DefaultThreshold); len(got) != 0 {
		t.Fatalf("0.5 should not suggest: %v", got)
	}
	// 3 shared of union 5 => 0.6
	sixty := []Candidate{{ModelID: 11, FP: fpN(1, 4)}} // f1..f4 vs f0..f3: shared 3, union 5
	got := Suggest(missing, sixty, DefaultThreshold)
	if len(got) != 1 || got[0].MissingID != 1 || got[0].CandidateID != 11 || got[0].Score != 0.6 {
		t.Fatalf("got %v", got)
	}
}

func TestSuggestUniqueClaim(t *testing.T) {
	cand := Candidate{ModelID: 100, FP: fpN(0, 5)}
	alt := Candidate{ModelID: 101, FP: fpN(0, 4)}
	m1 := Candidate{ModelID: 1, FP: fpN(0, 5)} // 1.0 with 100, 0.8 with 101
	m2 := Candidate{ModelID: 2, FP: fpN(0, 4)} // 0.8 with 100, 1.0 with 101
	m3 := Candidate{ModelID: 3, FP: fpN(0, 5)} // ties m1 for 100
	got := Suggest([]Candidate{m1, m2}, []Candidate{cand, alt}, DefaultThreshold)
	if len(got) != 2 || got[0].MissingID != 1 || got[0].CandidateID != 100 ||
		got[1].MissingID != 2 || got[1].CandidateID != 101 {
		t.Fatalf("got %v", got)
	}
	// higher score wins the only candidate; loser gets nothing
	got = Suggest([]Candidate{m2, m1}, []Candidate{cand}, DefaultThreshold)
	if len(got) != 1 || got[0].MissingID != 1 || got[0].Score != 1.0 {
		t.Fatalf("got %v", got)
	}
	// tie: lower MissingID wins
	got = Suggest([]Candidate{m3, m1}, []Candidate{cand}, DefaultThreshold)
	if len(got) != 1 || got[0].MissingID != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestSuggestExceptSkipsBeforeClaim(t *testing.T) {
	cand := Candidate{ModelID: 100, FP: fpN(0, 5)}
	alt := Candidate{ModelID: 101, FP: fpN(0, 4)}
	m1 := Candidate{ModelID: 1, FP: fpN(0, 5)} // 1.0 with 100 (skipped), 0.8 with 101
	skip := func(m, c int64) bool { return m == 1 && c == 100 }
	got := SuggestExcept([]Candidate{m1}, []Candidate{cand, alt}, DefaultThreshold, skip)
	if len(got) != 1 || got[0].CandidateID != 101 || got[0].Score != 0.8 {
		t.Fatalf("got %v", got)
	}
}
