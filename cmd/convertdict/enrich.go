package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/jakob/simple-vocabulary/internal/dictionary"
)

// kaikkiTraits carries the bits an enrichment pass backfills onto entries
// that came from sources without morphology (WikDict rows): noun gender and
// a normalized POS tag.
type kaikkiTraits struct {
	gender string
	pos    string
}

// enrichPOS keeps only the tags the dictionary treats as lemma-level parts of
// speech; kaikki's form-entry labels ("verb form", "suffix", …) are dropped.
var enrichPOS = map[string]bool{
	"n": true, "v": true, "adj": true, "adv": true,
	"pron": true, "prep": true, "conj": true, "intj": true, "num": true,
}

// loadKaikkiTraits scans kaikki JSONL (plain or .gz) for word-level gender
// and POS. Senses tagged masculine/feminine set gender.
func loadKaikkiTraits(path string) (map[string]kaikkiTraits, error) {
	f, err := openMaybeGzip(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	out := map[string]kaikkiTraits{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 256*1024), 8*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var w struct {
			Word   string        `json:"word"`
			POS    string        `json:"pos"`
			Senses []kaikkiSense `json:"senses"`
		}
		if err := json.Unmarshal([]byte(line), &w); err != nil {
			continue
		}
		word := strings.TrimSpace(w.Word)
		if word == "" {
			continue
		}
		key := strings.ToLower(word)
		t := out[key]
		if t.pos == "" {
			if pos := kaikkiPOS(w.POS); enrichPOS[pos] {
				t.pos = pos
			}
		}
		if t.gender == "" {
			t.gender = kaikkiGender(w.Senses)
		}
		out[key] = t
	}
	return out, sc.Err()
}

func kaikkiGender(senses []kaikkiSense) string {
	for _, s := range senses {
		for _, tag := range s.Tags {
			switch tag {
			case "masculine":
				return "m"
			case "feminine":
				return "f"
			}
		}
	}
	return ""
}

// enrichKaikki backfills missing gender/POS from kaikki traits; existing
// values win (FreeDict beats WikDict beats kaikki).
func enrichKaikki(entries map[string]Entry, traits map[string]kaikkiTraits) (enriched int) {
	for key, e := range entries {
		t, ok := traits[key]
		if !ok {
			continue
		}
		changed := false
		if e.Gender == "" && t.gender != "" {
			e.Gender = t.gender
			changed = true
		}
		if len(e.POS) == 0 && t.pos != "" {
			e.POS = dictionary.PosTags{t.pos}
			changed = true
		}
		if changed {
			entries[key] = e
			enriched++
		}
	}
	return enriched
}

func openMaybeGzip(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		zr, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		return struct {
			io.Reader
			io.Closer
		}{Reader: zr, Closer: multiCloser{zr, f}}, nil
	}
	return f, nil
}

type multiCloser []io.Closer

func (m multiCloser) Close() error {
	var first error
	for _, c := range m {
		if err := c.Close(); first == nil {
			first = err
		}
	}
	return first
}
