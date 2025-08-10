# lispy-go

A Lisp interpreter written in Go, inspired by the wonderful book ["Build Your Own Lisp"](https://buildyourownlisp.com/).

This project implements a small Lisp dialect from the ground up in Go. It includes a parser, an evaluator, an environment for variable bindings, and a set of built-in functions. It supports an interactive REPL (Read-Eval-Print Loop) and can execute code from files.

## Features

-   **Interactive REPL**: A simple `lispy> ` prompt for interactive coding.
-   **File Execution**: Run `.lspy` script files from the command line.
-   **Data Types**:
    -   Numbers (64-bit integers)
    -   Symbols
    -   Strings (with escape characters)
    -   S-Expressions (for code execution)
    -   Q-Expressions (for lists of data)
-   **Core Functionality**:
    -   Variable definition (global and local scope)
    -   User-defined functions with `\` (lambda)
    -   Variadic functions
    -   Conditional logic with `if`
-   **Rich Built-in Library**: A set of functions for math, list manipulation, and logic.
-   **Go-Idiomatic Implementation**: Refactored from the original C-style to leverage Go's features like garbage collection, resulting in simpler and safer code.

## Go-Specific Refinements

This implementation takes advantage of Go's standard library and runtime to improve upon the original C version from the book:

1.  **Automatic Memory Management**: All manual memory management (`malloc`, `free`) has been removed. Go's garbage collector handles this automatically, simplifying the code and eliminating an entire class of bugs.
2.  **Optimized Parsing**: The regular expression for parsing symbols and numbers is compiled only once at startup for better performance.
3.  **Robust Input Handling**: Uses Go's `bufio.Scanner` for clean and reliable REPL input and `os.ReadFile` for file loading. The parser correctly handles multiple expressions on a single line or in a file.
4.  **Safe and Simple Typing**: Go's static typing and clear struct definitions make the core `Lval` (Lisp Value) and `Lenv` (Lisp Environment) structures easy to understand and maintain.

## Getting Started

### Prerequisites

-   [Go](https://golang.org/dl/) (version 1.18 or later is recommended)

### Build

To build the interpreter, clone the repository and run the `go build` command. This will create a `lispy-go` (or `lispy-go.exe`) executable in the project root.

```bash
git clone <repository-url>
cd lispy-go
go build
```

## Usage

### Interactive REPL

Run the executable with no arguments to start the REPL.

```bash
./lispy-go
```

You will be greeted with the prompt:

```
Lispy Version 0.0.0.1.1 (Go Edition)
Press Ctrl+c to Exit

lispy>
```

You can now type Lisp expressions.

```lisp
lispy> + 2 2
4
lispy> (def {add-together} (\ {x y} {+ x y}))
()
lispy> add-together 10 5
15
lispy> head {1 2 3 4}
{1}
lispy> load "samples/prelude.lspy"
()
lispy> fact 5
120
```

### Executing Files

You can execute a script file by passing its path as a command-line argument.

```bash
./lispy-go samples/hello_world.lspy
```

The interpreter will execute the code in the file. For example, `hello_world.lspy` contains:

```lisp
; Hello World in Lispy
(print "Hello, World!")
```

Running it will produce:

```
"Hello, World!"
```

## Language Reference

### Data Types

-   **Number**: A 64-bit integer. `10`, `-55`
-   **Symbol**: An identifier used for variables and functions. `x`, `my-function`, `+`
-   **String**: A sequence of characters enclosed in double quotes. Supports escape sequences like `\n`, `\t`, `\\`, `\"`. `"Hello"`, `"Line 1\nLine 2"`
-   **S-Expression**: A sequence enclosed in `()`. The first element must be a function. The expression is evaluated immediately. `(+ 1 2)`
-   **Q-Expression**: A sequence enclosed in `{}`. It represents a list of data and is not evaluated by default. `{1 2 3}`, `{a b c}`
-   **Function**: Created with `\` or a built-in operator.

### Comments

Comments start with a semicolon `;` and extend to the end of the line.

```lisp
; This is a comment
(+ 1 2) ; This is also a comment
```

### Built-in Functions

#### Variable and Function Definition

-   `def {syms} {vals}`: Defines one or more global variables.
-   `= {syms} {vals}`: Defines one or more local variables in the current scope.
-   `\ {args} {body}`: Creates a new function (a lambda).

    ```lisp
    ; Define a global variable
    lispy> def {x} 100
    ()
    ; Define a function
    lispy> def {square} (\ {n} {* n n})
    ()
    lispy> square 10
    100
    ```

#### List Manipulation

-   `list ...`: Creates a new Q-Expression (list) from the arguments. `(list 1 2 3)` -> `{1 2 3}`
-   `head {list}`: Returns a list containing only the first element. `(head {1 2 3})` -> `{1}`
-   `tail {list}`: Returns a list with the first element removed. `(tail {1 2 3})` -> `{2 3}`
-   `join {list1} {list2} ...`: Joins multiple lists into a single list. `(join {1} {2 3})` -> `{1 2 3}`
-   `eval {list}`: Evaluates a Q-Expression as if it were an S-Expression. `(eval {+ 1 2})` -> `3`

#### Math Operations

-   `+`, `-`, `*`, `/`: Standard arithmetic operators. They can take multiple arguments. `(+ 1 2 3)`, `(* 5 5)`

#### Comparison and Logic

-   `>`, `<`, `>=`, `<=`: Numerical comparison. Return `1` for true and `0` for false.
-   `==`, `!=`: Equality and inequality checks. Work on any data type. Return `1` for true and `0` for false.
-   `if {cond} {then} {else}`: Standard conditional. If `cond` is not `0`, evaluates `then`, otherwise evaluates `else`.

    ```lisp
    lispy> if (> 5 2) {"Greater"} {"Lesser"}
    "Greater"
    ```

#### File and String I/O

-   `load "filename"`: Loads and evaluates a Lispy script file.
-   `print ...`: Prints values to the console, separated by spaces.
-   `error "message"`: Halts execution and prints an error message.
