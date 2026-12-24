# DannyScript syntax

This document describes the language as the example files in `examples/` use it. The examples are the reference. When this file and an example disagree, the example is right and this file needs updating.

The language is meant to be read like English, so most lines are sentences. Symbols are kept for math and comparisons. Parentheses are allowed for grouping, but a name for an intermediate step is usually clearer.

## Files and order

A program is one or more `.ds` files. The file that runs is the one you start. Code runs from top to bottom. Nothing can be used before its `define`, so put imports first, then types, then functions, then the code that runs.

Imports look like this:

    from system/io import Stdout Stderr Stdin
    from math import Add Subtract Multiply Divide

Names under `system/` are built in. Names under a provider, such as `provider/library`, come from installed packages. A plain name like `math` is a file next to the one doing the import, so `from math` reads as `./math.ds`.

Names are separated by spaces, not commas.

## Comments

A comment starts with the word `comment`. If text follows it on the same line, the comment is that line:

    comment go back to the start of the loop

If `comment` stands alone, every line indented under it is the comment. The comment ends where the indentation ends:

    comment
        this is a longer note.
        It can say anything, including "quotes" and $symbols.

## Names and visibility

A name that starts with a capital letter is public. A name that starts with a lowercase letter is private to the file or the struct it belongs to. Fields and methods follow the same rule. `Person.Name` can be read from anywhere, and `savings.balance` cannot be read from outside `Account`.

A field can have the same name as its type, such as `Country as Country`, because a field is always read through its owner.

A block only sees the names defined in it and in the blocks around it. If an inner block defines a name that already exists outside, the inner name is used inside that block. Defining the same name twice in one block is an error.

## Types

The basic types are `integer`, `decimal`, `string` and `boolean`. Other types are:

- Enums, declared with `define Name as one of`.
- Structs, declared with `define Name which has`.
- Lists, written `list of Type`.
- Maps, written `Map of KeyType and ValueType`. A key is a basic type. A value can be any type.
- Any type followed by `or Error`, which holds either a value or an error.

Literals are `7`, `2.5`, `"text"`, `'text'`, `True` and `False`. Inside a double-quoted string, `\"` is a quote and `\n` is a new line. Single quotes can hold double quotes without escaping.

## Variables

A variable is declared with `define`, a name, `as`, its type, and then where its value comes from:

    define whole as integer by set 7
    define total as mutable integer by set 3

Variables are fixed by default. To change one, declare it `mutable` and use `change`:

    change total to 5

`change` works only on mutable names and fields. A fixed value cannot be changed, and the compiler says so.

Where the value comes from is one of:

- `by set`, for a value you write or already have.
- `by call`, for a function that is run. If the function can fail, see the errors section.
- `by match`, for a value chosen by a `match`.
- `with`, for a struct built from its fields (see below).

## Operators

Math uses `+`, `-`, `*` and `/`, with `*` and `/` before `+` and `-`. Use parentheses when you need another order, as in `(2 + 3) * 4`.

Integer division cuts off the decimals without rounding, so `7 / 2` is `3`. Division can fail, so it needs `or`.

Comparisons are words: `equals`, `is less than` and `is greater than`. Logic is `and`, `or` and `not`.

When `or` follows something that can fail, it handles the error. When it follows booleans, it is logic. If a call that can fail is used as a boolean, handle it first and store the result:

    define allowed as boolean by call IsAllowed with age or False
    if allowed or hasTicket

## Text

Text inside `"..."` or `'...'` can contain `$name` for a variable, or `${expression}` for any expression. Numbers become text automatically inside a string.

## Functions

A function is declared with `define`, its name, and what it receives and returns:

    define Add which receives a as integer b as integer and returns integer
        exit with a + b

A function with no inputs leaves out `receives`. A function with no result leaves out `returns`:

    define Hello which receives name as string
        from Stdout call PrintLine with "hello ${name}"

A function gives a value with `exit with`. A function with no value leaves with `exit function`. `exit loop` leaves a loop. `restart loop` goes back to the start of a loop.

Functions are called with `call`, and the arguments follow `with`:

    define four as integer by call Square with 4
    call Hello with "Ana"

Functions that belong to a library or a struct are called with `from`:

    from Stdout call PrintLine with "hello"
    from ana call Greet

A call takes everything to its right as its arguments, so one call can sit at the end of another without parentheses.

## Structs and methods

A struct lists its fields with their types. A field can have a default with `by set`, and a field with no default must be given when the struct is built:

    define Person which has
        Name as string
        Country as Country
        Age as mutable integer by set 0

A struct is built by naming its fields after `with`:

    define person as Person with Name "Ana" Country Country.Ecuador

If you want a struct built by a function, define a function named `New` for it:

    define New for Person which receives name as string and returns Person
        define person as Person with Name name Country Country.Ecuador
        exit with person

    define ana as New Person with Name "Ana"

A method belongs to its struct and is defined with `for`. Inside a method, `self` is the struct the method was called on, so it is not written in the header:

    define Live for Person
        change self.Age to self.Age + 1

## Enums

An enum lists its cases. Each case can have a text value with `as`:

    define Operation as one of
        Add as "+"
        Subtract as "-"

Cases are read with the enum name: `Operation.Add`. The text of a case is `.Text`.

Enums and structs can be compared with `equals`.

## Lists

A list is declared with its type and built empty with `List.Empty`:

    define travels as mutable list of Country by set from List Empty

`add` puts a value at the end of a list, and `at` reads an item by position. Position 0 is the first item, and -1 is the last:

    add Country.Ecuador to travels
    from Stdout call PrintLine with "first: ${travels at 0 or panic with error}"

Adding to a list needs the list to be `mutable`. A list that is not `mutable` cannot change its items, but the list can still be shared with another name that is mutable.

## Maps

A map is declared with its key and value types and built empty with `Map.Empty`:

    define persons as mutable Map of string and Country by set from Map Empty
    add Country.Ecuador to persons at "Moises Caicedo"
    from Stdout call PrintLine with "${persons at "Moises Caicedo" or panic with error}"

Reading a key that is not in the map gives an error, the same as a list item that is out of range.

## Copying and sharing

Numbers, text and booleans are copied when assigned. Lists, maps and structs are shared, as in Java. Two names that point at the same list both see its changes.

## Conditionals and matching

`if` runs its block when the condition is true, and `else if` and `else` cover the other cases:

    if age is less than 18
        from Stdout call PrintLine with "minor"
    else if age is greater than 65
        from Stdout call PrintLine with "senior"
    else
        from Stdout call PrintLine with "adult"

`match` picks a branch by a value. It must cover every case of an enum, or have an `otherwise`:

    define label as string by match age
        when is 17 "seventeen"
        when is 18 "eighteen"
        otherwise "another age"

## Loops

    loop while count is less than 3
        change count to count + 1

    loop forever
        exit loop

    for each name in names
        from Stdout call PrintLine with name

    for each i in 1 to 10
        from Stdout call PrintLine with i

`loop while` checks the condition before each round. `for each i in 1 to 10` includes 10.

## Errors

A function that can fail says so in its result type, with `or Error`:

    define Divide which receives a as integer b as integer and returns integer or Error
        if b equals 0
            exit with Error with "b should not be 0"
        exit with a / b

A call that can fail needs one of the following. Writing `call` with a plain type and no `or` is a compile error.

Store the error. The variable has the `or Error` type and holds either the value or the error:

    define quotient as integer or Error by call Divide with 7 0

Handle it with a value. The variable gets a plain value, and `or` gives the value to use when the call fails:

    define safe as integer by call Divide with 7 0 or 0

Handle it with a block. The block must give a value or leave the function:

    define half as integer by call Divide with n 2 or do
        exit with 0

Stop the program. `or panic with error` prints the error and its stack, then quits:

    define number as integer by call from Integer call fromString with "12" or panic with error

A stored error is read through `IsOk`, `Value` and `Error`. `Value` is read only after a check that `IsOk` is true, and `Error` only after a check that it is false. The check can sit in an `if`, or it can be an early exit that always leaves:

    if not quotient.IsOk
        from Stdout call PrintLine with "error"
        exit loop
    from Stdout call PrintLine with quotient.Value

An error has these parts: `Message`, the text; `Stack`, where it was created; `Cause`, the error it wraps; and `HasCause`, true when there is one. Read `Cause` only after checking `HasCause`.

Making an error with `Error with "text"` records the stack where it was made. Passing an existing error as a second value wraps it:

    exit with Error with "the port is not valid" error

Recoverable failures are always returned as `or Error`. `panic` is for failures that cannot be recovered from. It prints the error and its stack and quits. Nothing can catch it, and no cleanup runs after it.

## Reserved words

These words belong to the language and cannot be used as names:

    add and as at by call change comment define do each else exit
    for forever from function has if import in is less greater
    than loop match mutable not of one or otherwise panic receives
    restart returns self set to True False which while when with

`than`, `less` and `greater` are part of the comparison words `is less than` and `is greater than`. `function` is only used in `exit function`.

## Standard library

These are the functions the examples use. Each one does what its name says.

- `Stdout.PrintLine` and `Stderr.PrintLine` write a line of text to standard output or standard error.
- `Stdout.PrintError` and `Stderr.PrintError` write an error with its message and stack.
- `Stdin.ReadLine` takes a prompt, reads a line, and gives `string or Error`.
- `Integer.fromString` takes text and gives `integer or Error`.
- `List.Empty` and `Map.Empty` build empty collections.

## Program exit

A program that finishes without a panic exits with the usual success code. A `panic` exits with the usual failure code for the system. The language does not choose these numbers.
