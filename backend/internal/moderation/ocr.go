package moderation

import "strings"

type OCRProvider interface {
	ExtractText(image []byte) (string, error)
}
type SensitiveMatcher struct {
	transitions []map[rune]int
	fail        []int
	outputs     [][]string
	keywords    []string
}

func NewSensitiveMatcher(keywords []string) *SensitiveMatcher {
	m := &SensitiveMatcher{transitions: []map[rune]int{{}}, outputs: [][]string{{}}, keywords: keywords}
	for _, keyword := range keywords {
		if strings.TrimSpace(keyword) != "" {
			m.add(keyword)
		}
	}
	m.buildFailure()
	return m
}
func (m *SensitiveMatcher) add(keyword string) {
	state := 0
	for _, char := range strings.ToLower(keyword) {
		next, ok := m.transitions[state][char]
		if !ok {
			next = len(m.transitions)
			m.transitions[state][char] = next
			m.transitions = append(m.transitions, map[rune]int{})
			m.outputs = append(m.outputs, []string{})
		}
		state = next
	}
	m.outputs[state] = append(m.outputs[state], keyword)
}
func (m *SensitiveMatcher) buildFailure() {
	m.fail = make([]int, len(m.transitions))
	queue := []int{}
	for _, next := range m.transitions[0] {
		queue = append(queue, next)
	}
	for len(queue) > 0 {
		state := queue[0]
		queue = queue[1:]
		for char, next := range m.transitions[state] {
			queue = append(queue, next)
			fallback := m.fail[state]
			for fallback != 0 {
				if target, ok := m.transitions[fallback][char]; ok {
					fallback = target
					goto found
				}
				fallback = m.fail[fallback]
			}
			if target, ok := m.transitions[0][char]; ok && target != next {
				fallback = target
			}
		found:
			m.fail[next] = fallback
			m.outputs[next] = append(m.outputs[next], m.outputs[fallback]...)
		}
	}
}
func (m *SensitiveMatcher) Match(text string) []string {
	state := 0
	found := []string{}
	seen := map[string]bool{}
	for _, char := range strings.ToLower(text) {
		for state != 0 {
			if next, ok := m.transitions[state][char]; ok {
				state = next
				goto matched
			}
			state = m.fail[state]
		}
		if next, ok := m.transitions[0][char]; ok {
			state = next
		}
	matched:
		for _, keyword := range m.outputs[state] {
			if !seen[keyword] {
				seen[keyword] = true
				found = append(found, keyword)
			}
		}
	}
	return found
}
func ReviewOCR(text string, matcher *SensitiveMatcher) Decision {
	if matcher == nil || len(matcher.Match(text)) == 0 {
		return DecisionApproved
	}
	return DecisionReview
}
