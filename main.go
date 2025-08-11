package main

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

/*
* NOTE: This file has been refactored to remove C-style patterns
* and adopt more idiomatic Go practices.
*
* Key Changes:
* 1. Removed Manual Memory Management: All `LvalDel` and `LenvDel` functions
*    and their calls have been removed. Go's garbage collector handles this
*    automatically, simplifying the code and eliminating potential bugs.
* 2. Optimized Regex Compilation: The regex for parsing symbols is now
*    compiled only once at startup, improving performance.
* 3. Simplified Parsing Logic: The function `readSymbol` now uses
*    `strconv.ParseInt` for robust number parsing, which is more reliable
*    than the previous manual implementation.
* 4. Code Cleanup: Removed unused variables (e.g., the global `buffer`),
*    unnecessary checks, and C-specific comments.
* 5. Improved REPL and File Loading: The main loop and `load` function now
*    correctly handle multiple expressions on a single line or in a file.
 */

const rootEnd byte = 127

// 历史记录函数，在Go中简化实现
func addHistory(line string) {}

// Lisp值类型枚举
const (
	LispValErr = iota
	LispValNum
	LispValSym
	LispValStr
	LispValFun
	LispValSExpr
	LispValQExpr
)

// LispBuiltinFunction 函数类型定义
type LispBuiltinFunction func(*LispEnv, *LispValue) *LispValue

// LispValue Lisp值结构体
type LispValue struct {
	Type    int
	Num     int64
	Err     string
	Symbol  string
	Str     string
	Builtin LispBuiltinFunction
	Env     *LispEnv
	Formals *LispValue
	Body    *LispValue
	Count   int
	Cell    []*LispValue
}

// 创建数值类型Lval
func NewLispNumber(x int64) *LispValue {
	return &LispValue{Type: LispValNum, Num: x}
}

// 创建错误类型Lval
func NewLispErr(fmtStr string, v ...interface{}) *LispValue {
	return &LispValue{Type: LispValErr, Err: fmt.Sprintf(fmtStr, v...)}
}

// 创建符号类型Lval
func NewLispSymbol(s string) *LispValue {
	return &LispValue{Type: LispValSym, Symbol: s}
}

// 创建字符串类型Lval
func NewLispString(s string) *LispValue {
	return &LispValue{Type: LispValStr, Str: s}
}

// 创建内置函数类型Lval
func NewLispBuiltinFunction(funcPtr LispBuiltinFunction) *LispValue {
	return &LispValue{Type: LispValFun, Builtin: funcPtr}
}

// 创建lambda函数类型Lval
func NewLispLambda(formals, body *LispValue) *LispValue {
	return &LispValue{
		Type:    LispValFun,
		Builtin: nil,
		Env:     NewLispEnv(),
		Formals: formals,
		Body:    body,
	}
}

// 创建S表达式
func NewLispSExpr() *LispValue {
	return &LispValue{Type: LispValSExpr, Count: 0, Cell: []*LispValue{}}
}

// 创建Q表达式
func NewLispQExpr() *LispValue {
	return &LispValue{Type: LispValQExpr, Count: 0, Cell: []*LispValue{}}
}

// 复制Lval
func (v *LispValue) copy() *LispValue {
	x := &LispValue{Type: v.Type}
	switch v.Type {
	case LispValFun:
		if v.Builtin != nil {
			x.Builtin = v.Builtin
		} else {
			x.Env = v.Env.copy()
			x.Formals = v.Formals.copy()
			x.Body = v.Body.copy()
		}
	case LispValNum:
		x.Num = v.Num
	case LispValErr:
		x.Err = v.Err
	case LispValSym:
		x.Symbol = v.Symbol
	case LispValStr:
		x.Str = v.Str
	case LispValSExpr, LispValQExpr:
		x.Count = v.Count
		x.Cell = make([]*LispValue, x.Count)
		for i := 0; i < x.Count; i++ {
			x.Cell[i] = v.Cell[i].copy()
		}
	}
	return x
}

// 向Lval添加元素
func (v *LispValue) add(x *LispValue) *LispValue {
	v.Cell = append(v.Cell, x)
	v.Count = len(v.Cell)
	return v
}

// 合并两个Lval
func (v *LispValue) join(y *LispValue) *LispValue {
	for _, cell := range y.Cell {
		v.add(cell)
	}
	y.Cell = nil
	y.Count = 0
	return v
}

// 从Lval中弹出指定索引的元素
func (v *LispValue) pop(i int) *LispValue {
	if i < 0 || i >= v.Count {
		return nil
	}
	x := v.Cell[i]
	v.Cell = append(v.Cell[:i], v.Cell[i+1:]...)
	v.Count = len(v.Cell)
	return x
}

// 从Lval中取出指定索引的元素
func (v *LispValue) take(i int) *LispValue {
	x := v.pop(i)
	return x
}

// 可转义字符映射
var charUnescapable = map[rune]rune{
	'a':  '\a',
	'b':  '\b',
	'f':  '\f',
	'n':  '\n',
	'r':  '\r',
	't':  '\t',
	'v':  '\v',
	'\\': '\\',
	'\'': '\'',
	'"':  '"',
}

// 不可转义字符映射
var charEscapable = map[rune]string{
	'\a': "\\a",
	'\b': "\\b",
	'\f': "\\f",
	'\n': "\\n",
	'\r': "\\r",
	'\t': "\\t",
	'\v': "\\v",
	'\\': "\\\\",
	'\'': "\\'",
	'"':  "\\\"",
}

// 打印字符串类型Lval
func (v *LispValue) printStr() {
	fmt.Print("\"")
	for _, c := range v.Str {
		if esc, ok := charEscapable[c]; ok {
			fmt.Print(esc)
		} else {
			fmt.Print(string(c))
		}
	}
	fmt.Print("\"")
}

// 打印表达式
func (v *LispValue) printExpr(open, close rune) {
	fmt.Print(string(open))
	for i, cell := range v.Cell {
		cell.print()
		if i != v.Count-1 {
			fmt.Print(" ")
		}
	}
	fmt.Print(string(close))
}

// 打印Lval
func (v *LispValue) print() {
	switch v.Type {
	case LispValFun:
		if v.Builtin != nil {
			fmt.Print("<builtin>")
		} else {
			fmt.Print("(\\ ")
			v.Formals.print()
			fmt.Print(" ")
			v.Body.print()
			fmt.Print(")")
		}
	case LispValNum:
		fmt.Print(v.Num)
	case LispValErr:
		fmt.Print("Error: ", v.Err)
	case LispValSym:
		fmt.Print(v.Symbol)
	case LispValStr:
		v.printStr()
	case LispValSExpr:
		v.printExpr('(', ')')
	case LispValQExpr:
		v.printExpr('{', '}')
	}
}

// 打印Lval并换行
func (v *LispValue) println() {
	v.print()
	fmt.Println()
}

// 判断两个Lval是否相等
func (v *LispValue) eq(y *LispValue) bool {
	if v.Type != y.Type {
		return false
	}

	switch v.Type {
	case LispValNum:
		return v.Num == y.Num
	case LispValErr:
		return v.Err == y.Err
	case LispValSym:
		return v.Symbol == y.Symbol
	case LispValStr:
		return v.Str == y.Str
	case LispValFun:
		if v.Builtin != nil || y.Builtin != nil {
			return &v.Builtin == &y.Builtin
		}
		return v.Formals.eq(y.Formals) && v.Body.eq(y.Body)
	case LispValQExpr, LispValSExpr:
		if v.Count != y.Count {
			return false
		}
		for i := 0; i < v.Count; i++ {
			if !v.Cell[i].eq(y.Cell[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// 获取类型名称
func TypeName(t int) string {
	switch t {
	case LispValFun:
		return "Function"
	case LispValNum:
		return "Number"
	case LispValErr:
		return "Error"
	case LispValSym:
		return "Symbol"
	case LispValStr:
		return "Str"
	case LispValSExpr:
		return "S-Expression"
	case LispValQExpr:
		return "Q-Expression"
	default:
		return "Unknown"
	}
}

// 环境结构体
type LispEnv struct {
	Parent  *LispEnv
	Count   int
	Symbols []string
	Values  []*LispValue
}

// 创建新环境
func NewLispEnv() *LispEnv {
	return &LispEnv{
		Parent:  nil,
		Count:   0,
		Symbols: []string{},
		Values:  []*LispValue{},
	}
}

// 复制环境
func (e *LispEnv) copy() *LispEnv {
	n := &LispEnv{
		Parent:  e.Parent,
		Count:   e.Count,
		Symbols: make([]string, e.Count),
		Values:  make([]*LispValue, e.Count),
	}
	for i := 0; i < e.Count; i++ {
		n.Symbols[i] = e.Symbols[i]
		n.Values[i] = e.Values[i].copy()
	}
	return n
}

// 从环境中获取值
func (e *LispEnv) get(k *LispValue) *LispValue {
	for i, sym := range e.Symbols {
		if sym == k.Symbol {
			return e.Values[i].copy()
		}
	}

	if e.Parent != nil {
		return e.Parent.get(k)
	}
	return NewLispErr("Unbound Symbol '%s'", k.Symbol)
}

// 向环境中存入值
func (e *LispEnv) put(k *LispValue, v *LispValue) {
	for i, sym := range e.Symbols {
		if sym == k.Symbol {
			e.Values[i] = v.copy()
			return
		}
	}

	e.Symbols = append(e.Symbols, k.Symbol)
	e.Values = append(e.Values, v.copy())
	e.Count = len(e.Symbols)
}

// 向顶层环境中存入值
func (e *LispEnv) def(k *LispValue, v *LispValue) {
	env := e
	for env.Parent != nil {
		env = env.Parent
	}
	env.put(k, v)
}

func lispAssertType(funcName string, args *LispValue, index, expect int) *LispValue {
	if args.Cell[index].Type != expect {
		return NewLispErr(
			"Function '%s' passed incorrect type for argument %d. Got %s, Expected %s.",
			funcName, index, TypeName(args.Cell[index].Type), TypeName(expect),
		)
	}
	return nil
}

func lispAssertNum(funcName string, args *LispValue, num int) *LispValue {
	if args.Count != num {
		return NewLispErr(
			"Function '%s' passed incorrect number of arguments. Got %d, Expected %d.",
			funcName, args.Count, num,
		)
	}
	return nil
}

func lipsAssertNotEmpty(funcName string, args *LispValue, index int) *LispValue {
	if args.Cell[index].Count == 0 {
		return NewLispErr(
			"Function '%s' passed {} for argument %d.",
			funcName, index,
		)
	}
	return nil
}

// 内置函数：lambda
func builtinLambda(e *LispEnv, a *LispValue) *LispValue {
	if err := lispAssertNum("\\", a, 2); err != nil {
		return err
	}
	if err := lispAssertType("\\", a, 0, LispValQExpr); err != nil {
		return err
	}
	if err := lispAssertType("\\", a, 1, LispValQExpr); err != nil {
		return err
	}

	for i := 0; i < a.Cell[0].Count; i++ {
		if a.Cell[0].Cell[i].Type != LispValSym {
			return NewLispErr(
				"Cannot define non-symbol. Got %s, Expected %s.",
				TypeName(a.Cell[0].Cell[i].Type), TypeName(LispValSym),
			)
		}
	}

	formals := a.pop(0)
	body := a.pop(0)

	return NewLispLambda(formals, body)
}

// 内置函数：list
func builtinList(e *LispEnv, a *LispValue) *LispValue {
	a.Type = LispValQExpr
	return a
}

// 内置函数：head
func builtinHead(e *LispEnv, a *LispValue) *LispValue {
	if err := lispAssertNum("head", a, 1); err != nil {
		return err
	}
	if err := lispAssertType("head", a, 0, LispValQExpr); err != nil {
		return err
	}
	if err := lipsAssertNotEmpty("head", a, 0); err != nil {
		return err
	}

	v := a.take(0)
	for v.Count > 1 {
		v.pop(1)
	}
	return v
}

// 内置函数：tail
func builtinTail(e *LispEnv, a *LispValue) *LispValue {
	if err := lispAssertNum("tail", a, 1); err != nil {
		return err
	}
	if err := lispAssertType("tail", a, 0, LispValQExpr); err != nil {
		return err
	}
	if err := lipsAssertNotEmpty("tail", a, 0); err != nil {
		return err
	}

	v := a.take(0)
	v.pop(0)
	return v
}

// 内置函数：eval
func builtinEval(e *LispEnv, a *LispValue) *LispValue {
	if err := lispAssertNum("eval", a, 1); err != nil {
		return err
	}
	if err := lispAssertType("eval", a, 0, LispValQExpr); err != nil {
		return err
	}

	x := a.take(0)
	x.Type = LispValSExpr
	return x.eval(e)
}

// 内置函数：join
func builtinJoin(e *LispEnv, a *LispValue) *LispValue {
	for i := 0; i < a.Count; i++ {
		if err := lispAssertType("join", a, i, LispValQExpr); err != nil {
			return err
		}
	}

	x := a.pop(0)

	for a.Count > 0 {
		y := a.pop(0)
		x = x.join(y)
	}

	return x
}

// 内置函数：算术操作
func builtinOp(e *LispEnv, a *LispValue, op string) *LispValue {
	for i := 0; i < a.Count; i++ {
		if err := lispAssertType(op, a, i, LispValNum); err != nil {
			return err
		}
	}

	x := a.pop(0)

	if op == "-" && a.Count == 0 {
		x.Num = -x.Num
	}

	for a.Count > 0 {
		y := a.pop(0)

		switch op {
		case "+":
			x.Num += y.Num
		case "-":
			x.Num -= y.Num
		case "*":
			x.Num *= y.Num
		case "/":
			if y.Num == 0 {
				return NewLispErr("Division By Zero.")
			}
			x.Num /= y.Num
		}
	}

	return x
}

func builtinAdd(e *LispEnv, a *LispValue) *LispValue { return builtinOp(e, a, "+") }
func builtinSub(e *LispEnv, a *LispValue) *LispValue { return builtinOp(e, a, "-") }
func builtinMul(e *LispEnv, a *LispValue) *LispValue { return builtinOp(e, a, "*") }
func builtinDiv(e *LispEnv, a *LispValue) *LispValue { return builtinOp(e, a, "/") }

// 内置函数：变量操作
func builtinVar(e *LispEnv, a *LispValue, funcName string) *LispValue {
	if err := lispAssertType(funcName, a, 0, LispValQExpr); err != nil {
		return err
	}

	symbols := a.Cell[0]
	for i := 0; i < symbols.Count; i++ {
		if symbols.Cell[i].Type != LispValSym {
			return NewLispErr(
				"Function '%s' cannot define non-symbol. Got %s, Expected %s.",
				funcName, TypeName(symbols.Cell[i].Type), TypeName(LispValSym),
			)
		}
	}

	if symbols.Count != a.Count-1 {
		return NewLispErr(
			"Function '%s' passed too many arguments for symbols. Got %d, Expected %d.",
			funcName, symbols.Count, a.Count-1,
		)
	}

	for i := 0; i < symbols.Count; i++ {
		if funcName == "def" {
			e.def(symbols.Cell[i], a.Cell[i+1])
		}
		if funcName == "=" {
			e.put(symbols.Cell[i], a.Cell[i+1])
		}
	}

	return NewLispSExpr()
}

func builtinDef(e *LispEnv, a *LispValue) *LispValue { return builtinVar(e, a, "def") }
func builtinPut(e *LispEnv, a *LispValue) *LispValue { return builtinVar(e, a, "=") }

// 内置函数：比较操作
func builtinOrd(e *LispEnv, a *LispValue, op string) *LispValue {
	if err := lispAssertNum(op, a, 2); err != nil {
		return err
	}
	if err := lispAssertType(op, a, 0, LispValNum); err != nil {
		return err
	}
	if err := lispAssertType(op, a, 1, LispValNum); err != nil {
		return err
	}

	var r int64
	switch op {
	case ">":
		if a.Cell[0].Num > a.Cell[1].Num {
			r = 1
		}
	case "<":
		if a.Cell[0].Num < a.Cell[1].Num {
			r = 1
		}
	case ">=":
		if a.Cell[0].Num >= a.Cell[1].Num {
			r = 1
		}
	case "<=":
		if a.Cell[0].Num <= a.Cell[1].Num {
			r = 1
		}
	}
	return NewLispNumber(r)
}

func builtinGt(e *LispEnv, a *LispValue) *LispValue { return builtinOrd(e, a, ">") }
func builtinLt(e *LispEnv, a *LispValue) *LispValue { return builtinOrd(e, a, "<") }
func builtinGe(e *LispEnv, a *LispValue) *LispValue { return builtinOrd(e, a, ">=") }
func builtinLe(e *LispEnv, a *LispValue) *LispValue { return builtinOrd(e, a, "<=") }

// 内置函数：相等比较
func builtinCmp(e *LispEnv, a *LispValue, op string) *LispValue {
	if err := lispAssertNum(op, a, 2); err != nil {
		return err
	}

	var r int64
	switch op {
	case "==":
		if a.Cell[0].eq(a.Cell[1]) {
			r = 1
		}
	case "!=":
		if !a.Cell[0].eq(a.Cell[1]) {
			r = 1
		}
	}
	return NewLispNumber(r)
}

func builtinEq(e *LispEnv, a *LispValue) *LispValue { return builtinCmp(e, a, "==") }
func builtinNe(e *LispEnv, a *LispValue) *LispValue { return builtinCmp(e, a, "!=") }

// 内置函数：if
func builtinIf(e *LispEnv, a *LispValue) *LispValue {
	if err := lispAssertNum("if", a, 3); err != nil {
		return err
	}
	if err := lispAssertType("if", a, 0, LispValNum); err != nil {
		return err
	}
	if err := lispAssertType("if", a, 1, LispValQExpr); err != nil {
		return err
	}
	if err := lispAssertType("if", a, 2, LispValQExpr); err != nil {
		return err
	}

	a.Cell[1].Type = LispValSExpr
	a.Cell[2].Type = LispValSExpr

	var x *LispValue
	if a.Cell[0].Num != 0 {
		x = a.pop(1).eval(e)
	} else {
		x = a.pop(2).eval(e)
	}

	return x
}

// Parser struct
type Parser struct {
	input string
	pos   int
}

// NewParser creates a new parser
func NewParser(input string) *Parser {
	return &Parser{input: input, pos: 0}
}

// 读取表达式
func (p *Parser) readExpr(end byte) *LispValue {
	var x *LispValue
	if end == ')' || end == rootEnd {
		x = NewLispSExpr()
	} else {
		x = NewLispQExpr()
	}

	for {
		// 跳过空白和注释
		for p.hasMore() {
			c := p.ch()
			if strings.ContainsRune(" \t\n\r;", rune(c)) {
				if c == ';' {
					// 跳过注释
					for p.hasMore() && p.ch() != '\n' {
						p.incr()
					}
				} else {
					p.incr()
				}
			} else {
				break
			}
		}

		if p.isOutOfBound() {
			break
		}

		if p.ch() == end {
			break
		}

		y := p.read()
		if y.Type == LispValErr {
			return y
		}
		// If read returns an empty Sexpr, it means end of input, so we stop.
		if y.Type == LispValSExpr && y.Count == 0 {
			break
		}
		x.add(y)
	}

	if end == rootEnd {
		return x
	}

	if end != 0 && (p.isOutOfBound() || p.ch() != end) {
		return NewLispErr("Unclosed expression. Expected '%c'", end)
	}

	if end != 0 {
		p.incr()
	}
	return x
}

func (p *Parser) hasMore() bool {
	return p.pos < len(p.input)
}

func (p *Parser) isOutOfBound() bool {
	return p.pos >= len(p.input)
}

func (p *Parser) ch() uint8 {
	return p.input[p.pos]
}

// Pre-compile regex for symbol parsing for efficiency.
var symRegex = regexp.MustCompile(`^[a-zA-Z0-9_\+\-\*\\/=<>&!]+`)

// readSymbol reads a symbol or number from the input string.
// It tries to parse the token as a number first, and if that fails,
// it treats it as a symbol.
func (p *Parser) readSymbol() *LispValue {
	// Find the end of the symbol/number token.
	match := symRegex.FindString(p.input[p.pos:])
	if match == "" {
		return NewLispErr("Invalid symbol character: %c", p.ch())
	}

	p.pos += len(match)

	// Try to parse as a number.
	num, err := strconv.ParseInt(match, 10, 64)
	if err == nil {
		return NewLispNumber(num)
	}

	// If it's not a number, it's a symbol.
	return NewLispSymbol(match)
}

// 读取字符串
func (p *Parser) readString() *LispValue {
	var sb strings.Builder
	p.incr() // 跳过开头的引号

	for p.hasMore() && p.ch() != '"' {
		c := p.ch()
		if c == '\\' {
			p.incr()
			if p.isOutOfBound() {
				return NewLispErr("Unterminated escape sequence")
			}
			escChar := rune(p.ch())
			if unesc, ok := charUnescapable[escChar]; ok {
				sb.WriteRune(unesc)
			} else {
				return NewLispErr("Invalid escape sequence: \\%c", escChar)
			}
		} else {
			sb.WriteByte(c)
		}
		p.incr()
	}

	if p.isOutOfBound() {
		return NewLispErr("Unterminated string")
	}

	p.incr() // 跳过结尾的引号
	return NewLispString(sb.String())
}

func (p *Parser) incr() {
	p.pos++
}

// 读取Lisp值
func (p *Parser) read() *LispValue {
	// 跳过空白和注释
	for p.hasMore() {
		c := p.ch()
		if strings.ContainsRune(" \t\n\r;", rune(c)) {
			if c == ';' {
				// 跳过注释
				for p.hasMore() && p.ch() != '\n' {
					p.incr()
				}
			} else {
				p.incr()
			}
		} else {
			break
		}
	}

	if p.isOutOfBound() {
		// This is not an error, just the end of input.
		// Return an empty S-expr to signify no more expressions were read.
		return NewLispSExpr()
	}

	c := p.ch()
	var x *LispValue

	switch {
	case c == '(':
		p.incr()
		x = p.readExpr(')')
	case c == '{':
		p.incr()
		x = p.readExpr('}')
	case c == '"':
		x = p.readString()
	case symRegex.MatchString(p.input[p.pos:]):
		x = p.readSymbol()
	default:
		x = NewLispErr("Unexpected character: %c", c)
	}

	return x
}

// 内置函数：load
func builtinLoad(e *LispEnv, a *LispValue) *LispValue {
	if err := lispAssertNum("load", a, 1); err != nil {
		return err
	}
	if err := lispAssertType("load", a, 0, LispValStr); err != nil {
		return err
	}

	filename := a.Cell[0].Str
	content, err := os.ReadFile(filename)
	if err != nil {
		return NewLispErr("Could not load library %s: %v", filename, err)
	}

	input := string(content)
	parser := NewParser(input)

	// Read all expressions from the file.
	expr := parser.readExpr(rootEnd)
	if expr.Type == LispValErr {
		expr.println()
	}

	// Don't evaluate empty expressions that result from trailing whitespace
	if expr.Type == LispValSExpr && expr.Count != 0 {
		for _, lispValue := range expr.Cell {
			result := lispValue.eval(e)
			if result.Type == LispValErr {
				result.println()
			}
		}
	}

	return NewLispSExpr()
}

// 内置函数：print
func builtinPrint(e *LispEnv, a *LispValue) *LispValue {
	for i, cell := range a.Cell {
		cell.print()
		if i != a.Count-1 {
			fmt.Print(" ")
		}
	}
	fmt.Println()
	return NewLispSExpr()
}

// 内置函数：error
func builtinError(e *LispEnv, a *LispValue) *LispValue {
	if err := lispAssertNum("error", a, 1); err != nil {
		return err
	}
	if err := lispAssertType("error", a, 0, LispValStr); err != nil {
		return err
	}

	return NewLispErr(a.Cell[0].Str)
}

// 向环境添加内置函数
func (e *LispEnv) addBuiltin(name string, f LispBuiltinFunction) {
	k := NewLispSymbol(name)
	v := NewLispBuiltinFunction(f)
	e.put(k, v)
}

// 向环境添加所有内置函数
func (e *LispEnv) addBuiltins() {
	// 变量函数
	e.addBuiltin("\\", builtinLambda)
	e.addBuiltin("def", builtinDef)
	e.addBuiltin("=", builtinPut)

	// 列表函数
	e.addBuiltin("list", builtinList)
	e.addBuiltin("head", builtinHead)
	e.addBuiltin("tail", builtinTail)
	e.addBuiltin("eval", builtinEval)
	e.addBuiltin("join", builtinJoin)

	// 数学函数
	e.addBuiltin("+", builtinAdd)
	e.addBuiltin("-", builtinSub)
	e.addBuiltin("*", builtinMul)
	e.addBuiltin("/", builtinDiv)

	// 比较函数
	e.addBuiltin("if", builtinIf)
	e.addBuiltin("==", builtinEq)
	e.addBuiltin("!=", builtinNe)
	e.addBuiltin(">", builtinGt)
	e.addBuiltin("<", builtinLt)
	e.addBuiltin(">=", builtinGe)
	e.addBuiltin("<=", builtinLe)

	// 字符串函数
	e.addBuiltin("load", builtinLoad)
	e.addBuiltin("error", builtinError)
	e.addBuiltin("print", builtinPrint)
}

// 调用函数
func (f *LispValue) call(e *LispEnv, a *LispValue) *LispValue {
	if f.Builtin != nil {
		return f.Builtin(e, a)
	}

	given := a.Count
	total := f.Formals.Count

	for a.Count > 0 {
		if f.Formals.Count == 0 {
			return NewLispErr(
				"Function passed too many arguments. Got %d, Expected %d.",
				given, total,
			)
		}

		sym := f.Formals.pop(0)

		if sym.Symbol == "&" {
			if f.Formals.Count != 1 {
				return NewLispErr(
					"Function format invalid. Symbol '&' not followed by single symbol.",
				)
			}

			nsym := f.Formals.pop(0)
			f.Env.put(nsym, builtinList(e, a))
			break
		}

		val := a.pop(0)
		f.Env.put(sym, val)
	}

	if f.Formals.Count > 0 && f.Formals.Cell[0].Symbol == "&" {
		if f.Formals.Count != 2 {
			return NewLispErr(
				"Function format invalid. Symbol '&' not followed by single symbol.",
			)
		}

		f.Formals.pop(0) // Pop '&' symbol

		sym := f.Formals.pop(0)
		val := NewLispQExpr()
		f.Env.put(sym, val)
	}

	if f.Formals.Count == 0 {
		f.Env.Parent = e
		return builtinEval(f.Env, NewLispSExpr().add(f.Body.copy()))
	} else {
		return f.copy()
	}
}

// 评估S表达式
func (v *LispValue) evalSExpr(e *LispEnv) *LispValue {
	for i := 0; i < v.Count; i++ {
		v.Cell[i] = v.Cell[i].eval(e)
	}

	for i := 0; i < v.Count; i++ {
		if v.Cell[i].Type == LispValErr {
			return v.take(i)
		}
	}

	if v.Count == 0 {
		return v
	}
	if v.Count == 1 {
		return v.take(0).eval(e)
	}

	f := v.pop(0)
	if f.Type != LispValFun {
		return NewLispErr(
			"S-Expression starts with incorrect type. Got %s, Expected %s.",
			TypeName(f.Type), TypeName(LispValFun),
		)
	}

	return f.call(e, v)
}

// 评估Lisp值
func (v *LispValue) eval(e *LispEnv) *LispValue {
	if v.Type == LispValSym {
		return e.get(v)
	}
	if v.Type == LispValSExpr {
		return v.evalSExpr(e)
	}
	return v
}

func main() {
	e := NewLispEnv()
	e.addBuiltins()

	if len(os.Args) == 1 {
		// 交互式模式
		fmt.Println("Lispy Version 0.0.0.1.1 (Go Edition)")
		fmt.Println("Press Ctrl+c to Exit")
		fmt.Println()

		scanner := bufio.NewScanner(os.Stdin)
		for {
			fmt.Print("lispy> ")
			if !scanner.Scan() {
				break
			}
			input := scanner.Text()
			if input == "" {
				continue
			}
			addHistory(input)

			parser := NewParser(input)
			for parser.pos < len(strings.TrimSpace(input)) {
				expr := parser.readExpr(rootEnd)
				if expr.Type == LispValErr {
					expr.println()
					break
				}
				// Don't evaluate empty S-Expressions that can result from comments or whitespace
				if expr.Type == LispValSExpr && expr.Count == 0 {
					continue
				}
				x := expr.eval(e)
				x.println()
			}
		}
	} else {
		// 执行文件
		for i := 1; i < len(os.Args); i++ {
			args := NewLispSExpr().add(NewLispString(os.Args[i]))
			x := builtinLoad(e, args)
			if x.Type == LispValErr {
				x.println()
			}
		}
	}
}
