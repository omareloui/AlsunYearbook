// Command scopecss turns the @scope (.s-name) { … } blocks Sass writes (one per old Vue
// component, see web/styles/app.scss) into plain prefixed rules, to stand in for Vue's scoped
// styles: each selector matches inside the component's root (.s-name .a) or on the root
// itself (.s-name.a). (CSS @scope only matches descendants of the root, which isn't what
// the Vue styles meant.)
//
//	go run ./tools/scopecss in.css out.css
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: scopecss in.css out.css")
		os.Exit(2)
	}
	in, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out, err := Rewrite(string(in))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(os.Args[2], []byte(out), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Rewrite rewrites every top-level @scope (.class) block of css.
func Rewrite(css string) (string, error) {
	var b strings.Builder
	i := 0
	for i < len(css) {
		j := indexTop(css, i, "@scope")
		if j < 0 {
			b.WriteString(css[i:])
			break
		}
		b.WriteString(css[i:j])
		open := strings.IndexByte(css[j:], '{')
		if open < 0 {
			return "", fmt.Errorf("unterminated @scope at %d", j)
		}
		prelude := strings.TrimSpace(css[j+len("@scope") : j+open])
		prelude = strings.TrimSuffix(strings.TrimPrefix(prelude, "("), ")")
		scope := strings.TrimSpace(prelude)
		if !strings.HasPrefix(scope, ".") || strings.ContainsAny(scope, " >+~,:[") {
			return "", fmt.Errorf("unsupported @scope root %q", scope)
		}
		bodyStart := j + open + 1
		end := matchBrace(css, bodyStart-1)
		if end < 0 {
			return "", fmt.Errorf("unbalanced @scope at %d", j)
		}
		body, err := rewriteBlock(css[bodyStart:end], scope)
		if err != nil {
			return "", err
		}
		b.WriteString(body)
		i = end + 1
	}
	return b.String(), nil
}

// rewriteBlock rewrites the rules of a block body (style rules and nested at-rules).
func rewriteBlock(body, scope string) (string, error) {
	var b strings.Builder
	i := 0
	for i < len(body) {
		for i < len(body) && (body[i] == ' ' || body[i] == '\n' || body[i] == '\t' || body[i] == ';') {
			i++
		}
		if i >= len(body) {
			break
		}
		open := nextTop(body, i, '{')
		if open < 0 {
			return "", fmt.Errorf("bad rule in scope %s: %q", scope, body[i:])
		}
		end := matchBrace(body, open)
		if end < 0 {
			return "", fmt.Errorf("unbalanced rule in scope %s", scope)
		}
		prelude := strings.TrimSpace(body[i:open])
		inner := body[open+1 : end]
		switch {
		case strings.HasPrefix(prelude, "@keyframes"), strings.HasPrefix(prelude, "@font-face"):
			b.WriteString(prelude + "{" + inner + "}")
		case strings.HasPrefix(prelude, "@"):
			r, err := rewriteBlock(inner, scope)
			if err != nil {
				return "", err
			}
			b.WriteString(prelude + "{" + r + "}")
		default:
			b.WriteString(scopeSelectors(prelude, scope) + "{" + inner + "}")
		}
		i = end + 1
	}
	return b.String(), nil
}

// scopeSelectors rewrites a selector list: each selector S becomes "scope S" and S with
// scope added to its first compound selector.
func scopeSelectors(list, scope string) string {
	var out []string
	for _, sel := range splitTop(list, ',') {
		sel = strings.TrimSpace(sel)
		if sel == "" {
			continue
		}
		out = append(out, scope+" "+sel, onFirstCompound(sel, scope))
	}
	return strings.Join(out, ",")
}

// onFirstCompound adds scope to sel's first compound selector (before any pseudo-element).
func onFirstCompound(sel, scope string) string {
	end := len(sel)
	depth := 0
	for k := 0; k < len(sel); k++ {
		switch c := sel[k]; c {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ' ', '>', '+', '~':
			if depth == 0 {
				end = k
				k = len(sel)
			}
		}
	}
	first, rest := sel[:end], sel[end:]
	if p := strings.Index(first, "::"); p >= 0 {
		return first[:p] + scope + first[p:] + rest
	}
	return first + scope + rest
}

func indexTop(s string, from int, needle string) int {
	k := strings.Index(s[from:], needle)
	if k < 0 {
		return -1
	}
	return from + k
}

// nextTop finds c outside of strings, parentheses and brackets.
func nextTop(s string, from int, c byte) int {
	depth := 0
	var quote byte
	for k := from; k < len(s); k++ {
		ch := s[k]
		switch {
		case quote != 0:
			if ch == '\\' {
				k++
			} else if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '(' || ch == '[':
			depth++
		case ch == ')' || ch == ']':
			depth--
		case ch == c && depth == 0:
			return k
		}
	}
	return -1
}

// matchBrace returns the index of the } closing the { at open.
func matchBrace(s string, open int) int {
	depth := 0
	var quote byte
	for k := open; k < len(s); k++ {
		ch := s[k]
		switch {
		case quote != 0:
			if ch == '\\' {
				k++
			} else if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '{':
			depth++
		case ch == '}':
			depth--
			if depth == 0 {
				return k
			}
		}
	}
	return -1
}

func splitTop(s string, sep byte) []string {
	var parts []string
	start := 0
	for {
		k := nextTop(s, start, sep)
		if k < 0 {
			return append(parts, s[start:])
		}
		parts = append(parts, s[start:k])
		start = k + 1
	}
}
