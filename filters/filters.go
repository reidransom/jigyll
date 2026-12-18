package filters

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math/rand"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/reidransom/jigyll/config"
	"github.com/reidransom/liquid"
	"github.com/reidransom/liquid/evaluator"
	"github.com/reidransom/liquid/expressions"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// AddJekyllFilters adds the Jekyll filters to the Liquid engine. Sass include
// paths are used to resolve imports in strings passed through scssify.
func AddJekyllFilters(e *liquid.Engine, c *config.Config, sassIncludePaths ...string) {
	AddJekyllFiltersWithAssets(e, c, nil, sassIncludePaths...)
}

// AddJekyllFiltersWithAssets also resolves hosted paths for one rendering engine.
// The map contains site paths with a leading slash and their absolute asset URLs.
func AddJekyllFiltersWithAssets(e *liquid.Engine, c *config.Config, assets map[string]string, sassIncludePaths ...string) {
	// array filters
	e.RegisterFilter("array_to_sentence_string", arrayToSentenceStringFilter)
	// TODO doc neither Liquid nor Jekyll docs this, but it appears to be present
	e.RegisterFilter("filter", func(values []map[string]interface{}, key string) []interface{} {
		var result []interface{}
		for _, value := range values {
			if _, ok := value[key]; ok {
				result = append(result, value)
			}
		}
		return result
	})
	e.RegisterFilter("group_by", groupByFilter)
	e.RegisterFilter("group_by_exp", groupByExpFilter)
	e.RegisterFilter("sample", func(array []interface{}) interface{} {
		if len(array) == 0 {
			return nil
		}
		return array[rand.Intn(len(array))]
	})
	// sort overrides the Liquid filter with one that takes parameters
	e.RegisterFilter("sort", sortFilter)
	e.RegisterFilter("where", whereFilter) // TODO test case
	e.RegisterFilter("where_exp", whereExpFilter)
	e.RegisterFilter("limit", limitFilter)
	e.RegisterFilter("uniq", uniqFilter)
	e.RegisterFilter("xml_escape", xml.Marshal)
	e.RegisterFilter("push", func(array []interface{}, item interface{}) interface{} {
		return append(array, evaluator.MustConvertItem(item, array))
	})
	e.RegisterFilter("pop", popFilter)
	e.RegisterFilter("shift", shiftFilter)
	e.RegisterFilter("unshift", func(array []interface{}, item interface{}) interface{} {
		return append([]interface{}{evaluator.MustConvertItem(item, array)}, array...)
	})

	// dates
	e.RegisterFilter("date_to_rfc822", func(date time.Time) string {
		return date.Format(time.RFC822)
		// Out: Mon, 07 Nov 2008 13:07:54 -0800
	})
	e.RegisterFilter("date_to_string_us", func(date time.Time) string {
		return date.Format("Jan 2, 2006")
		// Out: Nov 7, 2008
	})
	e.RegisterFilter("date_to_string", func(date time.Time) string {
		return date.Format("02 Jan 2006")
		// Out: 07 Nov 2008
	})
	e.RegisterFilter("date_to_long_string", func(date time.Time) string {
		return date.Format("02 January 2006")
		// Out: 07 November 2008
	})
	e.RegisterFilter("date_to_xmlschema", func(date time.Time) string {
		return date.Format("2006-01-02T15:04:05-07:00")
		// Out: 2008-11-07T13:07:54-08:00
	})

	// strings
	registerURLFilters(e, c, assets)
	e.RegisterFilter("jsonify", json.Marshal)
	e.RegisterFilter("markdownify", markdownify)
	e.RegisterFilter("normalize_whitespace", func(s string) string {
		// s = strings.Replace(s, "n", "N", -1)
		wsPattern := regexp.MustCompile(`(?s:[\s\n]+)`)
		return wsPattern.ReplaceAllString(s, " ")
	})
	e.RegisterFilter("slugify", func(s, mode string) string {
		if mode == "" {
			mode = "default"
		}
		p := map[string]string{
			"raw":     `\s+`,
			"default": `[^[:alnum:]]+`,
			"pretty":  `[^[:alnum:]\._~!$&'()+,;=@]+`,
		}[mode]
		if p != "" {
			s = regexp.MustCompile(p).ReplaceAllString(s, "-")
		}
		return strings.ToLower(s)
	})
	e.RegisterFilter("to_integer", func(n int) int { return n })
	e.RegisterFilter("number_of_words", func(s string) int {
		wordPattern := regexp.MustCompile(`\w+`) // TODO what's the Jekyll spec for a word?
		m := wordPattern.FindAllStringIndex(s, -1)
		if m == nil {
			return 0
		}
		return len(m)
	})

	// string escapes
	e.RegisterFilter("cgi_escape", url.QueryEscape)
	e.RegisterFilter("sassify", sassifyFilter)
	e.RegisterFilter("scssify", func(s string) (string, error) {
		return scssifyFilter(s, sassIncludePaths)
	})
	e.RegisterFilter("smartify", smartifyFilter)
	e.RegisterFilter("uri_escape", func(s string) string {
		return regexp.MustCompile(`\?(.+?)=([^&]*)(?:\&(.+?)=([^&]*))*`).ReplaceAllStringFunc(s, func(m string) string {
			pair := strings.SplitN(m, "=", 2)
			return pair[0] + "=" + url.QueryEscape(pair[1])
		})
	})
	e.RegisterFilter("xml_escape", func(s string) string {
		// TODO can't handle maps
		// eval https://github.com/clbanning/mxj
		// adapt https://stackoverflow.com/questions/30928770/marshall-map-to-xml-in-go
		buf := new(bytes.Buffer)
		if err := xml.EscapeText(buf, []byte(s)); err != nil {
			panic(err)
		}
		return buf.String()
	})

	// money (Shopify-style); prices are an integer number of cents
	newMoneyFormatter(c).register(e.RegisterFilter)
}

// array filters

func popFilter(array []interface{}, count func(int) int) ([]interface{}, error) {
	removalCount := count(1)
	if removalCount < 0 {
		return nil, fmt.Errorf("pop count must not be negative")
	}

	retainedLength := max(len(array)-removalCount, 0)
	result := make([]interface{}, retainedLength)
	copy(result, array[:retainedLength])
	return result, nil
}

func shiftFilter(array []interface{}, count func(int) int) ([]interface{}, error) {
	removalCount := count(1)
	if removalCount < 0 {
		return nil, fmt.Errorf("shift count must not be negative")
	}

	firstRetainedIndex := min(removalCount, len(array))
	result := make([]interface{}, len(array)-firstRetainedIndex)
	copy(result, array[firstRetainedIndex:])
	return result, nil
}

func arrayToSentenceStringFilter(array []string, conjunction func(string) string) string {
	conj := conjunction("and ")
	switch len(array) {
	case 1:
		return array[0]
	default:
		rt := reflect.ValueOf(array)
		ar := make([]string, rt.Len())
		for i, v := range array {
			ar[i] = v
			if i == rt.Len()-1 {
				ar[i] = conj + v
			}
		}
		return strings.Join(ar, ", ")
	}
}

func groupByExpFilter(array []map[string]interface{}, name string, expr expressions.Closure) ([]map[string]interface{}, error) {
	rt := reflect.ValueOf(array)
	// If input is a fixed-size array but not a slice, return nil to prevent errors
	// This is a safety check to ensure we only operate on iterable collections
	if rt.Kind() == reflect.Array && rt.Kind() != reflect.Slice {
		return nil, nil
	}
	groups := map[interface{}][]interface{}{}
	for i := range rt.Len() {
		item := rt.Index(i).Interface()
		key, err := expr.Bind(name, item).Evaluate()
		if err != nil {
			return nil, err
		}
		if group, found := groups[key]; found {
			groups[key] = append(group, item)
		} else {
			groups[key] = []interface{}{item}
		}
	}
	var result []map[string]interface{}
	for k, v := range groups {
		result = append(result, map[string]interface{}{"name": k, "items": v})
	}
	return result, nil
}

func groupByFilter(array []map[string]interface{}, property string) []map[string]interface{} {
	rt := reflect.ValueOf(array)
	// If input is a fixed-size array but not a slice, return nil to prevent errors
	// This is a safety check to ensure we only operate on iterable collections
	if rt.Kind() == reflect.Array && rt.Kind() != reflect.Slice {
		return nil
	}
	groups := map[string][]interface{}{}
	for i := range rt.Len() {
		irt := rt.Index(i)
		key := ""
		if irt.Kind() == reflect.Map && irt.Type().Key().Kind() == reflect.String {
			krt := irt.MapIndex(reflect.ValueOf(property))
			if krt.IsValid() && krt.CanInterface() && krt.Interface() != nil {
				key = fmt.Sprint(krt.Interface())
			}
		}
		groups[key] = append(groups[key], irt.Interface())
	}
	var result []map[string]interface{}
	for k, v := range groups {
		result = append(result, map[string]interface{}{"name": k, "items": v})
	}
	return result
}

func sortFilter(array []interface{}, key interface{}, nilFirst func(bool) bool) []interface{} {
	nf := nilFirst(true)
	result := make([]interface{}, len(array))
	copy(result, array)
	if key == nil {
		evaluator.Sort(result)
	} else {
		// TODO error if key is not a string
		evaluator.SortByProperty(result, key.(string), nf)
	}
	return result
}

func whereExpFilter(array []interface{}, name string, expr expressions.Closure) ([]interface{}, error) {
	rt := reflect.ValueOf(array)
	if rt.Kind() != reflect.Array && rt.Kind() != reflect.Slice {
		return nil, nil
	}
	var result []interface{}
	for i := 0; i < rt.Len(); i++ {
		item := rt.Index(i).Interface()
		value, err := expr.Bind(name, item).Evaluate()
		if err != nil {
			return nil, err
		}
		if value != nil && value != false {
			result = append(result, item)
		}
	}
	return result, nil
}

func whereFilter(array []map[string]interface{}, key string, value interface{}) []interface{} {
	rt := reflect.ValueOf(array)
	if rt.Kind() != reflect.Array && rt.Kind() != reflect.Slice {
		return nil
	}
	var result []interface{}
	valueStr := fmt.Sprint(value)
	for i := 0; i < rt.Len(); i++ {
		item := rt.Index(i)
		if item.Kind() == reflect.Map && item.Type().Key().Kind() == reflect.String {
			attr := item.MapIndex(reflect.ValueOf(key))
			if attr.IsValid() && fmt.Sprint(attr.Interface()) == valueStr {
				result = append(result, item.Interface())
			}
		}
	}
	return result
}

func limitFilter(array []interface{}, limit int) []interface{} {
	if limit < 0 {
		return []interface{}{}
	}
	if limit > len(array) {
		return array
	}
	return array[:limit]
}

func uniqFilter(array []interface{}) []interface{} {
	if len(array) == 0 {
		return array
	}
	seen := make(map[interface{}]bool)
	result := []interface{}{}
	for _, item := range array {
		// Use string representation for comparison to handle different types
		key := fmt.Sprint(item)
		if !seen[key] {
			seen[key] = true
			result = append(result, item)
		}
	}
	return result
}

// markdownify converts markdown text to HTML using goldmark,
// matching the same configuration as the main rendering pipeline.
func markdownify(md []byte) ([]byte, error) {
	engine := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.DefinitionList,
			extension.Footnote,
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
			parser.WithAttribute(),
		),
		goldmark.WithRendererOptions(
			gmhtml.WithXHTML(),
			gmhtml.WithUnsafe(),
		),
	)
	var buf bytes.Buffer
	if err := engine.Convert(md, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
