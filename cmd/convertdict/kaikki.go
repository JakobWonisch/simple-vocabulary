package main

import (
	"bufio"
	"encoding/json"
	"os"
	"regexp"
	"strings"
)

// kaikki.go parses the kaikki.org (English Wiktionary extract) JSONL for
// Amharic into dictionary entries: fidäl lemma, English glosses, scholarly
// romanization from the head templates, and a German-letter phonetic.
// Optionally each English gloss is mapped through a WikDict en→de file so
// cards can prefer a German translation and keep the English one as backup.

type kaikkiSense struct {
	Glosses []string      `json:"glosses"`
	FormOf  []kaikkiFormOf `json:"form_of"`
	Tags    []string      `json:"tags"`
}

type kaikkiFormOf struct {
	Word string `json:"word"`
}

type kaikkiHeadTpl struct {
	Expansion string `json:"expansion"`
}

type kaikkiWord struct {
	Word          string          `json:"word"`
	POS           string          `json:"pos"`
	Senses        []kaikkiSense   `json:"senses"`
	HeadTemplates []kaikkiHeadTpl `json:"head_templates"`
}

// romanFromHeadTemplates pulls the romanization out of expansions like
// "ጓደኛ • (gʷaddäñña) m or f by sense (plural …)": the first parenthesized
// group, cut at " or " alternatives.
func romanFromHeadTemplates(tpls []kaikkiHeadTpl) string {
	for _, t := range tpls {
		for _, m := range romanParenRe.FindAllStringSubmatch(t.Expansion, -1) {
			roman := strings.TrimSpace(m[1])
			if i := strings.Index(roman, " or "); i >= 0 {
				roman = strings.TrimSpace(roman[:i])
			}
			roman = strings.TrimSuffix(roman, "?")
			if roman != "" {
				return roman
			}
		}
	}
	return ""
}

var romanParenRe = regexp.MustCompile(`\(([^()]*)\)`)

func kaikkiPOS(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "noun", "name":
		return "n"
	case "verb":
		return "v"
	case "adj", "adjective":
		return "adj"
	case "adv", "adverb":
		return "adv"
	default:
		return strings.ToLower(strings.TrimSpace(p))
	}
}

// glossKeeps reports whether a sense carries real glosses (form-of and
// inflection stubs like "plural of X" are skipped).
func glossKeeps(s kaikkiSense) bool {
	if len(s.FormOf) > 0 {
		return false
	}
	for _, tag := range s.Tags {
		if tag == "form-of" || tag == "no-gloss" {
			return false
		}
	}
	return true
}

const maxKaikkiGlosses = 8

func loadKaikki(path string) (map[string]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	entries := map[string]Entry{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 256*1024), 8*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var w kaikkiWord
		if err := json.Unmarshal([]byte(line), &w); err != nil {
			continue
		}
		lemma := strings.TrimSpace(w.Word)
		if lemma == "" {
			continue
		}
		key := strings.ToLower(lemma)
		e := entries[key]
		e.Lemma = lemma
		if pos := kaikkiPOS(w.POS); pos != "" {
			e.POS = mergePOS(e.POS, pos)
		}
		if e.Roman == "" {
			e.Roman = romanFromHeadTemplates(w.HeadTemplates)
		}
		for _, sense := range w.Senses {
			if !glossKeeps(sense) {
				continue
			}
			for _, g := range sense.Glosses {
				g = cleanKaikkiGloss(g)
				if g == "" {
					continue
				}
				e.Translations = uniqAppend(e.Translations, g)
			}
		}
		if len(e.Translations) > maxKaikkiGlosses {
			e.Translations = e.Translations[:maxKaikkiGlosses]
		}
		entries[key] = e
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	for k, e := range entries {
		e.Phonetic = phoneticFor(e.Lemma, e.Roman)
		entries[k] = e
	}
	return entries, nil
}

// cleanGloss trims a Wiktionary gloss to a card-sized meaning: text after a
// semicolon or colon tends to be encyclopedic detail and is dropped; the
// leading parenthetical "(countable)" style tags are removed.
var glossParenRe = regexp.MustCompile(`\s*\([^()]*\)\s*`)

func cleanKaikkiGloss(g string) string {
	g = strings.TrimSpace(g)
	if i := strings.IndexAny(g, ";:"); i >= 0 {
		g = strings.TrimSpace(g[:i])
	}
	// Keep a trailing parenthetical only when it carries the meaning
	// (e.g. country names); drop template-ish leading tags elsewhere.
	for strings.HasPrefix(g, "(") {
		end := strings.Index(g, ")")
		if end < 0 {
			break
		}
		g = strings.TrimSpace(g[end+1:])
	}
	return strings.TrimRight(g, " .!?")
}

// glossLookupKey derives the English headword a gloss most likely maps to:
// text before the first comma or parenthesis, minus a leading "to ".
func glossLookupKey(g string) string {
	key := g
	if i := strings.IndexAny(key, ",;:"); i >= 0 {
		key = key[:i]
	}
	key = glossParenRe.ReplaceAllString(key, " ")
	key = strings.Join(strings.Fields(key), " ")
	key = strings.TrimPrefix(strings.ToLower(key), "to ")
	return strings.TrimRight(strings.TrimSpace(key), " .!?")
}

// maxGermanGlosses caps German glosses prepended to an entry so a word with
// many English senses ("house", "room", "family", …) does not balloon.
const maxGermanGlosses = 4

// enrichWithGerman prepends WikDict de glosses found for each English gloss.
// English glosses stay in the list behind the German ones.
func enrichWithGerman(entries map[string]Entry, ende map[string][]string) (enriched int) {
	for key, e := range entries {
		if len(e.Translations) == 0 {
			continue
		}
		var de []string
		for _, g := range e.Translations {
			if len(de) >= maxGermanGlosses {
				break
			}
			lk := glossLookupKey(g)
			if lk == "" {
				continue
			}
			if trs, ok := ende[lk]; ok {
				de = uniqAppend(de, trs...)
			}
		}
		if len(de) == 0 {
			continue
		}
		if len(de) > maxGermanGlosses {
			de = de[:maxGermanGlosses]
		}
		// A German gloss can repeat an English one ("I" → "ich"/"I"):
		// re-dedupe the combined list case-insensitively.
		e.Translations = uniqAppend(append([]string(nil), de...), e.Translations...)
		entries[key] = e
		enriched++
	}
	return enriched
}

// wikdictEnDe builds an English→German map from WikDict rows.
func wikdictEnDe(rows []wikdictRow) map[string][]string {
	m := make(map[string][]string, len(rows))
	for _, r := range rows {
		rep := strings.ToLower(strings.TrimSpace(r.WrittenRep))
		if rep == "" {
			continue
		}
		m[rep] = uniqAppend(m[rep], splitWikdictTranslations(r.TransList)...)
	}
	return m
}
