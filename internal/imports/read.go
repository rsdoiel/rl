package imports

import (
	"errors"
	"strings"
)

// datum is the little of Lisp the import map and a module's head need: lists,
// atoms and strings, with ; comments.
type datum struct {
	list     []datum
	atom     string
	isList   bool
	isString bool
}

func isHead(d datum, word string) bool {
	return d.isList && len(d.list) > 0 && d.list[0].atom == word && !d.list[0].isString
}

// read gives every datum in text.
func read(text string) ([]datum, error) {
	var out []datum
	for {
		text = skip(text)
		if text == "" {
			return out, nil
		}
		d, rest, err := readOne(text)
		if err != nil {
			return nil, err
		}
		out, text = append(out, d), rest
	}
}

func skip(text string) string {
	for text != "" {
		switch {
		case strings.ContainsRune(" \t\r\n", rune(text[0])):
			text = text[1:]
		case text[0] == ';':
			if i := strings.IndexByte(text, '\n'); i >= 0 {
				text = text[i:]
			} else {
				text = ""
			}
		default:
			return text
		}
	}
	return text
}

func readOne(text string) (datum, string, error) {
	switch text[0] {
	case '(':
		d := datum{isList: true}
		text = text[1:]
		for {
			if text = skip(text); text == "" {
				return d, "", errors.New("a list is not closed")
			}
			if text[0] == ')' {
				return d, text[1:], nil
			}
			e, rest, err := readOne(text)
			if err != nil {
				return d, "", err
			}
			d.list, text = append(d.list, e), rest
		}
	case ')':
		return datum{}, "", errors.New("an unexpected )")
	case '"':
		var b strings.Builder
		for i := 1; i < len(text); i++ {
			switch c := text[i]; {
			case c == '\\' && i+1 < len(text):
				i++
				b.WriteByte(text[i])
			case c == '"':
				return datum{atom: b.String(), isString: true}, text[i+1:], nil
			default:
				b.WriteByte(c)
			}
		}
		return datum{}, "", errors.New("a string is not closed")
	}
	end := strings.IndexAny(text, " \t\r\n();\"")
	if end < 0 {
		end = len(text)
	}
	return datum{atom: text[:end]}, text[end:], nil
}
