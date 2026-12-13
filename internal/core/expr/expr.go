// Package expr parses and evaluates XDF scaling equations (ADR-0008).
//
// An equation converts a raw value X read from the ROM into an engineering
// value, for example "(X-32768)/327.68". The grammar is deliberately small:
// numbers (decimal or 0x hex), the variable X, + - * / ^ %, parentheses,
// unary minus and plus, and the functions abs, min, max, sqrt, log (natural),
// exp and pow. Anything else is a parse error, which makes the parameter
// read-only. There is no eval and no third-party engine, so an untrusted XDF
// can't run code.
package expr

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// maxDepth bounds nesting so a hostile equation can't exhaust the stack.
const maxDepth = 200

// Error is a parse or evaluation error. Pos is the 1-based column, or 0.
type Error struct {
	Pos int
	Msg string
}

func (e *Error) Error() string {
	if e.Pos > 0 {
		return fmt.Sprintf("column %d: %s", e.Pos, e.Msg)
	}
	return e.Msg
}

// Expr is a parsed equation.
type Expr struct {
	src  string
	root node
	vars []string // variables other than X, sorted
}

// Parse parses an equation in X. Other variable names are allowed only if
// listed in vars (XDF <VAR> ids that link to other parameters); their values
// must then be supplied to EvalWith.
func Parse(src string, vars ...string) (*Expr, error) {
	p := &parser{src: src, allowed: map[string]string{}}
	for _, v := range vars {
		if !strings.EqualFold(v, "X") {
			p.allowed[strings.ToUpper(v)] = v
		}
	}
	if err := p.lex(); err != nil {
		return nil, err
	}
	if len(p.toks) == 1 {
		return nil, &Error{Msg: "empty equation"}
	}
	root, err := p.expr(0, 0)
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != tEOF {
		return nil, &Error{Pos: t.pos, Msg: fmt.Sprintf("unexpected %s", t.text)}
	}
	e := &Expr{src: strings.TrimSpace(src), root: root}
	for _, name := range p.used {
		e.vars = append(e.vars, name)
	}
	sort.Strings(e.vars)
	return e, nil
}

// String returns the equation as written, trimmed.
func (e *Expr) String() string { return e.src }

// Vars returns the variables other than X that the equation uses.
func (e *Expr) Vars() []string { return append([]string(nil), e.vars...) }

// UsesOnlyX reports whether X is the only variable.
func (e *Expr) UsesOnlyX() bool { return len(e.vars) == 0 }

// Eval evaluates the equation with X = x. It fails if the equation uses
// other variables or the result isn't a finite number.
func (e *Expr) Eval(x float64) (float64, error) { return e.EvalWith(x, nil) }

// EvalWith evaluates the equation with X = x and other variables from env.
func (e *Expr) EvalWith(x float64, env map[string]float64) (float64, error) {
	v, err := e.root.eval(x, env)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, &Error{Msg: fmt.Sprintf("%s is not a finite number at X=%s", e.src, strconv.FormatFloat(x, 'g', -1, 64))}
	}
	return v, nil
}

// --- AST -------------------------------------------------------------------

type node interface {
	eval(x float64, env map[string]float64) (float64, error)
}

type num float64

func (n num) eval(float64, map[string]float64) (float64, error) { return float64(n), nil }

type varX struct{}

func (varX) eval(x float64, _ map[string]float64) (float64, error) { return x, nil }

type varRef string

func (v varRef) eval(_ float64, env map[string]float64) (float64, error) {
	if val, ok := env[string(v)]; ok {
		return val, nil
	}
	return 0, &Error{Msg: fmt.Sprintf("no value for variable %s", string(v))}
}

type neg struct{ x node }

func (n neg) eval(x float64, env map[string]float64) (float64, error) {
	v, err := n.x.eval(x, env)
	return -v, err
}

type binary struct {
	op   byte
	l, r node
}

func (b binary) eval(x float64, env map[string]float64) (float64, error) {
	l, err := b.l.eval(x, env)
	if err != nil {
		return 0, err
	}
	r, err := b.r.eval(x, env)
	if err != nil {
		return 0, err
	}
	switch b.op {
	case '+':
		return l + r, nil
	case '-':
		return l - r, nil
	case '*':
		return l * r, nil
	case '/':
		return l / r, nil
	case '%':
		return math.Mod(l, r), nil
	default: // '^'
		return math.Pow(l, r), nil
	}
}

type call struct {
	fn   string
	args []node
}

// functions lists the allowed functions with their argument counts
// (max -1 means any number from min up).
var functions = map[string]struct{ min, max int }{
	"abs":  {1, 1},
	"sqrt": {1, 1},
	"log":  {1, 1},
	"exp":  {1, 1},
	"pow":  {2, 2},
	"min":  {1, -1},
	"max":  {1, -1},
}

func (c call) eval(x float64, env map[string]float64) (float64, error) {
	a := make([]float64, len(c.args))
	for i, n := range c.args {
		v, err := n.eval(x, env)
		if err != nil {
			return 0, err
		}
		a[i] = v
	}
	switch c.fn {
	case "abs":
		return math.Abs(a[0]), nil
	case "sqrt":
		return math.Sqrt(a[0]), nil
	case "log":
		return math.Log(a[0]), nil
	case "exp":
		return math.Exp(a[0]), nil
	case "pow":
		return math.Pow(a[0], a[1]), nil
	case "min":
		m := a[0]
		for _, v := range a[1:] {
			m = math.Min(m, v)
		}
		return m, nil
	default: // max
		m := a[0]
		for _, v := range a[1:] {
			m = math.Max(m, v)
		}
		return m, nil
	}
}

// --- lexer -----------------------------------------------------------------

type tokKind int

const (
	tEOF tokKind = iota
	tNum
	tIdent
	tOp // + - * / ^ % ( ) ,
)

type token struct {
	kind tokKind
	text string
	val  float64
	pos  int // 1-based column
}

type parser struct {
	src     string
	toks    []token
	i       int
	allowed map[string]string // upper-case name → name as declared
	used    map[string]string
}

func (p *parser) lex() error {
	s := p.src
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case strings.IndexByte("+-*/^%(),", c) >= 0:
			p.toks = append(p.toks, token{kind: tOp, text: string(c), pos: i + 1})
			i++
		case c >= '0' && c <= '9' || c == '.':
			j, v, err := lexNumber(s, i)
			if err != nil {
				return err
			}
			p.toks = append(p.toks, token{kind: tNum, text: s[i:j], val: v, pos: i + 1})
			i = j
		case isLetter(c):
			j := i + 1
			for j < len(s) && (isLetter(s[j]) || s[j] >= '0' && s[j] <= '9') {
				j++
			}
			p.toks = append(p.toks, token{kind: tIdent, text: s[i:j], pos: i + 1})
			i = j
		default:
			return &Error{Pos: i + 1, Msg: fmt.Sprintf("unexpected character %q", c)}
		}
	}
	p.toks = append(p.toks, token{kind: tEOF, text: "end of equation", pos: len(s) + 1})
	return nil
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }

func lexNumber(s string, i int) (int, float64, error) {
	bad := func(j int) (int, float64, error) {
		return 0, 0, &Error{Pos: i + 1, Msg: fmt.Sprintf("bad number %q", s[i:j])}
	}
	if s[i] == '0' && i+1 < len(s) && (s[i+1] == 'x' || s[i+1] == 'X') {
		j := i + 2
		for j < len(s) && strings.IndexByte("0123456789abcdefABCDEF", s[j]) >= 0 {
			j++
		}
		v, err := strconv.ParseUint(s[i+2:j], 16, 64)
		if err != nil {
			return bad(j)
		}
		return j, float64(v), nil
	}
	j := i
	for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
		j++
	}
	if j < len(s) && (s[j] == 'e' || s[j] == 'E') {
		j++
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
	}
	v, err := strconv.ParseFloat(s[i:j], 64)
	if err != nil {
		return bad(j)
	}
	return j, v, nil
}

// --- Pratt parser ----------------------------------------------------------

func (p *parser) peek() token { return p.toks[p.i] }

func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}

// Binding powers: + - 10, * / % 20, unary minus 25, ^ 30 (right-associative).
func infixPower(t token) (left, right int, ok bool) {
	if t.kind != tOp {
		return 0, 0, false
	}
	switch t.text {
	case "+", "-":
		return 10, 11, true
	case "*", "/", "%":
		return 20, 21, true
	case "^":
		return 30, 29, true
	}
	return 0, 0, false
}

func (p *parser) expr(minPower, depth int) (node, error) {
	if depth > maxDepth {
		return nil, &Error{Pos: p.peek().pos, Msg: "equation is nested too deep"}
	}
	left, err := p.prefix(depth)
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		lp, rp, ok := infixPower(t)
		if !ok || lp < minPower {
			return left, nil
		}
		p.next()
		right, err := p.expr(rp, depth+1)
		if err != nil {
			return nil, err
		}
		left = binary{op: t.text[0], l: left, r: right}
	}
}

func (p *parser) prefix(depth int) (node, error) {
	t := p.next()
	switch t.kind {
	case tNum:
		return num(t.val), nil
	case tIdent:
		return p.ident(t, depth)
	case tOp:
		switch t.text {
		case "-":
			x, err := p.expr(25, depth+1)
			if err != nil {
				return nil, err
			}
			return neg{x}, nil
		case "+":
			return p.expr(25, depth+1)
		case "(":
			x, err := p.expr(0, depth+1)
			if err != nil {
				return nil, err
			}
			if c := p.next(); c.text != ")" {
				return nil, &Error{Pos: c.pos, Msg: "expected ) but found " + c.text}
			}
			return x, nil
		}
	case tEOF:
		return nil, &Error{Pos: t.pos, Msg: "unexpected end of equation"}
	}
	return nil, &Error{Pos: t.pos, Msg: "unexpected " + t.text}
}

func (p *parser) ident(t token, depth int) (node, error) {
	name := strings.ToLower(t.text)
	if arity, ok := functions[name]; ok {
		if o := p.next(); o.text != "(" {
			return nil, &Error{Pos: o.pos, Msg: "expected ( after " + t.text}
		}
		var args []node
		if p.peek().text != ")" {
			for {
				a, err := p.expr(0, depth+1)
				if err != nil {
					return nil, err
				}
				args = append(args, a)
				if p.peek().text != "," {
					break
				}
				p.next()
			}
		}
		if c := p.next(); c.text != ")" {
			if c.kind == tEOF {
				return nil, &Error{Pos: c.pos, Msg: "unexpected end of equation"}
			}
			return nil, &Error{Pos: c.pos, Msg: "expected ) but found " + c.text}
		}
		if len(args) < arity.min || arity.max >= 0 && len(args) > arity.max {
			return nil, &Error{Pos: t.pos, Msg: fmt.Sprintf("%s takes %s, got %d", name, argCount(arity.min, arity.max), len(args))}
		}
		return call{fn: name, args: args}, nil
	}
	if strings.EqualFold(t.text, "X") {
		return varX{}, nil
	}
	if p.i < len(p.toks) && p.peek().text == "(" {
		return nil, &Error{Pos: t.pos, Msg: "unknown function " + t.text}
	}
	if declared, ok := p.allowed[strings.ToUpper(t.text)]; ok {
		if p.used == nil {
			p.used = map[string]string{}
		}
		p.used[declared] = declared
		return varRef(declared), nil
	}
	return nil, &Error{Pos: t.pos, Msg: "unknown variable " + t.text}
}

func argCount(lo, hi int) string {
	switch {
	case hi < 0:
		return fmt.Sprintf("at least %d argument(s)", lo)
	case hi == 1 && lo == 1:
		return "1 argument"
	case lo == hi:
		return fmt.Sprintf("%d arguments", lo)
	}
	return fmt.Sprintf("%d to %d arguments", lo, hi)
}
