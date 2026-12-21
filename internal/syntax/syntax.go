// Package syntax reads rl source the way a tool needs it (DR-0059): the forms
// as a tree, with the comments and the blank lines kept and every node's place
// in the file. rl fmt, rl vet and rl test share it.
//
// It is not the compiler's reader. The compiler's reader (written in rl)
// throws comments away and builds values; this one builds nothing to run. It
// reads the same text: lists in parentheses, strings in double quotes with a
// backslash escape, atoms that end at a space, a parenthesis, a semicolon or a
// quote, and comments from a semicolon to the end of the line. A lone dot is
// an atom. A string's text is kept as written, escapes and all.
package syntax

import (
	"fmt"
	"strings"
)

// Kind says what a node is.
type Kind int

const (
	List    Kind = iota // ( ... ): Items holds what is inside, comments too
	Atom                // a symbol, a number, #t, #f or a lone dot: Text is the source text
	String              // "...": Text is the source text with its quotes
	Comment             // ; to the end of the line: Text is the source text without the newline
)

func (k Kind) String() string {
	return [...]string{"list", "atom", "string", "comment"}[k]
}

/** Node is one thing in the source: a list, an atom, a string or a comment.
 *
 * Fields:
 *   Kind — what it is
 *   Text — the source text of an atom, string or comment; empty for a list
 *   Items — what a list holds, in order, comments among them
 *   Start, End — the byte offsets of the node, End exclusive; a list runs from
 *     its ( to just past its )
 *   Line, Col — where it starts, counted from 1 (Col in bytes)
 *   EndLine — the line it ends on
 *   Blank — the blank lines just before it, at most as many as there are
 *   Trailing — a comment that follows a form on the same line
 */
type Node struct {
	Kind     Kind
	Text     string
	Items    []*Node
	Start    int
	End      int
	Line     int
	Col      int
	EndLine  int
	Blank    int
	Trailing bool
}

/** File is the source of one file.
 *
 * Fields:
 *   Nodes — the top-level forms and comments in order
 *   Source — the text that was read
 */
type File struct {
	Nodes  []*Node
	Source []byte
}

/** Error says why a source cannot be read and where.
 *
 * Fields:
 *   Line, Col — where the problem is, counted from 1
 *   Message — what is wrong, in words, with no place in it
 */
type Error struct {
	Line    int
	Col     int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Col, e.Message) }

type parser struct {
	src  []byte
	pos  int
	line int
	col  int
	// the line and column just past the last form or comment read, for Trailing
	lastEndLine int
}

/** Parse reads source into a tree. A problem is an *Error: a parenthesis that
 * is never closed, one that closes nothing, or a string that is never closed.
 *
 * Example:
 *   f, err := syntax.Parse([]byte("(define x 1) ; one\n"))
 */
func Parse(src []byte) (*File, error) {
	p := &parser{src: src, line: 1, col: 1}
	nodes, err := p.items(false)
	if err != nil {
		return nil, err
	}
	return &File{Nodes: nodes, Source: src}, nil
}

func (p *parser) peek() byte {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

func (p *parser) eof() bool { return p.pos >= len(p.src) }

func (p *parser) advance() {
	if p.src[p.pos] == '\n' {
		p.line++
		p.col = 1
	} else {
		p.col++
	}
	p.pos++
}

// items reads forms and comments until the end of the text or, inside a list,
// its closing parenthesis (left unread).
func (p *parser) items(inList bool) ([]*Node, error) {
	var out []*Node
	for {
		blank := p.skipSpace()
		if p.eof() {
			return out, nil
		}
		switch c := p.peek(); {
		case c == ')':
			if inList {
				return out, nil
			}
			return nil, &Error{p.line, p.col, "the ) closes nothing"}
		case c == ';':
			n := p.comment()
			n.Blank = blank
			out = append(out, n)
		default:
			n, err := p.form()
			if err != nil {
				return nil, err
			}
			n.Blank = blank
			out = append(out, n)
		}
	}
}

// skipSpace skips white space and gives the number of blank lines it holds. A
// comment that starts on the line of the form before it is Trailing; that is
// found here, by the comment, from lastEndLine.
func (p *parser) skipSpace() int {
	newlines := 0
	for !p.eof() {
		switch p.peek() {
		case ' ', '\t', '\r':
			p.advance()
		case '\n':
			newlines++
			p.advance()
		default:
			if newlines > 0 {
				return newlines - 1
			}
			return 0
		}
	}
	if newlines > 0 {
		return newlines - 1
	}
	return 0
}

func (p *parser) comment() *Node {
	n := &Node{Kind: Comment, Start: p.pos, Line: p.line, Col: p.col, Trailing: p.lastEndLine == p.line}
	for !p.eof() && p.peek() != '\n' {
		p.advance()
	}
	n.End, n.EndLine = p.pos, p.line
	n.Text = strings.TrimRight(string(p.src[n.Start:n.End]), "\r")
	p.lastEndLine = n.EndLine
	return n
}

func (p *parser) form() (*Node, error) {
	switch p.peek() {
	case '(':
		return p.list()
	case '"':
		return p.str()
	}
	n := &Node{Kind: Atom, Start: p.pos, Line: p.line, Col: p.col}
	for !p.eof() && !isDelim(p.peek()) {
		p.advance()
	}
	n.End, n.EndLine = p.pos, p.line
	n.Text = string(p.src[n.Start:n.End])
	p.lastEndLine = n.EndLine
	return n, nil
}

func (p *parser) list() (*Node, error) {
	n := &Node{Kind: List, Start: p.pos, Line: p.line, Col: p.col}
	p.advance() // (
	p.lastEndLine = 0
	items, err := p.items(true)
	if err != nil {
		return nil, err
	}
	if p.eof() {
		return nil, &Error{n.Line, n.Col, "the ( is never closed"}
	}
	p.advance() // )
	n.Items, n.End, n.EndLine = items, p.pos, p.line
	p.lastEndLine = n.EndLine
	return n, nil
}

func (p *parser) str() (*Node, error) {
	n := &Node{Kind: String, Start: p.pos, Line: p.line, Col: p.col}
	p.advance() // "
	for !p.eof() {
		switch p.peek() {
		case '\\':
			p.advance()
			if !p.eof() {
				p.advance()
			}
		case '"':
			p.advance()
			n.End, n.EndLine = p.pos, p.line
			n.Text = string(p.src[n.Start:n.End])
			p.lastEndLine = n.EndLine
			return n, nil
		default:
			p.advance()
		}
	}
	return nil, &Error{n.Line, n.Col, "the string is never closed"}
}

// isDelim is what ends an atom (CONTRACT, is_delim; DR-0049).
func isDelim(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '\n', '(', ')', ';', '"':
		return true
	}
	return false
}

/** Head gives the name a list starts with: the text of its first item when that
 * is an atom, after any comments.
 *
 * Example:
 *   name := n.Head() // "define" for (define x 1)
 */
func (n *Node) Head() string {
	if n.Kind != List {
		return ""
	}
	for _, it := range n.Items {
		if it.Kind == Comment {
			continue
		}
		if it.Kind == Atom {
			return it.Text
		}
		return ""
	}
	return ""
}

/** Forms gives a list's items without the comments.
 *
 * Example:
 *   parts := n.Forms()
 */
func (n *Node) Forms() []*Node {
	var out []*Node
	for _, it := range n.Items {
		if it.Kind != Comment {
			out = append(out, it)
		}
	}
	return out
}

/** Forms gives the top-level forms of the file without the comments.
 *
 * Example:
 *   for _, f := range file.Forms() { ... }
 */
func (f *File) Forms() []*Node {
	var out []*Node
	for _, n := range f.Nodes {
		if n.Kind != Comment {
			out = append(out, n)
		}
	}
	return out
}
