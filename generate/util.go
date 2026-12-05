package generate

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jinzhu/inflection"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func formatTags(tags map[string]string) string {
	if len(tags) == 0 {
		return ""
	}
	parts := make([]string, 0, len(tags))
	for k, v := range tags {
		parts = append(parts, fmt.Sprintf("%s:%q", k, v))
	}
	slices.Sort(parts)
	return strings.Join(parts, " ")
}

func lowerFirstWord(s string) string {
	runes := []rune(s)
	upper := 0
	for upper < len(runes) && unicode.IsUpper(runes[upper]) {
		upper++
	}
	if upper > 1 && upper < len(runes) && unicode.IsLower(runes[upper]) {
		upper--
	}
	for i := range upper {
		runes[i] = unicode.ToLower(runes[i])
	}
	return string(runes)
}

func trimSliceAndPointerPrefix(v string) string {
	v = strings.TrimPrefix(v, "[]")
	v = strings.TrimPrefix(v, "*")
	return v
}

func hasPrefixIgnoringSliceAndPointerPrefix(s string, prefix string) bool {
	trimmedS := trimSliceAndPointerPrefix(s)
	trimmedPrefix := trimSliceAndPointerPrefix(prefix)
	return strings.HasPrefix(trimmedS, trimmedPrefix)
}

func escape(s string) string {
	if isReserved(s) {
		return s + "_"
	}
	return s
}

func escapeVariable(s string) string {
	generatedNames := []string{
		"err", "item", "items", "q", "queryParams", "result", "row", "rows", "sql", "strings",
	}
	if isReserved(s) || slices.Contains(generatedNames, s) {
		return s + "_"
	}
	return s
}

func isReserved(s string) bool {
	keywords := []string{
		"break", "default", "func", "interface",
		"select", "case", "defer", "go",
		"map", "struct", "chan", "else",
		"goto", "package", "switch", "const",
		"fallthrough", "if", "range", "type",
		"continue", "for", "import", "return",
		"var",
	}
	return slices.Contains(keywords, s)
}

func fillSlice(n int, s string) []string {
	slice := make([]string, n)
	for i := range slice {
		slice[i] = s
	}
	return slice
}

func getGoType(column *plugin.Column) string {
	innerType := getGoInnerType(column)
	if column.IsSqlcSlice {
		return "[]" + innerType
	}
	if column.IsArray {
		return strings.Repeat("[]", int(column.ArrayDims)) + innerType
	}
	return innerType
}

func getGoInnerType(column *plugin.Column) string {
	return getType(column)
}

func toSingular(s string, exclusions []string) string {
	for _, exclusion := range exclusions {
		if strings.EqualFold(s, exclusion) {
			return s
		}
	}

	return inflection.Singular(s)
}

func toPlural(s string, exclusions []string) string {
	for _, exclusion := range exclusions {
		if strings.EqualFold(s, exclusion) {
			return s + "List"
		}
	}

	return inflection.Plural(s)
}

func nameWords(name string) []string {
	return strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func renamedWord(word string, options *Options) (string, bool) {
	if rename := options.Rename[word]; rename != "" {
		return rename, true
	}
	if word == "id" {
		return "ID", true
	}
	return "", false
}

func identifierWord(word string, options *Options) string {
	if rename, found := renamedWord(word, options); found {
		return rename
	}
	if singular, found := strings.CutSuffix(word, "s"); found {
		if rename, found := renamedWord(singular, options); found {
			return rename + "s"
		}
	}
	return cases.Title(language.English).String(word)
}

func leadingDigit(s string) string {
	if r, _ := utf8.DecodeRuneInString(s); unicode.IsDigit(r) {
		return "_" + s
	}
	return s
}

func getIdentifierName(name string, options *Options) string {
	if rename := options.Rename[name]; rename != "" {
		return rename
	}
	var out strings.Builder
	for _, word := range nameWords(name) {
		out.WriteString(identifierWord(word, options))
	}
	return leadingDigit(out.String())
}

func getVariableName(name string, options *Options) string {
	words := nameWords(name)
	if rename := options.Rename[name]; rename != "" && len(words) > 1 {
		return lowerFirstWord(rename)
	}
	var out strings.Builder
	for i, word := range words {
		if i == 0 {
			out.WriteString(strings.ToLower(word))
		} else {
			out.WriteString(identifierWord(word, options))
		}
	}
	return leadingDigit(out.String())
}

func oneline(s string) string {
	return regexp.MustCompile(`\s+`).ReplaceAllString(strings.TrimSpace(s), " ")
}
