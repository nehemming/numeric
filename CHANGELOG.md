# Changelog

Each change is recorded under the version it is released in, when the change is made. Tagging a release therefore needs no change to this file.

## v0.3.0

### Decimal precision and performance

- Added N384 and N512 for intermediate calculations. Widening exact N192 inputs to N384 or N256 inputs to N512 before multiplication preserves the full product. The default `numeric.Numeric` remains N256.
- Fixed widening of truncated N128 values. Converting to a finer scale now changes `~` to `~~` so later rounding cannot claim unwarranted precision. The same rule applies to the new widths and to typed protobuf conversions.
- Optimised short products in N128 and N256 on amd64 and arm64. The `numeric_portable` build keeps the reference implementation.
- Added SQL adapters for the wider decimals.
- Added `numeric.v1.N384` and `numeric.v1.N512` protobuf messages, with `NewN384`, `AsN384`, `NewN512`, `AsN512` and Decimal conversions in `encoding/nproto`. The v1 schema gains these two messages and no others change.
- Added `MarshalJSONTo` to the integer types, `i128`, `u128`, `i256` and `u256`, so they write JSON straight into an encoder as the decimal types do.
- Fixed `StringFixed` and `AppendFixed` of an N128 overflow, which wrote the limit of N192 with 36 decimal places. They now write the limit of N128 with 18, as `String` does.
- Added a third-party section to the README: the licence of each dependency of `encoding/nproto` and `checks`, references for the published division algorithms, and a note on the names used. The licence's copyright line now reads 2025-2026.
- CI no longer runs on macOS. GitHub's hosted macOS machines were too often unavailable, which failed runs whose tests had not run. Linux arm64 still covers the arm64 code, and Linux amd64 and Windows are unchanged.
- `encoding/nproto` is released as a module for the first time, tagged `encoding/nproto/v0.3.0` on the same commit as `v0.3.0`. It depends on v0.3.0 of the main module, so `go get github.com/nehemming/numeric/encoding/nproto` now works from another program.

## v0.2.0

The [arithmetic review](https://github.com/nehemming/numeric/pull/1) covers the changes to parsing, formatting and the default width. Tests use `math/big` as a reference and compare N192 and N256 with shopspring/decimal.

### One package per type, named by size in bits

Each type now has a package of its own, and the packages have the same names
inside as each other. The top-level package `numeric` has every type as an
alias, so a program that used it keeps working once the names below are
changed.

| Package | Type | Top-level name | What it is |
|---|---|---|---|
| `n256` | `n256.Numeric` | `Numeric`, `N256` | 32 bytes, 36 digits either side of the point |
| `n384` | `n384.Numeric` | `N384` | 48 bytes, 36 whole digits and 72 fractional places |
| `n512` | `n512.Numeric` | `N512` | 64 bytes, 72 whole digits and 72 fractional places |
| `n192` | `n192.Numeric` | `N192` | 24 bytes, 18 digits before the point and 36 after |
| `n128` | `n128.Numeric` | `N128` | **new**: 16 bytes, 18 digits either side of the point |
| `i128`, `u128` | `Int`, `UInt` | `I128`, `U128` | **new**: signed and unsigned integers of 128 bits |
| `i256`, `u256` | `Int`, `UInt` | `I256`, `U256` | **new**: signed and unsigned integers of 256 bits |

Types are named for their size in bits, as `float64` is named. For code built
against `main` after the review and before this change:

| Before | Now |
|---|---|
| `numeric.Numeric24` | `numeric.N192`, or `n192.Numeric` |
| `Numeric24FromString`, `Numeric24Sum` and the other `Numeric24` functions | the same name with the prefix `N192`: `N192FromString`, `N192Sum` |
| `n.Numeric24()` | `n.N192()` |
| `x.Numeric()`, on a `Numeric24` | `numeric.FromN192(x)` |
| `nsql.NumericVal`, `NumericStr`, `NullNumericVal`, `NullNumericStr` | the same names in `encoding/nsql/sqln256` |
| `nsql.Numeric24Val`, `Numeric24Str`, `NullNumeric24Val`, `NullNumeric24Str` | `NumericVal`, `NumericStr`, `NullNumericVal`, `NullNumericStr` in `encoding/nsql/sqln192` |
| protobuf messages `numeric.v1.Numeric` and `numeric.v1.Numeric24` | `numeric.v1.N256` and `numeric.v1.N192`. The bytes on the wire are unchanged |
| `nproto.New`, `New24`, `AsNumeric`, `AsNumeric24` | `nproto.NewN256`, `NewN192`, `AsN256`, `AsN192` |
| `nproto.NewDecimal`, `FromDecimal`, `NewDecimal24`, `FromDecimal24` | `nproto.NewDecimalN256`, `FromDecimalN256`, `NewDecimalN192`, `FromDecimalN192` |
| `u128.Int`, `u256.Int`, and `IntVal`, `NullIntVal` in `sqlu128` and `sqlu256` | `u128.UInt`, `u256.UInt`, `UIntVal`, `NullUIntVal`. The signed packages keep `Int` |
| `numeric.Zero`, a variable | `numeric.Zero()`, a function |
| `%#v` prints `Numeric(1.5)` | `%#v` prints `n256.Numeric(1.5)` |

The public packages have no package-level variables. The errors are constants,
still matched with `errors.Is`.

### Added since the review

- **`n128`**, a 16-byte decimal with 18 digits either side of the decimal
  point: half the size of `n256`, with the same methods and the same marks.
  A truncated value is one cut short at the 18th place.
- **`i128`, `u128`, `i256` and `u256`**, wide integers. Arithmetic is checked:
  each operation returns its result and whether it is in range, and the
  `Wrapping` methods return the wrapped result alone. Division by zero
  returns zero and `false`, and does not panic.
- **Conversions** between every decimal type and every integer type. `I128()`,
  `U128()`, `I256()` and `U256()` give a decimal's whole part, cut toward
  zero, and whether it fitted; `FromI128` and the rest go the other way.
- **`RoundSignificant(digits, mode)`** rounds to a number of significant
  digits. **`Precision()`** reports the significant digits of a value and
  **`Scale()`** the decimal places it uses.
- **Database adapters for every type**, one package each under
  `encoding/nsql`. `OrNull()` stores a value that is NaN, overflowed or
  inexact as `NULL`, chosen per statement, where the default is an error.
  The nullable adapters hold a `Valid` flag and no pointer.
- **Protocol buffer messages** `N128`, `I128`, `U128`, `I256` and `U256`, and
  `google.type.Decimal` conversions for each. Every message is named for the
  type it carries, and the functions follow one pattern: `New<T>`, `As<T>`,
  `NewDecimal<T>` and `FromDecimal<T>`.
- **A README in each package**, with the type's layout in memory, and a
  runnable example for every function and method.

### `Numeric` is now the 36.36 type

In v0.1.0-beta `Numeric` was 24 bytes with 18 digits before the decimal point.
It is now 32 bytes with 36 digits before the point and the same 36 after. The
24-byte type is still here as `N192`, in package `n192`.

Existing code that uses the parent package compiles and gets the wider type:
values are 8 bytes larger and overflow at 10<sup>36</sup> instead of
10<sup>18</sup>. To keep the old size and range, rename:

| In v0.1.0-beta | To keep 24 bytes |
|---|---|
| `Numeric` | `numeric.N192`, or `n192.Numeric` |
| `FromString`, `FromInt`, `FromFloat64`, `Sum`, `NaN()`, `One`, `Zero`, `ValidateIntRange`, `ValidateFloatRange` | the same name with the prefix `N192`: `N192FromString` and so on. In package `n192` they have their plain names |
| `nsql.NumericVal`, `NumericStr`, `NullNumericVal`, `NullNumericStr` | the same names in `encoding/nsql/sqln192` |

`numeric.FromN192(x)` and `n.N192()` convert between the two. Widening is
exact. Narrowing gives an overflow if the value does not fit.

### A result with no mark is exactly right

The inexact mark used to say one thing, that digits had been dropped at some
point, and rounding always removed it. That left a gap: after a chain such as
`1 - 1/3`, or `(1/3) * 3`, rounding could return a value with no mark that
was one unit out in the place rounded to. The mark now comes in two kinds,
and rounding removes it only where the answer is certain.

| Written | Kind | What it claims |
|---|---|---|
| `~1.23` | truncated | the true result cut short at the 36th place: the true value is strictly between this one and the next one further from zero |
| `~~1.23` | approximate | computed from a value that was itself not exact; close, with no bound |

The guarantee that follows, and that the tests now check against exact
rational arithmetic: a result with no mark is the true result; a result
marked `~` is the true result truncated; an overflow written `<` with no `~`
is certainly out of range.

What changes for existing code:

| What | Before | Now |
|---|---|---|
| A result computed from an inexact value | `~`, whatever the operation | `~~`, unless it is still provably the true value cut short (below) or does not depend on what was lost |
| A truncated value plus or minus an exact one | the digits added, marked `~`; could be the wrong side of the true value | the true result truncated, marked `~`. Where the exact value outweighs it from the other side of zero this is one unit in the last place less: `1 - 1/3` is `~0.666…666`, and `3 - ~1` is `~1.999…999`, where it was `~2` |
| `Sum` and `Avg` with one truncated value among exact ones | as above | the true total or mean, truncated |
| A truncated value negated, multiplied by exactly `1` or `-1`, or divided by an exact whole number | `~` | `~`, and now a checked claim |
| `Round` and `Quantize` of a value from a chain of inexact operations | exact, and possibly one unit out | the digits rounded, still marked `~~`. Rounding an exact or a truncated value is unchanged and gives an exact result |
| `Round` at 36 places, and `Quantize` by an odd step, of a truncated value under a half mode, when what was lost decides | the value unchanged, still `~`, which the next operation then took to be the true value cut short | the stored digits rounded, marked `~~`. Rounding never returns a truncated value |
| `Min` and `Max` against an approximate value or a `~<` overflow | whichever operand the digits chose, with its own mark, although the other may truly lie on either side of it | the one the digits give, marked `~~` (or `~<`) |
| `DivRem` and `Mod` by a `~<` overflow | `0` and the dividend, unmarked | the same digits, marked `~~`: such a divisor is only judged to be out of range |
| `0 / x` for a `~<` overflow `x` | `0` | `~~0` |
| `Quantize` by a step that is not exact | `~` | `~~`, worked out on the stored digits |
| `0 / x`, and `DivRem(0, x)`, for an approximate `x` | `0` | `~~0`: an approximate divisor may be zero |
| `0 * x`, for an approximate `x` or a `~<` overflow | `0` | `~~0`: such a value may stand for no number at all, as the quotient of a division truly by zero does. Zero times a truncated value is still `0` |
| `x.Pow(0)`, for an approximate `x` or a `~<` overflow | `1` | `~~1`, for the same reason. A truncated value to the power zero is still `1` |
| The text of an `N192` overflow, read as a `Numeric` by `FromString`, `UnmarshalText`, `UnmarshalJSON` or a database text column | an overflow of a `Numeric`: a claim that the value is at least 10^36 | `NaN`, as `.Numeric()` gives for the same value. Other text after `<` reads as before |
| `Band`, two approximate zeros of opposite sign in one band | the sign of whichever came first | `~~0`, in any order |
| `StringFixed`, `%f` and `%d` of a value that shows as zero | a minus sign for approximate values, and for a truncated negative zero at 36 places | no sign |
| `Pow` of an inexact value | `~` | `~~`, apart from the first power |
| Text | one `~` at most; a second was an error | `~~` reads and writes as approximate; a third is the error |
| Binary form | flags in the top bit of limbs 0 to 3 | a fifth flag, approximate, in the top bit of limb 4. Values written before read back unchanged. A reader of the old layout rejects an approximate value |
| `Band`, a band that an inexact price was rounded into | carried the mark of whichever price opened it | carries the most doubtful mark among its prices, in any order, so a band with no mark holds only items that certainly belong to it |
| An overflow marked `~<` | reached with digits dropped | reached through a value that was not exact; it carries one `~` whichever kind that was |

New methods on both types:

- `IsTruncated` and `IsApproximate` tell the two kinds apart. `HasUnderflow`
  is true for either and `IsExact` for neither, as before.
- `AsExact` returns the value with its inexact mark removed. It is how a
  caller accepts an approximate result as a plain number, which rounding
  used to do without being asked.

Code that divided or multiplied once and then rounded behaves as it did. Code
that rounded the result of a longer chain and then stored it through one of
the strict writers (the `NumericVal` database adapters, `nproto.NewDecimal`)
will now be refused with `ErrIsUnderOverNaN` or `ErrNotExact` until it calls
`AsExact`, or is rearranged so that the inexact step comes last.

### Breaking changes

Behaviour that was wrong has been corrected in place rather than kept beside
a fixed variant. Code that depended on the old behaviour needs the changes
listed here.

Go 1.27 or later is required, by all three modules. Go 1.24 to 1.26 are no
longer supported.

| What | Before | Now |
|---|---|---|
| `Truncate` | `Truncate(n2 Numeric)`, which ignored its argument and truncated to an integer | `Truncate(places int)`. Replace `x.Truncate(y)` with `x.Truncate(0)`. |
| `Sign` of zero | `1` | `0` |
| `FromString` on error | returned zero with the error | returns `NaN` with the error, so an unchecked error cannot pass as a valid zero |
| `IsUnderOverNaN` | pointer receiver | value receiver. Callers are unaffected unless they used the method expression `(*Numeric).IsUnderOverNaN`. |
| Negative zero | `-1 * 0` gave `-0`, which was not equal to `0` | an exact zero never has a sign |
| Comparison of inexact values | `~1 <= ~1` was false; `Cmp(~1, ~1)` was 1 | comparisons use the stored value and ignore the inexact mark, so `~1` equals `1` |
| `Cmp` with NaN | `Cmp(NaN, NaN)` was -1 | total order, as `cmp.Compare` for floats: NaN sorts first and equals itself |
| Predicates with NaN | varied | `IsEqual`, `IsLessThan`, `IsLessThanEqual`, `IsGreaterThan`, `IsGreaterEqual` are all false when either operand is NaN |
| Comparison of overflow | a positive overflow compared below 1 | a positive overflow is above every finite value, a negative one below |
| `overflow - overflow`, `x / overflow` | returned an overflow | `NaN`: nothing is known about the result. An exact `0 / overflow` is `0` |
| `overflow + x` where `x` has the other sign, `overflow - x` where it has the same | returned an overflow | `NaN`: the result may be back in range, as `max + 1 - 1` is. Moving an overflow further out, or adding an exact zero, still gives an overflow |
| `overflow * y` with `y` below one in magnitude, `overflow / y` with `y` above one | returned an overflow | `NaN`: the result may be back in range. `overflow * 2` and `overflow / 0.5` are still overflows. An inexact `y` must be at least 2, or below 0.5, to count |
| `Round`, `Floor`, `Ceil`, `Truncate` of an inexact value | decided on the stored digits alone | the dropped digits count as a little more, away from zero: `Ceil` of `~2` is `3`, and `~2.5` rounds to `3` in every half mode. The result is exact |
| `Sum` when a running total leaves the range | overflow, depending on the order of the values | the exact total: `Sum(max, 1, -1)` is `max` |
| `DivRem` when the quotient overflows | `NaN, NaN` | overflow quotient with the exact remainder |
| `Round` with `places` of 36 or more | panicked | returns the value. An inexact one is settled by a directed mode and returned as it is, still inexact, by a half mode |
| `Round` with negative `places` | `NaN` | rounds to tens, hundreds and so on |
| `Round` carrying past the largest value | wrapped to `0` | overflow |
| `RoundHalfDown` | looked only at the first discarded digit, so `0.5000000001` rounded to `0` | compares all discarded digits |
| `Float64` | cut the value to 18 significant digits before converting, so a near-tie could round the wrong way | the nearest `float64` to the stored value |
| `FromInt(999999999999999999)` | reported an overflow | exact; the value is in range |
| `%f` and `%F` | converted through `float64` | exact decimal, rounded half away from zero |
| `UnmarshalJSON` of `null` | error | leaves the receiver unchanged, as `encoding/json` expects |
| Parsing `"1e18"`-style overflow with a zero mantissa | `"0e99"` was an overflow | `0` |
| Parsing 18 whole digits with more than 36 decimals | overflow | inexact (`~`) |

In `encoding/nsql`:

| What | Before | Now |
|---|---|---|
| `NullNumericVal.Value` of a valid value that is NaN, overflowed or inexact | wrote `NULL` | returns `ErrIsUnderOverNaN`. Only an invalid value is `NULL` |
| `NumericVal.Scan` and `NullNumericVal.Scan` of text that is NaN, out of range or has more than 36 decimals | accepted, or read as `NULL` | returns `ErrIsUnderOverNaN`, as the same value arriving as an integer or float always did |
| `NullNumericVal.UnmarshalJSON` of a value that is NaN, overflowed or inexact | invalid | valid, so that `Value` reports it rather than storing `NULL` |

The parser is stricter. These inputs were accepted and are now errors:

- a sign or marker after the first digit: `"1-2"` (was read as 12), `"1.5-"`, `"1-e5"`
- a sign or marker with no digits: `"+"`, `"-"`, `"~"` (previously `NaN` with no error)
- an exponent too large for its accumulator, which used to wrap
  (`"1e18446744073709551617"` was read as 10) or panic
  (`"1e9223372036854775808"`); these are now an overflow or inexact zero as
  the mathematics says

Errors no longer quote unbounded input: at most 64 bytes of the rejected text
are included.

The unexported helpers `f24.Digits`, `digits.F24`, `digits.Float64` and
`digits.String` are gone. They were methods on unexported types and could not
be called from outside the package.

### Fixed

- `Div` could loop forever (`-93758924720332047.05 / 0.3`), return wrong
  digits (`0.3 / 3.114296132`), or return limbs holding values that are not
  digits, which printed as `:`, `@` or `<`.
- `Mul` could leave a carry unresolved and corrupt a digit
  (`9.999999999999999999999999999999999999 * -2.00000000000000000060002`).
- `Mul` gave different answers for `overflow * 0` and `0 * overflow`.
- Division and multiplication set the inexact mark unreliably.
- Addition gave the wrong sign for `-1 + overflow`.
- Values marshalled by `encoding/json` that contained `<` did not unmarshal,
  because the encoder escapes it as `\u003c`.
- `UnmarshalText` and the SQL adapters used `unsafe` to view caller-owned
  bytes as a string. They now parse the bytes directly.
- `Quantize` of an inexact value under a half mode gave a definite, exact
  answer in a case it could not know: a step that is an odd number of units
  in the last place, with the value one unit short of the half-way point,
  where the digits it lost decide which way it goes. `~0.666...666` quantized
  to the last place came back as exactly `0.666...666` when the value it
  stands for, two thirds, rounds to `0.666...667`. It now returns the value
  as it is, still inexact, as `Round` already did at the last place.
- `Sum` of values that included an overflow could report an overflow for a
  total that might be back in range, when two or more inexact values pulled
  against it and the total was within a few units of the limit. Each inexact
  value now counts for one unit more than its digits, and the result is NaN
  unless the total is out of range even so.
- `UnmarshalJSON` refused the JSON escapes `\n`, `\t`, `\r` and `\f` around
  a number, while accepting the same white space written literally or as
  `\u000a`. It now reads them as `FromString` reads the characters.
- `AppendText` and `AppendFixed`, new in this release, wrote up to eight
  bytes past the text they returned when the buffer had 76 or more bytes of
  spare capacity. The text was right, but bytes a caller had already placed
  after it were overwritten. They now write only what they return.

### Added

- `MarshalJSONTo` on both types and on the nullable `nsql` types: the
  streaming method of `encoding/json/v2`, which `encoding/json` also uses in
  Go 1.27. It writes straight into the encoder's buffer. `json.Marshal` of a
  struct of two values goes from 3 allocations to 1, the document returned,
  and `json.MarshalEncode` to an encoder makes none. There is no
  `UnmarshalJSONFrom`: `UnmarshalJSON` already reads without allocating, and
  both packages call it 4% faster than they would the streaming method.
- `Parse` and `ParseBytes`: strict parsing for input that must be an ordinary
  number. Anything `FromString` would report through a mark (NaN, empty text,
  an overflow, digits past the 36th place) is an error wrapping `ErrNotExact`.
- Rounding modes `RoundHalfEven` (banker's rounding), `RoundCeiling` and
  `RoundFloor`. The values of the existing modes are unchanged.
- `Quantize(step, mode)`: round to a multiple of any step, such as a tick size.
- `Pow(exp int)`: integer powers, negative exponents included. The result is
  the true power truncated once at the 36th place, not the product of
  repeated truncating multiplications.
- `Avg`: the mean of the exact total, truncated once, so values near the top
  of the range average correctly.
- `Band` and `BandFunc`: gather a slice of records into price bands and
  merge the records that share a band, as a level-2 price feed is aggregated.
  One generic function serves both types through the new constraint `Number`;
  the result is built in a slice the caller provides, so nothing is
  allocated, and it is the same whatever order the input is in.
- `Mod`, `Floor`, `Ceil`, `Min`, `Max`.
- `IsNegative`, `IsPositive`, `IsInteger`, `IsExact`.
- `Int64() (int64, bool)`, which reports whether the whole part fitted.
- `FromBytes`, `MustFromString`.
- `StringFixed(places)` and `AppendFixed(buf, places)`.
- `AppendText`, `AppendBinary`, `MarshalBinary`, `UnmarshalBinary`
  (`encoding.TextAppender`, `encoding.BinaryAppender` and friends), and
  `ErrInvalidBinary`.
- `encoding/nsql`: the nullable types implement the text and binary
  marshalling interfaces themselves, so `Valid` survives encoding as text,
  XML or gob. An invalid value is empty text, or a single zero byte.
- `encoding/nproto`, a module of its own, carries both types in protocol
  buffer messages. `numeric.v1.N256` and `numeric.v1.N192` hold the
  fixed binary form and lose nothing; `NewN256`, `NewN192`, `Set`, `AsN256` and
  `AsN192` convert. `NewDecimalN256`, `FromDecimalN256` and their `N192`
  forms convert to and from Google's standard `google.type.Decimal`, strictly:
  only an exact number passes in either direction. The main module still has
  no dependencies.

### Performance

Measured on an Apple M4 Pro (arm64) against the original code in one
sitting; the full table is in the review in pull request 1. Across the 32 benchmarks the
original has, the geometric mean falls from 27.4 ns to 11.7 ns on amd64 and
arm64, and to 15.7 ns on the limb storage used elsewhere.

- On amd64 and arm64 a value is now held as 64-bit words, which Go passes in
  registers, and the common operations work on the words directly: add,
  subtract, multiply, divide, `DivRem`, `Mod`, `Quantize`, `Round`, compare,
  negate, `Abs`, `Int`, `Float64`, `FromInt`, a square, widening, narrowing
  and text output.
  Every other platform keeps the limb arrays, with straight-line code for
  add, subtract, multiply and the short divide. Results, text and encodings
  are the same on both; the size of each type is unchanged. The build tag
  `numeric_portable` selects the limb arrays on any platform.
- Addition is 3 times faster (5.7 to 1.8 ns) and subtraction 4 times (9.0 to
  2.3 ns).
- Division is 9 to 15 times faster for divisors of up to 18 significant
  digits (`Div` 274 to 23 ns, `DivRem` 307 to 21 ns), which take the
  dividend two limbs at a time.
- Multiplication works in base 1e18 and is 3.3 times faster (15.8 to 4.7
  ns), with a shorter form when both operands have at most 18 decimal places.
- `Float64` is about 17 times faster for values of up to nine decimals below
  2^53, and `FromFloat64` of a whole number skips the text round trip.
- `Pow(2)` is a single multiplication; the wide multiply behind `Pow`
  computes each cross product of a square once.
- `String`, `MarshalText` and `MarshalJSON` are about twice as fast and make
  one allocation instead of two to four.
- Slower than the original: `UnmarshalJSON` by about 2 ns (it now decodes
  string escapes and rejects malformed input) and parsing of long text by
  about 6%. On the word storage, division by a divisor that needs more than
  two limbs, the binary form and `Pow` above a square unpack the words into
  limbs and are 1 to 14 ns slower than on the limb storage.
- `fmt` formatting, `FromFloat64` and parsing no longer allocate.
- Every arithmetic, comparison, rounding and parsing operation on both types
  makes no allocations, whether called from inside or outside the package.
  Tests enforce both.

### Testing

- Every fast path is held bit for bit to the general routine it stands in
  for, on every pairing of operands chosen to sit on the boundaries, and the
  whole suite runs on both ways of storing a value.
- CI runs both storages on Linux amd64, Linux arm64, macOS arm64 and Windows
  amd64, and proves which one each job built; runs the general code on 386,
  arm, s390x, riscv64 and ppc64le; and runs the oldest supported Go.
- Every arithmetic and rounding operation is compared with `math/big` on
  hundreds of thousands of generated values per type, biased toward limb
  boundaries and runs of nines and zeros.
- The `checks` module compares every operation with shopspring/decimal
  exactly, where it previously compared only leading digits of four
  operations.
- The rules for overflow and NaN are checked against what they mean: each
  operand is given the set of true values it could stand for, the operation
  is carried out on the sets, and the library must answer with an overflow
  exactly when every possible result is out of range.
- Rounding of truncated values is checked against the rounding of the
  untruncated value, and for being idempotent.
- Fuzz targets cover parsing, arithmetic, rounding, powers and binary
  decoding.
- Three rounds of mutation testing found 209 behaviours no test pinned
  down; `mutation_test.go`, `kernel_test.go` and `laws_test.go` now do. The
  third round covers every source file and can be repeated with
  `scripts/mutate.py`. The mutants that still survived were then given to
  independent reviewers to break, which found 48 more behaviours to pin
  down and the `Quantize` and `Sum` defects above.
- What the marks claim is checked against exact rational arithmetic
  (`TestMarksAreSound`, and the fuzz target `FuzzMarks`). Each operand is
  exact, truncated or approximate; a truncated one stands for several true
  values across the unit it lost. Every operation is carried out on those
  true values with `math/big`, and a result must be unmarked only if every
  one of them gives exactly that value, marked `~` only if every one lies in
  the interval the mark means, and a certain overflow only if every one is
  out of range. Operations documented to keep a truncated value truncated
  must do so. `TestMarkChains` carries the true values through chains of two
  to six operations, so that what one operation returns is what the next is
  given. Twelve deliberate weakenings of the rules each fail one or both.
- An independent reviewer was then set to break the guarantee, and did, in
  three places: `Min` and `Max` against a value that claims nothing,
  `DivRem` by an overflow that is only judged to be one, and the one rounding
  case that cannot be settled. All three are fixed, in the table above, and
  each is caught by the two tests.
- A second reviewer attacked the repaired code with an oracle that checks a
  result against every real value its operands allow. Within one type it
  found no break. It found the cross-width overflow text, zero times a value
  that claims nothing, the order of a band's zero and the sign of a displayed
  zero, all in the table above. `TestNothingCertainOfNothing` checks the rule
  that now has no exceptions: no operation on a value that claims nothing
  returns one that claims anything.
- The rules for inexact values are checked against what the mark means:
  rounding by a model of the values a mark could stand for, and sums with
  inexact values among the operands by the interval oracle.
- `laws_test.go` checks the laws of arithmetic between the operations, with
  no oracle, and that `Numeric` and `N192`, whose multiply and divide are
  separate code, agree on every operation.
- The tests pass on 32-bit x86 and ARM, big-endian s390x, riscv64 and amd64
  under emulation (`scripts/platforms.sh`). CI runs them on Go 1.27.0, the
  oldest version the module supports.
- The database adapters are tested through `database/sql` itself, with an
  in-memory driver.
- Every code sample in the README is run by a test that checks the value the
  page states.
- `NUMERIC_SOAK=25 go test ./...` runs every generated test at 25 times its
  size, and `NUMERIC_SEED` moves them to values not tried before.
- `scripts/fuzz.sh` runs every fuzz target in turn. The parsing target now
  also checks that the Append methods write nothing but their result.
- A `.golangci.yml` enables 60 linters for both modules; the code passes
  them all. The few exceptions are annotated in place with their reason.
- Runnable examples were added for `Parse`, `IsExact`, `Max`, `Float64`,
  `IsInteger`, `MarshalBinary` and `AppendFixed`.
- `checks/cmd/compare` prints a side by side comparison of `float64`,
  shopspring/decimal and `numeric`: time, allocations and the error of each
  answer.
- `numeric24.go` and `encoding/nsql/sql24.go` are generated from their
  `Numeric` counterparts by `go generate`; a test fails if they are stale.
