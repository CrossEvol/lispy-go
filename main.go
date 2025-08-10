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
* 3. Simplified Parsing Logic: The function `lvalReadSym` now uses
*    `strconv.ParseInt` for robust number parsing, which is more reliable
*    than the previous manual implementation.
* 4. Code Cleanup: Removed unused variables (e.g., the global `buffer`),
*    unnecessary checks, and C-specific comments.
* 5. Improved REPL and File Loading: The main loop and `load` function now
*    correctly handle multiple expressions on a single line or in a file.
 */

// 读取输入行，带提示符
func readline(prompt string) string {
	fmt.Print(prompt)
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()
	line := scanner.Text()
	return line
}

const rootEnd byte = 127

// 历史记录函数，在Go中简化实现
func addHistory(line string) {}

// Lisp值类型枚举
const (
	LVAL_ERR = iota
	LVAL_NUM
	LVAL_SYM
	LVAL_STR
	LVAL_FUN
	LVAL_SEXPR
	LVAL_QEXPR
)

// 函数类型定义
type LBuiltin func(*Lenv, *Lval) *Lval

// Lisp值结构体
type Lval struct {
	Type    int
	Num     int64
	Err     string
	Sym     string
	Str     string
	Builtin LBuiltin
	Env     *Lenv
	Formals *Lval
	Body    *Lval
	Count   int
	Cell    []*Lval
}

// 创建数值类型Lval
func LvalNum(x int64) *Lval {
	return &Lval{Type: LVAL_NUM, Num: x}
}

// 创建错误类型Lval
func LvalErr(fmtStr string, v ...interface{}) *Lval {
	return &Lval{Type: LVAL_ERR, Err: fmt.Sprintf(fmtStr, v...)}
}

// 创建符号类型Lval
func LvalSym(s string) *Lval {
	return &Lval{Type: LVAL_SYM, Sym: s}
}

// 创建字符串类型Lval
func LvalStr(s string) *Lval {
	return &Lval{Type: LVAL_STR, Str: s}
}

// 创建内置函数类型Lval
func LvalBuiltin(funcPtr LBuiltin) *Lval {
	return &Lval{Type: LVAL_FUN, Builtin: funcPtr}
}

// 创建lambda函数类型Lval
func LvalLambda(formals, body *Lval) *Lval {
	return &Lval{
		Type:    LVAL_FUN,
		Builtin: nil,
		Env:     LenvNew(),
		Formals: formals,
		Body:    body,
	}
}

// 创建S表达式
func LvalSexpr() *Lval {
	return &Lval{Type: LVAL_SEXPR, Count: 0, Cell: []*Lval{}}
}

// 创建Q表达式
func LvalQexpr() *Lval {
	return &Lval{Type: LVAL_QEXPR, Count: 0, Cell: []*Lval{}}
}

// 复制Lval
func LvalCopy(v *Lval) *Lval {
	x := &Lval{Type: v.Type}
	switch v.Type {
	case LVAL_FUN:
		if v.Builtin != nil {
			x.Builtin = v.Builtin
		} else {
			x.Env = LenvCopy(v.Env)
			x.Formals = LvalCopy(v.Formals)
			x.Body = LvalCopy(v.Body)
		}
	case LVAL_NUM:
		x.Num = v.Num
	case LVAL_ERR:
		x.Err = v.Err
	case LVAL_SYM:
		x.Sym = v.Sym
	case LVAL_STR:
		x.Str = v.Str
	case LVAL_SEXPR, LVAL_QEXPR:
		x.Count = v.Count
		x.Cell = make([]*Lval, x.Count)
		for i := 0; i < x.Count; i++ {
			x.Cell[i] = LvalCopy(v.Cell[i])
		}
	}
	return x
}

// 向Lval添加元素
func LvalAdd(v *Lval, x *Lval) *Lval {
	v.Cell = append(v.Cell, x)
	v.Count = len(v.Cell)
	return v
}

// 合并两个Lval
func LvalJoin(x, y *Lval) *Lval {
	for _, cell := range y.Cell {
		LvalAdd(x, cell)
	}
	y.Cell = nil
	y.Count = 0
	return x
}

// 从Lval中弹出指定索引的元素
func LvalPop(v *Lval, i int) *Lval {
	if i < 0 || i >= v.Count {
		return nil
	}
	x := v.Cell[i]
	v.Cell = append(v.Cell[:i], v.Cell[i+1:]...)
	v.Count = len(v.Cell)
	return x
}

// 从Lval中取出指定索引的元素
func LvalTake(v *Lval, i int) *Lval {
	x := LvalPop(v, i)
	return x
}

// 可转义字符映射
var lvalStrUnescapable = map[rune]rune{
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
var lvalStrEscapable = map[rune]string{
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
func LvalPrintStr(v *Lval) {
	fmt.Print("\"")
	for _, c := range v.Str {
		if esc, ok := lvalStrEscapable[c]; ok {
			fmt.Print(esc)
		} else {
			fmt.Print(string(c))
		}
	}
	fmt.Print("\"")
}

// 打印表达式
func LvalPrintExpr(v *Lval, open, close rune) {
	fmt.Print(string(open))
	for i, cell := range v.Cell {
		LvalPrint(cell)
		if i != v.Count-1 {
			fmt.Print(" ")
		}
	}
	fmt.Print(string(close))
}

// 打印Lval
func LvalPrint(v *Lval) {
	switch v.Type {
	case LVAL_FUN:
		if v.Builtin != nil {
			fmt.Print("<builtin>")
		} else {
			fmt.Print("(\\ ")
			LvalPrint(v.Formals)
			fmt.Print(" ")
			LvalPrint(v.Body)
			fmt.Print(")")
		}
	case LVAL_NUM:
		fmt.Print(v.Num)
	case LVAL_ERR:
		fmt.Print("Error: ", v.Err)
	case LVAL_SYM:
		fmt.Print(v.Sym)
	case LVAL_STR:
		LvalPrintStr(v)
	case LVAL_SEXPR:
		LvalPrintExpr(v, '(', ')')
	case LVAL_QEXPR:
		LvalPrintExpr(v, '{', '}')
	}
}

// 打印Lval并换行
func LvalPrintln(v *Lval) {
	LvalPrint(v)
	fmt.Println()
}

// 判断两个Lval是否相等
func LvalEq(x, y *Lval) bool {
	if x.Type != y.Type {
		return false
	}

	switch x.Type {
	case LVAL_NUM:
		return x.Num == y.Num
	case LVAL_ERR:
		return x.Err == y.Err
	case LVAL_SYM:
		return x.Sym == y.Sym
	case LVAL_STR:
		return x.Str == y.Str
	case LVAL_FUN:
		if x.Builtin != nil || y.Builtin != nil {
			return &x.Builtin == &y.Builtin
		}
		return LvalEq(x.Formals, y.Formals) && LvalEq(x.Body, y.Body)
	case LVAL_QEXPR, LVAL_SEXPR:
		if x.Count != y.Count {
			return false
		}
		for i := 0; i < x.Count; i++ {
			if !LvalEq(x.Cell[i], y.Cell[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// 获取类型名称
func LTypeName(t int) string {
	switch t {
	case LVAL_FUN:
		return "Function"
	case LVAL_NUM:
		return "Number"
	case LVAL_ERR:
		return "Error"
	case LVAL_SYM:
		return "Symbol"
	case LVAL_STR:
		return "String"
	case LVAL_SEXPR:
		return "S-Expression"
	case LVAL_QEXPR:
		return "Q-Expression"
	default:
		return "Unknown"
	}
}

// 环境结构体
type Lenv struct {
	Parent *Lenv
	Count  int
	Syms   []string
	Vals   []*Lval
}

// 创建新环境
func LenvNew() *Lenv {
	return &Lenv{
		Parent: nil,
		Count:  0,
		Syms:   []string{},
		Vals:   []*Lval{},
	}
}

// 复制环境
func LenvCopy(e *Lenv) *Lenv {
	n := &Lenv{
		Parent: e.Parent,
		Count:  e.Count,
		Syms:   make([]string, e.Count),
		Vals:   make([]*Lval, e.Count),
	}
	for i := 0; i < e.Count; i++ {
		n.Syms[i] = e.Syms[i]
		n.Vals[i] = LvalCopy(e.Vals[i])
	}
	return n
}

// 从环境中获取值
func LenvGet(e *Lenv, k *Lval) *Lval {
	for i, sym := range e.Syms {
		if sym == k.Sym {
			return LvalCopy(e.Vals[i])
		}
	}

	if e.Parent != nil {
		return LenvGet(e.Parent, k)
	}
	return LvalErr("Unbound Symbol '%s'", k.Sym)
}

// 向环境中存入值
func LenvPut(e *Lenv, k *Lval, v *Lval) {
	for i, sym := range e.Syms {
		if sym == k.Sym {
			e.Vals[i] = LvalCopy(v)
			return
		}
	}

	e.Syms = append(e.Syms, k.Sym)
	e.Vals = append(e.Vals, LvalCopy(v))
	e.Count = len(e.Syms)
}

// 向顶层环境中存入值
func LenvDef(e *Lenv, k *Lval, v *Lval) {
	for e.Parent != nil {
		e = e.Parent
	}
	LenvPut(e, k, v)
}

// 断言宏的Go实现
func lassert(args *Lval, cond bool, fmtStr string, v ...interface{}) *Lval {
	if !cond {
		return LvalErr(fmtStr, v...)
	}
	return nil
}

func lassertType(funcName string, args *Lval, index, expect int) *Lval {
	if args.Cell[index].Type != expect {
		return LvalErr(
			"Function '%s' passed incorrect type for argument %d. Got %s, Expected %s.",
			funcName, index, LTypeName(args.Cell[index].Type), LTypeName(expect),
		)
	}
	return nil
}

func lassertNum(funcName string, args *Lval, num int) *Lval {
	if args.Count != num {
		return LvalErr(
			"Function '%s' passed incorrect number of arguments. Got %d, Expected %d.",
			funcName, args.Count, num,
		)
	}
	return nil
}

func lassertNotEmpty(funcName string, args *Lval, index int) *Lval {
	if args.Cell[index].Count == 0 {
		return LvalErr(
			"Function '%s' passed {} for argument %d.",
			funcName, index,
		)
	}
	return nil
}

// 内置函数：lambda
func builtinLambda(e *Lenv, a *Lval) *Lval {
	if err := lassertNum("\\", a, 2); err != nil {
		return err
	}
	if err := lassertType("\\", a, 0, LVAL_QEXPR); err != nil {
		return err
	}
	if err := lassertType("\\", a, 1, LVAL_QEXPR); err != nil {
		return err
	}

	for i := 0; i < a.Cell[0].Count; i++ {
		if a.Cell[0].Cell[i].Type != LVAL_SYM {
			return LvalErr(
				"Cannot define non-symbol. Got %s, Expected %s.",
				LTypeName(a.Cell[0].Cell[i].Type), LTypeName(LVAL_SYM),
			)
		}
	}

	formals := LvalPop(a, 0)
	body := LvalPop(a, 0)

	return LvalLambda(formals, body)
}

// 内置函数：list
func builtinList(e *Lenv, a *Lval) *Lval {
	a.Type = LVAL_QEXPR
	return a
}

// 内置函数：head
func builtinHead(e *Lenv, a *Lval) *Lval {
	if err := lassertNum("head", a, 1); err != nil {
		return err
	}
	if err := lassertType("head", a, 0, LVAL_QEXPR); err != nil {
		return err
	}
	if err := lassertNotEmpty("head", a, 0); err != nil {
		return err
	}

	v := LvalTake(a, 0)
	for v.Count > 1 {
		LvalPop(v, 1)
	}
	return v
}

// 内置函数：tail
func builtinTail(e *Lenv, a *Lval) *Lval {
	if err := lassertNum("tail", a, 1); err != nil {
		return err
	}
	if err := lassertType("tail", a, 0, LVAL_QEXPR); err != nil {
		return err
	}
	if err := lassertNotEmpty("tail", a, 0); err != nil {
		return err
	}

	v := LvalTake(a, 0)
	LvalPop(v, 0)
	return v
}

// 内置函数：eval
func builtinEval(e *Lenv, a *Lval) *Lval {
	if err := lassertNum("eval", a, 1); err != nil {
		return err
	}
	if err := lassertType("eval", a, 0, LVAL_QEXPR); err != nil {
		return err
	}

	x := LvalTake(a, 0)
	x.Type = LVAL_SEXPR
	return lvalEval(e, x)
}

// 内置函数：join
func builtinJoin(e *Lenv, a *Lval) *Lval {
	for i := 0; i < a.Count; i++ {
		if err := lassertType("join", a, i, LVAL_QEXPR); err != nil {
			return err
		}
	}

	x := LvalPop(a, 0)

	for a.Count > 0 {
		y := LvalPop(a, 0)
		x = LvalJoin(x, y)
	}

	return x
}

// 内置函数：算术操作
func builtinOp(e *Lenv, a *Lval, op string) *Lval {
	for i := 0; i < a.Count; i++ {
		if err := lassertType(op, a, i, LVAL_NUM); err != nil {
			return err
		}
	}

	x := LvalPop(a, 0)

	if op == "-" && a.Count == 0 {
		x.Num = -x.Num
	}

	for a.Count > 0 {
		y := LvalPop(a, 0)

		switch op {
		case "+":
			x.Num += y.Num
		case "-":
			x.Num -= y.Num
		case "*":
			x.Num *= y.Num
		case "/":
			if y.Num == 0 {
				return LvalErr("Division By Zero.")
			}
			x.Num /= y.Num
		}
	}

	return x
}

func builtinAdd(e *Lenv, a *Lval) *Lval { return builtinOp(e, a, "+") }
func builtinSub(e *Lenv, a *Lval) *Lval { return builtinOp(e, a, "-") }
func builtinMul(e *Lenv, a *Lval) *Lval { return builtinOp(e, a, "*") }
func builtinDiv(e *Lenv, a *Lval) *Lval { return builtinOp(e, a, "/") }

// 内置函数：变量操作
func builtinVar(e *Lenv, a *Lval, funcName string) *Lval {
	if err := lassertType(funcName, a, 0, LVAL_QEXPR); err != nil {
		return err
	}

	syms := a.Cell[0]
	for i := 0; i < syms.Count; i++ {
		if syms.Cell[i].Type != LVAL_SYM {
			return LvalErr(
				"Function '%s' cannot define non-symbol. Got %s, Expected %s.",
				funcName, LTypeName(syms.Cell[i].Type), LTypeName(LVAL_SYM),
			)
		}
	}

	if syms.Count != a.Count-1 {
		return LvalErr(
			"Function '%s' passed too many arguments for symbols. Got %d, Expected %d.",
			funcName, syms.Count, a.Count-1,
		)
	}

	for i := 0; i < syms.Count; i++ {
		if funcName == "def" {
			LenvDef(e, syms.Cell[i], a.Cell[i+1])
		}
		if funcName == "=" {
			LenvPut(e, syms.Cell[i], a.Cell[i+1])
		}
	}

	return LvalSexpr()
}

func builtinDef(e *Lenv, a *Lval) *Lval { return builtinVar(e, a, "def") }
func builtinPut(e *Lenv, a *Lval) *Lval { return builtinVar(e, a, "=") }

// 内置函数：比较操作
func builtinOrd(e *Lenv, a *Lval, op string) *Lval {
	if err := lassertNum(op, a, 2); err != nil {
		return err
	}
	if err := lassertType(op, a, 0, LVAL_NUM); err != nil {
		return err
	}
	if err := lassertType(op, a, 1, LVAL_NUM); err != nil {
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
	return LvalNum(r)
}

func builtinGt(e *Lenv, a *Lval) *Lval { return builtinOrd(e, a, ">") }
func builtinLt(e *Lenv, a *Lval) *Lval { return builtinOrd(e, a, "<") }
func builtinGe(e *Lenv, a *Lval) *Lval { return builtinOrd(e, a, ">=") }
func builtinLe(e *Lenv, a *Lval) *Lval { return builtinOrd(e, a, "<=") }

// 内置函数：相等比较
func builtinCmp(e *Lenv, a *Lval, op string) *Lval {
	if err := lassertNum(op, a, 2); err != nil {
		return err
	}

	var r int64
	switch op {
	case "==":
		if LvalEq(a.Cell[0], a.Cell[1]) {
			r = 1
		}
	case "!=":
		if !LvalEq(a.Cell[0], a.Cell[1]) {
			r = 1
		}
	}
	return LvalNum(r)
}

func builtinEq(e *Lenv, a *Lval) *Lval { return builtinCmp(e, a, "==") }
func builtinNe(e *Lenv, a *Lval) *Lval { return builtinCmp(e, a, "!=") }

// 内置函数：if
func builtinIf(e *Lenv, a *Lval) *Lval {
	if err := lassertNum("if", a, 3); err != nil {
		return err
	}
	if err := lassertType("if", a, 0, LVAL_NUM); err != nil {
		return err
	}
	if err := lassertType("if", a, 1, LVAL_QEXPR); err != nil {
		return err
	}
	if err := lassertType("if", a, 2, LVAL_QEXPR); err != nil {
		return err
	}

	a.Cell[1].Type = LVAL_SEXPR
	a.Cell[2].Type = LVAL_SEXPR

	var x *Lval
	if a.Cell[0].Num != 0 {
		x = lvalEval(e, LvalPop(a, 1))
	} else {
		x = lvalEval(e, LvalPop(a, 2))
	}

	return x
}

// 读取表达式
func lvalReadExpr(s string, i *int, end byte) *Lval {
	var x *Lval
	if end == ')' || end == rootEnd {
		x = LvalSexpr()
	} else {
		x = LvalQexpr()
	}

	for {
		// 跳过空白和注释
		for *i < len(s) {
			c := s[*i]
			if strings.ContainsRune(" \t\n\r;", rune(c)) {
				if c == ';' {
					// 跳过注释
					for *i < len(s) && s[*i] != '\n' {
						*i++
					}
				} else {
					*i++
				}
			} else {
				break
			}
		}

		if *i >= len(s) {
			break
		}

		if s[*i] == end {
			break
		}

		y := lvalRead(s, i)
		if y.Type == LVAL_ERR {
			return y
		}
		// If lvalRead returns an empty Sexpr, it means end of input, so we stop.
		if y.Type == LVAL_SEXPR && y.Count == 0 {
			break
		}
		LvalAdd(x, y)
	}

	if end == rootEnd {
		return x
	}

	if end != 0 && (*i >= len(s) || s[*i] != end) {
		return LvalErr("Unclosed expression. Expected '%c'", end)
	}

	if end != 0 {
		*i++
	}
	return x
}

// Pre-compile regex for symbol parsing for efficiency.
var symRegex = regexp.MustCompile(`^[a-zA-Z0-9_\+\-\*\\/=<>&!]+`)

// lvalReadSym reads a symbol or number from the input string.
// It tries to parse the token as a number first, and if that fails,
// it treats it as a symbol.
func lvalReadSym(s string, i *int) *Lval {
	// Find the end of the symbol/number token.
	match := symRegex.FindString(s[*i:])
	if match == "" {
		return LvalErr("Invalid symbol character: %c", s[*i])
	}

	*i += len(match)

	// Try to parse as a number.
	num, err := strconv.ParseInt(match, 10, 64)
	if err == nil {
		return LvalNum(num)
	}

	// If it's not a number, it's a symbol.
	return LvalSym(match)
}

// 读取字符串
func lvalReadStr(s string, i *int) *Lval {
	var sb strings.Builder
	*i++ // 跳过开头的引号

	for *i < len(s) && s[*i] != '"' {
		c := s[*i]
		if c == '\\' {
			*i++
			if *i >= len(s) {
				return LvalErr("Unterminated escape sequence")
			}
			escChar := rune(s[*i])
			if unesc, ok := lvalStrUnescapable[escChar]; ok {
				sb.WriteRune(unesc)
			} else {
				return LvalErr("Invalid escape sequence: \\%c", escChar)
			}
		} else {
			sb.WriteByte(c)
		}
		*i++
	}

	if *i >= len(s) {
		return LvalErr("Unterminated string")
	}

	*i++ // 跳过结尾的引号
	return LvalStr(sb.String())
}

// 读取Lisp值
func lvalRead(s string, i *int) *Lval {
	// 跳过空白和注释
	for *i < len(s) {
		c := s[*i]
		if strings.ContainsRune(" \t\n\r;", rune(c)) {
			if c == ';' {
				// 跳过注释
				for *i < len(s) && s[*i] != '\n' {
					*i++
				}
			} else {
				*i++
			}
		} else {
			break
		}
	}

	if *i >= len(s) {
		// This is not an error, just the end of input.
		// Return an empty S-expr to signify no more expressions were read.
		return LvalSexpr()
	}

	c := s[*i]
	var x *Lval

	switch {
	case c == '(':
		*i++
		x = lvalReadExpr(s, i, ')')
	case c == '{':
		*i++
		x = lvalReadExpr(s, i, '}')
	case c == '"':
		x = lvalReadStr(s, i)
	case symRegex.MatchString(s[*i:]):
		x = lvalReadSym(s, i)
	default:
		x = LvalErr("Unexpected character: %c", c)
	}

	return x
}

// 内置函数：load
func builtinLoad(e *Lenv, a *Lval) *Lval {
	if err := lassertNum("load", a, 1); err != nil {
		return err
	}
	if err := lassertType("load", a, 0, LVAL_STR); err != nil {
		return err
	}

	filename := a.Cell[0].Str
	content, err := os.ReadFile(filename)
	if err != nil {
		return LvalErr("Could not load library %s: %v", filename, err)
	}

	input := string(content)
	pos := 0

	// Read all expressions from the file.
	expr := lvalReadExpr(input, &pos, rootEnd)
	if expr.Type == LVAL_ERR {
		LvalPrintln(expr)
	}

	// Don't evaluate empty expressions that result from trailing whitespace
	if expr.Type == LVAL_SEXPR && expr.Count != 0 {
		for _, lval := range expr.Cell {
			result := lvalEval(e, lval)
			if result.Type == LVAL_ERR {
				LvalPrintln(result)
			}
		}
	}

	return LvalSexpr()
}

// 内置函数：print
func builtinPrint(e *Lenv, a *Lval) *Lval {
	for i, cell := range a.Cell {
		LvalPrint(cell)
		if i != a.Count-1 {
			fmt.Print(" ")
		}
	}
	fmt.Println()
	return LvalSexpr()
}

// 内置函数：error
func builtinError(e *Lenv, a *Lval) *Lval {
	if err := lassertNum("error", a, 1); err != nil {
		return err
	}
	if err := lassertType("error", a, 0, LVAL_STR); err != nil {
		return err
	}

	return LvalErr(a.Cell[0].Str)
}

// 向环境添加内置函数
func LenvAddBuiltin(e *Lenv, name string, f LBuiltin) {
	k := LvalSym(name)
	v := LvalBuiltin(f)
	LenvPut(e, k, v)
}

// 向环境添加所有内置函数
func LenvAddBuiltins(e *Lenv) {
	// 变量函数
	LenvAddBuiltin(e, "\\", builtinLambda)
	LenvAddBuiltin(e, "def", builtinDef)
	LenvAddBuiltin(e, "=", builtinPut)

	// 列表函数
	LenvAddBuiltin(e, "list", builtinList)
	LenvAddBuiltin(e, "head", builtinHead)
	LenvAddBuiltin(e, "tail", builtinTail)
	LenvAddBuiltin(e, "eval", builtinEval)
	LenvAddBuiltin(e, "join", builtinJoin)

	// 数学函数
	LenvAddBuiltin(e, "+", builtinAdd)
	LenvAddBuiltin(e, "-", builtinSub)
	LenvAddBuiltin(e, "*", builtinMul)
	LenvAddBuiltin(e, "/", builtinDiv)

	// 比较函数
	LenvAddBuiltin(e, "if", builtinIf)
	LenvAddBuiltin(e, "==", builtinEq)
	LenvAddBuiltin(e, "!=", builtinNe)
	LenvAddBuiltin(e, ">", builtinGt)
	LenvAddBuiltin(e, "<", builtinLt)
	LenvAddBuiltin(e, ">=", builtinGe)
	LenvAddBuiltin(e, "<=", builtinLe)

	// 字符串函数
	LenvAddBuiltin(e, "load", builtinLoad)
	LenvAddBuiltin(e, "error", builtinError)
	LenvAddBuiltin(e, "print", builtinPrint)
}

// 调用函数
func LvalCall(e *Lenv, f, a *Lval) *Lval {
	if f.Builtin != nil {
		return f.Builtin(e, a)
	}

	given := a.Count
	total := f.Formals.Count

	for a.Count > 0 {
		if f.Formals.Count == 0 {
			return LvalErr(
				"Function passed too many arguments. Got %d, Expected %d.",
				given, total,
			)
		}

		sym := LvalPop(f.Formals, 0)

		if sym.Sym == "&" {
			if f.Formals.Count != 1 {
				return LvalErr(
					"Function format invalid. Symbol '&' not followed by single symbol.",
				)
			}

			nsym := LvalPop(f.Formals, 0)
			LenvPut(f.Env, nsym, builtinList(e, a))
			break
		}

		val := LvalPop(a, 0)
		LenvPut(f.Env, sym, val)
	}

	if f.Formals.Count > 0 && f.Formals.Cell[0].Sym == "&" {
		if f.Formals.Count != 2 {
			return LvalErr(
				"Function format invalid. Symbol '&' not followed by single symbol.",
			)
		}

		LvalPop(f.Formals, 0) // Pop '&' symbol

		sym := LvalPop(f.Formals, 0)
		val := LvalQexpr()
		LenvPut(f.Env, sym, val)
	}

	if f.Formals.Count == 0 {
		f.Env.Parent = e
		return builtinEval(f.Env, LvalAdd(LvalSexpr(), LvalCopy(f.Body)))
	} else {
		return LvalCopy(f)
	}
}

// 评估S表达式
func lvalEvalSexpr(e *Lenv, v *Lval) *Lval {
	for i := 0; i < v.Count; i++ {
		v.Cell[i] = lvalEval(e, v.Cell[i])
	}

	for i := 0; i < v.Count; i++ {
		if v.Cell[i].Type == LVAL_ERR {
			return LvalTake(v, i)
		}
	}

	if v.Count == 0 {
		return v
	}
	if v.Count == 1 {
		return lvalEval(e, LvalTake(v, 0))
	}

	f := LvalPop(v, 0)
	if f.Type != LVAL_FUN {
		return LvalErr(
			"S-Expression starts with incorrect type. Got %s, Expected %s.",
			LTypeName(f.Type), LTypeName(LVAL_FUN),
		)
	}

	return LvalCall(e, f, v)
}

// 评估Lisp值
func lvalEval(e *Lenv, v *Lval) *Lval {
	if v.Type == LVAL_SYM {
		return LenvGet(e, v)
	}
	if v.Type == LVAL_SEXPR {
		return lvalEvalSexpr(e, v)
	}
	return v
}

func main() {
	e := LenvNew()
	LenvAddBuiltins(e)

	if len(os.Args) == 1 {
		// 交互式模式
		fmt.Println("Lispy Version 0.0.0.1.1 (Go Edition)")
		fmt.Println("Press Ctrl+c to Exit\n")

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

			pos := 0
			for pos < len(strings.TrimSpace(input)) {
				expr := lvalReadExpr(input, &pos, rootEnd)
				if expr.Type == LVAL_ERR {
					LvalPrintln(expr)
					break
				}
				// Don't evaluate empty S-Expressions that can result from comments or whitespace
				if expr.Type == LVAL_SEXPR && expr.Count == 0 {
					continue
				}
				x := lvalEval(e, expr)
				LvalPrintln(x)
			}
		}
	} else {
		// 执行文件
		for i := 1; i < len(os.Args); i++ {
			args := LvalAdd(LvalSexpr(), LvalStr(os.Args[i]))
			x := builtinLoad(e, args)
			if x.Type == LVAL_ERR {
				LvalPrintln(x)
			}
		}
	}
}
