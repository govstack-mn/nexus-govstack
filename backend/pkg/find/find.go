/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

// Package find is how every search of the platform reads what somebody typed.
//
// A Mongolian name is written in Cyrillic, or in Latin in more ways than one:
// Мөнхцэцэг, Munkhtsetseg and monhceceg are the same. What is typed and what
// is searched are both folded to one spelling, and every word typed must be
// somewhere in the text, in any order.
//
// The folding is written three times: Fold here, SQL for a query, and
// blocksdk/look/find.js for a page. same.json holds examples all three are
// tested with.
package find

import "strings"

// from and to are letters changed one for one.
const (
	from = "абвгдезийклмноөпрстуүфыьъэқңғұіһәöüoqw"
	to   = "abvgdeziiklmnuuprstuufiiieknguihauuukv"
)

// steps are the rest, in turn. An h alone and an x are kh, and a c alone is ts;
// the h of sh and ch waits as a sign nobody types. A doubled letter is often
// written once; a doubled digit is not the same number.
var steps = func() [][2]string {
	s := [][2]string{
		{"ё", "yu"}, {"ю", "yu"}, {"я", "ya"}, {"ж", "j"}, {"х", "kh"}, {"ц", "ts"}, {"ч", "ch"}, {"ш", "sh"}, {"щ", "sh"},
		{"ye", "e"}, {"y", "i"},
		{"zh", "j"}, {"sh", "\x01"}, {"ch", "\x02"}, {"kh", "h"}, {"x", "h"}, {"h", "kh"}, {"c", "ts"}, {"\x01", "sh"}, {"\x02", "ch"},
		{"-", ""}, {".", " "},
	}
	for c := 'a'; c <= 'z'; c++ {
		s = append(s, [2]string{string(c) + string(c), string(c)})
	}
	return s
}()

var one = func() *strings.Replacer {
	pairs, t := []string{}, []rune(to)
	for i, c := range []rune(from) {
		pairs = append(pairs, string(c), string(t[i]))
	}
	return strings.NewReplacer(pairs...)
}()

// Fold is text in the one spelling.
func Fold(text string) string {
	text = one.Replace(strings.ToLower(text))
	for _, s := range steps {
		text = strings.ReplaceAll(text, s[0], s[1])
	}
	return text
}

// SQL is an expression for Fold of a SQL expression. Capitals are listed
// because lower() leaves Cyrillic as it is under the C collation.
func SQL(text string) string {
	const several = "ёюяжхцчшщ"
	text = "translate(lower(" + text + "), '" + from + strings.ToUpper(from+several) + "', '" + to + to + several + "')"
	for _, s := range steps {
		text = "replace(" + text + ", '" + s[0] + "', '" + s[1] + "')"
	}
	return text
}

// Words is what somebody typed as Match and Where take it: none for nothing
// typed, which everything matches. What has no letter or digit left finds nothing.
func Words(typed string) []string {
	words := strings.Fields(Fold(typed))
	if len(words) == 0 && strings.TrimSpace(typed) != "" {
		return []string{"\x01"}
	}
	return words
}

// Match reports whether every one of the words is somewhere in the texts.
func Match(words []string, texts ...string) bool {
	all := Fold(strings.Join(texts, "\n"))
	for _, w := range words {
		if !strings.Contains(all, w) {
			return false
		}
	}
	return true
}

// Where is Match as a SQL condition: text is an expression, words the
// parameter (such as $1) that Words goes into. Join several columns with
// concat_ws.
func Where(text, words string) string {
	return "NOT EXISTS (SELECT 1 FROM unnest(" + words + "::text[]) AS asked(word) WHERE strpos(" + SQL("coalesce("+text+", '')") + ", asked.word) = 0)"
}

// Indexed is text for to_tsvector: as it is, and folded with the parts of a
// name both apart and together, since a tsquery finds a word by its beginning.
func Indexed(text string) string {
	return text + "\n" + Fold(text) + "\n" + Fold(strings.ReplaceAll(text, "-", " "))
}
