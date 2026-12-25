package conjugation

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
)

// Kaikki / Wiktextract JSONL record (fields we care about).
type kaikkiEntry struct {
	Word     string        `json:"word"`
	POS      string        `json:"pos"`
	LangCode string        `json:"lang_code"`
	Senses   []kaikkiSense `json:"senses"`
	Forms    []kaikkiForm  `json:"forms"`
}

type kaikkiSense struct {
	Tags   []string          `json:"tags"`
	FormOf []kaikkiFormOfRef `json:"form_of"`
}

type kaikkiFormOfRef struct {
	Word string `json:"word"`
}

type kaikkiForm struct {
	Form string   `json:"form"`
	Tags []string `json:"tags"`
}

// ParseKaikki reads Kaikki/Wiktextract Spanish verb JSONL (one object per line)
// and builds paradigms in the same shape as ParseUniMorph.
//
// Only lemma entries with conjugation tables are kept (form-of rows and
// multiword verbs are skipped). When tú and vos spellings share a slot,
// tuteo wins via better().
func ParseKaikki(r io.Reader) (map[string]Paradigm, error) {
	return ParseKaikkiLang(r, "es")
}

// ParseKaikkiLang is ParseKaikki parameterized by language ("es" or "it").
// Italian tables tag the passato remoto as historic+past, carry a single
// imperfect subjunctive (mapped to sbjv "ipfv"), sometimes leave the present
// subjunctive untagged, and mark stress on every form with accents — those
// are stripped back to plain orthography (parlerò and è keep theirs, hò and
// fù lose theirs).
func ParseKaikkiLang(r io.Reader, lang string) (map[string]Paradigm, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	drafts := map[string]*verbDraft{}

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var entry kaikkiEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			return nil, err
		}
		lemma, ok := kaikkiLemma(entry, lang)
		if !ok {
			continue
		}
		d := drafts[lemma]
		if d == nil {
			d = newVerbDraft()
			if lang == "it" {
				// Variant forms (parlerèbbe/parlerébbe, sii/sia, sono/sò)
				// share a slot and register tags are unreliable, so the
				// first — canonical — form listed wins.
				d.pick = keepFirst
			}
			drafts[lemma] = d
		}
		for _, fr := range entry.Forms {
			applyKaikkiForm(d, fr.Form, fr.Tags, lang)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	out := make(map[string]Paradigm, len(drafts))
	for lemma, d := range drafts {
		p := d.paradigm()
		if p.HasForms() {
			out[lemma] = p
		}
	}
	return out, nil
}

// ParseWiktextract is an alias for ParseKaikki.
func ParseWiktextract(r io.Reader) (map[string]Paradigm, error) {
	return ParseKaikki(r)
}

func kaikkiLemma(entry kaikkiEntry, lang string) (string, bool) {
	if entry.POS != "" && entry.POS != "verb" {
		return "", false
	}
	if entry.LangCode != "" && entry.LangCode != lang {
		return "", false
	}
	lemma := normalize(entry.Word)
	if lemma == "" || strings.Contains(lemma, " ") {
		return "", false
	}
	if !looksLikeInfinitive(lemma, lang) {
		return "", false
	}
	if kaikkiFormOfOnly(entry.Senses) {
		return "", false
	}
	if !kaikkiHasConjugationTable(entry.Forms) {
		return "", false
	}
	return lemma, true
}

func looksLikeInfinitive(s, lang string) bool {
	if lang == "it" {
		// -are/-ere/-ire plus the contracted -rre forms (trarre, produrre);
		// -si reflexive infinitives (lavarsi) end in si and stay excluded.
		return strings.HasSuffix(s, "re")
	}
	for _, suf := range []string{"ar", "er", "ir", "ár", "ér", "ír"} {
		if strings.HasSuffix(s, suf) {
			return true
		}
	}
	return false
}

func kaikkiFormOfOnly(senses []kaikkiSense) bool {
	if len(senses) == 0 {
		return false
	}
	for _, s := range senses {
		if len(s.FormOf) == 0 && !tagHas(s.Tags, "form-of") {
			return false
		}
	}
	return true
}

func kaikkiHasConjugationTable(forms []kaikkiForm) bool {
	for _, fr := range forms {
		if tagHas(fr.Tags, "indicative") || tagHas(fr.Tags, "subjunctive") || tagHas(fr.Tags, "imperative") {
			return true
		}
	}
	return false
}

func applyKaikkiForm(d *verbDraft, form string, tags []string, lang string) {
	form = stripStressMarks(strings.TrimSpace(form), lang)
	if form == "" || form == "-" || strings.Contains(form, " ") {
		return
	}
	if lang == "it" && hasAnyTag(tags, itRegisterTags) {
		return
	}
	if tagHas(tags, "combined-form") || tagHas(tags, "with-clitic") {
		return
	}
	if tagHas(tags, "table-tags") || tagHas(tags, "inflection-template") || tagHas(tags, "class") {
		return
	}
	if tagHas(tags, "infinitive") {
		return
	}

	if tagHas(tags, "gerund") {
		// Bare gerund only (no attached clitics / person tags).
		if tagHas(tags, "first-person") || tagHas(tags, "second-person") || tagHas(tags, "third-person") {
			return
		}
		if tagHas(tags, "dative") || tagHas(tags, "accusative") {
			return
		}
		d.ger = d.pick(d.ger, form)
		return
	}

	if tagHas(tags, "participle") && tagHas(tags, "past") {
		if tagHas(tags, "feminine") || tagHas(tags, "plural") {
			return
		}
		// Masculine singular, or ungendered head-table "past participle".
		d.ptcp = d.pick(d.ptcp, form)
		return
	}

	b, ok := kaikkiBundle(tags, lang)
	if !ok {
		return
	}
	slot, fallback, ok := kaikkiPersonSlot(tags)
	if !ok {
		return
	}
	d.row(b).set(slot, form, fallback, d.pick)
}

// itRegisterTags mark secondary or deprecated Italian variants (sò, semo,
// sarìa, siète); the standard form always wins the slot.
var itRegisterTags = map[string]bool{
	"archaic": true, "obsolete": true, "dated": true, "rare": true,
	"literary": true, "poetic": true, "regional": true, "dialectal": true,
	"nonstandard": true, "colloquial": true, "alternative": true,
	"apocopic": true, "traditional": true, "error-unrecognized-form": true,
}

func hasAnyTag(tags []string, want map[string]bool) bool {
	for _, t := range tags {
		if want[strings.ToLower(t)] {
			return true
		}
	}
	return false
}

// keepFirst keeps the first form seen for a slot (Italian variant order is
// canonical-first, so no scoring is needed).
func keepFirst(current, next string) string {
	if current != "" {
		return current
	}
	return next
}

func kaikkiBundle(tags []string, lang string) (bundle, bool) {
	if tagHas(tags, "imperative") {
		if tagHas(tags, "negative") {
			return bundle{group: "nimp"}, true
		}
		return bundle{group: "imp"}, true
	}
	if tagHas(tags, "subjunctive") {
		switch {
		case tagHas(tags, "present"):
			return bundle{group: "sbjv", tense: "prs"}, true
		case tagHas(tags, "future"):
			return bundle{group: "sbjv", tense: "fut"}, true
		case tagHas(tags, "imperfect"):
			if tagHas(tags, "imperfect-se") {
				return bundle{group: "sbjv", tense: "se"}, true
			}
			if lang == "it" {
				// Congiuntivo imperfetto: Italian has a single past
				// subjunctive, not the Spanish -ra/-se split.
				return bundle{group: "sbjv", tense: "ipfv"}, true
			}
			return bundle{group: "sbjv", tense: "ra"}, true
		case lang == "it":
			// Some Italian tables (essere, avere) carry no tense tag on
			// the present subjunctive forms.
			return bundle{group: "sbjv", tense: "prs"}, true
		}
		return bundle{}, false
	}
	if tagHas(tags, "conditional") {
		return bundle{group: "ind", tense: "cond"}, true
	}
	if tagHas(tags, "indicative") {
		switch {
		case tagHas(tags, "present"):
			return bundle{group: "ind", tense: "prs"}, true
		case tagHas(tags, "imperfect"):
			return bundle{group: "ind", tense: "ipfv"}, true
		case tagHas(tags, "preterite"):
			return bundle{group: "ind", tense: "pfv"}, true
		case lang == "it" && tagHas(tags, "historic") && tagHas(tags, "past"):
			// Passato remoto (parlai, andò, fu).
			return bundle{group: "ind", tense: "pfv"}, true
		case tagHas(tags, "future"):
			return bundle{group: "ind", tense: "fut"}, true
		}
	}
	return bundle{}, false
}

// stripStressMarks removes the stress accents kaikki puts on every Italian
// form (parlàre, pàrlo, avèndo). Standard orthography accents only
// word-final stressed vowels in polysyllables (parlerò, città) plus a few
// disambiguating monosyllables (è, dà, può); facultative accents on other
// monosyllables (hò, và, fù, stà) are dropped.
func stripStressMarks(s, lang string) string {
	if lang != "it" || !strings.ContainsAny(s, "àèéìíòóù") {
		return s
	}
	if italianKeepAccent[s] {
		return s
	}
	rs := []rune(s)
	poly := italianVowelRuns(rs) > 1
	for i, r := range rs {
		base, ok := italianStressFold[r]
		if !ok {
			continue
		}
		if poly && i == len(rs)-1 {
			continue
		}
		rs[i] = base
	}
	return string(rs)
}

// italianKeepAccent lists monosyllabic forms whose written accent standard
// orthography keeps: è, dà, può, and the apostrophied imperatives.
var italianKeepAccent = map[string]bool{
	"è": true, "dà": true, "può": true,
	"dà'": true, "dì'": true, "fà'": true, "stà'": true,
}

// italianVowelRuns counts maximal vowel runs (diphthongs count once), which
// approximates the syllable count for accent purposes.
func italianVowelRuns(rs []rune) int {
	runs := 0
	inVowel := false
	for _, r := range rs {
		v := isItalianVowel(r)
		if v && !inVowel {
			runs++
		}
		inVowel = v
	}
	return runs
}

func isItalianVowel(r rune) bool {
	switch r {
	case 'a', 'e', 'i', 'o', 'u', 'y',
		'à', 'è', 'é', 'ì', 'í', 'ò', 'ó', 'ù':
		return true
	default:
		return false
	}
}

var italianStressFold = map[rune]rune{
	'à': 'a', 'è': 'e', 'é': 'e', 'ì': 'i', 'í': 'i',
	'ò': 'o', 'ó': 'o', 'ù': 'u',
}

func kaikkiPersonSlot(tags []string) (slot int, fallback, ok bool) {
	formal := tagHas(tags, "formal") || tagHas(tags, "second-person-semantically")
	switch {
	case tagHas(tags, "first-person") && tagHas(tags, "singular"):
		return 0, false, true
	case tagHas(tags, "first-person") && tagHas(tags, "plural"):
		return 3, false, true
	case tagHas(tags, "second-person") && tagHas(tags, "singular"):
		if formal {
			return 2, true, true
		}
		// tú and vos both land in slot 1; better() prefers tuteo.
		return 1, false, true
	case tagHas(tags, "second-person") && tagHas(tags, "plural"):
		if formal {
			return 5, true, true
		}
		return 4, false, true
	case tagHas(tags, "third-person") && tagHas(tags, "singular"):
		return 2, false, true
	case tagHas(tags, "third-person") && tagHas(tags, "plural"):
		return 5, false, true
	default:
		return 0, false, false
	}
}

func tagHas(tags []string, want string) bool {
	for _, t := range tags {
		if t == want {
			return true
		}
	}
	return false
}
