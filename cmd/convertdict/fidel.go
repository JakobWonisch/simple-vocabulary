package main

import (
	"strings"
	"unicode"
)

// fidel.go turns Amharic fidäl spellings into a German-friendly phonetic
// rendering ("common letters"). Amharic fidäl is an abugida: each character is
// consonant + vowel from a fixed table, so transliteration is deterministic.
// Two sources feed the phonetic field:
//   - the scholarly Wiktionary romanization, normalized by germanizeRoman
//   - transliterateFidel as a fallback that reads the characters directly

// fidelVowels is the German-letter rendering of the seven vowel orders.
// 1st and 5th orders collapse to "e"; the 6th order vowel is dropped
// word-finally (it marks a bare consonant there).
var fidelVowels = []string{"e", "u", "i", "a", "e", "e", "o"}

// Glottal series render the first order as "a" (አማርኛ → "amarinya", not
// "emarenya") because their first-order vowel is articulated further back.
var fidelGlottalVowels = []string{"a", "u", "i", "a", "e", "e", "o"}

// fidelRows maps each base series to its German-letter consonant. Rows are
// seven characters in fidäl order (ä,u,i,a,e,ə,o).
var fidelRows = []struct {
	cons    string
	forms   string
	glottal bool
}{
	{"h", "ሀሁሂሃሄህሆ", false},
	{"l", "ለሉሊላሌልሎ", false},
	{"h", "ሐሑሒሓሔሕሖ", false},
	{"m", "መሙሚማሜምሞ", false},
	{"s", "ሠሡሢሣሤሥሦ", false},
	{"r", "ረሩሪራሬርሮ", false},
	{"s", "ሰሱሲሳሴስሶ", false},
	{"sch", "ሸሹሺሻሼሽሾ", false},
	{"k", "ቀቁቂቃቄቅቆ", false},
	{"b", "በቡቢባቤብቦ", false},
	{"w", "ቨቩቪቫቬቭቮ", false},
	{"t", "ተቱቲታቴትቶ", false},
	{"tsch", "ቸቹቺቻቼችቾ", false},
	{"ch", "ኀኁኂኃኄኅኆ", false},
	{"n", "ነኑኒናኔንኖ", false},
	{"nj", "ኘኙኚኛኜኝኞ", false},
	{"", "አኡኢኣኤእኦ", true},
	{"k", "ከኩኪካኬክኮ", false},
	{"ch", "ኸኹኺኻኼኽኾ", false},
	{"w", "ወዉዊዋዌውዎ", false},
	{"", "ዐዑዒዓዔዕዖ", true},
	{"z", "ዘዙዚዛዜዝዞ", false},
	{"sch", "ዠዡዢዣዤዥዦ", false},
	{"j", "የዩዪያዬይዮ", false},
	{"d", "ደዱዲዳዴድዶ", false},
	{"dsch", "ጀጁጂጃጄጅጆ", false},
	{"g", "ገጉጊጋጌግጎ", false},
	{"t", "ጠጡጢጣጤጥጦ", false},
	{"tsch", "ጨጩጪጫጬጭጮ", false},
	{"p", "ጰጱጲጳጴጵጶ", false},
	{"z", "ጸጹጺጻጼጽጾ", false},
	{"z", "ፀፁፂፃፄፅፆ", false},
	{"f", "ፈፉፊፋፌፍፎ", false},
	{"p", "ፐፑፒፓፔፕፖ", false},
}

// fidelLabialized are the "w-rounded" syllable signs outside the base rows.
var fidelLabialized = []struct {
	cons  string
	forms string
}{
	{"h", "ሇ"}, {"l", "ሏ"}, {"h", "ሗ"}, {"m", "ሟ"}, {"s", "ሧ"},
	{"r", "ሯ"}, {"s", "ሷ"}, {"sch", "ሿ"}, {"b", "ቧ"}, {"w", "ቯ"},
	{"t", "ቷ"}, {"tsch", "ቿ"}, {"ch", "ኇ"}, {"n", "ኗ"}, {"nj", "ኟ"},
	{"", "ኧ"}, {"w", "዇"}, {"sch", "ዟ"}, {"dsch", "ዧ"}, {"t", "ጧ"},
	{"tsch", "ጯ"}, {"p", "ጷ"}, {"z", "ጿ"}, {"z", "ፇ"}, {"f", "ፏ"},
	{"p", "ፗ"},
}

// fidelLabRows are the six-sign labiovelar blocks: ä,(unused),i,a,e,ə orders.
var fidelLabRows = []struct {
	cons  string
	forms string
}{
	{"k", "ቈ቉ቊቋቌቍ"},
	{"k", "ኰ኱ኲኳኴኵ"},
	{"g", "ጐ጑ጒጓጔጕ"},
	{"ch", "ዀ዁ዂዃዄዅ"},
	{"tsch", "ቐቑቒቓቔቕ"},
}

// labVowels matches the six-slot labiovelar blocks: ä, archaic-ä, i, a, e, ə.
var labVowels = []string{"a", "a", "i", "a", "e", "e"}

// fidelChar maps each fidäl sign to its German-letter syllable.
// fidelBare maps signs in 6th (ə) order to their vowel-less form; it is used
// when such a sign closes the word (ሰላም → selam, not selame).
var fidelChar, fidelBare = func() (map[rune]string, map[rune]string) {
	m := make(map[rune]string, 400)
	bare := make(map[rune]string, 64)
	for _, row := range fidelRows {
		vowels := fidelVowels
		if row.glottal {
			vowels = fidelGlottalVowels
		}
		for i, r := range []rune(row.forms) {
			m[r] = row.cons + vowels[i]
			if i == 5 {
				bare[r] = row.cons
			}
		}
	}
	for _, item := range fidelLabialized {
		for _, r := range []rune(item.forms) {
			m[r] = item.cons + "wa"
		}
	}
	for _, row := range fidelLabRows {
		for i, r := range []rune(row.forms) {
			m[r] = row.cons + "w" + labVowels[i]
			if i == 5 {
				bare[r] = row.cons + "w"
			}
		}
	}
	return m, bare
}()

// transliterateFidel renders a fidäl word in common German letters. A final
// 6th-order sign loses its vowel because it stands for a bare consonant;
// mid-word it reads as "e".
func transliterateFidel(word string) string {
	runes := []rune(word)
	var b strings.Builder
	for i, r := range runes {
		syl, ok := fidelChar[r]
		if !ok {
			// Pass through anything not in the table (spaces, hyphens,
			// Latin chars) so mixed-script words stay readable.
			if unicode.IsLetter(r) || unicode.IsSpace(r) || r == '-' {
				b.WriteRune(r)
			}
			continue
		}
		if i == len(runes)-1 {
			if v, ok := fidelBare[r]; ok {
				syl = v
			}
		}
		b.WriteString(syl)
	}
	return strings.ToLower(strings.TrimSpace(b.String()))
}

// romanizeLetterReplacements maps scholarly-romanization letters to German
// letters. Multi-letter targets (tsch, dsch) need no ordering beyond plain
// replacement because every source char is distinct.
var romanizeLetterReplacements = []struct{ from, to string }{
	// Ordered: longer graphemes and the glottal+vowel special cases first.
	{"ññ", "nnj"}, {"ñ", "nj"}, {"ŋ", "ng"},
	{"ʾä", "a"}, {"ʿä", "a"}, {"ʾā", "a"}, {"ʿā", "a"},
	// Doubled affricates collapse ("-wočč" → "wotsch", not "tschtsch").
	{"čč", "tsch"}, {"ǧǧ", "dsch"}, {"ǰǰ", "dsch"}, {"šš", "sch"}, {"žž", "sch"},
	{"č", "tsch"}, {"ǧ", "dsch"}, {"ǰ", "dsch"}, {"š", "sch"}, {"ž", "sch"},
	{"q", "k"}, {"x", "ch"}, {"ḫ", "ch"}, {"ḥ", "h"}, {"ħ", "h"}, {"ś", "s"},
	// Precomposed ejective/emphatic letters survive the combining-mark
	// stripping below because they are single codepoints — flatten them here.
	{"ḳ", "k"}, {"ṭ", "t"}, {"ṯ", "t"}, {"ṗ", "p"}, {"ṣ", "s"},
	{"ḍ", "d"}, {"ẓ", "z"}, {"ḷ", "l"}, {"ṛ", "r"}, {"ṅ", "n"}, {"ṃ", "m"},
	{"y", "j"},
	{"ä", "e"}, {"ə", "e"}, {"ǝ", "e"}, {"ɛ", "e"},
	{"ā", "a"}, {"ē", "e"}, {"ī", "i"}, {"ō", "o"}, {"ū", "u"},
	{"ʾ", ""}, {"ʿ", ""}, {"ʕ", ""}, {"ʔ", ""}, {"ʼ", ""}, {"’", ""}, {"'", ""}, {"`", ""},
	{"ʷ", "w"},
}

// germanizeRoman converts a Wiktionary-style romanization ("gʷaddäñña") into
// common German letters ("gwaddenja"). Remaining diacritics (dot below, …)
// are stripped so ejective marks disappear into the base letter.
func germanizeRoman(roman string) string {
	s := strings.ToLower(strings.TrimSpace(roman))
	for _, r := range romanizeLetterReplacements {
		s = strings.ReplaceAll(s, r.from, r.to)
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r):
			// combining marks (dot below, tilde, …) drop away
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) || r == '-' || r == '.':
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// phoneticFor picks the best German-letter rendering of a fidäl word: the
// germanized scholarly romanization when present (it knows gemination and
// vowel choices the spelling hides), else the mechanical transliteration.
func phoneticFor(fidel, roman string) string {
	if p := germanizeRoman(roman); p != "" {
		return p
	}
	return transliterateFidel(fidel)
}
