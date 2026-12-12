package quant

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/JasonHonKL/Myrida/internal/domain"
)

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokNumber
	tokIdent
	tokLParen
	tokRParen
	tokComma
	tokPlus
	tokMinus
	tokStar
	tokSlash
	tokGT
	tokGTE
	tokLT
	tokLTE
	tokEQ
	tokNEQ
	tokAnd
	tokOr
	tokNot
)

type token struct {
	kind tokenKind
	text string
	pos  int
}

func tokenize(input string) ([]token, error) {
	var tokens []token
	i := 0
	n := len(input)
	for i < n {
		ch := rune(input[i])
		if unicode.IsSpace(ch) {
			i++
			continue
		}
		start := i
		switch {
		case unicode.IsDigit(ch) || (ch == '.' && i+1 < n && unicode.IsDigit(rune(input[i+1]))):
			hasDot := false
			for i < n && (unicode.IsDigit(rune(input[i])) || (input[i] == '.' && !hasDot)) {
				if input[i] == '.' {
					hasDot = true
				}
				i++
			}
			tokens = append(tokens, token{kind: tokNumber, text: input[start:i], pos: start})

		case unicode.IsLetter(ch) || ch == '_':
			for i < n && (unicode.IsLetter(rune(input[i])) || unicode.IsDigit(rune(input[i])) || input[i] == '_') {
				i++
			}
			word := strings.ToLower(input[start:i])
			switch word {
			case "and":
				tokens = append(tokens, token{kind: tokAnd, text: word, pos: start})
			case "or":
				tokens = append(tokens, token{kind: tokOr, text: word, pos: start})
			case "not":
				tokens = append(tokens, token{kind: tokNot, text: word, pos: start})
			default:
				tokens = append(tokens, token{kind: tokIdent, text: word, pos: start})
			}

		case ch == '(':
			tokens = append(tokens, token{kind: tokLParen, text: "(", pos: start})
			i++
		case ch == ')':
			tokens = append(tokens, token{kind: tokRParen, text: ")", pos: start})
			i++
		case ch == ',':
			tokens = append(tokens, token{kind: tokComma, text: ",", pos: start})
			i++
		case ch == '+':
			tokens = append(tokens, token{kind: tokPlus, text: "+", pos: start})
			i++
		case ch == '-':
			tokens = append(tokens, token{kind: tokMinus, text: "-", pos: start})
			i++
		case ch == '*':
			tokens = append(tokens, token{kind: tokStar, text: "*", pos: start})
			i++
		case ch == '/':
			tokens = append(tokens, token{kind: tokSlash, text: "/", pos: start})
			i++
		case ch == '>':
			if i+1 < n && input[i+1] == '=' {
				tokens = append(tokens, token{kind: tokGTE, text: ">=", pos: start})
				i += 2
			} else {
				tokens = append(tokens, token{kind: tokGT, text: ">", pos: start})
				i++
			}
		case ch == '<':
			if i+1 < n && input[i+1] == '=' {
				tokens = append(tokens, token{kind: tokLTE, text: "<=", pos: start})
				i += 2
			} else {
				tokens = append(tokens, token{kind: tokLT, text: "<", pos: start})
				i++
			}
		case ch == '=':
			if i+1 < n && input[i+1] == '=' {
				tokens = append(tokens, token{kind: tokEQ, text: "==", pos: start})
				i += 2
			} else {
				tokens = append(tokens, token{kind: tokEQ, text: "=", pos: start})
				i++
			}
		case ch == '!':
			if i+1 < n && input[i+1] == '=' {
				tokens = append(tokens, token{kind: tokNEQ, text: "!=", pos: start})
				i += 2
			} else {
				tokens = append(tokens, token{kind: tokNot, text: "!", pos: start})
				i++
			}
		case ch == '&' && i+1 < n && input[i+1] == '&':
			tokens = append(tokens, token{kind: tokAnd, text: "&&", pos: start})
			i += 2
		case ch == '|' && i+1 < n && input[i+1] == '|':
			tokens = append(tokens, token{kind: tokOr, text: "||", pos: start})
			i += 2
		default:
			return nil, fmt.Errorf("unexpected character %q at col %d", string(ch), start+1)
		}
	}
	tokens = append(tokens, token{kind: tokEOF, pos: n})
	return tokens, nil
}

type valType int

const (
	valNum valType = iota
	valBool
)

type evalValue struct {
	kind       valType
	numSeries  []float64
	scalar     float64
	isScalar   bool
	boolSeries []bool
}

func (v evalValue) asNumSeries(length int) ([]float64, error) {
	if v.kind != valNum {
		return nil, fmt.Errorf("expected numeric expression, got boolean condition")
	}
	if v.isScalar {
		out := make([]float64, length)
		for i := range out {
			out[i] = v.scalar
		}
		return out, nil
	}
	return v.numSeries, nil
}

func (v evalValue) asScalarInt(fn string) (int, error) {
	if v.kind != valNum || !v.isScalar {
		return 0, fmt.Errorf("%s() period argument must be a constant number", fn)
	}
	n := int(math.Round(v.scalar))
	if n <= 0 {
		return 0, fmt.Errorf("%s() period must be > 0 (got %d)", fn, n)
	}
	return n, nil
}

func (v evalValue) asScalarFloat(fn string) (float64, error) {
	if v.kind != valNum || !v.isScalar {
		return 0, fmt.Errorf("%s() parameter must be a constant number", fn)
	}
	return v.scalar, nil
}

type exprNode interface {
	eval(ctx *evalContext) (evalValue, error)
}

type evalContext struct {
	bars  []domain.OHLCVBar
	cache map[string][]float64
}

func newEvalContext(bars []domain.OHLCVBar) *evalContext {
	return &evalContext{
		bars:  bars,
		cache: make(map[string][]float64),
	}
}

func (c *evalContext) field(name string) []float64 {
	key := "field:" + name
	if s, ok := c.cache[key]; ok {
		return s
	}
	s := ExtractSeries(c.bars, name)
	c.cache[key] = s
	return s
}

type numberNode struct {
	val float64
}

func (n numberNode) eval(_ *evalContext) (evalValue, error) {
	return evalValue{kind: valNum, scalar: n.val, isScalar: true}, nil
}

type identNode struct {
	name string
}

func (id identNode) eval(ctx *evalContext) (evalValue, error) {
	switch id.name {
	case "close", "price":
		return evalValue{kind: valNum, numSeries: ctx.field("close")}, nil
	case "open":
		return evalValue{kind: valNum, numSeries: ctx.field("open")}, nil
	case "high":
		return evalValue{kind: valNum, numSeries: ctx.field("high")}, nil
	case "low":
		return evalValue{kind: valNum, numSeries: ctx.field("low")}, nil
	case "volume", "vol":
		return evalValue{kind: valNum, numSeries: ctx.field("volume")}, nil
	case "true":
		b := make([]bool, len(ctx.bars))
		for i := range b {
			b[i] = true
		}
		return evalValue{kind: valBool, boolSeries: b}, nil
	case "false":
		return evalValue{kind: valBool, boolSeries: make([]bool, len(ctx.bars))}, nil
	default:
		return evalValue{}, fmt.Errorf("unknown identifier %q (supported: close, open, high, low, volume, sma, ema, rsi, macd, bb_lower...)", id.name)
	}
}

type unaryNode struct {
	op    tokenKind
	child exprNode
}

func (u unaryNode) eval(ctx *evalContext) (evalValue, error) {
	v, err := u.child.eval(ctx)
	if err != nil {
		return evalValue{}, err
	}
	switch u.op {
	case tokMinus:
		if v.kind != valNum {
			return evalValue{}, fmt.Errorf("unary '-' requires a numeric expression")
		}
		if v.isScalar {
			return evalValue{kind: valNum, scalar: -v.scalar, isScalar: true}, nil
		}
		out := make([]float64, len(v.numSeries))
		for i, x := range v.numSeries {
			out[i] = -x
		}
		return evalValue{kind: valNum, numSeries: out}, nil
	case tokPlus:
		return v, nil
	case tokNot:
		if v.kind != valBool {
			return evalValue{}, fmt.Errorf("'not' requires a boolean condition")
		}
		out := make([]bool, len(v.boolSeries))
		for i, b := range v.boolSeries {
			out[i] = !b
		}
		return evalValue{kind: valBool, boolSeries: out}, nil
	default:
		return evalValue{}, fmt.Errorf("unsupported unary operator")
	}
}

type binaryNode struct {
	op          tokenKind
	left, right exprNode
}

func (b binaryNode) eval(ctx *evalContext) (evalValue, error) {
	lv, err := b.left.eval(ctx)
	if err != nil {
		return evalValue{}, err
	}
	rv, err := b.right.eval(ctx)
	if err != nil {
		return evalValue{}, err
	}
	n := len(ctx.bars)

	switch b.op {
	case tokAnd, tokOr:
		if lv.kind != valBool || rv.kind != valBool {
			return evalValue{}, fmt.Errorf("logical 'and'/'or' requires boolean conditions on both sides")
		}
		out := make([]bool, n)
		for i := 0; i < n; i++ {
			if b.op == tokAnd {
				out[i] = lv.boolSeries[i] && rv.boolSeries[i]
			} else {
				out[i] = lv.boolSeries[i] || rv.boolSeries[i]
			}
		}
		return evalValue{kind: valBool, boolSeries: out}, nil

	case tokPlus, tokMinus, tokStar, tokSlash:
		if lv.kind == valNum && rv.kind == valNum && lv.isScalar && rv.isScalar {
			var res float64
			switch b.op {
			case tokPlus:
				res = lv.scalar + rv.scalar
			case tokMinus:
				res = lv.scalar - rv.scalar
			case tokStar:
				res = lv.scalar * rv.scalar
			case tokSlash:
				if rv.scalar == 0 {
					res = math.NaN()
				} else {
					res = lv.scalar / rv.scalar
				}
			}
			return evalValue{kind: valNum, scalar: res, isScalar: true}, nil
		}
		ls, err := lv.asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		rs, err := rv.asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		out := make([]float64, n)
		for i := 0; i < n; i++ {
			a, c := ls[i], rs[i]
			if math.IsNaN(a) || math.IsNaN(c) {
				out[i] = math.NaN()
				continue
			}
			switch b.op {
			case tokPlus:
				out[i] = a + c
			case tokMinus:
				out[i] = a - c
			case tokStar:
				out[i] = a * c
			case tokSlash:
				if c == 0 {
					out[i] = math.NaN()
				} else {
					out[i] = a / c
				}
			}
		}
		return evalValue{kind: valNum, numSeries: out}, nil

	case tokGT, tokGTE, tokLT, tokLTE, tokEQ, tokNEQ:
		ls, err := lv.asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		rs, err := rv.asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		out := make([]bool, n)
		for i := 0; i < n; i++ {
			a, c := ls[i], rs[i]
			if math.IsNaN(a) || math.IsNaN(c) {
				out[i] = false
				continue
			}
			switch b.op {
			case tokGT:
				out[i] = a > c
			case tokGTE:
				out[i] = a >= c
			case tokLT:
				out[i] = a < c
			case tokLTE:
				out[i] = a <= c
			case tokEQ:
				out[i] = math.Abs(a-c) <= 1e-9
			case tokNEQ:
				out[i] = math.Abs(a-c) > 1e-9
			}
		}
		return evalValue{kind: valBool, boolSeries: out}, nil
	}

	return evalValue{}, fmt.Errorf("unsupported binary operator")
}

type callNode struct {
	name string
	args []exprNode
}

func (c callNode) eval(ctx *evalContext) (evalValue, error) {
	n := len(ctx.bars)
	vals := make([]evalValue, len(c.args))
	for i, arg := range c.args {
		v, err := arg.eval(ctx)
		if err != nil {
			return evalValue{}, err
		}
		vals[i] = v
	}

	resolveSeriesAndPeriod := func(defaultField string, defaultPeriod int) ([]float64, int, error) {
		switch len(vals) {
		case 0:
			return ctx.field(defaultField), defaultPeriod, nil
		case 1:
			p, err := vals[0].asScalarInt(c.name)
			if err != nil {
				return nil, 0, err
			}
			return ctx.field(defaultField), p, nil
		case 2:
			s, err := vals[0].asNumSeries(n)
			if err != nil {
				return nil, 0, err
			}
			p, err := vals[1].asScalarInt(c.name)
			if err != nil {
				return nil, 0, err
			}
			return s, p, nil
		default:
			return nil, 0, fmt.Errorf("%s() expects 1 or 2 arguments", c.name)
		}
	}

	switch c.name {
	case "sma":
		s, p, err := resolveSeriesAndPeriod("close", 20)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: SMA(s, p)}, nil

	case "ema":
		s, p, err := resolveSeriesAndPeriod("close", 20)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: EMA(s, p)}, nil

	case "vol_sma":
		p := 20
		if len(vals) == 1 {
			var err error
			p, err = vals[0].asScalarInt(c.name)
			if err != nil {
				return evalValue{}, err
			}
		} else if len(vals) > 1 {
			return evalValue{}, fmt.Errorf("vol_sma() expects at most 1 period argument")
		}
		return evalValue{kind: valNum, numSeries: SMA(ctx.field("volume"), p)}, nil

	case "rsi":
		s, p, err := resolveSeriesAndPeriod("close", 14)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: RSI(s, p)}, nil

	case "roc", "ret":
		s, p, err := resolveSeriesAndPeriod("close", 20)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: ROC(s, p)}, nil

	case "std":
		s, p, err := resolveSeriesAndPeriod("close", 20)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: RollingStd(s, p)}, nil

	case "volatility", "vol_ann":
		s, p, err := resolveSeriesAndPeriod("close", 20)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: AnnualizedVolatility(s, p)}, nil

	case "atr":
		p := 14
		if len(vals) == 1 {
			var err error
			p, err = vals[0].asScalarInt(c.name)
			if err != nil {
				return evalValue{}, err
			}
		} else if len(vals) > 1 {
			return evalValue{}, fmt.Errorf("atr() expects at most 1 period argument")
		}
		return evalValue{kind: valNum, numSeries: ATR(ctx.bars, p)}, nil

	case "bb_upper", "bb_mid", "bb_lower":
		p := 20
		mult := 2.0
		var err error
		if len(vals) >= 1 {
			p, err = vals[0].asScalarInt(c.name)
			if err != nil {
				return evalValue{}, err
			}
		}
		if len(vals) >= 2 {
			mult, err = vals[1].asScalarFloat(c.name)
			if err != nil {
				return evalValue{}, err
			}
		}
		if len(vals) > 2 {
			return evalValue{}, fmt.Errorf("%s() expects (period, std_mult)", c.name)
		}
		up, mid, lo := BollingerBands(ctx.field("close"), p, mult)
		switch c.name {
		case "bb_upper":
			return evalValue{kind: valNum, numSeries: up}, nil
		case "bb_mid":
			return evalValue{kind: valNum, numSeries: mid}, nil
		default:
			return evalValue{kind: valNum, numSeries: lo}, nil
		}

	case "macd", "macd_signal", "macd_hist":
		fast, slow, sig := 12, 26, 9
		if len(vals) == 3 {
			var err error
			if fast, err = vals[0].asScalarInt(c.name); err != nil {
				return evalValue{}, err
			}
			if slow, err = vals[1].asScalarInt(c.name); err != nil {
				return evalValue{}, err
			}
			if sig, err = vals[2].asScalarInt(c.name); err != nil {
				return evalValue{}, err
			}
		} else if len(vals) != 0 {
			return evalValue{}, fmt.Errorf("%s() expects 0 or 3 arguments (fast, slow, signal)", c.name)
		}
		mLine, sLine, hLine := MACD(ctx.field("close"), fast, slow, sig)
		switch c.name {
		case "macd":
			return evalValue{kind: valNum, numSeries: mLine}, nil
		case "macd_signal":
			return evalValue{kind: valNum, numSeries: sLine}, nil
		default:
			return evalValue{kind: valNum, numSeries: hLine}, nil
		}

	case "highest":
		s, p, err := resolveSeriesAndPeriod("high", 20)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: Highest(s, p)}, nil

	case "lowest":
		s, p, err := resolveSeriesAndPeriod("low", 20)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: Lowest(s, p)}, nil

	case "prev_highest":
		s, p, err := resolveSeriesAndPeriod("high", 20)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: Lag(Highest(s, p), 1)}, nil

	case "prev_lowest":
		s, p, err := resolveSeriesAndPeriod("low", 20)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: Lag(Lowest(s, p), 1)}, nil

	case "prev":
		if len(vals) != 1 {
			return evalValue{}, fmt.Errorf("prev() expects 1 argument")
		}
		s, err := vals[0].asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: Lag(s, 1)}, nil

	case "lag":
		if len(vals) != 2 {
			return evalValue{}, fmt.Errorf("lag(series, offset) expects 2 arguments")
		}
		s, err := vals[0].asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		off, err := vals[1].asScalarInt("lag")
		if err != nil {
			return evalValue{}, err
		}
		return evalValue{kind: valNum, numSeries: Lag(s, off)}, nil

	case "abs":
		if len(vals) != 1 {
			return evalValue{}, fmt.Errorf("abs() expects 1 numeric argument")
		}
		s, err := vals[0].asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		out := make([]float64, n)
		for i, x := range s {
			out[i] = math.Abs(x)
		}
		return evalValue{kind: valNum, numSeries: out}, nil

	case "min", "max":
		if len(vals) != 2 {
			return evalValue{}, fmt.Errorf("%s(a, b) expects 2 numeric arguments", c.name)
		}
		a, err := vals[0].asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		b, err := vals[1].asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		out := make([]float64, n)
		for i := 0; i < n; i++ {
			if c.name == "min" {
				out[i] = math.Min(a[i], b[i])
			} else {
				out[i] = math.Max(a[i], b[i])
			}
		}
		return evalValue{kind: valNum, numSeries: out}, nil

	case "cross_up", "crosses_above", "cross_down", "crosses_below":
		if len(vals) != 2 {
			return evalValue{}, fmt.Errorf("%s(a, b) expects 2 numeric arguments", c.name)
		}
		a, err := vals[0].asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		b, err := vals[1].asNumSeries(n)
		if err != nil {
			return evalValue{}, err
		}
		isUp := c.name == "cross_up" || c.name == "crosses_above"
		out := make([]bool, n)
		for i := 1; i < n; i++ {
			if math.IsNaN(a[i-1]) || math.IsNaN(b[i-1]) || math.IsNaN(a[i]) || math.IsNaN(b[i]) {
				continue
			}
			if isUp {
				out[i] = a[i-1] <= b[i-1] && a[i] > b[i]
			} else {
				out[i] = a[i-1] >= b[i-1] && a[i] < b[i]
			}
		}
		return evalValue{kind: valBool, boolSeries: out}, nil

	default:
		return evalValue{}, fmt.Errorf("unknown function %q", c.name)
	}
}

type parser struct {
	tokens []token
	pos    int
}

func (p *parser) peek() token {
	if p.pos >= len(p.tokens) {
		return token{kind: tokEOF}
	}
	return p.tokens[p.pos]
}

func (p *parser) next() token {
	t := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return t
}

func (p *parser) parseOr() (exprNode, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOr {
		op := p.next().kind
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = binaryNode{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseAnd() (exprNode, error) {
	left, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokAnd {
		op := p.next().kind
		right, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		left = binaryNode{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseNot() (exprNode, error) {
	if p.peek().kind == tokNot {
		op := p.next().kind
		child, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return unaryNode{op: op, child: child}, nil
	}
	return p.parseComparison()
}

func (p *parser) parseComparison() (exprNode, error) {
	left, err := p.parseAddSub()
	if err != nil {
		return nil, err
	}
	switch p.peek().kind {
	case tokGT, tokGTE, tokLT, tokLTE, tokEQ, tokNEQ:
		op := p.next().kind
		right, err := p.parseAddSub()
		if err != nil {
			return nil, err
		}
		return binaryNode{op: op, left: left, right: right}, nil
	}
	return left, nil
}

func (p *parser) parseAddSub() (exprNode, error) {
	left, err := p.parseMulDiv()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokPlus || p.peek().kind == tokMinus {
		op := p.next().kind
		right, err := p.parseMulDiv()
		if err != nil {
			return nil, err
		}
		left = binaryNode{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseMulDiv() (exprNode, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokStar || p.peek().kind == tokSlash {
		op := p.next().kind
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = binaryNode{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseUnary() (exprNode, error) {
	if p.peek().kind == tokMinus || p.peek().kind == tokPlus {
		op := p.next().kind
		child, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return unaryNode{op: op, child: child}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (exprNode, error) {
	tok := p.peek()
	switch tok.kind {
	case tokNumber:
		p.next()
		v, err := strconv.ParseFloat(tok.text, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid number %q at col %d", tok.text, tok.pos+1)
		}
		return numberNode{val: v}, nil

	case tokIdent:
		p.next()
		if p.peek().kind == tokLParen {
			p.next() // consume '('
			var args []exprNode
			if p.peek().kind != tokRParen {
				for {
					arg, err := p.parseOr()
					if err != nil {
						return nil, err
					}
					args = append(args, arg)
					if p.peek().kind == tokComma {
						p.next()
						continue
					}
					break
				}
			}
			if p.peek().kind != tokRParen {
				return nil, fmt.Errorf("expected ')' after %s(...) at col %d", tok.text, p.peek().pos+1)
			}
			p.next() // consume ')'
			return callNode{name: tok.text, args: args}, nil
		}
		return identNode{name: tok.text}, nil

	case tokLParen:
		p.next()
		inner, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tokRParen {
			return nil, fmt.Errorf("expected closing ')' at col %d", p.peek().pos+1)
		}
		p.next()
		return inner, nil

	default:
		if tok.kind == tokEOF {
			return nil, fmt.Errorf("unexpected end of rule expression")
		}
		return nil, fmt.Errorf("unexpected token %q at col %d", tok.text, tok.pos+1)
	}
}

func compileRule(rule string) (exprNode, error) {
	rule = strings.TrimSpace(rule)
	if rule == "" {
		return nil, fmt.Errorf("rule expression cannot be empty")
	}
	tokens, err := tokenize(rule)
	if err != nil {
		return nil, err
	}
	p := &parser{tokens: tokens}
	node, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tokEOF {
		t := p.peek()
		return nil, fmt.Errorf("unexpected trailing token %q at col %d", t.text, t.pos+1)
	}
	return node, nil
}

// ValidateRule parses and dry-runs a boolean DSL expression against synthetic OHLCV data
// so invalid function names, wrong arg counts, or non-boolean expressions fail immediately.
func ValidateRule(rule string) error {
	node, err := compileRule(rule)
	if err != nil {
		return err
	}
	dummy := make([]domain.OHLCVBar, 30)
	for i := range dummy {
		px := 100.0 + float64(i)
		dummy[i] = domain.OHLCVBar{Open: px, High: px + 1, Low: px - 1, Close: px, Volume: 1000}
	}
	val, err := node.eval(newEvalContext(dummy))
	if err != nil {
		return err
	}
	if val.kind != valBool {
		return fmt.Errorf("rule must evaluate to a boolean condition (e.g. rsi(14) < 30 or cross_up(ema(12), ema(26)))")
	}
	return nil
}

// EvalBooleanRule compiles and evaluates a DSL rule over OHLCV bars, returning a []bool mask.
func EvalBooleanRule(rule string, bars []domain.OHLCVBar) ([]bool, error) {
	node, err := compileRule(rule)
	if err != nil {
		return nil, err
	}
	if len(bars) == 0 {
		return nil, nil
	}
	val, err := node.eval(newEvalContext(bars))
	if err != nil {
		return nil, err
	}
	if val.kind != valBool {
		return nil, fmt.Errorf("rule must evaluate to a boolean condition")
	}
	return val.boolSeries, nil
}
