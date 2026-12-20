package gatlingtest

import "github.com/galax-io/parsec/internal/corpus"

// count adds one operation to a total/ok/ko split.
func count(t corpus.Triple, ok bool) corpus.Triple {
	t.Total++

	if ok {
		t.OK++
	} else {
		t.KO++
	}

	return t
}
