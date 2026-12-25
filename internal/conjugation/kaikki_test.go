package conjugation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseKaikkiCommonIrregulars(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "kaikki_verbs_sample.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	got, err := ParseKaikki(f)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := got["quiero"]; ok {
		t.Fatal("form-of entry quiero must not become a lemma")
	}
	if _, ok := got["tener que"]; ok {
		t.Fatal("multiword verb must be skipped")
	}

	hablar := got["hablar"]
	wantPrs := []string{"hablo", "hablas", "habla", "hablamos", "habláis", "hablan"}
	if strings.Join(hablar.Ind["prs"], ",") != strings.Join(wantPrs, ",") {
		t.Fatalf("hablar present %v", hablar.Ind["prs"])
	}
	if hablar.Ger != "hablando" || hablar.Ptcp != "hablado" {
		t.Fatalf("hablar ger %q ptcp %q", hablar.Ger, hablar.Ptcp)
	}
	if hablar.Imp[1] != "habla" || hablar.Imp[2] != "hable" || hablar.Imp[4] != "hablad" {
		t.Fatalf("hablar imp %v", hablar.Imp)
	}
	if hablar.Nimp[1] != "hables" || hablar.Nimp[4] != "habléis" {
		t.Fatalf("hablar nimp %v", hablar.Nimp)
	}
	if hablar.Sbjv["ra"][0] != "hablara" || hablar.Sbjv["se"][0] != "hablase" {
		t.Fatalf("hablar sbjv ra=%v se=%v", hablar.Sbjv["ra"], hablar.Sbjv["se"])
	}

	checks := map[string][]string{
		"querer": {"quiero", "quieres", "quiere", "queremos", "queréis", "quieren"},
		"tener":  {"tengo", "tienes", "tiene", "tenemos", "tenéis", "tienen"},
		"poder":  {"puedo", "puedes", "puede", "podemos", "podéis", "pueden"},
		"venir":  {"vengo", "vienes", "viene", "venimos", "venís", "vienen"},
		"poner":  {"pongo", "pones", "pone", "ponemos", "ponéis", "ponen"},
	}
	for lemma, want := range checks {
		p, ok := got[lemma]
		if !ok {
			t.Fatalf("missing %s", lemma)
		}
		if strings.Join(p.Ind["prs"], ",") != strings.Join(want, ",") {
			t.Fatalf("%s present %v want %v", lemma, p.Ind["prs"], want)
		}
	}

	if got["ser"].Ind["prs"][1] != "eres" {
		t.Fatalf("ser tú %v", got["ser"].Ind["prs"])
	}
	if got["hacer"].Imp[1] != "haz" {
		t.Fatalf("hacer imp %v", got["hacer"].Imp)
	}
	if got["ir"].Imp[1] != "ve" {
		t.Fatalf("ir imp %v", got["ir"].Imp)
	}
	if got["fiar"].Ind["prs"][1] != "fías" {
		t.Fatalf("fiar prefers accented tuteo %v", got["fiar"].Ind["prs"])
	}
	if got["freír"].Ptcp != "frito" {
		t.Fatalf("freír ptcp %q", got["freír"].Ptcp)
	}
	if got["haber"].Ind["prs"][2] != "ha" {
		t.Fatalf("haber 3sg %v", got["haber"].Ind["prs"])
	}
}

func TestParseKaikkiItalian(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "kaikki_it_verbs_sample.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	got, err := ParseKaikkiLang(f, "it")
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := got["parla"]; ok {
		t.Fatal("form-of entry parla must not become a lemma")
	}
	if _, ok := got["lavarsi"]; ok {
		t.Fatal("reflexive infinitive lavarsi stays excluded")
	}

	parlare := got["parlare"]
	wantPrs := []string{"parlo", "parli", "parla", "parliamo", "parlate", "parlano"}
	if strings.Join(parlare.Ind["prs"], ",") != strings.Join(wantPrs, ",") {
		t.Fatalf("parlare present %v", parlare.Ind["prs"])
	}
	// Passato remoto lands in pfv via the historic+past tags.
	if parlare.Ind["pfv"][0] != "parlai" || parlare.Ind["pfv"][2] != "parlò" {
		t.Fatalf("parlare pfv %v", parlare.Ind["pfv"])
	}
	// Congiuntivo imperfetto is the single Italian past subjunctive.
	if parlare.Sbjv["ipfv"][0] != "parlassi" || parlare.Sbjv["ipfv"][2] != "parlasse" {
		t.Fatalf("parlare sbjv ipfv %v", parlare.Sbjv["ipfv"])
	}
	if parlare.Sbjv["prs"][0] != "parli" {
		t.Fatalf("parlare sbjv prs %v", parlare.Sbjv["prs"])
	}
	if parlare.Ger != "parlando" || parlare.Ptcp != "parlato" {
		t.Fatalf("parlare ger %q ptcp %q", parlare.Ger, parlare.Ptcp)
	}
	// Negative imperative second person is the infinitive (non parlare).
	if parlare.Nimp[1] != "parlare" {
		t.Fatalf("parlare nimp %v", parlare.Nimp)
	}
	// Word-final accents are real orthography and survive stripping.
	if parlare.Ind["fut"][0] != "parlerò" || parlare.Ind["fut"][2] != "parlerà" {
		t.Fatalf("parlare fut %v", parlare.Ind["fut"])
	}
	if parlare.Ind["cond"][0] != "parlerei" {
		t.Fatalf("parlare cond %v", parlare.Ind["cond"])
	}

	essere := got["essere"]
	if essere.Ind["prs"][0] != "sono" || essere.Ind["prs"][2] != "è" {
		t.Fatalf("essere prs %v", essere.Ind["prs"])
	}
	if essere.Ind["pfv"][0] != "fui" || essere.Ind["pfv"][2] != "fù" {
		t.Fatalf("essere pfv %v", essere.Ind["pfv"])
	}
	if essere.Sbjv["prs"][0] != "sia" || essere.Sbjv["ipfv"][0] != "fossi" {
		t.Fatalf("essere sbjv %v / %v", essere.Sbjv["prs"], essere.Sbjv["ipfv"])
	}
	if essere.Ger != "essendo" || essere.Ptcp != "stato" {
		t.Fatalf("essere ger %q ptcp %q", essere.Ger, essere.Ptcp)
	}
}

func TestParseKaikkiEmpty(t *testing.T) {
	got, err := ParseKaikki(strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d", len(got))
	}
}
