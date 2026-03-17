package store

import "sort"

type ScoredMember struct {
	Member string  `json:"member"`
	Score  float64 `json:"score,omitempty"`
}

type SortedSet struct {
	members map[string]float64
}

func NewSortedSet() *SortedSet {
	return &SortedSet{members: make(map[string]float64)}
}

// Add adds or updates a member. Returns true if the member was new.
func (ss *SortedSet) Add(member string, score float64) bool {
	_, exists := ss.members[member]
	ss.members[member] = score
	return !exists
}

func (ss *SortedSet) Remove(member string) bool {
	_, exists := ss.members[member]
	if exists {
		delete(ss.members, member)
	}
	return exists
}

func (ss *SortedSet) Score(member string) (float64, bool) {
	score, ok := ss.members[member]
	return score, ok
}

func (ss *SortedSet) Len() int {
	return len(ss.members)
}

func (ss *SortedSet) sorted() []ScoredMember {
	result := make([]ScoredMember, 0, len(ss.members))
	for m, s := range ss.members {
		result = append(result, ScoredMember{Member: m, Score: s})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Score == result[j].Score {
			return result[i].Member < result[j].Member
		}
		return result[i].Score < result[j].Score
	})
	return result
}

// Range returns members by rank [start, stop] (inclusive, 0-based, supports negative indices).
func (ss *SortedSet) Range(start, stop int, withScores bool) []ScoredMember {
	sorted := ss.sorted()
	n := len(sorted)
	if n == 0 {
		return nil
	}

	// Normalize negative indices
	if start < 0 {
		start = n + start
	}
	if stop < 0 {
		stop = n + stop
	}
	if start < 0 {
		start = 0
	}
	if stop >= n {
		stop = n - 1
	}
	if start > stop {
		return nil
	}

	result := make([]ScoredMember, 0, stop-start+1)
	for i := start; i <= stop; i++ {
		sm := ScoredMember{Member: sorted[i].Member}
		if withScores {
			sm.Score = sorted[i].Score
		}
		result = append(result, sm)
	}
	return result
}

// RangeByScore returns members with score in [min, max].
func (ss *SortedSet) RangeByScore(min, max float64, withScores bool) []ScoredMember {
	sorted := ss.sorted()
	var result []ScoredMember
	for _, sm := range sorted {
		if sm.Score >= min && sm.Score <= max {
			entry := ScoredMember{Member: sm.Member}
			if withScores {
				entry.Score = sm.Score
			}
			result = append(result, entry)
		}
	}
	return result
}
