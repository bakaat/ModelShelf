// Package match fingerprints models by their files and suggests renames.
package match

import (
	"path"
	"sort"
	"strconv"

	"modelshelf/api/internal/scan/detect"
)

// DefaultThreshold is the minimum Jaccard score for a rename suggestion.
const DefaultThreshold = 0.6

// Fingerprint is a multiset of model and archive files.
// Key: basename + "\x00" + size. Value: occurrence count.
type Fingerprint map[string]int

// FingerprintOf counts model and archive files by (basename, size).
func FingerprintOf(files []detect.FileEntry) Fingerprint {
	fp := Fingerprint{}
	for _, f := range files {
		if f.Kind != detect.KindModel && f.Kind != detect.KindArchive {
			continue
		}
		fp[path.Base(f.RelPath)+"\x00"+strconv.FormatInt(f.Size, 10)]++
	}
	return fp
}

// Overlap returns the multiset sizes sum(min) and sum(max) of a and b.
func Overlap(a, b Fingerprint) (matched, total int) {
	for k, ca := range a {
		cb := b[k]
		matched += min(ca, cb)
		total += max(ca, cb)
	}
	for k, cb := range b {
		if _, ok := a[k]; !ok {
			total += cb
		}
	}
	return matched, total
}

// Jaccard returns the multiset similarity sum(min)/sum(max); 0 when both are empty.
func Jaccard(a, b Fingerprint) float64 {
	minSum, maxSum := Overlap(a, b)
	if maxSum == 0 {
		return 0
	}
	return float64(minSum) / float64(maxSum)
}

// Candidate is a model with its fingerprint.
type Candidate struct {
	ModelID int64
	FP      Fingerprint
}

// Suggestion pairs a missing model with a likely renamed candidate.
type Suggestion struct {
	MissingID, CandidateID int64
	Score                  float64
}

// Suggest pairs missing models with pool candidates scoring >= threshold.
// Pairs are taken greedily by score (ties: lower MissingID, then lower
// CandidateID); each missing model and candidate is used at most once.
func Suggest(missing, pool []Candidate, threshold float64) []Suggestion {
	return SuggestExcept(missing, pool, threshold, nil)
}

// SuggestExcept is Suggest with pairs for which skip returns true removed
// before the greedy claim, so a skipped pair never blocks another match.
// A nil skip skips nothing.
func SuggestExcept(missing, pool []Candidate, threshold float64, skip func(missingID, candidateID int64) bool) []Suggestion {
	var pairs []Suggestion
	for _, m := range missing {
		for _, c := range pool {
			if skip != nil && skip(m.ModelID, c.ModelID) {
				continue
			}
			if s := Jaccard(m.FP, c.FP); s >= threshold && s > 0 {
				pairs = append(pairs, Suggestion{m.ModelID, c.ModelID, s})
			}
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		a, b := pairs[i], pairs[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.MissingID != b.MissingID {
			return a.MissingID < b.MissingID
		}
		return a.CandidateID < b.CandidateID
	})
	usedM := map[int64]bool{}
	usedC := map[int64]bool{}
	var out []Suggestion
	for _, p := range pairs {
		if usedM[p.MissingID] || usedC[p.CandidateID] {
			continue
		}
		usedM[p.MissingID], usedC[p.CandidateID] = true, true
		out = append(out, p)
	}
	return out
}
