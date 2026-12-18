package secrets

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// every replacement pair is a secret followed by its placeholder.
const stringsPerPair = 2

var _ Subscriber = (*Replacer)(nil)

type Replacer struct {
	replacer *strings.Replacer

	mu sync.RWMutex
}

func NewReplacer() *Replacer {
	return &Replacer{
		replacer: strings.NewReplacer(),
	}
}

func (r *Replacer) UpdateSecrets(secrets map[string]string) error {
	// lock fill service. If secrets is updated, new secrets can leak without lock
	r.mu.Lock()
	defer r.mu.Unlock()

	keys := make([]string, 0, len(secrets))
	for k := range secrets {
		keys = append(keys, k)
	}

	// sort is necceccary cause sorter secret can hide a part of longer
	sort.Slice(keys, func(a, b int) bool {
		firstKey := keys[a]
		secondKey := keys[b]

		firstValue := secrets[firstKey]
		secondValue := secrets[secondKey]

		return len(firstValue) > len(secondValue)
	})

	pairs := make([]string, 0, len(keys)*stringsPerPair)
	for _, k := range keys {
		// suuuuper edge case
		if secrets[k] == "" {
			continue
		}

		secret := secrets[k]
		placeholder := fmt.Sprintf("{ env.%s }", k)

		pairs = append(pairs, secret, placeholder)
	}

	r.replacer = strings.NewReplacer(pairs...)

	return nil
}

func (r *Replacer) Replace(text string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.replacer.Replace(text)
}
