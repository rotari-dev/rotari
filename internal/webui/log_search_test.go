package webui

import (
	"context"
	"strings"
	"testing"
)

// A word is found wherever it lies in a log without line ends, also across the
// border of two chunks.
func TestSearchLogAcrossChunks(t *testing.T) {
	const word = "損失 NaN"
	for before := logSearchChunk - 40; before < logSearchChunk+80; before++ {
		log := strings.Repeat("x", before) + word + strings.Repeat("y", logSearchChunk)
		for _, test := range []struct {
			word       string
			ignoreCase bool
			want       bool
		}{{word, false, true}, {"損失 nan", true, true}, {"損失 nan", false, false}} {
			got, err := searchLog(context.Background(), strings.NewReader(log), test.word, test.ignoreCase)
			if err != nil || got != test.want {
				t.Fatalf("%q after %d bytes, ignoring case %t: %t, %v", test.word, before, test.ignoreCase, got, err)
			}
		}
	}
}

func TestSearchLogStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := searchLog(ctx, strings.NewReader("word"), "word", false); err == nil {
		t.Fatal("a cancelled search read on")
	}
}
