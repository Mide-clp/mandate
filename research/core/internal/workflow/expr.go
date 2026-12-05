package workflow

import (
	"fmt"
	"strconv"
	"strings"
)

// Expr is a parsed auto-approve or skip expression. The grammar is small on
// purpose: comparisons between dotted paths and literals, joined by and,
// or and not, with parentheses. Paths resolve against the namespaces the
// driver passes (state, settings, run). A missing path is null, which
// compares equal only to null and is false as a boolean, so a gate whose
// inputs are missing stays human.
//
//	expr    := or
//	or      := and ("or" and)*
//	and     := not ("and" not)*
//	not     := "not" not | cmp
//	cmp     := term (("==" | "!=" | ">=" | "<=" | ">" | "<") term)?
//	term    := "(" expr ")" | number | string | true | false | null | path
type Expr struct {
	root node
	src  string
}

type node interface {
	eval(env map[string]any) any
}

type literal struct{ v any }
type pathNode struct{ parts []string }
type binaryNode struct {
	op   string
	l, r node
}
type unary struct{ x node }

// ParseExpr parses an expression once; the driver evaluates it per tick.
func ParseExpr(src string) (*Expr, error) {
	p := &parser{toks: tokenize(src)}
	n, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.toks) {
		return nil, fmt.Errorf("unexpected %q", p.toks[p.pos])
	}
	return &Expr{root: n, src: src}, nil
}

// Eval returns the boolean value of the expression over env.
func (e *Expr) Eval(env map[string]any) bool {
	if e == nil || e.root == nil {
		return false
	}
	return truthy(e.root.eval(env))
}

// EvalExpr parses and evaluates in one call.
func EvalExpr(src string, env map[string]any) (bool, error) {
	e, err := ParseExpr(src)
	if err != nil {
		return false, err
	}
	return e.Eval(env), nil
}

func tokenize(src string) []string {
	var toks []string
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n':
			i++
		case c == '(' || c == ')':
			toks = append(toks, string(c))
			i++
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(src) && src[j] != c {
				j++
			}
			if j >= len(src) {
				j = len(src) - 1
			}
			toks = append(toks, src[i:j+1])
			i = j + 1
		case strings.ContainsRune("=!<>", rune(c)):
			if i+1 < len(src) && src[i+1] == '=' {
				toks = append(toks, src[i:i+2])
				i += 2
			} else {
				toks = append(toks, string(c))
				i++
			}
		default:
			j := i
			for j < len(src) && !strings.ContainsRune(" \t\n()=!<>\"'", rune(src[j])) {
				j++
			}
			toks = append(toks, src[i:j])
			i = j
		}
	}
	return toks
}

type parser struct {
	toks []string
	pos  int
}

func (p *parser) peek() string {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return ""
}

func (p *parser) next() string {
	t := p.peek()
	p.pos++
	return t
}

func (p *parser) parseOr() (node, error) {
	l, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek() == "or" {
		p.next()
		r, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		l = &binaryNode{"or", l, r}
	}
	return l, nil
}

func (p *parser) parseAnd() (node, error) {
	l, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for p.peek() == "and" {
		p.next()
		r, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		l = &binaryNode{"and", l, r}
	}
	return l, nil
}

func (p *parser) parseNot() (node, error) {
	if p.peek() == "not" {
		p.next()
		x, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return &unary{x}, nil
	}
	return p.parseCmp()
}

func (p *parser) parseCmp() (node, error) {
	l, err := p.parseTerm()
	if err != nil {
		return nil, err
	}
	switch op := p.peek(); op {
	case "==", "!=", ">=", "<=", ">", "<":
		p.next()
		r, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		return &binaryNode{op, l, r}, nil
	case "=", "!":
		return nil, fmt.Errorf("bad operator %q", op)
	}
	return l, nil
}

func (p *parser) parseTerm() (node, error) {
	t := p.next()
	switch {
	case t == "":
		return nil, fmt.Errorf("unexpected end of expression")
	case t == "(":
		n, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.next() != ")" {
			return nil, fmt.Errorf("missing )")
		}
		return n, nil
	case t == ")":
		return nil, fmt.Errorf("unexpected )")
	case t == "true":
		return &literal{true}, nil
	case t == "false":
		return &literal{false}, nil
	case t == "null" || t == "nil":
		return &literal{nil}, nil
	case t[0] == '"' || t[0] == '\'':
		return &literal{strings.Trim(t, string(t[0]))}, nil
	}
	if f, err := strconv.ParseFloat(t, 64); err == nil {
		return &literal{f}, nil
	}
	if t == "and" || t == "or" || t == "not" {
		return nil, fmt.Errorf("unexpected %q", t)
	}
	for _, r := range t {
		if !(r == '.' || r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return nil, fmt.Errorf("bad token %q", t)
		}
	}
	return &pathNode{strings.Split(t, ".")}, nil
}

func (l *literal) eval(map[string]any) any { return l.v }

func (p *pathNode) eval(env map[string]any) any {
	var cur any = env
	for _, part := range p.parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur, ok = m[part]
		if !ok {
			return nil
		}
	}
	return cur
}

func (u *unary) eval(env map[string]any) any { return !truthy(u.x.eval(env)) }

func (b *binaryNode) eval(env map[string]any) any {
	switch b.op {
	case "and":
		return truthy(b.l.eval(env)) && truthy(b.r.eval(env))
	case "or":
		return truthy(b.l.eval(env)) || truthy(b.r.eval(env))
	}
	l, r := b.l.eval(env), b.r.eval(env)
	lf, lok := number(l)
	rf, rok := number(r)
	if lok && rok {
		switch b.op {
		case "==":
			return lf == rf
		case "!=":
			return lf != rf
		case ">=":
			return lf >= rf
		case "<=":
			return lf <= rf
		case ">":
			return lf > rf
		case "<":
			return lf < rf
		}
	}
	switch b.op {
	case "==":
		return fmt.Sprint(l) == fmt.Sprint(r) && (l == nil) == (r == nil)
	case "!=":
		return !(fmt.Sprint(l) == fmt.Sprint(r) && (l == nil) == (r == nil))
	}
	// An ordering against null (a missing path) is false, so a gate whose
	// inputs are missing stays human.
	if l == nil || r == nil {
		return false
	}
	ls, rs := fmt.Sprint(l), fmt.Sprint(r)
	switch b.op {
	case ">=":
		return ls >= rs
	case "<=":
		return ls <= rs
	case ">":
		return ls > rs
	case "<":
		return ls < rs
	}
	return false
}

// number coerces JSON-ish values: float64, int, bool-free strings that
// parse, and json.Number through its string form.
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	case fmt.Stringer:
		f, err := strconv.ParseFloat(x.String(), 64)
		return f, err == nil
	}
	return 0, false
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != "" && x != "false" && x != "0"
	case float64:
		return x != 0
	case int:
		return x != 0
	case map[string]any:
		return len(x) > 0
	case []any:
		return len(x) > 0
	}
	return true
}
